package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// AI is additive to the rule-derived business-first baseline. Only a verified
// developer model of the requesting PAA account can modify draft code files.
const (
	dsModeDeterministic = "DETERMINISTIC"
	dsModeHybrid        = "HYBRID"
	dsModeDeveloper     = "DEVELOPER"
	dsReviewNone        = "NONE"
	dsReviewAssistant   = "ASSISTANCE"
	dsReviewDual        = "DUAL"
)

func dsValidGenerationMode(x string) bool {
	return x == dsModeDeterministic || x == dsModeHybrid || x == dsModeDeveloper
}
func dsValidReviewMode(x string) bool {
	return x == dsReviewNone || x == dsReviewAssistant || x == dsReviewDual
}
func dsUserEnterprise(a *App, owner int, requireDev bool) (AIConnection, string, error) {
	a.store.mu.RLock()
	var chosen AIConnection
	for _, x := range a.store.state.AIConnections {
		if x.UserID != owner || x.Provider != enterpriseProvider || x.Disabled || x.Status != "CONNECTED" {
			continue
		}
		if x.IsDefault || chosen.ID == 0 {
			chosen = x
		}
	}
	a.store.mu.RUnlock()
	if chosen.ID == 0 {
		return chosen, "", errors.New("اتصال سازمانی شخصی برای این کاربر موجود نیست")
	}
	if requireDev && chosen.EnterpriseDevVerifiedAt == "" {
		return chosen, "", errors.New("مدل Developer برای این توکن شخصی تأیید نشده است؛ از تنظیمات هوش مصنوعی آزمون هر دو مدل را انجام دهید")
	}
	key, err := a.decryptSecret(chosen.EncAccess)
	if err != nil {
		return chosen, "", errors.New("توکن سازمانی شخصی قابل رمزگشایی نیست؛ اتصال را دوباره ثبت کنید")
	}
	return chosen, key, nil
}
func dsAITransport(a *App, owner int, jobID string, developer bool) (string, string, error) {
	cfg, key, err := dsUserEnterprise(a, owner, developer)
	if err != nil {
		return "", "", err
	}
	tok, err := makeEnterpriseToken(key, cfg, owner, "paa-studio-"+jobID)
	if err != nil {
		return "", "", err
	}
	model := cfg.Model
	if developer {
		model = cfg.EnterpriseDevModel
	}
	if !validEnterpriseModel(model) {
		return "", "", errors.New("مدل انتخاب‌شده خارج از فهرست مدل‌های سازمانی است")
	}
	return tok, model, nil
}
func dsExtractJSON(input string) (map[string]any, error) {
	text := strings.TrimSpace(input)
	if strings.HasPrefix(text, "```") {
		if i := strings.Index(text, "\n"); i >= 0 {
			text = text[i+1:]
		}
		if i := strings.LastIndex(text, "```"); i >= 0 {
			text = text[:i]
		}
	}
	text = strings.TrimSpace(text)
	var x map[string]any
	if json.Unmarshal([]byte(text), &x) != nil || x == nil {
		return nil, errors.New("پاسخ AI مطابق JSON سوئگری توسعه نیست")
	}
	return x, nil
}
func dsAIProcess(a *App, run AnalysisRun, j *DSJob, files map[string][]byte, warnings *[]string) error {
	if j.GenerationMode == "" {
		j.GenerationMode = dsModeDeterministic
	}
	if j.ReviewMode == "" {
		j.ReviewMode = dsReviewNone
	}
	if j.GenerationMode == dsModeDeterministic && j.ReviewMode == dsReviewNone {
		return nil
	}
	var operations []TokenUsageOperation
	record := func(stage string) *UsageMeter {
		return &UsageMeter{capture: func(u AIUsage, measured bool) {
			op := TokenUsageOperation{Stage: stage, InputTokens: u.InputTokens, OutputTokens: u.OutputTokens, TotalTokens: u.TotalTokens, Measured: measured}
			operations = append(operations, op)
			// Durable progress: users can inspect token usage while later AI calls are active.
			dsMu.Lock()
			if live, err := dsLoadJob(a, j.ID); err == nil {
				live.AIOperations = append(live.AIOperations, op)
				if measured {
					live.TokenInput += u.InputTokens
					live.TokenOutput += u.OutputTokens
				}
				_ = dsUpdateJob(a, &live, "AI_USAGE", "مصرف گزارش‌شده مرحله «"+stage+"» ثبت شد", live.Progress)
			}
			dsMu.Unlock()
		}}
	}
	defer func() {
		j.AIOperations = append(j.AIOperations, operations...)
		for _, u := range operations {
			if u.Measured {
				j.TokenInput += u.InputTokens
				j.TokenOutput += u.OutputTokens
			}
		}
	}()
	_, bffHash := dsBFFMappingFromResources(a, j.Owner, run.BusinessID)
	hasBFF := bffHash != ""
	if j.GenerationMode != dsModeDeterministic {
		tok, model, err := dsAITransport(a, j.Owner, j.ID, true)
		if err != nil {
			return err
		}
		j.ModelUsed = model
		// Never allow the model to manufacture integration endpoints when BFF is unverified.
		candidates := []string{}
		for path := range files {
			if strings.HasSuffix(path, ".tsx") && !strings.Contains(path, "node_modules/") {
				candidates = append(candidates, path)
			}
		}
		sort.Strings(candidates)
		if len(candidates) == 0 {
			return errors.New("فایل React برای توسعه با مدل یافت نشد")
		}
		for index, path := range candidates {
			if index >= 4 {
				*warnings = append(*warnings, "برای کنترل Context فقط چهار فایل React اول وارد بازنویسی هوشمند شدند")
				break
			}
			original := string(files[path])
			if len(original) > 42000 {
				if j.GenerationMode == dsModeDeveloper {
					return errors.New("فایل انتخاب‌شده از بودجه ورودی بازنویسی هوشمند بزرگ‌تر است")
				}
				*warnings = append(*warnings, "فایل بزرگ خارج از پردازش AI نگه داشته شد: "+path)
				continue
			}
			controls := "سوئگر BFF برای این بیزنس تأیید نشده است: ساختار پیش‌نویس و وضعیت اتصال غیرفعال باید حفظ شود. هیچ endpoint یا DTO اختراعی اضافه نکن."
			if hasBFF {
				controls = "فقط از سوئگر BFF تأییدشده و فایل مرجع موجود استفاده کن؛ هیچ endpoint/field حدسی ایجاد نکن."
			}
			specPath := "sdd/specs/" + sddFeature(run) + "/spec.md"
			contractPath := "sdd/specs/" + sddFeature(run) + "/contracts/service-contracts.md"
			governingSpec := string(files[specPath])
			if len(governingSpec) > 9500 {
				governingSpec = governingSpec[:9500] + "\n[additional requirements remain in full specification]"
			}
			governingContract := string(files[contractPath])
			if len(governingContract) > 5000 {
				governingContract = governingContract[:5000] + "\n[full contract in artifact]"
			}
			prompt := fmt.Sprintf("Analysis ID: %d\nBusiness: %s\nFile: %s\nBFF mapping verified: %t\nRules: business-first; preserve the single page/form/table per business; related row actions belong in .modal.tsx; use TypeScript type not interface; do not replace resultData.items with content; preserve all imports and exports; no new libraries without contract.\n%s\n\nSPEC KIT SOURCE OF TRUTH (DO NOT INVENT):\n%s\n\nSWAGGER CONTRACT INVENTORY:\n%s\n\nSOURCE CODE:\n%s", run.ID, pstr(run.Analysis, "businessName", "documentTitle"), path, hasBFF, controls, governingSpec, governingContract, original)
			system := "You are a bank enterprise React/TypeScript programmer. Return ONLY JSON object {\"path\":\"...\",\"content\":\"complete TypeScript/React source\",\"notes\":\"one concise statement\"}. No markdown. Preserve functionality and source contract. Do not invent BFF endpoints, business rules, imports or third party packages. Never use interface; use type."
			output, e := dsStructuredAI(tok, model, system, prompt, dsPatchSchema(), record("توسعه: "+filepath.Base(path)))
			if e != nil {
				if j.GenerationMode == dsModeDeveloper {
					return e
				}
				*warnings = append(*warnings, "بازنویسی AI این فایل انجام نشد؛ نسخه قطعی نگهداری شد: "+path)
				continue
			}
			patch, e := dsExtractJSON(output)
			if e != nil {
				if j.GenerationMode == dsModeDeveloper {
					return e
				}
				*warnings = append(*warnings, "پاسخ Developer معتبر نبود؛ فایل اصلی حفظ شد: "+path)
				continue
			}
			newCode := asString(patch["content"])
			if asString(patch["path"]) != path || len(newCode) < 100 || len(newCode) > 70000 || (!strings.Contains(newCode, "export") && !strings.Contains(newCode, "const ")) || strings.Contains(newCode, "```") {
				if j.GenerationMode == dsModeDeveloper {
					return errors.New("پچ کد تولیدشده اعتبارسنجی ساختاری را پاس نکرد")
				}
				*warnings = append(*warnings, "پچ AI برای "+path+" رد شد و نسخه قبلی نگهداری شد")
				continue
			}
			if !hasBFF && (!strings.Contains(newCode, "BFF") || !strings.Contains(newCode, "غیرفعال")) {
				if j.GenerationMode == dsModeDeveloper {
					return errors.New("مدل توسعه بدون BFF معتبر، وضعیت منع اتصال را حفظ نکرد")
				}
				*warnings = append(*warnings, "خروجی AI شرط عدم اتصال بدون سوئگر BFF را رعایت نکرد؛ فایل اصلی حفظ شد")
				continue
			}
			files["evidence/ai-baseline/"+strings.ReplaceAll(path, "/", "_")] = []byte(original)
			files[path] = []byte(newCode)
			j.AIChangedFiles = append(j.AIChangedFiles, path)
		}
		if len(j.AIChangedFiles) == 0 && j.GenerationMode == dsModeDeveloper {
			return errors.New("مدل Developer هیچ فایل معتبر قابل اعمالی تولید نکرد")
		}
	}
	if j.ReviewMode != dsReviewNone {
		devSummary := map[string]string{}
		for p, b := range files {
			if strings.HasSuffix(p, ".tsx") && len(devSummary) < 4 {
				txt := string(b)
				if len(txt) > 12000 {
					txt = txt[:12000]
				}
				devSummary[p] = txt
			}
		}
		content, _ := json.Marshal(map[string]any{"analysisName": pstr(run.Analysis, "businessName", "documentTitle"), "code": devSummary, "bffConfirmed": hasBFF})
		report := map[string]any{"kind": "ADVISORY_ONLY", "reviewers": []any{}, "automaticallyApproved": false}
		models := []string{"assistance-model"}
		if j.ReviewMode == dsReviewDual {
			models = append(models, "developer-model")
		}
		for _, model := range models {
			tok, _, err := dsAITransport(a, j.Owner, j.ID, model == "developer-model")
			if err != nil {
				*warnings = append(*warnings, "بازبینی "+model+": "+err.Error())
				continue
			}
			system := "Inspect this banking React draft against supplied evidence only. Output JSON with keys findings (array of severity,file,reason,evidence), risks (array), recommendations (array). Do not approve build/deployment; missing monorepo tests must be identified. No credentials."
			out, err := dsStructuredAI(tok, model, system, string(content), dsReviewSchema(), record("بازبینی: "+model))
			if err != nil {
				*warnings = append(*warnings, "بازبینی "+model+" پاسخ نداد")
				continue
			}
			parsed, err := dsExtractJSON(out)
			if err != nil {
				*warnings = append(*warnings, "بازبینی "+model+" ساختار قابل استفاده ندارد")
				continue
			}
			report["reviewers"] = append(asSlice(report["reviewers"]), map[string]any{"model": model, "report": parsed})
		}
		raw, _ := json.MarshalIndent(report, "", "  ")
		files["evidence/AI_CODE_REVIEW.json"] = raw
		if len(asSlice(report["reviewers"])) == 0 {
			*warnings = append(*warnings, "بازبینی AI معتبر ثبت نشد؛ بازبینی انسانی همچنان الزامی است")
		}
	}
	return nil
}

func dsStructuredAI(token, model, instructions, input string, schema map[string]any, meter *UsageMeter) (string, error) {
	body := map[string]any{"model": model, "instructions": instructions, "input": responsesUserInput(input), "max_output_tokens": 7800, "stream": true, "store": false,
		"response_format": map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "paa_structured", "strict": true, "schema": schema}}}
	return callResponsesStreamOnce(token, body, meter)
}
func dsPatchSchema() map[string]any {
	return map[string]any{"type": "object", "properties": map[string]any{"path": map[string]any{"type": "string"}, "content": map[string]any{"type": "string"}, "notes": map[string]any{"type": "string"}}, "required": []string{"path", "content", "notes"}, "additionalProperties": false}
}
func dsReviewSchema() map[string]any {
	return map[string]any{"type": "object", "properties": map[string]any{"findings": map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{"severity": map[string]any{"type": "string"}, "file": map[string]any{"type": "string"}, "reason": map[string]any{"type": "string"}, "evidence": map[string]any{"type": "string"}}, "required": []string{"severity", "file", "reason", "evidence"}, "additionalProperties": false}}, "risks": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}, "recommendations": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}}, "required": []string{"findings", "risks", "recommendations"}, "additionalProperties": false}
}

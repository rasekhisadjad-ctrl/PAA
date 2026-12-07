package main

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var assistantSwaggerQuestion = regexp.MustCompile(`(?i)(swagger|سو[ئای]?گر|سواگر|openapi)`)
var assistantEnumRequest = regexp.MustCompile(`(?i)(enums?|اینام|اینوم)`)
var assistantRepairRequest = regexp.MustCompile(`(?i)(اصلاح|درستش کن|رفع|بازتولید|بازسازی|fix|repair)`)

func (a *App) assistantAnalysisSource(u *User, id string) (*AnalysisRun, string, string) {
	n, _ := strconv.Atoi(id)
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	run := a.store.runByIDLocked(n)
	if run == nil || run.Archived || !a.workspaceRunAllowed(u, *run) || !a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID) {
		return nil, "", ""
	}
	snapshot := *run
	snapshot.Analysis = assistantClone(run.Analysis)
	var doc, sw string
	if src := a.store.sourceByIDLocked(run.APIDocSourceID); src != nil && src.BusinessID == run.BusinessID {
		doc = src.Path
	}
	if ver := a.store.swaggerByIDLocked(run.SwaggerVersionID); ver != nil && ver.TeamID == run.TeamID {
		sw = ver.Path
	}
	return &snapshot, doc, sw
}

func (a *App) assistantPinnedSwagger(u *User, id string) string {
	run, _, sw := a.assistantAnalysisSource(u, id)
	if run == nil {
		return ""
	}
	if sw == "" {
		return "فایل نسخهٔ Swagger ثبت‌شده برای این تحلیل موجود نیست."
	}
	snapshot, err := parseSwaggerFile(sw)
	if err != nil {
		return "فایل نسخهٔ Swagger ثبت‌شده برای این تحلیل باز شد ولی قابل پردازش نبود."
	}
	selected := map[string]bool{}
	for _, raw := range asSlice(run.Analysis["services"]) {
		service := anyMap(raw)
		c := anyMap(service["effectiveContract"])
		selected[strings.ToUpper(pstr(c, "method"))+" "+normalizedDocEndpoint(pstr(c, "endpoint"))] = true
	}
	var out strings.Builder
	fmt.Fprintf(&out, "نسخهٔ Swagger مبنای همین تحلیل خوانده شد. تعداد عملیات در این فایل: %d. عملیات منطبق و مقادیر صریح سوئگر:\n", len(snapshot.Endpoints))
	for _, ep := range snapshot.Endpoints {
		if !selected[strings.ToUpper(ep.Method)+" "+normalizedDocEndpoint(ep.Path)] {
			continue
		}
		fmt.Fprintf(&out, "%s %s\n", ep.Method, ep.Path)
		for _, fields := range [][]map[string]any{ep.Request, ep.Response} {
			for _, field := range fields {
				if vals := asSlice(field["enumValues"]); len(vals) > 0 {
					fmt.Fprintf(&out, "  %s: %v\n", pstr(field, "technicalName"), vals)
				}
				if out.Len() >= 5500 {
					return assistantLimitText(out.String(), 5500)
				}
			}
		}
	}
	return out.String()
}

func (a *App) assistantEnumRepair(j *assistantJob, id string) (string, error) {
	if j.user.Role == "VIEWER" {
		return "", errors.New("این حساب فقط مجوز مشاهده دارد")
	}
	run, path, _ := a.assistantAnalysisSource(&j.user, id)
	if run == nil || run.Analysis == nil || run.Status == "RUNNING" || run.Status == "QUEUED" {
		return "", errors.New("تحلیل تکمیل‌شدهٔ قابل ویرایش در دسترس نیست")
	}
	if !isDOCX(path) {
		return "", errors.New("فایل Word مبنای همان تحلیل در دسترس نیست")
	}
	recovered := mergeTitledDOCXEnums(nil, path)
	if len(recovered) == 0 {
		return "", errors.New("در سند مبنا جدول Enum با مقدارهای صریح پیدا نشد")
	}
	candidate := assistantClone(run.Analysis)
	enums := append([]any{}, asSlice(candidate["enums"])...)
	var recoveredNames []string
	for _, item := range recovered {
		name := pstr(anyMap(item), "name")
		slot := -1
		for i, existing := range enums {
			if strings.EqualFold(pstr(anyMap(existing), "name"), name) {
				slot = i
				break
			}
		}
		if slot < 0 {
			enums = append(enums, item)
			recoveredNames = append(recoveredNames, name)
			continue
		}
		if len(asSlice(anyMap(enums[slot])["values"])) == 0 {
			anyMap(item)["fieldRefs"] = anyMap(enums[slot])["fieldRefs"]
			enums[slot] = item
			recoveredNames = append(recoveredNames, name)
		}
	}
	if len(recoveredNames) == 0 {
		return "جدول‌های Enum سند مبنا پیش‌تر در نتیجه ثبت شده‌اند.", nil
	}
	candidate["enums"] = enums
	applySourceTableRules(candidate, path)
	linkDOCXEnumFields(candidate)
	candidate["documentationPresentationVersion"] = enumPresentationVersion
	msg := fmt.Sprintf("بازیابی مقادیر مستند برای %d Enum و تولید دوبارهٔ خروجی‌های تحلیل. گروه‌ها: %s", len(recoveredNames), strings.Join(recoveredNames, "، "))
	p := assistantProposal{ID: assistantID(), RunID: run.ID, Base: assistantFingerprint(run.Analysis), Summary: msg, Candidate: candidate, Before: run.Analysis}
	j.addProposal(p)
	return msg + " آمادهٔ تأیید است.", nil
}

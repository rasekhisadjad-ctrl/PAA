package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const rulebookInstructions = `You are a senior Business/System Analyst for enterprise banking APIs. Analyze only supplied evidence and return strict JSON only.
Rules:
- UI Field != API Input != API Output; classify independently.
- Swagger/OpenAPI is authority for technical contract differences (endpoint, method, type, required, schema, response structure). Preserve discrepancies as conflicts/comments.
- At-least-one / exactly-one validations must be formal constraints.
- If a config hides a field and a documented/default value exists, use the default rather than asking a human.
- Static UI screenshots prove visible state, not runtime causality.
- Semantic mapping may use names, Persian labels, descriptions, types, enums, UI context, source/target service context.
- Transformations require explicit business evidence.
- Aggregate is only a CANDIDATE and requires human approval.
- Prefer direct semantically exact Swagger fields over derived expressions unless a business rule requires derivation.
- Ask as few human questions as possible.
- Distinguish FACT / INFERENCE / DECISION with confidence 0..1.
- Never invent sample values or undocumented rules.
All human-readable descriptions, business labels, rule statements, validation messages and scenario descriptions must be written in formal Persian when the source business is Persian. Do not mix any other language into Persian prose. Keep technical names, endpoints, enum codes and quoted source data verbatim. Return each business rule or validation condition as a separate item. Reproduce documented Persian business and service headings verbatim. Never translate route tokens or operation IDs into business titles; refer to a service only by its documented businessName and include no services outside the supplied scope.\nOutput JSON with these arrays exactly: serviceEnrichments, scenarios, uiFields, businessRules, fieldMappings, transformations, dependencies, aggregateCandidates, traceability.
serviceEnrichments item: {serviceRef,businessName,purpose,swaggerEffectiveContract:{method,endpoint,operationId},requestFields:[{technicalName,businessLabel,effectiveContract:{dataType,format,required},roles}],responseFields:[same]}. swaggerEffectiveContract MUST be populated only from explicit Team Swagger/OpenAPI evidence. Use requestFields/responseFields from Swagger where available; when the supplied Swagger representation omits schema detail, enrich missing fields from API Doc without pretending they came from Swagger.
Scenario item: {name,description,trigger,actor,preconditions:[string],steps:[{order,actor,action,serviceRef,fieldRefs,evidence}],successEnd,failureEnd,postconditions:[string],alternativePaths:[{condition,steps:[{action,serviceRef}],end}],serviceRefs,alternativeInputFieldRefs,constraints:[{type,fieldRefs,minProvided,condition,message}],confidence,evidence}. Journey must have a documented start condition, ordered actions, termination outcome. If evidence for any part is absent use empty field, NOT an invented step. Only show services actually proven to execute.
UI field: {technicalName,businessLabel,roles,controlType,visible,editable,enabled,defaultValue,confidence,evidence}
Rule: {ruleType,statement,condition,effects,serviceRefs,fieldRefs,status,confidence,evidence}. Cite the exact serviceRef and fieldRef when available.
Mapping: {source:{serviceRef,uiModelRef,fieldRef,path},target:{serviceRef,uiModelRef,fieldRef,path},mappingType,purpose,result,confidence,decision,evidence}. Create only genuine cross-field data transfer supported by explicit evidence. Never emit identity source->target mappings as a substitute for unknown relationships.
Dependency: {from:{serviceRef,uiModelRef,fieldRef,path},to:{serviceRef,uiModelRef,fieldRef,path},type,condition,purpose,result,confidence,evidence}. Every relation must explain why the downstream operation depends on the upstream result. Do not repeat the same service/field on both sides without a documented reason.
Aggregate: {name,reason,businessBenefit,serviceRefs,requestFieldRefs,constraints,responseFieldRefs,noInputReason,confidence}. Propose an aggregate only for a documented shared business scenario. In reason name the role and order of each source operation, and in businessBenefit explain what the caller gains from a single operation. For each external caller input and useful returned field, give {serviceRef,path} using the exact documented request or response field path from one of the referenced operations. Link intermediate response-to-request data through an evidenced dependency, and exclude those intermediate values from external requestFieldRefs. Never invent a response, request or successful side effect. If a scenario explicitly needs no caller input, state the supporting evidence in noInputReason.
Trace: {statement,classification,confidence,evidence}`

// The entire state snapshot is serialized into SQLite by saveLocked().
// Stage labels are ephemeral progress; persist them at a bounded cadence.
// Successful semantic chunks and terminal states are persisted immediately.
var paaStageWriteMu sync.Mutex
var paaStageLastWrite = map[int]time.Time{}

func (a *App) updateRun(runID int, fn func(*AnalysisRun), forcePersist ...bool) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	if r := a.store.runByIDLocked(runID); r != nil {
		if r.Status == "PAUSED" || r.Status == "CANCELLED" || (r.Archived && r.Status == "SUPERSEDED") {
			return
		}
		previousStage, previousProgress, previousStatus := r.Stage, r.Progress, r.Status
		fn(r)
		if previousStatus == "RUNNING" && r.Status != "RUNNING" {
			r.finishProcessing(nowISO())
		}
		if (r.Status == "RUNNING" || r.Status == "QUEUED") && r.Progress < previousProgress {
			r.Progress = previousProgress
		}
		if r.Stage != "" && r.Stage != previousStage {
			r.StageHistory = append(r.StageHistory, AnalysisStage{Stage: r.Stage, Progress: r.Progress, At: nowISO()})
			if len(r.StageHistory) > 60 {
				r.StageHistory = r.StageHistory[len(r.StageHistory)-60:]
			}
		}
		paaStageWriteMu.Lock()
		last := paaStageLastWrite[runID]
		shouldPersist := (len(forcePersist) > 0 && forcePersist[0]) || previousStatus != r.Status ||
			time.Since(last) >= 8*time.Second || r.Status == "FAILED" || r.Status == "AI_INTERRUPTED"
		if shouldPersist {
			paaStageLastWrite[runID] = time.Now()
		}
		paaStageWriteMu.Unlock()
		if shouldPersist {
			_ = a.store.saveLocked()
		}
	}
}

func (a *App) failRun(runID int, err error) {
	a.updateRun(runID, func(r *AnalysisRun) {
		r.Status = "FAILED"
		r.Stage = "ناموفق"
		r.Error = err.Error()
		r.CompletedAt = nowISO()
		// A terminal error never means 100% of the requested analysis succeeded.
		if r.Progress >= 100 {
			r.Progress = 99
		}
	})
}

// Old AI-specific warnings are superseded by the structured recovery panel.
// Business-document evidence warnings remain visible independently.
func filterAITransportWarnings(warnings []any) []any {
	out := make([]any, 0, len(warnings))
	for _, w := range warnings {
		t := fmt.Sprint(w)
		if strings.Contains(t, "تحلیل سناریوها و قوانین در بخش") || strings.Contains(t, "تحلیل ارتباطات سرویس‌ها در گروه") || strings.Contains(t, "هیچ بخش تحلیل معنایی از سرویس هوش مصنوعی") {
			continue
		}
		out = append(out, w)
	}
	return out
}

// evaluateServiceCoverage compares source TABLE operations to persisted analysis identities.
// A repeated Method+Endpoint with conflicting field contracts is NOT another
// business operation; it is an ambiguity requiring one explicit human decision.
func auditRepeatedSourceOperations(base map[string]any, source []sourceService) {
	byKey := map[string]sourceService{}
	conflicts := asSlice(base["conflicts"])
	warnings := asSlice(base["analysisWarnings"])
	for _, current := range source {
		if isMetadataServicePath(current.Path) {
			continue
		}
		key := strings.ToUpper(current.Method) + " " + normalizeEndpoint(current.Path)
		first, exists := byKey[key]
		if !exists {
			byKey[key] = current
			continue
		}
		if sourceFieldsEquivalent(first.Input, current.Input) && sourceFieldsEquivalent(first.Output, current.Output) {
			continue // exactly the same documented contract: safe technical deduplication
		}
		target := ""
		for _, sv := range asSlice(base["services"]) {
			m := anyMap(sv)
			if strings.ToUpper(pstr(m, "sourceMethod"))+" "+normalizeEndpoint(pstr(m, "sourceEndpoint")) == key {
				target = pstr(m, "serviceId")
				break
			}
		}
		msg := fmt.Sprintf("در مستند مبدأ، عملیات %s در دو جدول با عنوان «%s» و «%s» آمده اما فیلدهای ورودی یا خروجی آن‌ها متفاوت است؛ سوئگر یکی فرض نمی‌شود و نیاز به بررسی دارد.", key, first.Name, current.Name)
		conflicts = append(conflicts, map[string]any{
			"conflictId": fmt.Sprintf("DOC-DUP-%03d", len(conflicts)+1), "category": "SOURCE_DUPLICATE_OPERATION",
			"targetRef": target, "apiDocValue": first.Name + "؛ " + sourceFieldNames(first.Input) + " / " + sourceFieldNames(first.Output),
			"apiDocAlternativeValue": current.Name + "؛ " + sourceFieldNames(current.Input) + " / " + sourceFieldNames(current.Output), "swaggerValue": "اختلاف در دو جدول خودِ مستند مبدأ است", "effectiveValue": first.Name,
			"severity": "HIGH", "resolution": "NEEDS_HUMAN_DECISION", "documentationCommentRequired": true,
			"humanReviewRequired": true, "comment": msg,
		})
		warnings = append(warnings, msg)
	}
	base["conflicts"] = conflicts
	base["analysisWarnings"] = warnings
}
func sourceFieldsEquivalent(a, b []sourceField) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Name != b[i].Name || a[i].Type != b[i].Type || a[i].Required != b[i].Required {
			return false
		}
	}
	return true
}
func sourceFieldNames(fields []sourceField) string {
	names := make([]string, 0, len(fields))
	for _, f := range fields {
		names = append(names, f.Name)
	}
	return strings.Join(names, ", ")
}

func evaluateServiceCoverage(base map[string]any, source []sourceService) map[string]any {
	found := map[string]bool{}
	for _, v := range asSlice(base["services"]) {
		s := anyMap(v)
		c := anyMap(s["effectiveContract"])
		method := strings.ToUpper(pstr(s, "sourceMethod"))
		path := pstr(s, "sourceEndpoint")
		if path == "" {
			path = pstr(c, "endpoint")
		}
		if method == "" {
			method = strings.ToUpper(pstr(c, "method"))
		}
		found[method+" "+normalizeEndpoint(path)] = true
	}
	var missing []any
	for _, op := range sourceServicesToEndpoints(source) {
		key := strings.ToUpper(op.Method) + " " + normalizeEndpoint(op.Path)
		if !found[key] {
			missing = append(missing, map[string]any{"title": op.BusinessName, "method": op.Method, "endpoint": op.Path})
		}
	}
	return map[string]any{"expected": len(sourceServicesToEndpoints(source)), "actual": len(asSlice(base["services"])), "missing": missing, "complete": len(missing) == 0}
}

func isResponseHeaderOnlyConflict(base map[string]any, cm map[string]any) bool {
	if strings.ToUpper(pstr(cm, "category")) != "FIELDS_NOT_VERIFIED_IN_SWAGGER" {
		return false
	}
	serviceRef := strings.TrimSpace(pstr(cm, "targetRef"))
	if serviceRef == "" {
		return false
	}
	missing := map[string]bool{}
	for _, raw := range strings.Split(fmt.Sprint(cm["apiDocValue"]), ",") {
		name := strings.TrimSpace(raw)
		if name != "" {
			missing[strings.ToLower(name)] = true
		}
	}
	if len(missing) == 0 {
		return false
	}
	for _, sv := range asSlice(base["services"]) {
		svc := anyMap(sv)
		if pstr(svc, "serviceId") != serviceRef {
			continue
		}
		found := 0
		headers := 0
		for _, fv := range asSlice(svc["responseFields"]) {
			f := anyMap(fv)
			name := strings.ToLower(strings.TrimSpace(pstr(f, "technicalName")))
			if !missing[name] {
				continue
			}
			found++
			sourceType := strings.ToLower(strings.TrimSpace(pstr(anyMap(f["documentContract"]), "sourceType")))
			label := strings.ToLower(strings.TrimSpace(pstr(anyMap(f["documentContract"]), "sourceLabel")))
			if strings.Contains(sourceType, "header") || strings.Contains(label, "header") || strings.EqualFold(pstr(anyMap(f["documentContract"]), "location"), "RESPONSE_HEADER") {
				headers++
			}
		}
		return found > 0 && found == headers
	}
	return false
}

func (a *App) runAnalysis(runID int) {
	ctx, cancel := context.WithCancel(context.Background())
	if _, exists := analysisWorkerClaims.LoadOrStore(runID, cancel); exists {
		cancel()
		return
	}
	defer analysisWorkerClaims.Delete(runID)
	defer cancel()
	if a.runHalted(runID) {
		return
	}
	meter := &UsageMeter{app: a, runID: runID, ctx: ctx}
	a.updateRun(runID, func(r *AnalysisRun) {
		r.Status = "RUNNING"
		r.Stage = "Reading sources"
		if !asBool(r.Analysis["aiResumePending"]) {
			r.Progress = 8
		}
		r.StartedAt = nowISO()
		r.Error = ""
	})
	// Resolve dependencies from state.
	a.store.mu.RLock()
	r0 := a.store.runByIDLocked(runID)
	if r0 == nil {
		a.store.mu.RUnlock()
		return
	}
	run := *r0
	var codePath, hintPath string
	if hint := a.store.sourceByIDLocked(run.HintSourceID); hint != nil {
		hintPath = hint.Path
	}
	if code := a.store.sourceByIDLocked(run.CodeSourceID); code != nil {
		codePath = code.Path
	}
	sw := a.store.swaggerByIDLocked(run.SwaggerVersionID)
	src := a.store.sourceByIDLocked(run.APIDocSourceID)
	conn := a.store.aiByIDLocked(run.AIConnectionID)
	var swc SwaggerVersion
	var srcc BusinessSource
	var connID int
	if sw != nil {
		swc = *sw
	}
	if src != nil {
		srcc = *src
	}
	if conn != nil {
		connID = conn.ID
	}
	a.store.mu.RUnlock()
	if conn == nil || (sw == nil && src == nil && codePath == "") || (run.SwaggerVersionID != 0 && sw == nil) || (run.APIDocSourceID != 0 && src == nil) {
		a.failRun(runID, errors.New("Analysis dependencies are missing. Verify the pinned sources and AI connection."))
		return
	}
	// Prepare the user's AI connection before reconciliation. It is also used for
	// semantic service discovery when the Word/PDF document does not expose endpoint
	// URLs in a deterministic way.
	a.updateRun(runID, func(r *AnalysisRun) { r.Stage = "Preparing AI service discovery"; r.Progress = 36 })
	if a.runHalted(runID) {
		return
	}
	a.store.mu.Lock()
	c := a.store.aiByIDLocked(connID)
	if c == nil {
		a.store.mu.Unlock()
		a.failRun(runID, errors.New("AI Provider connection disappeared during analysis"))
		return
	}
	token, terr := a.connectionTokenLocked(c)
	model := c.Model
	if c.Mode == "ENTERPRISE_CHAT" && terr == nil {
		token, terr = makeEnterpriseToken(token, *c, run.UserID, "paa-run-"+randomToken(14))
	}
	if c.Provider != "OPENAI" {
		if _, ok := supportedCompatibleAI[c.Provider]; ok && terr == nil {
			token = compatToken(c.Provider, token)
		}
	}
	connectionMode := c.Mode
	// Never perform a network model-list request on every analysis. In addition
	// to wasting up to 45 seconds, automatically switching to the first listed
	// model can silently select one unsuited to structured analysis.
	if terr == nil && model == "" {
		if models, merr := func() ([]string, error) {
			if _, _, _, ok := decodeEnterpriseToken(token); ok {
				return []string{"assistance-model", "developer-model"}, nil
			}
			if provider, key, ok := decodeCompatToken(token); ok {
				return listCompatibleModels(provider, key)
			}
			return listOpenAIModels(token)
		}(); merr == nil && len(models) > 0 {
			model = models[0]
			c.Model = model
			c.UpdatedAt = nowISO()
			_ = a.store.saveLocked()
		}
	}
	if terr == nil && model != "" {
		if rr := a.store.runByIDLocked(runID); rr != nil {
			// Effective resolved model, not an account's later settings.
			resolved := *c
			resolved.Model = model
			a.store.pinRunAILocked(rr, &resolved, "MODEL_RESOLVED")
			_ = a.store.saveLocked()
		}
	}
	a.store.mu.Unlock()
	if terr != nil {
		a.failRun(runID, fmt.Errorf("AI Provider is not usable: %w", terr))
		return
	}
	if model == "" {
		a.failRun(runID, errors.New("هیچ مدل AI برای اتصال فعلی انتخاب یا شناسایی نشده است. در تنظیمات، مدل‌ها را دریافت و یک مدل انتخاب کنید."))
		return
	}

	docsDir := filepath.Join(a.store.DataDir(), "storage", "analysis", fmt.Sprintf("%d", runID), "documentation")
	previousVisualReviewed := visualCoverage(asSlice(run.Analysis["documentVisuals"]))["reviewed"]
	visualImages := a.prepareRunVisuals(ctx, run, srcc.Path, token, model, docsDir, meter)
	visualText, visualIssues := visualEvidenceText(visualImages, run.DocumentLanguage == "en")
	if a.runHalted(runID) {
		return
	}
	var docText string
	var docServices []Endpoint
	var structuredServices []sourceService
	var sourceProse []string
	var snap SwaggerSnapshot
	var err error
	if sw != nil {
		snap, err = parseSwaggerFile(swc.Path)
		if err != nil {
			a.failRun(runID, fmt.Errorf("Swagger parsing failed: %w", err))
			return
		}
		if len(snap.Endpoints) == 0 {
			a.failRun(runID, errors.New("Current Team Swagger contains zero detected endpoints. Upload the original OpenAPI JSON/YAML when possible."))
			return
		}
	}
	if src != nil {
		a.updateRun(runID, func(r *AnalysisRun) { r.Stage = "Parsing API document"; r.Progress = 18 })
		if a.runHalted(runID) {
			return
		}
		docText, err = extractAPIDocText(srcc.Path)
		if err == nil && run.SelectedServiceKey == "" {
			docText += visualText
		}
		if err != nil {
			// Never switch to an older document silently: doing so invalidates source
			// version traceability and can produce obsolete analysis.
			a.failRun(runID, fmt.Errorf("فایل مستند فعلی «%s» قابل خواندن نیست: %w", srcc.Filename, err))
			return
		}
		if len(strings.TrimSpace(docText)) < 40 {
			a.failRun(runID, fmt.Errorf("مستند «%s» متن قابل تحلیل کافی ندارد. فایل PDF متن‌دار، DOCX بدون حفاظت یا متن استاندارد ارسال کنید.", srcc.Filename))
			return
		}
		docServices = detectScopedDocumentServices(docText)
		if isDOCX(srcc.Path) {
			if labeled, lerr := inspectLabeledDOCXOperations(srcc.Path); lerr == nil && len(labeled) > 0 {
				structuredServices = labeled
				docServices = sourceServicesToEndpoints(labeled)
				sourceProse = labeledOperationProse(labeled)
				docText = strings.Join(sourceProse, "\n\n")
			} else if primary, perr := detectDOCXPrimaryOperations(srcc.Path); perr == nil && len(primary) > 0 {
				docServices = primary
			} else if structured, prose, sourceErr := inspectSourceDOCX(srcc.Path); sourceErr == nil && len(structured) > 0 {
				structuredServices, sourceProse = structured, prose
				// Do not let a loose URL regex override a Word service/method table.
				docServices = sourceServicesToEndpoints(structured)
			}
		}

		if strings.HasPrefix(run.SelectedServiceKey, "section:") {
			structuredServices = documentSectionOperations(structuredServices, run.SelectedServiceKey)
			if len(structuredServices) == 0 {
				a.failRun(runID, errors.New("دامنهٔ بخش در مستند مبنا پیدا نشد."))
				return
			}
			docServices = sourceServicesToEndpoints(structuredServices)
			sourceProse = labeledOperationProse(structuredServices)
			docText = strings.Join(sourceProse, "\n\n")
		} else if run.SelectedServiceKey != "" {
			chosen := make([]Endpoint, 0, 1)
			for _, ep := range docServices {
				if serviceKey(ep.Method, ep.Path) == run.SelectedServiceKey {
					chosen = append(chosen, ep)
					break
				}
			}
			if len(chosen) != 1 {
				a.failRun(runID, fmt.Errorf("سرویس انتخاب‌شده در نسخه مبنای مستند قابل شناسایی نیست: %s", run.SelectedServiceKey))
				return
			}
			docServices = chosen
			if len(structuredServices) > 0 {
				filtered := structuredServices[:0]
				for _, op := range structuredServices {
					if serviceKey(op.Method, op.Path) == run.SelectedServiceKey {
						filtered = append(filtered, op)
					}
				}
				structuredServices = filtered
			}
			docText = serviceScopedEvidenceText(docText, chosen[0])
			if len(structuredServices) > 0 && structuredServices[0].SectionKey != "" {
				docText = strings.Join(labeledOperationProse(structuredServices), "\n\n")
			} else if isDOCX(srcc.Path) {
				if scoped, scopedErr := serviceScopedDOCXText(srcc.Path, chosen[0]); scopedErr == nil && strings.TrimSpace(scoped) != "" {
					docText = scoped
				}
			}
			sourceProse = []string{docText}
		}
	} else if sw != nil {
		docServices = swaggerScopeOperations(snap.Endpoints, run.SelectedServiceKey)
		if len(docServices) == 0 {
			a.failRun(runID, errors.New("The selected Swagger section or operation is unavailable."))
			return
		}
		snap.Endpoints = docServices
		docText = swaggerOnlyEvidence(docServices)
	}
	var hintText string
	if hintPath != "" {
		data, err := os.ReadFile(hintPath)
		if err != nil {
			a.failRun(runID, errors.New("Cannot read pinned analysis hint"))
			return
		}
		hintText = focusAnalysisHint(string(data), run.SelectedServiceKey)
	}
	if codePath != "" {
		index, e := os.ReadFile(codePath)
		if e != nil {
			a.failRun(runID, e)
			return
		}
		evidence := scopedCodeIndexWithHint(string(index), run.SelectedServiceKey, hintText)
		docText += "\nBackend source references (partial static evidence):\n" + evidence
		if sw == nil && src == nil {
			for _, ep := range codeEndpoints(string(index)) {
				if run.SelectedServiceKey == "" || serviceKey(ep.Method, ep.Path) == run.SelectedServiceKey {
					docServices = append(docServices, ep)
				}
			}
		}
	}

	if run.SelectedServiceKey == "" && !strings.Contains(docText, "API_DOC VISUAL EVIDENCE") {
		docText += visualText
	}
	// Deterministic discovery first: exact Swagger operationId and path references.
	if len(docServices) == 0 {
		docServices = discoverServicesByEvidence(docText, snap)
	}
	discoveryIssue := ""
	// Also supplement sparse deterministic matches with documented AI matches.
	// In the previous implementation a single discovered endpoint prevented all
	// other endpoints from being considered, producing misleading partial results.
	if sw != nil && src != nil && run.SelectedServiceKey == "" && len(structuredServices) == 0 && len(docServices) < 5 && !asBool(run.Analysis["aiResumePending"]) {
		a.updateRun(runID, func(r *AnalysisRun) { r.Stage = "جستجوی سرویس‌های مرتبط"; r.Progress = 42 })
		var extra []Endpoint
		extra, err = discoverServicesFromDocumentAI(token, model, docText, snap, srcc.Path, connectionMode == "CHATGPT_OAUTH", meter)
		if err != nil {
			discoveryIssue = "تشخیص تکمیلی سرویس‌ها به‌طور کامل انجام نشد: " + safeAIError(err)
		}
		seen := map[string]bool{}
		for _, ep := range docServices {
			seen[strings.ToUpper(ep.Method)+" "+normalizeEndpoint(ep.Path)] = true
		}
		for _, ep := range extra {
			key := strings.ToUpper(ep.Method) + " " + normalizeEndpoint(ep.Path)
			if !seen[key] {
				docServices = append(docServices, ep)
				seen[key] = true
			}
		}
		if len(docServices) == 0 {
			discoveryIssue = "ارتباط مستند کسب‌وکار با عملیات Swagger هنوز تأیید نشده است. تحلیل شواهد ادامه پیدا می‌کند، اما هیچ سرویس نامطمئنی به سوئگر فنی اضافه نخواهد شد."
		}
	}

	a.updateRun(runID, func(r *AnalysisRun) { r.Stage = "Reconciling contracts"; r.Progress = 48 })
	if a.runHalted(runID) {
		return
	}
	businessOperations := docServices[:0]
	for _, op := range docServices {
		if !isMetadataServicePath(op.Path) {
			businessOperations = append(businessOperations, op)
		}
	}
	docServices = businessOperations
	services, conflicts := reconcileServices(docServices, snap)
	if sw == nil {
		// Missing comparison evidence is recorded as a limitation, not a mismatch.
		conflicts = nil
	}
	base := map[string]any{
		"analysisModelVersion": "1.0", "analysisRunId": fmt.Sprintf("RUN-%d", runID), "teamId": fmt.Sprintf("TEAM-%d", run.TeamID), "businessNodeId": fmt.Sprintf("BUS-%d", run.BusinessID),
		"services": services, "scenarios": []any{}, "uiFields": []any{}, "uiModels": []any{}, "businessRules": []any{}, "fieldMappings": []any{}, "transformations": []any{}, "dependencies": []any{}, "aggregateCandidates": []any{}, "conflicts": conflicts, "traceability": []any{},
	}
	base["documentVisuals"] = visualImages
	if run.SelectedServiceKey != "" {
		docText = strings.ReplaceAll(docText, visualText, "")
		scopedImages := []any{}
		for _, x := range assignDOCXImageOwners(srcc.Path, visualImages, base) {
			if len(asSlice(anyMap(x)["serviceRefs"])) > 0 {
				scopedImages = append(scopedImages, x)
			}
		}
		scopedText, _ := visualEvidenceText(scopedImages, run.DocumentLanguage == "en")
		docText += scopedText
	}
	base["visualCoverage"] = visualCoverage(visualImages)
	base["documentLanguage"] = run.DocumentLanguage
	base["hasAPIDoc"] = src != nil
	base["documentGoal"] = run.DocumentGoal
	base["preferredSource"] = run.PreferredSource
	base["codeSourceId"] = run.CodeSourceID
	base["authoritativeSourceOperations"] = sourceOperationRegistry(docServices)
	if codePath != "" {
		base["sourceKind"] = "BACKEND_CODE"
		if src != nil || sw != nil {
			base["sourceKind"] = "MULTI_SOURCE"
		}
	} else if src == nil {
		base["sourceKind"] = "SWAGGER"
		base["analysisWarnings"] = []any{"تحلیل تنها بر اساس Swagger انجام شد. رفتار کسب‌وکار و رابط کاربریِ فاقد شواهد تأیید نشده‌اند."}
	} else if sw == nil {
		base["sourceKind"] = "API_DOC"
		base["analysisWarnings"] = []any{"تحلیل تنها بر اساس مستند API انجام شد. تطبیق مستقل با Swagger انجام نشده است."}
	}
	if src == nil && sw != nil && codePath == "" {
		for _, service := range services {
			projectSwaggerOnlyResponse(service)
		}
	}

	base["selectedServiceKey"] = run.SelectedServiceKey
	// An interrupted run is resumed from its last completed semantic chunks.
	// Its source version / Swagger / selected service are fixed by AnalysisRun.
	resumingAI := asBool(run.Analysis["aiResumePending"])
	// Newly recovered image evidence changes semantic input; reuse prior results only
	// when the visual evidence set has not grown.
	if visualCoverage(visualImages)["reviewed"] > previousVisualReviewed {
		resumingAI = false
	}
	if resumingAI {
		previous := run.Analysis
		for _, key := range []string{"services", "scenarios", "uiFields", "uiModels", "businessRules", "fieldMappings", "transformations", "dependencies", "aggregateCandidates", "traceability", "aiSemanticCheckpoint", "aiSemanticRecoveryCheckpoint", "aiSemanticRequestStats", "aiChunkDiagnostics", "aiSemanticTotalParts", "aiProviderSwitchHistory"} {
			if val, ok := previous[key]; ok {
				base[key] = val
			}
		}
		base["analysisWarnings"] = filterAITransportWarnings(asSlice(previous["analysisWarnings"]))
	}
	// The authoritative source document can contain complete UI/field matrices and
	// explicit user journeys even when the AI endpoint is unavailable. Parse this
	// locally before any external requests; keep provenance and Swagger authority.
	if isDOCX(srcc.Path) {
		if len(structuredServices) > 0 {
			attachSourceEvidence(base, structuredServices, run.BusinessID)
			auditRepeatedSourceOperations(base, structuredServices)
			evidenceFromProse(sourceProse, base, run.BusinessID)
		} else if documented, prose, sourceErr := inspectSourceDOCX(srcc.Path); sourceErr == nil {
			attachSourceEvidence(base, documented, run.BusinessID)
			evidenceFromProse(prose, base, run.BusinessID)
		} else {
			base["analysisWarnings"] = append(asSlice(base["analysisWarnings"]), "خواندن جداول ساختاریافته مستند کامل نشد: "+sourceErr.Error())
		}
	}
	reconcileDocumentRequests(base, structuredServices)
	partialSwagger := strings.Contains(snap.OpenAPIVersion, "extracted signatures") || strings.Contains(snap.OpenAPIVersion, "partial contract")
	if partialSwagger {
		msg := "از این نسخهٔ Swagger فقط بخش‌های قابل خواندن سوئگر استخراج شده است. برای بررسی قطعی فیلدها، نوع داده و الزامی بودن، نسخهٔ اصلی OpenAPI JSON را بارگذاری کنید."
		base["analysisWarnings"] = append(asSlice(base["analysisWarnings"]), msg)
		base["contractCoverage"] = "PARTIAL_PDF"
	}
	if discoveryIssue != "" {
		base["evidenceStatus"] = "SERVICE_MAPPING_PENDING"
		base["analysisWarnings"] = append(asSlice(base["analysisWarnings"]), discoveryIssue)
	}
	base["analysisSummary"] = summaryFromAnalysis(base)
	// Spec-first: persist an explicitly provisional specification from normalized evidence
	// BEFORE semantic AI enrichment. The final spec later replaces it atomically.
	preliminaryRun := run
	preliminaryRun.Analysis = base
	preliminaryArtifacts, _, preliminaryErr := sddScopedFiles(preliminaryRun, 0)
	if preliminaryErr == nil {
		preliminaryDir := filepath.Join(a.store.DataDir(), "storage", "analysis", fmt.Sprintf("%d", runID), "documentation")
		preliminaryErr = sddWriteAnalysis(preliminaryDir, preliminaryArtifacts)
	}
	if preliminaryErr != nil {
		a.failRun(runID, fmt.Errorf("Spec Kit preliminary specification failed: %w", preliminaryErr))
		return
	}
	a.updateRun(runID, func(r *AnalysisRun) { r.Analysis = base; r.SDDStatus = "DRAFT" })
	if a.runHalted(runID) {
		return
	}

	a.updateRun(runID, func(r *AnalysisRun) { r.Stage = "AI semantic analysis"; r.Progress = 58 })
	if a.runHalted(runID) {
		return
	}

	// Evidence is normalized locally. Never upload an entire Team Swagger,
	// enormous PDF, DOCX binary, or every DTO to a single Responses request.
	// The bounded pipeline persists each successful semantic part and continues
	// after temporary AI outages, rather than discarding the known contracts.
	if a.runHalted(runID) {
		return
	}
	if run.DocumentGoal != "" || run.PreferredSource != "" {
		docText += "\nAnalysis goal: " + run.DocumentGoal + "; preferred evidence for conflicting claims: " + run.PreferredSource + ". Preserve contradictions for analyst review."
	}
	semanticWarnings := a.analyzeSemanticInChunks(runID, token, model, docText, base, run.BusinessID, hintText, meter)
	semanticWarnings = append(semanticWarnings, visualIssues...)
	base["analysisWarnings"] = append(filterVisualWarnings(asSlice(base["analysisWarnings"])), visualIssues...)
	if a.runHalted(runID) {
		return
	}
	if len(semanticWarnings) > 0 {
		base["evidenceStatus"] = "PARTIAL_AI"
		base["aiRecovery"] = map[string]any{"retryable": true, "issues": semanticWarnings, "completedParts": len(anyMap(base["aiSemanticCheckpoint"])), "message": "دریافت پاسخ کامل هوش مصنوعی انجام نشد؛ خروجی مراحل موفق حفظ شده است."}
	} else {
		delete(base, "aiRecovery")
		delete(base, "aiResumePending")
		if pstr(base, "evidenceStatus") == "PARTIAL_AI" {
			delete(base, "evidenceStatus")
		}
	}
	if singleAnalysisService(run.SelectedServiceKey) || len(asSlice(base["services"])) < 2 {
		base["aggregateCandidates"] = []any{}
	}
	base["analysisSummary"] = summaryFromAnalysis(base)
	sum := anyMap(base["analysisSummary"])
	semanticCount := asInt(sum["scenariosDetected"]) + asInt(sum["semanticMappings"]) + asInt(sum["dependencies"]) + len(asSlice(base["businessRules"])) + len(asSlice(base["uiFields"]))
	if semanticCount == 0 && len(semanticWarnings) == 0 {
		base["evidenceStatus"] = "SEMANTIC_REVIEW_REQUIRED"
		base["analysisWarnings"] = append(asSlice(base["analysisWarnings"]), "استخراج داده‌های قطعی سرویس انجام شد، اما شواهد کافی برای ثبت سناریوها، قوانین و ارتباطات به دست نیامد؛ موارد نامشخص برای بررسی انسانی باز مانده‌اند.")
	}

	// Verify coverage independently of AI; never mark a partial service catalog complete.
	if len(structuredServices) > 0 {
		coverage := evaluateServiceCoverage(base, structuredServices)
		base["serviceCoverage"] = coverage
		if missing := asSlice(coverage["missing"]); len(missing) > 0 {
			base["analysisWarnings"] = append(asSlice(base["analysisWarnings"]), fmt.Sprintf("پوشش سرویس‌ها کامل نیست: %d عملیات موجود در جدول‌های مستند مبدأ به خروجی تحلیل منتقل نشده‌اند. فهرست موارد در گزارش پوشش سرویس ثبت شد.", len(missing)))
			base["evidenceStatus"] = "SERVICE_COVERAGE_INCOMPLETE"
		}
	}

	// Analysis of source evidence is not the same as confirmed API-to-Swagger mapping.
	var reviews []ReviewDecision
	if partialSwagger {
		reviews = append(reviews, ReviewDecision{DecisionKey: fmt.Sprintf("DEC-SWAGGER-PDF-%d", runID), Category: "SOURCE_QUALITY", Title: "بازبینی کیفیت منبع Swagger", Question: "منبع فعلی تمام جزئیات سوئگر فنی را مشخص نمی‌کند. فیلدها و الزامی بودن با نسخهٔ اصلی OpenAPI JSON تطبیق داده شوند.", Context: map[string]any{"swaggerFilename": swc.Filename, "extractedEndpoints": len(snap.Endpoints)}, Options: []string{"APPROVE", "REJECT"}, Status: "OPEN"})
	}
	if discoveryIssue != "" {
		reviews = append(reviews, ReviewDecision{DecisionKey: fmt.Sprintf("DEC-MAPPING-%d", runID), Category: "SOURCE_MAPPING", Title: "تعیین سرویس‌های مرتبط", Question: "مستند قابل خواندن است، اما ارتباط آن با سرویس‌های Swagger تأیید نشده است. Swagger فعال، API Doc و عملیات مرتبط را بررسی کنید و تحلیل را پس از اصلاح شواهد تکرار کنید.", Context: map[string]any{"issue": discoveryIssue, "sourceFile": srcc.Filename, "swaggerFile": swc.Filename}, Options: []string{"APPROVE", "REJECT"}, Status: "OPEN"})
	}
	if semanticCount == 0 && len(semanticWarnings) == 0 {
		reviews = append(reviews, ReviewDecision{DecisionKey: fmt.Sprintf("DEC-SEMANTIC-%d", runID), Category: "EVIDENCE", Title: "بازبینی تحلیل معنایی", Question: "خروجی تحلیل معنایی جزئیات کافی ندارد. بررسی انسانی مستند و پیکربندی مدل AI لازم است.", Context: map[string]any{"sourceFile": srcc.Filename}, Options: []string{"APPROVE", "REJECT"}, Status: "OPEN"})
	}
	// Transport failures, timeouts and incomplete AI responses are operational
	// incidents, NOT evidence disputes. They must never require APPROVE/REJECT.
	prepareAggregateCandidates(base)
	for i, av := range asSlice(base["aggregateCandidates"]) {
		am := anyMap(av)
		name := pstr(am, "name")
		if name == "" {
			name = fmt.Sprintf("Aggregate Candidate %d", i+1)
		}
		question := "آیا Aggregate پیشنهادی از نظر معماری تأیید می‌شود؟"
		options := []string{"APPROVE", "EDIT", "REJECT"}
		if issue := aggregateCandidateIssue(base, am); issue != "" {
			am["status"] = "NEEDS_EVIDENCE"
			question = issue
			options = []string{"EDIT", "REJECT"}
		}
		reviews = append(reviews, ReviewDecision{DecisionKey: fmt.Sprintf("DEC-AGG-%d-%d", runID, i+1), Category: "ARCHITECTURE", Title: name, Question: question, Context: map[string]any{"aggregateIndex": i, "target": am}, Options: options, Status: "OPEN"})
	}
	for _, cv := range visibleAnalysisConflicts(base) {
		cm := anyMap(cv)
		if isResponseHeaderOnlyConflict(base, cm) {
			cm["humanReviewRequired"] = false
			cm["resolution"] = "AUTO_ACCEPT_RESPONSE_HEADERS"
			cm["comment"] = strings.TrimSpace(pstr(cm, "comment") + " — فیلدهای موردنظر از نوع Header در پاسخ بوده‌اند؛ به Review منتقل نشدند و فقط در گزارش تحلیل ثبت شدند.")
		}
		category := pstr(cm, "category")
		explicit := category == "ENDPOINT" || category == "HTTP_METHOD" || category == "REQUIRED" || category == "FIELD_TYPE"
		if (explicit && !sourceReviewMissing(cm["apiDocValue"]) && !sourceReviewMissing(cm["swaggerValue"])) || asBool(cm["humanReviewRequired"]) {
			reviews = append(reviews, ReviewDecision{DecisionKey: pstr(cm, "conflictId"), Category: "CONTRACT", Title: pstr(cm, "category"), Question: pstr(cm, "comment"), Context: map[string]any{"targetRef": cm["targetRef"], "conflictId": cm["conflictId"], "comment": cm["comment"], "apiDocValue": cm["apiDocValue"], "swaggerValue": cm["swaggerValue"], "effectiveValue": cm["effectiveValue"]}, Options: []string{sourceSwagger, sourceAPIDoc}, Status: "OPEN"})
		}
	}

	canonicalizeServiceModel(base, docServices)
	groundScenarioTitles(base)
	if src != nil {
		annotateOutputEvidence(base, docText, srcc.Path)
		applySourceTableRules(base, srcc.Path)
	}
	reconcileDocumentRequests(base, structuredServices)
	linkDOCXEnumFields(base)
	applyAnalysisPagination(base)
	if len(structuredServices) > 0 && structuredServices[0].SectionKey != "" {
		attachLabeledOperationDetails(base, structuredServices)
		applyScopedEnumEvidence(base, snap)
	}
	mergeSwaggerDocumentEnums(base)
	bindDocumentConfigs(base)
	if src == nil {
		base["sourceUseCaseTitle"] = run.SelectedServiceTitle
	} else {
		base["sourceUseCaseTitle"] = sourceDocumentUseCaseTitle(srcc.Path)
	}
	if strings.HasPrefix(run.SelectedServiceKey, "section:") {
		base["sourceUseCaseTitle"] = structuredServices[0].Section
	}
	base["documentTitle"] = base["sourceUseCaseTitle"]
	a.store.mu.RLock()
	for _, account := range a.store.state.Users {
		if account.ID == run.UserID {
			base["generatedByFullName"] = persianFullName(account.FullName)
			break
		}
	}
	a.store.mu.RUnlock()
	// Snapshot UI evidence for inclusion in each generated document; only provided images are used.
	var uiSources []string
	a.store.mu.RLock()
	for _, evidence := range a.store.state.Sources {
		if evidence.BusinessID == run.BusinessID && evidence.SourceType == "UI_IMAGE" && evidence.IsCurrent {
			uiSources = append(uiSources, evidence.Path)
		}
	}
	a.store.mu.RUnlock()
	a.updateRun(runID, func(r *AnalysisRun) { r.Stage = "Rendering documentation"; r.Progress = 88; r.Analysis = base })
	if a.runHalted(runID) {
		return
	}
	base["uiEvidenceImages"] = assignDOCXImageOwners(srcc.Path, append(sourceImageEvidence("", uiSources, docsDir), visualImages...), base)
	attachImagesByText(base, docsDir)
	base["documentationPresentationVersion"] = enumPresentationVersion
	base["qualityVersion"] = "1.6.4"
	if err := renderDocumentation(base, docsDir); err != nil {
		a.failRun(runID, fmt.Errorf("Documentation rendering failed: %w", err))
		return
	}
	if err := renderAllExports(base, docsDir, runID); err != nil {
		a.failRun(runID, fmt.Errorf("Export rendering failed: %w", err))
		return
	}
	// Spec Kit is an enforced analysis artifact gate, not a UI-only export.
	// Persist the evidence-backed specification before claiming completion.
	sddSnapshot := run
	sddSnapshot.Analysis = base
	sddFiles, sddStatus, sddErr := sddScopedFiles(sddSnapshot, len(reviews))
	if sddErr == nil {
		sddErr = sddWriteAnalysis(docsDir, sddFiles)
	}
	if sddErr != nil {
		a.failRun(runID, fmt.Errorf("Spec Kit specification gate failed: %w", sddErr))
		return
	}

	a.store.mu.Lock()
	r := a.store.runByIDLocked(runID)
	if r == nil || r.Status == "PAUSED" || r.Status == "CANCELLED" || (r.Archived && r.Status == "SUPERSEDED") {
		a.store.mu.Unlock()
		return
	}
	// Preserve any prior analyst decisions during retry. Operational AI failures
	// never become approve/reject questions.
	decided := map[string]ReviewDecision{}
	filtered := a.store.state.Reviews[:0]
	for _, d := range a.store.state.Reviews {
		if d.RunID != runID {
			filtered = append(filtered, d)
		} else if d.Status != "OPEN" && d.DecisionKey != "" {
			decided[d.DecisionKey] = d
		}
	}
	a.store.state.Reviews = filtered
	for i := range reviews {
		if previous, ok := decided[reviews[i].DecisionKey]; ok {
			reviews[i].Status = previous.Status
			reviews[i].SelectedOption = previous.SelectedOption
			reviews[i].ResolutionComment = previous.ResolutionComment
		}
		reviews[i].ID = a.store.nextIDLocked()
		reviews[i].RunID = runID
		a.store.state.Reviews = append(a.store.state.Reviews, reviews[i])
	}
	r.Analysis = base
	r.DocumentationDir = docsDir
	recordAnalysisRevision(r, "تکمیل اجرای تحلیل")
	r.SDDStatus = sddStatus
	r.CompletedAt = nowISO()
	r.finishProcessing(r.CompletedAt)
	if len(semanticWarnings) > 0 {
		r.Status = "AI_INTERRUPTED"
		r.Stage = "تحلیل هوش مصنوعی ناتمام؛ امکان تلاش مجدد"
		r.Error = "بخشی از تحلیل به دلیل پاسخ ناقص یا خطای سرویس هوش مصنوعی متوقف شده است. می‌توانید بخش‌های تکمیل‌نشده را ادامه دهید."
		// 100% means every AI stage succeeded, not simply that partial documents exist.
		r.Progress = minInt(r.Progress, 87)
	} else if len(reviews) > 0 {
		r.Progress = 100
		r.Status = "NEEDS_REVIEW"
		r.Stage = "Needs review"
	} else {
		r.Progress = 100
		r.Status = "COMPLETED"
		r.Stage = "Completed"
	}
	if completedRun(r.Status) {
		a.store.supersedeEarlierPendingLocked(*r)
	}
	_ = a.store.saveLocked()
	a.store.mu.Unlock()
}

func discoverServicesFromDocumentAI(token, model, docText string, snap SwaggerSnapshot, docPath string, chatGPTPlan bool, meters ...*UsageMeter) ([]Endpoint, error) {
	// Process the complete operation catalog without attaching a megabyte-scale
	// Swagger document. Each request is independently bounded and retryable.
	_ = docPath
	_ = chatGPTPlan
	const batchSize = 55
	instructions := `You are a banking analyst performing evidence-based SERVICE DISCOVERY only.
Return strictly JSON: {"services":[{"endpoint":"/exact/swagger/path","method":"POST","businessName":"نام فارسی"}]}.
Only return operations explicitly supported by the document's business meaning, steps or named functionality.
Every method+endpoint MUST be an exact match from the given operation candidates.
Do not add adjacent CRUD operations solely because they exist in the Swagger.
Omit unrelated endpoints and invented functionality. An empty services array is valid.`
	seen := map[string]bool{}
	var result []Endpoint
	var errorsByBatch []string
	r := []rune(docText)
	// Opening and closing sections usually include purpose, scope and appendices.
	summary := docText
	if len(r) > 20000 {
		summary = string(r[:15000]) + "\n[... middle of document omitted from discovery; analyzed separately ...]\n" + string(r[len(r)-5000:])
	}
	for i := 0; i < len(snap.Endpoints); i += batchSize {
		end := minInt(i+batchSize, len(snap.Endpoints))
		candidates := make([]map[string]any, 0, end-i)
		byKey := map[string]Endpoint{}
		for _, ep := range snap.Endpoints[i:end] {
			candidates = append(candidates, map[string]any{"method": ep.Method, "endpoint": ep.Path, "operationId": ep.OperationID, "tags": ep.Tags})
			byKey[strings.ToUpper(ep.Method)+" "+normalizeEndpoint(ep.Path)] = ep
		}
		b, _ := json.Marshal(map[string]any{"apiDocText": summary, "teamSwaggerEndpoints": candidates})
		text, err := callBoundedAI(token, model, instructions, "INPUT:\n"+string(b), 2000, meters...)
		if err == nil {
			var obj map[string]any
			obj, err = extractJSONObject(text)
			if err == nil {
				for _, v := range asSlice(obj["services"]) {
					m := anyMap(v)
					key := strings.ToUpper(pstr(m, "method")) + " " + normalizeEndpoint(pstr(m, "endpoint", "path"))
					if ep, ok := byKey[key]; ok && !seen[key] {
						seen[key] = true
						if name := pstr(m, "businessName"); name != "" {
							ep.BusinessName = name
						}
						result = append(result, ep)
					}
				}
				continue
			}
		}
		errorsByBatch = append(errorsByBatch, fmt.Sprintf("دسته %d: %s", i/batchSize+1, safeAIError(err)))
	}
	if len(errorsByBatch) > 0 {
		return result, fmt.Errorf("%s", strings.Join(errorsByBatch, "؛ "))
	}
	return result, nil
}

func applyServiceEnrichments(base map[string]any, sem map[string]any) {
	enrich := asSlice(sem["serviceEnrichments"])
	if len(enrich) == 0 {
		return
	}
	services := asSlice(base["services"])
	for _, ev := range enrich {
		e := anyMap(ev)
		ref := pstr(e, "serviceRef")
		if ref == "" {
			continue
		}
		for _, sv := range services {
			s := anyMap(sv)
			if pstr(s, "serviceId") != ref {
				continue
			}
			if pstr(e, "businessName") != "" && pstr(s, "documentedOperationTitle") == "" {
				s["businessName"] = pstr(e, "businessName")
			}
			if pstr(e, "purpose") != "" {
				s["purpose"] = pstr(e, "purpose")
			}
			// The AI can suggest business labels, NOT mutate the authoritative
			// effective Swagger contract. In particular, an invented endpoint
			// must not silently clear a missing-endpoint conflict.
			if sec := anyMap(e["swaggerEffectiveContract"]); len(sec) > 0 {
				current := anyMap(s["effectiveContract"])
				if proposed := pstr(sec, "endpoint"); proposed != "" && normalizeEndpoint(proposed) != normalizeEndpoint(pstr(current, "endpoint")) {
					base["analysisWarnings"] = append(asSlice(base["analysisWarnings"]), fmt.Sprintf("پیشنهاد تغییر مسیر سرویس %s از طرف AI کنار گذاشته شد؛ Swagger مرجع فنی است.", ref))
				}
				if proposed := pstr(sec, "method"); proposed != "" && !strings.EqualFold(proposed, pstr(current, "method")) {
					base["analysisWarnings"] = append(asSlice(base["analysisWarnings"]), fmt.Sprintf("پیشنهاد تغییر متد سرویس %s از طرف AI کنار گذاشته شد؛ Swagger مرجع فنی است.", ref))
				}
			}
			if pstr(base, "sourceKind") == "SWAGGER" {
				for _, fieldGroup := range []string{"requestFields", "responseFields"} {
					for _, proposed := range asSlice(e[fieldGroup]) {
						suggestion := anyMap(proposed)
						name, label := pstr(suggestion, "technicalName"), pstr(suggestion, "businessLabel")
						if name == "" || !isPersianText(label) {
							continue
						}
						for _, existing := range asSlice(s[fieldGroup]) {
							field := anyMap(existing)
							if pstr(field, "technicalName") == name && pstr(field, "swaggerPersianName") == "" {
								field["suggestedPersianName"] = label
							}
						}
					}
				}
			} else {
				if len(asSlice(s["requestFields"])) == 0 && len(asSlice(e["requestFields"])) > 0 {
					s["requestFields"] = e["requestFields"]
				}
				if len(asSlice(s["responseFields"])) == 0 && len(asSlice(e["responseFields"])) > 0 {
					s["responseFields"] = e["responseFields"]
				}
			}
		}
	}
	base["services"] = services
}

func mergeSemantic(base map[string]any, sem map[string]any, businessID int) {
	copyArray := func(k string) {
		if v, ok := sem[k]; ok {
			base[k] = v
		}
	}
	for _, k := range []string{"scenarios", "uiFields", "businessRules", "fieldMappings", "transformations", "dependencies", "aggregateCandidates", "traceability"} {
		copyArray(k)
	}
	// Normalize IDs required by the UI/review layer.
	for i, v := range asSlice(base["scenarios"]) {
		m := anyMap(v)
		m["scenarioId"] = fmt.Sprintf("SCN-%d-%03d", businessID, i+1)
	}
	for i, v := range asSlice(base["uiFields"]) {
		m := anyMap(v)
		m["fieldId"] = fmt.Sprintf("UIF-%d-%03d", businessID, i+1)
	}
	for i, v := range asSlice(base["businessRules"]) {
		m := anyMap(v)
		m["ruleId"] = fmt.Sprintf("RULE-%d-%03d", businessID, i+1)
	}
	for i, v := range asSlice(base["fieldMappings"]) {
		m := anyMap(v)
		m["mappingId"] = fmt.Sprintf("MAP-%d-%03d", businessID, i+1)
	}
	for i, v := range asSlice(base["dependencies"]) {
		m := anyMap(v)
		m["dependencyId"] = fmt.Sprintf("DEP-%d-%03d", businessID, i+1)
	}
	for i, v := range asSlice(base["aggregateCandidates"]) {
		m := anyMap(v)
		m["aggregateId"] = fmt.Sprintf("AGG-%d-%03d", businessID, i+1)
		if m["status"] == nil {
			m["status"] = "CANDIDATE"
		}
	}
}

func summaryFromAnalysis(a map[string]any) map[string]any {
	conf := visibleAnalysisConflicts(a)
	auto := 0
	human := 0
	for _, v := range conf {
		m := anyMap(v)
		if asBool(m["humanReviewRequired"]) {
			human++
		} else {
			auto++
		}
	}
	human += len(asSlice(a["aggregateCandidates"]))
	return map[string]any{"servicesDetected": len(asSlice(a["services"])), "scenariosDetected": len(asSlice(a["scenarios"])), "fieldsAnalyzed": countFields(a), "semanticMappings": len(asSlice(a["fieldMappings"])), "transformations": len(asSlice(a["transformations"])), "dependencies": len(asSlice(a["dependencies"])), "autoResolvedConflicts": auto, "aggregateCandidates": len(asSlice(a["aggregateCandidates"])), "humanDecisionsRequired": human, "status": "READY_FOR_REVIEW"}
}
func countFields(a map[string]any) int {
	n := len(asSlice(a["uiFields"]))
	for _, v := range asSlice(a["services"]) {
		m := anyMap(v)
		n += len(asSlice(m["requestFields"])) + len(asSlice(m["responseFields"]))
	}
	return n
}

func renderDocumentation(a map[string]any, dir string) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	style := `<style>body{font-family:Segoe UI,Tahoma,sans-serif;direction:rtl;background:#f6f8fc;color:#172033;margin:0;padding:32px}main{max-width:1050px;margin:auto;background:white;border:1px solid #dde4ef;border-radius:18px;padding:30px}h1,h2{color:#1b3158}table{width:100%;border-collapse:collapse;margin:16px 0}th,td{border:1px solid #d8dfeb;padding:10px;text-align:center}th{background:#173958;color:white}code{direction:ltr;display:inline-block}</style>`
	sum := anyMap(a["analysisSummary"])
	overview := `<!doctype html><meta charset="utf-8">` + style + `<main><h1>مستند تحلیل بیزنس</h1><p>این صفحه به‌صورت خودکار از Analysis Model تولید شده است.</p><table><tr><th>سرویس</th><th>سناریو</th><th>Mapping</th><th>Dependency</th><th>مغایرت حل‌شده</th></tr><tr><td>` + fmt.Sprint(sum["servicesDetected"]) + `</td><td>` + fmt.Sprint(sum["scenariosDetected"]) + `</td><td>` + fmt.Sprint(sum["semanticMappings"]) + `</td><td>` + fmt.Sprint(sum["dependencies"]) + `</td><td>` + fmt.Sprint(sum["autoResolvedConflicts"]) + `</td></tr></table></main>`
	if err := os.WriteFile(filepath.Join(dir, "00-overview.html"), []byte(overview), 0644); err != nil {
		return err
	}
	for i, v := range asSlice(a["services"]) {
		s := anyMap(v)
		html := servicePageHTMLQuality(a, s, dir)
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%02d-service.html", i+1)), []byte(html), 0644); err != nil {
			return err
		}
	}
	return nil
}
func fieldsHTML(items []any) string {
	var b strings.Builder
	b.WriteString(`<table><tr><th>نام فنی</th><th>نوع</th><th>اجباری</th></tr>`)
	for _, v := range items {
		m := anyMap(v)
		ec := anyMap(m["effectiveContract"])
		b.WriteString(`<tr><td><code>` + htmlEscape(pstr(m, "technicalName")) + `</code></td><td>` + htmlEscape(pstr(ec, "dataType")) + `</td><td>` + fmt.Sprint(ec["required"]) + `</td></tr>`)
	}
	b.WriteString(`</table>`)
	return b.String()
}
func htmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&#39;")
	return r.Replace(s)
}

var _ = time.Now

package main

import (
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"
)

type qualityCase struct{ name, given, when, then, evidence string }
type qualityText bool

func (en qualityText) pick(fa, english string) string {
	if en {
		return english
	}
	return fa
}

func qualityFieldEvidence(field map[string]any, keys ...string) string {
	for _, definition := range []map[string]any{field, anyMap(field["effectiveContract"]), anyMap(field["documentContract"]), anyMap(field["sourceTableEvidence"])} {
		for _, key := range keys {
			if v, ok := definition[key]; ok && v != nil && fmt.Sprint(v) != "" {
				return fmt.Sprint(v)
			}
		}
	}
	return ""
}

func qualityCases(analysis, service map[string]any, en qualityText) []qualityCase {
	contract := anyMap(service["effectiveContract"])
	operation := strings.TrimSpace(pstr(contract, "method") + " " + pstr(contract, "endpoint"))
	if operation == "" {
		operation = pstr(service, "technicalName", "businessName")
	}
	fieldEvidence := func(name string) string { return operation + " · " + name }
	send := en.pick("درخواست سرویس ارسال می‌شود.", "Send the service request.")
	baseline := en.pick("دادهٔ معتبر و پیش‌شرط‌های ثبت‌شده فراهم‌اند.", "Valid data and documented preconditions are in place.")
	result := en.pick("پاسخ با طرح و نتیجهٔ موفق ثبت‌شده در مستند سرویس تطبیق دارد. جزئیات ثبت‌نشده برای تأیید علامت‌گذاری شود.", "The response matches the documented success outcome and schema. Mark undocumented expectations for confirmation.")
	checks := []qualityCase{{en.pick("مسیر موفق", "Successful request"), baseline, send, result, operation}}
	for _, raw := range documentedInputFields(service) {
		f := anyMap(raw)
		name := reportFieldName(f)
		if name == "" {
			continue
		}
		path := firstScopeValue(pstr(f, "path", "fieldPath"), name)
		ref := fieldEvidence(path)
		given := en.pick("همهٔ ورودی‌های دیگر معتبرند.", "All other inputs are valid.")
		reject := en.pick("درخواست طبق قواعد اعتبارسنجی مستند رد می‌شود. در صورت نبود کد یا متن خطای مستند، انتظار دقیق برای تأیید ثبت شود.", "Reject according to the documented validation rules. Flag the exact status or error for confirmation when unspecified.")
		if qualityFieldEvidence(f, "required") == "true" || docRequired(f) == "الزامی" || docRequired(f) == "اجباری" {
			checks = append(checks, qualityCase{en.pick("حذف ورودی الزامی: ", "Missing required input: ") + path, given, en.pick("درخواست بدون این فیلد ارسال می‌شود.", "Send the request without this field."), reject, ref})
		}
		typ := qualityFieldEvidence(f, "type", "dataType")
		switch typ {
		case "integer", "number", "boolean", "array", "object", "string":
			checks = append(checks, qualityCase{en.pick("نوع دادهٔ نامعتبر: ", "Invalid input type: ") + path, given, en.pick("ورودی با نوعی خارج از تعریف ارسال می‌شود. نوع ثبت‌شده ", "Submit a value of an incompatible type. Documented type ") + typ, reject, ref})
		}
		if values := asSlice(f["enumValues"]); len(values) > 0 {
			parts := make([]string, 0, len(values))
			for _, value := range values {
				parts = append(parts, fmt.Sprint(value))
			}
			checks = append(checks,
				qualityCase{en.pick("مقادیر مجاز: ", "Allowed values: ") + path, given, en.pick("برای هر مقدار ثبت‌شده یک درخواست مستقل ارسال می‌شود. ", "Send a separate request for each documented value. ") + strings.Join(parts, " · "), en.pick("مقادیر طبق قواعد مرتبط در مستند پذیرفته و پردازش می‌شوند.", "Each value is accepted and processed according to the applicable rules."), ref},
				qualityCase{en.pick("مقدار خارج از فهرست: ", "Value outside the allowed set: ") + path, given, en.pick("مقداری خارج از فهرست مجاز ارسال می‌شود.", "Submit a value outside the documented set."), reject, ref})
		}
		for _, boundary := range []struct{ key, fa, en, invalidFA, invalidEN string }{
			{"minimum", "حداقل", "Minimum", "کمتر از حد", "below the bound"}, {"maximum", "حداکثر", "Maximum", "بیشتر از حد", "above the bound"},
			{"minLength", "حداقل طول", "Minimum length", "طول کمتر از حد", "a length below the bound"}, {"maxLength", "حداکثر طول", "Maximum length", "طول بیشتر از حد", "a length above the bound"},
		} {
			if value := qualityFieldEvidence(f, boundary.key); value != "" {
				checks = append(checks, qualityCase{en.pick("آزمون مرزی ", "Boundary test for ") + path + " · " + en.pick(boundary.fa, boundary.en) + " " + value, given,
					en.pick("دو درخواست با مقدار یا طول روی مرز و ", "Submit separate requests at the bound and at ") + en.pick(boundary.invalidFA, boundary.invalidEN) + en.pick(" ارسال می‌شود.", "."),
					en.pick("نتیجه بر اساس شمول یا عدم شمول مرز در قرارداد کنترل شود و مقدار خارج از حد رد شود.", "Check the exact boundary using its documented inclusivity and reject the out-of-range value."), ref})
			}
		}
		if pattern := qualityFieldEvidence(f, "pattern"); pattern != "" {
			checks = append(checks, qualityCase{en.pick("فرمت ورودی: ", "Input pattern: ") + path, given, en.pick("یک مقدار مطابق و یک مقدار مغایر با الگوی ثبت‌شده ارسال می‌شود. ", "Submit one conforming value and one value that fails the documented pattern. ") + pattern, en.pick("مقدار مغایر رد می‌شود و مقدار معتبر با رعایت سایر قواعد پردازش می‌شود.", "Reject the nonconforming value and process the conforming value if other rules pass."), ref})
		}
	}
	if fields := asSlice(service["responseFields"]); len(fields) > 0 {
		var names []string
		for _, raw := range fields {
			f := anyMap(raw)
			path := firstScopeValue(pstr(f, "path", "fieldPath"), reportFieldName(f))
			if path == "" {
				continue
			}
			if typ := qualityFieldEvidence(f, "type", "dataType"); typ != "" {
				path += " (" + typ + ")"
			}
			names = append(names, path)
		}
		if len(names) > 0 {
			checks = append(checks, qualityCase{en.pick("ساختار پاسخ", "Response schema"), baseline, send, en.pick("وجود فیلدهای الزامی و ساختار، نوع و مسیر فیلدهای برگشتی با قرارداد کنترل شود. ", "Verify required fields and the structure, type, and path of returned values against the contract. ") + strings.Join(names, " · "), operation})
		}
	}
	serviceID := pstr(service, "serviceId")
	for _, raw := range asSlice(analysis["businessRules"]) {
		rule := anyMap(raw)
		if serviceID == "" || !containsRef(rule["serviceRefs"], serviceID) {
			continue
		}
		statement := docMeaningful(pstr(rule, "statement", "description"))
		if statement == "" {
			continue
		}
		name := firstScopeValue(pstr(rule, "title", "name"), en.pick("رفتار مطابق قاعدهٔ ثبت‌شده", "Documented business rule"))
		condition := firstScopeValue(pstr(rule, "condition"), baseline)
		expected := firstScopeValue(pstr(rule, "expectedResult", "outcome"), statement)
		checks = append(checks, qualityCase{name, condition, send, expected, operation + " · " + statement})
	}

	for _, raw := range asSlice(analysis["scenarios"]) {
		scenario := anyMap(raw)
		matches := false
		for _, ref := range asSlice(scenario["serviceRefs"]) {
			if v := fmt.Sprint(ref); v != "" && (v == serviceID || v == operation) {
				matches = true
			}
		}
		for _, step := range asSlice(scenario["steps"]) {
			if ref := pstr(anyMap(step), "serviceRef"); ref != "" && (ref == serviceID || ref == operation) {
				matches = true
			}
		}
		if !matches {
			continue
		}
		name := pstr(scenario, "documentedScenarioTitle", "name", "title")
		if name == "" {
			continue
		}
		expected := firstScopeValue(pstr(scenario, "successEnd", "failureEnd", "postconditions"), en.pick("نتیجهٔ مورد انتظار در شواهد کامل نیست و نیازمند تأیید است.", "The evidence does not fully specify the expected outcome. Confirm it before execution."))
		var actions []string
		for _, rawStep := range asSlice(scenario["steps"]) {
			if action := pstr(anyMap(rawStep), "action", "description", "text"); action != "" {
				actions = append(actions, action)
			}
		}
		steps := firstScopeValue(strings.Join(actions, " → "), pstr(scenario, "description", "trigger"), send)
		checks = append(checks, qualityCase{name, firstScopeValue(pstr(scenario, "preconditions"), baseline), steps, expected, operation + " · " + name})
	}
	return checks
}

func buildQualityDocument(analysis map[string]any, indices []int, kind string, en qualityText) (string, string) {
	title := map[string]string{
		"scenarios":  en.pick("سناریوهای تست", "Test scenarios"),
		"plan":       en.pick("تست‌پلن", "Test plan"),
		"acceptance": en.pick("معیارهای پذیرش", "Acceptance criteria"),
	}[kind]
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s\n\n", title, docLine(pstr(analysis, "documentTitle", "sourceUseCaseTitle", "businessName")))
	b.WriteString(en.pick("مبنای طراحی، شواهد ثبت‌شده در تحلیل و قرارداد مؤثر هر سرویس است. موارد فاقد شاهد باید پیش از اجرا تأیید شوند.", "The tests use recorded analysis evidence and the effective service contracts. Confirm expectations with missing evidence before execution.") + "\n\n")
	if kind == "plan" {
		plan := [][]string{
			{"دامنه و هدف", "Scope and objective", "اعتبارسنجی سناریوهای کسب‌وکار، ورودی‌ها، پاسخ‌ها و رفتارهای ثبت‌شدهٔ سرویس‌های انتخابی.", "Verify documented business scenarios, input validation, response schemas and service behavior."},
			{"پیش‌نیاز و دادهٔ تست", "Prerequisites and test data", "نسخهٔ قرارداد و محیط آزمون، دسترسی موردنیاز، دادهٔ ساختگی معتبر و دادهٔ نقض‌کنندهٔ هر محدودیت را آماده کنید.", "Prepare the contract version, staging environment, required access, synthetic valid data and input violating each constraint."},
			{"ترتیب اجرا و شواهد", "Execution and evidence", "ابتدا مسیر موفق، سپس ورودی‌های نامعتبر، مرزها و مسیرهای جایگزین را اجرا کنید. درخواست، پاسخ، نتیجهٔ مورد انتظار و شناسهٔ نقص را ثبت کنید.", "Run positive paths first, then negative cases, boundaries and alternate paths. Record the request, response, expectation and defect reference."},
			{"معیار خروج", "Exit criteria", "همهٔ سناریوهای در دامنه اجرا و موارد ناموفق تعیین‌تکلیف شوند. ابهام اثرگذار بر پذیرش پیش از تأیید بسته شود.", "Execute all in-scope cases and triage failures. Resolve any ambiguity affecting acceptance before sign-off."},
		}
		for _, item := range plan {
			fmt.Fprintf(&b, "## %s\n\n%s\n\n", en.pick(item[0], item[1]), en.pick(item[2], item[3]))
		}
	}
	services := asSlice(analysis["services"])
	next := 1
	for _, index := range indices {
		s := anyMap(services[index])
		contract := anyMap(s["effectiveContract"])
		name := firstScopeValue(pstr(s, "businessName", "technicalName"), pstr(contract, "endpoint"))
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", docLine(name), docLine(strings.TrimSpace(pstr(contract, "method")+" "+pstr(contract, "endpoint"))))
		checks := qualityCases(analysis, s, en)
		for _, check := range checks {
			fmt.Fprintf(&b, "### %s-%03d · %s\n\n", map[string]string{"scenarios": "TC", "plan": "COV", "acceptance": "AC"}[kind], next, docLine(check.name))
			if kind != "plan" {
				fmt.Fprintf(&b, "- %s %s\n- %s %s\n- %s %s\n", en.pick("با فرض اینکه", "Given"), docLine(check.given), en.pick("وقتی", "When"), docLine(check.when), en.pick("آنگاه", "Then"), docLine(check.then))
			}
			fmt.Fprintf(&b, "- %s · %s\n\n", en.pick("شاهد", "Evidence"), docLine(check.evidence))
			next++
		}
	}
	return title, b.String()
}

func qualityDocumentHTML(title, markdown, style string, en qualityText) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<!doctype html><html lang="%s" dir="%s"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title><style>body{background:#091526;color:#e5edf8;margin:0;padding:24px;font-family:Tahoma,sans-serif;line-height:1.75}main{max-width:970px;margin:auto}h1,h2,h3{line-height:1.45}h2{border-bottom:1px solid #5b7a99;padding-bottom:.4rem}li,p{overflow-wrap:anywhere}@media print{body{background:#fff;color:#161616;padding:0}}</style></head><body><main>`, en.pick("fa", "en"), en.pick("rtl", "ltr"), html.EscapeString(title))
	inList := false
	for _, line := range strings.Split(markdown, "\n") {
		bullet := strings.HasPrefix(line, "- ")
		if inList && !bullet {
			b.WriteString("</ul>")
			inList = false
		}
		if bullet {
			if !inList {
				b.WriteString("<ul>")
				inList = true
			}
			b.WriteString("<li>" + html.EscapeString(line[2:]) + "</li>")
			continue
		}
		head, body, found := strings.Cut(line, " ")
		if found && (head == "#" || head == "##" || head == "###") {
			level := len(head)
			fmt.Fprintf(&b, "<h%d>%s</h%d>", level, html.EscapeString(body), level)
		} else if line != "" {
			b.WriteString("<p>" + html.EscapeString(line) + "</p>")
		}
	}
	if inList {
		b.WriteString("</ul>")
	}
	b.WriteString("</main></body></html>")
	report := styleReportHTML(b.String(), style, swaggerTargets{})
	if en {
		report = strings.Replace(report, "</head>", "<style>html,body,main{direction:ltr!important}</style></head>", 1)
	}
	return report
}

func (a *App) handleTestDocuments(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	q := r.URL.Query()
	kind, format := q.Get("kind"), q.Get("format")
	structured := q.Get("layout") == "structured"
	if structured {
		_, known := verificationKinds[kind]
		if !known || (format != "html" && format != "md" && format != "docx" && format != "pdf" && !(kind == "rtm" && format == "png")) {
			jsonError(w, 400, "نوع یا فرمت فایل نامعتبر است")
			return
		}
	}
	if !structured && ((kind != "scenarios" && kind != "plan" && kind != "acceptance") || (format != "html" && format != "md")) {
		jsonError(w, 400, "نوع یا فرمت فایل نامعتبر است")
		return
	}
	a.store.mu.RLock()
	run := a.store.runByIDLocked(id)
	if run == nil || run.Archived || !a.workspaceRunAllowed(u, *run) || !a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID) {
		a.store.mu.RUnlock()
		jsonError(w, 404, "تحلیل پیدا نشد")
		return
	}
	analysis := run.Analysis
	count := len(asSlice(analysis["services"]))
	if count == 0 {
		a.store.mu.RUnlock()
		jsonError(w, 422, "سرویسی برای ساخت خروجی تست ثبت نشده است")
		return
	}
	var indices []int
	if scope := q.Get("service"); scope == "all" {
		for i := 0; i < count; i++ {
			indices = append(indices, i)
		}
	} else {
		index, err := strconv.Atoi(scope)
		if err != nil || index < 1 || index > count {
			a.store.mu.RUnlock()
			jsonError(w, 400, "دامنهٔ سرویس نامعتبر است")
			return
		}
		indices = []int{index - 1}
	}
	en := qualityText(q.Get("lang") == "en")
	if structured {
		snapshot := *run
		verificationAnalysis := make(map[string]any, len(analysis)+2)
		for k, v := range analysis {
			verificationAnalysis[k] = v
		}
		var refs []string
		if run.AnalysisRevisionAt != "" {
			refs = append(refs, run.AnalysisRevisionAt)
		} else if run.CreatedAt != "" {
			refs = append(refs, run.CreatedAt)
		}
		for _, source := range a.store.state.Sources {
			if source.ID == run.APIDocSourceID {
				refs = append(refs, fmt.Sprintf("API Doc · %s · v%d", source.Filename, source.VersionNo))
				break
			}
		}
		if source := a.store.swaggerByIDLocked(run.SwaggerVersionID); source != nil {
			refs = append(refs, fmt.Sprintf("Swagger · %s · v%d", source.Filename, source.VersionNo))
		}
		verificationAnalysis["verificationRevision"] = strings.Join(refs, " | ")
		doc := newVerificationDocument(verificationAnalysis, indices, kind, q.Get("gap"), en)
		active := SwaggerVersion{}
		if kind == "impact" {
			if version := a.store.currentSwaggerLocked(run.TeamID); version != nil {
				active = *version
			}
		}
		a.store.mu.RUnlock()
		if kind == "impact" {
			a.addVerificationSwaggerImpact(&doc, snapshot, active, indices)
		}
		doc.writeResponse(w, r, kind, format)
		return
	}
	title, body := buildQualityDocument(analysis, indices, kind, en)
	a.store.mu.RUnlock()
	w.Header().Set("Content-Disposition", `attachment; filename="`+kind+"."+format+`"`)
	w.Header().Set("Cache-Control", "no-store")
	if format == "html" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		body = qualityDocumentHTML(title, body, requestedExportStyle(r), en)
	} else {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		body = strings.NewReplacer("<", "&lt;", ">", "&gt;").Replace(body)
	}
	_, _ = fmt.Fprint(w, body)
}

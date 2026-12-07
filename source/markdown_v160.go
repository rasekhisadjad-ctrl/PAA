package main

// v1.6.0: documentation-only developer handoff. Neither the semantic pipeline
// nor the source Swagger/BFF contracts are altered by this renderer.
import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func docLine(v string) string {
	v = strings.Join(strings.Fields(strings.ReplaceAll(v, "|", "\\|")), " ")
	return strings.ReplaceAll(v, "\n", " ")
}
func serviceDisplayName(a map[string]any, ref string) string {
	ref = strings.TrimSpace(ref)
	for _, raw := range asSlice(a["services"]) {
		s := anyMap(raw)
		if strings.EqualFold(pstr(s, "serviceId"), ref) || strings.EqualFold(pstr(s, "technicalName"), ref) {
			if name := firstScopeValue(pstr(s, "businessName", "technicalName"), pstr(anyMap(s["effectiveContract"]), "endpoint")); name != "" {
				return name
			}
		}
	}
	if serviceCodeRX.MatchString(ref) {
		return "سرویس با نام نامشخص"
	}
	return ref
}

var analysisRunCodeRX = regexp.MustCompile(`(?i)\bRUN-[0-9]+\b`)
var serviceCodeRX = regexp.MustCompile(`(?i)\bSRV-[0-9]{2,5}\b`)

func resolveServiceNames(a map[string]any, raw string) string {
	return resolveServiceNamesWith(a, raw, func(s string) string { return s })
}

func resolveServiceNamesHTML(a map[string]any, raw string) string {
	return resolveServiceNamesWith(a, raw, html.EscapeString)
}

func resolveServiceNamesWith(a map[string]any, raw string, escape func(string) string) string {
	resolved := serviceCodeRX.ReplaceAllStringFunc(raw, func(x string) string { return escape(serviceDisplayName(a, x)) })
	if current := pstr(a, "analysisRunId"); current != "" {
		resolved = analysisRunCodeRX.ReplaceAllStringFunc(resolved, func(ref string) string {
			if strings.EqualFold(ref, current) {
				return escape(firstScopeValue(pstr(a, "documentTitle", "sourceUseCaseTitle"), "تحلیل جاری"))
			}
			return "تحلیل مرتبط"
		})
	}
	return resolved
}
func fieldEnumName(a map[string]any, f map[string]any) string {
	for _, src := range []map[string]any{anyMap(f["documentContract"]), anyMap(f["sourceTableEvidence"]), anyMap(f["effectiveContract"])} {
		if v := pstr(src, "enumName", "enum"); v != "" && !strings.EqualFold(v, "unknown") {
			return v
		}
	}
	name := strings.TrimSpace(pstr(f, "technicalName"))
	if name == "" || asBool(a["enumReferencesScoped"]) {
		return ""
	}
	for _, raw := range asSlice(a["enums"]) {
		en := anyMap(raw)
		for _, ref := range stringSlice(en["fieldRefs"]) {
			if strings.EqualFold(ref, name) || strings.HasSuffix(strings.ToLower(ref), "."+strings.ToLower(name)) {
				return pstr(en, "name")
			}
		}
	}
	return ""
}
func cleanedFieldRule(a, f map[string]any, service ...map[string]any) string {
	raw := fieldLogicSummary(a, f, service...)
	if raw == "" {
		return ""
	}
	var result []string
	for _, part := range fieldNoteLines(raw) {
		part = resolveServiceNames(a, part)
		if strings.HasPrefix(strings.ToLower(part), "enum:") {
			continue
		}
		result = append(result, part)
	}
	return strings.Join(result, "\n")
}
func developerServiceMarkdown(a map[string]any, svc map[string]any, _ int, ordinal int) string {
	c := anyMap(svc["effectiveContract"])
	name := firstScopeValue(pstr(svc, "businessName", "technicalName"), fmt.Sprintf("سرویس %d", ordinal))
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n## 1. شرح کاربرد\n\n%s\n\n", docLine(name), documentationFact(docShortSummary(a, svc)))
	b.WriteString("## 2. اطلاعات کلی سرویس‌ها\n\n| نوع | آدرس سرویس | نام سرویس | کاربرد |\n| --- | --- | --- | --- |\n")
	fmt.Fprintf(&b, "| %s | `%s` | %s | %s |\n\n", docLine(pstr(c, "method")), docLine(pstr(c, "endpoint")), docLine(name), documentationFact(docUsecaseService(a, svc)))
	fmt.Fprintf(&b, "مسیر عملیات: `%s %s`\n\n", docLine(pstr(c, "method")), docLine(pstr(c, "endpoint")))
	b.WriteString("## 3. ورودی سرویس\n\n| نام فارسی | نام لاتین | نوع | اجباری/اختیاری | نمایش در UI | توضیحات |\n| --- | --- | --- | --- | --- | --- |\n")
	for _, raw := range documentedInputFields(svc) {
		f := anyMap(raw)
		explanation := markdownFieldNotes(inputFieldExplanation(a, svc, f))
		visibility := "ثبت نشده"
		if strings.Contains(explanation, "نمایش در رابط کاربری") {
			visibility = "نمایش در رابط کاربری"
		}
		if n := docFieldValues(a, svc, f); n != "" {
			explanation = joinInputExplanation(explanation, "مقادیر: `"+docLine(n)+"`")
		}
		if link := inputBranchDocument(a, svc, f); link.index > 0 && link.title != "" {
			title := strings.NewReplacer("[", "\\[", "]", "\\]").Replace(docLine(link.title))
			explanation = linkedBranchDescription(explanation, "["+title+"]("+numberedServiceFilename(link.index, "md")+")")
		}
		fmt.Fprintf(&b, "| %s | `%s` | %s | %s | %s | %s |\n", docLine(docUIName(a, svc, f)), docLine(reportFieldName(f)), docLine(docFieldType(f)), docRequired(f), visibility, renderMarkdownFieldNotes(explanation))
	}
	b.WriteString("\n## 4. خروجی سرویس\n\n| نام فارسی | نام لاتین | نوع | نمایش در UI | توضیحات |\n| --- | --- | --- | --- | --- |\n")
	for _, raw := range asSlice(svc["responseFields"]) {
		f := anyMap(raw)
		description := markdownFieldNotes(reportFieldExplanation(a, f, svc))
		visibility := "ثبت نشده"
		if strings.Contains(description, "نمایش در خروجی") || strings.Contains(description, "نمایش در رابط کاربری") {
			visibility = "نمایش در رابط کاربری"
		}
		fmt.Fprintf(&b, "| %s | `%s` | %s | %s | %s |\n", docLine(docUIName(a, svc, f)), docLine(pstr(f, "technicalName")), docLine(docFieldType(f)), visibility, renderMarkdownFieldNotes(description))
	}
	b.WriteString("\n## 5. اعتبارسنجی‌ها\n\n")
	for _, row := range docValidationRows(a, svc) {
		fmt.Fprintf(&b, "- %s\n", documentationFact(strings.Join(row, " — ")))
	}
	b.WriteString("\n## 6. رفتار کسب‌وکار و رابط کاربری\n\n")
	for _, row := range docControlRows(a, svc) {
		fmt.Fprintf(&b, "- %s\n", documentationFact(strings.Join(row, " — ")))
	}
	if rows := docEnumRows(a, svc); len(rows) > 0 {
		b.WriteString("\n### مقادیر Enum\n\n| نام | فیلد | مقدار | شرح |\n| --- | --- | --- | --- |\n")
		for _, row := range rows {
			fmt.Fprintf(&b, "| `%s` | %s | %s | %s |\n", docLine(documentedEnumName(row[0])), docLine(row[1]), docLine(row[3]), documentationFact(row[2]))
		}
	}
	if rows := docConfigRows(a, svc); len(rows) > 0 {
		b.WriteString("\n### کانفیگ‌های مؤثر\n\n| نام کانفیگ | کاربرد | شرط و اثر |\n| --- | --- | --- |\n")
		for _, row := range rows {
			fmt.Fprintf(&b, "| `%s` | %s | %s |\n", docLine(row[0]), documentationFact(row[1]), documentationFact(row[2]))
		}
	}
	b.WriteString("\n## 7. نواقص / موارد نیازمند بازبینی\n\n")
	issues := 0
	for _, raw := range visibleAnalysisConflicts(a) {
		f := anyMap(raw)
		ref, _, _ := strings.Cut(pstr(f, "targetRef"), ".")
		if ref != pstr(svc, "serviceId") || pstr(f, "reviewStatus") == "APPROVE" {
			continue
		}
		if text := documentationFact(resolveServiceNames(a, pstr(f, "comment"))); text != "" {
			fmt.Fprintf(&b, "- %s\n", text)
			issues++
		}
	}
	if notes := anyMap(svc["requestPublicationAudit"]); asInt(notes["technical"]) > asInt(notes["published"]) {
		b.WriteString("- سوئگر فنی شامل فیلدهای دیگری است که در جدول ورودی این عملیات مستند نشده‌اند. شواهد فنی برای بازبینی در تحلیل حفظ شده‌اند.\n")
		issues++
	}
	if issues == 0 {
		b.WriteString("موردی در شواهد ثبت‌شده گزارش نشده است.\n")
	}
	b.WriteString("\n## 8. نمونه Request\n\nنمونهٔ ساختاری با دادهٔ آزمایشی.\n\n```json\n" + mockJSONString(documentedInputFields(svc)) + "\n```\n")
	b.WriteString("\n## 9. نمونه Response\n\n")
	sample := mockJSONString(asSlice(svc["responseFields"]))
	if asBool(svc["swaggerOnlyResponse"]) {
		sample = mockResponseJSON(svc, true)
	}
	if sample == "" {
		b.WriteString(responseSampleUnavailable + "\n")
	} else {
		b.WriteString("نمونهٔ ساختاری با دادهٔ آزمایشی.\n\n```json\n" + sample + "\n```\n")
	}
	return b.String()
}

func markdownFieldNotes(text string) string {
	var lines []string
	for _, note := range fieldNoteLines(text) {
		if clean := documentationFact(note); clean != "" {
			lines = append(lines, html.EscapeString(clean))
		}
	}
	return strings.Join(lines, "\n")
}

func renderMarkdownFieldNotes(text string) string {
	if text == "" {
		return ""
	}
	return `<span dir="rtl">• ` + strings.ReplaceAll(text, "\n", `</span><br><span dir="rtl">• `) + `</span>`
}

func documentationFact(text string) string {
	// The Markdown surface publishes observable behavior and evidence. Toolchain
	// prescriptions are generated by the development workflow, separately.
	var kept []string
	for _, line := range strings.Split(text, "\n") {
		lower := strings.ToLower(line)
		if strings.Contains(lower, "monorepo") || strings.Contains(lower, "typescript") || strings.Contains(lower, "rsbuild") || strings.Contains(lower, ".tsx") || strings.Contains(lower, "@brdp/") {
			continue
		}
		if line = strings.TrimSpace(line); line != "" {
			kept = append(kept, line)
		}
	}
	return docLine(strings.Join(kept, "؛ "))
}
func developerAllMarkdown(a map[string]any, runID int) string {
	var b strings.Builder
	b.WriteString("# مستند تحلیل سرویس‌ها\n\n")
	for i, s := range asSlice(a["services"]) {
		b.WriteString(developerServiceMarkdown(a, anyMap(s), runID, i+1))
		b.WriteString("\n---\n\n")
	}
	return b.String()
}
func writeDeveloperMarkdown(a map[string]any, dir string, id int) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, documentationBaseName(id)+".md"), []byte(developerAllMarkdown(a, id)), 0644); err != nil {
		return err
	}
	for i, s := range asSlice(a["services"]) {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%02d-service.md", i+1)), []byte(developerServiceMarkdown(a, anyMap(s), id, i+1)), 0644); err != nil {
			return err
		}
	}
	return nil
}

// Presentation-only migration for previously completed analyses. Source and
// semantic analysis are never rerun, and model data is never rewritten.
func (app *App) ensureV160Documentation(id int, u *User) {
	app.presentationMu.Lock()
	defer app.presentationMu.Unlock()
	app.store.mu.RLock()
	r := app.store.runByIDLocked(id)
	if r == nil || r.Analysis == nil || !app.store.hasTeamAccessLocked(u.ID, u.Role, r.TeamID) || r.DocumentationDir == "" {
		app.store.mu.RUnlock()
		return
	}
	dir := r.DocumentationDir
	raw, err := json.Marshal(r.Analysis)
	app.store.mu.RUnlock()
	if err != nil {
		return
	}
	var data map[string]any
	if json.Unmarshal(raw, &data) != nil {
		return
	}
	if groundScenarioTitles(data) {
		if raw, err = json.Marshal(data); err != nil {
			return
		}
	}
	fingerprint := fmt.Sprintf("%x", sha256.Sum256(raw))
	stamp := filepath.Join(dir, ".documentation-v2043.sha256")
	if old, e := os.ReadFile(stamp); e == nil && strings.TrimSpace(string(old)) == fingerprint {
		return
	}
	// Existing valid documents remain intact if refreshing fails. PDF/ZIP caches
	// are invalidated only after source Word and HTML have been rebuilt.
	attachImagesByText(data, dir)
	if err := refreshOutputDocs(data, dir, id); err != nil {
		return
	}
	_ = os.WriteFile(stamp, []byte(fingerprint), 0644)
}

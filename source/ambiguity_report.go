package main

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"path/filepath"
	"strings"
)

const ambiguityReportFilename = "Analysis_Ambiguities.html"
const ambiguityReportTitle = "مستند ابهامات تحلیل"

type ambiguityReportData struct {
	title, swagger, apiDoc string
	team                   int
	model                  map[string]any
	reviews                []ReviewDecision
}

type ambiguityFinding struct {
	service, operation, field, description, swagger, apiDoc, question string
}

func (a *App) ambiguityReportAvailable(id int, u *User) bool {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	run := a.store.runByIDLocked(id)
	return run != nil && run.DocumentationDir != "" && run.Analysis != nil && a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID) && a.workspaceRunAllowed(u, *run)
}

func (a *App) ambiguityReportSnapshot(id int, u *User) (ambiguityReportData, bool) {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	run := a.store.runByIDLocked(id)
	if run == nil || run.Analysis == nil || run.DocumentationDir == "" ||
		!a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID) || !a.workspaceRunAllowed(u, *run) {
		return ambiguityReportData{}, false
	}
	data := ambiguityReportData{
		team:  run.TeamID,
		title: displayRunTitle(*run, a.store.state.Businesses),
		model: assistantClone(run.Analysis),
	}
	if run.SwaggerVersionID != 0 {
		data.swagger = "نسخهٔ ثبت‌شدهٔ Swagger"
		if version := a.store.swaggerByIDLocked(run.SwaggerVersionID); version != nil && version.Filename != "" {
			data.swagger = filepath.Base(version.Filename)
		}
	}
	if run.APIDocSourceID != 0 {
		data.apiDoc = "نسخهٔ ثبت‌شدهٔ API Doc"
		if source := a.store.sourceByIDLocked(run.APIDocSourceID); source != nil && source.Filename != "" {
			data.apiDoc = filepath.Base(source.Filename)
		}
	}
	for _, item := range a.store.state.Reviews {
		if item.RunID == id && item.Status == "OPEN" && (item.Category == "SOURCE_QUALITY" || item.Category == "SOURCE_MAPPING") {
			// The renderer uses only the scalar review title, question and category.
			data.reviews = append(data.reviews, item)
		}
	}
	return data, true
}

func ambiguityEvidence(value any, required bool) string {
	if value == nil {
		return ""
	}
	if b, ok := value.(bool); ok && required {
		return reportRequiredLabel(b)
	}
	if text, ok := value.(string); ok {
		switch text {
		case "NOT_FOUND", "NOT_SPECIFIED":
			return "در منبع بررسی‌شده ثبت یا تأیید نشده است."
		default:
			return text
		}
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return string(raw)
}

func ambiguityFindings(data ambiguityReportData) [3][]ambiguityFinding {
	var groups [3][]ambiguityFinding
	services := map[string]map[string]any{}
	for _, raw := range asSlice(data.model["services"]) {
		svc := anyMap(raw)
		services[pstr(svc, "serviceId")] = svc
	}
	for _, raw := range visibleAnalysisConflicts(data.model) {
		conflict := anyMap(raw)
		category := pstr(conflict, "category")
		if category == "" {
			continue
		}
		ref, field, _ := strings.Cut(pstr(conflict, "targetRef"), ".")
		svc := services[ref]
		meta := anyMap(svc["effectiveContract"])
		row := ambiguityFinding{
			service:     pstr(svc, "businessName", "technicalName"),
			operation:   strings.TrimSpace(pstr(meta, "method") + " " + pstr(meta, "endpoint")),
			field:       field,
			description: resolveServiceNames(data.model, pstr(conflict, "comment", "category")),
			apiDoc:      ambiguityEvidence(conflict["apiDocValue"], category == "REQUIRED"),
			swagger:     ambiguityEvidence(conflict["swaggerValue"], category == "REQUIRED"),
			question:    "کدام مقدار یا تعریف برای این سرویس ملاک است و در کدام منبع باید ثبت یا اصلاح شود؟",
		}
		if source := pstr(conflict, "reviewSource"); isSourceReviewChoice(source) {
			label := "Swagger"
			if source == sourceAPIDoc {
				label = "API Doc"
			}
			row.question = "نظر نهایی ثبت شد بر اساس " + label
		}
		switch {
		case category == "SOURCE_DUPLICATE_OPERATION":
			row.swagger = ""
			if alternate := pstr(conflict, "apiDocAlternativeValue"); alternate != "" {
				row.apiDoc += "\nمورد دوم: " + alternate
			}
			row.question = "کدام جدول مبنای این سرویس است و آیا دو جدول باید ادغام یا تفکیک شوند؟"
			if data.apiDoc != "" {
				groups[1] = append(groups[1], row)
			}
		case strings.HasPrefix(category, "SWAGGER_"):
			row.apiDoc = ""
			row.question = "تعریف رسمی این بخش در Swagger چیست و در کدام عملیات یا Schema ثبت می‌شود؟"
			if data.swagger != "" {
				groups[0] = append(groups[0], row)
			}
		case data.swagger != "" && data.apiDoc != "":
			if row.swagger != "" || row.apiDoc != "" {
				groups[2] = append(groups[2], row)
			}
		}
	}
	for _, raw := range asSlice(data.model["services"]) {
		svc := anyMap(raw)
		meta := anyMap(svc["effectiveContract"])
		for _, fieldSet := range []string{"requestFields", "responseFields"} {
			for _, record := range asSlice(svc[fieldSet]) {
				f := anyMap(record)
				field := pstr(f, "technicalName")
				if field == "" {
					continue
				}
				row := ambiguityFinding{service: pstr(svc, "businessName", "technicalName"), operation: strings.TrimSpace(pstr(meta, "method") + " " + pstr(meta, "endpoint")), field: field}
				shape := anyMap(f["effectiveContract"])
				if data.swagger != "" && pstr(f, "evidenceSource") == "SWAGGER" && pstr(shape, "dataType") == "" {
					row.description = "فیلد در Swagger ثبت شده است، اما نوع داده در شواهد استخراج‌شده مشخص نیست."
					row.swagger = field
					if value := pstr(f, "description"); value != "" {
						row.swagger += " · " + value
					}
					row.question = "نوع داده یا مرجع Schema این فیلد چیست؟"
					groups[0] = append(groups[0], row)
				}
				doc := anyMap(f["documentContract"])
				if data.apiDoc != "" && fieldSet == "requestFields" && len(doc) > 0 && !asBool(doc["requiredKnown"]) {
					row.description = "در شواهد جدول API Doc، الزامی بودن این فیلد ورودی تعیین نشده است."
					row.apiDoc = field
					if value := pstr(doc, "sourceLabel", "businessLabel", "sourceType", "dataType"); value != "" {
						row.apiDoc += " · " + value
					}
					row.swagger = ""
					row.question = "این فیلد اجباری، اختیاری یا مشروط است؟ در صورت مشروط بودن، شرط چیست؟"
					groups[1] = append(groups[1], row)
				}
			}
		}
	}
	hidden := hiddenExampleConflictIDs(data.model)
	for _, item := range data.reviews {
		if hiddenExampleReview(item, hidden) { continue }
		row := ambiguityFinding{description: resolveServiceNames(data.model, item.Title), question: resolveServiceNames(data.model, item.Question)}
		if item.Category == "SOURCE_QUALITY" && data.swagger != "" && strings.Contains(item.Title, "Swagger") {
			row.swagger = data.swagger
			groups[0] = append(groups[0], row)
		}
		if item.Category == "SOURCE_MAPPING" && data.swagger != "" && data.apiDoc != "" {
			row.apiDoc = data.apiDoc
			row.swagger = data.swagger
			groups[2] = append(groups[2], row)
		}
	}
	return groups
}

func renderAmbiguityReport(data ambiguityReportData, style string, targets swaggerTargets) string {
	escape := html.EscapeString
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="fa" dir="rtl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>مستند ابهامات تحلیل</title><style>
	body{margin:0;background:#f2f5fa;color:#162641;font-size:14px;line-height:1.9;font-family:Vazirmatn,Tahoma,sans-serif}
	main{max-width:1060px;margin:26px auto;padding:0 18px 22px}header,section{background:#fff;border:1px solid #d9e2ee;border-radius:14px;padding:20px;margin:0 0 16px}
	header{border-top:5px solid #315b9c}h1,h2,h3,p{margin:0 0 8px;text-align:right}h1{font-size:25px}h2{font-size:18px}
	table{width:100%;border-collapse:collapse;table-layout:fixed}th,td{border:1px solid #d9e2ee;padding:8px 10px;text-align:center;vertical-align:middle;overflow-wrap:anywhere;white-space:pre-wrap}th{background:#e9eff8;font-weight:700}
	.source{color:#344866}.empty{background:#f4f7fb;border-radius:8px;padding:8px 12px}.evidence td{font-size:14px}.evidence th:first-child{width:6%}.evidence th:nth-child(2){width:20%}
	@media(max-width:720px){.scroll{overflow-x:auto}.evidence{min-width:670px}}@media print{body{background:white}main{max-width:none;margin:0;padding:0}section,header{padding:13px}tr{break-inside:avoid}h2{break-after:avoid}}
	</style></head><body><main><header><h1>مستند ابهامات تحلیل</h1><p><strong>موضوع تحلیل</strong> · ` + escape(data.title) + `</p>`)
	for _, src := range []struct{ label, name string }{{"Swagger", data.swagger}, {"API Doc", data.apiDoc}} {
		fmt.Fprintf(&b, `<p class="source"><strong>%s</strong> · <bdi>%s</bdi></p>`, src.label, escape(firstScopeValue(src.name, "ارائه نشده · بررسی نشده")))
	}
	b.WriteString("</header>")
	groups := ambiguityFindings(data)
	ordinal := 0
	for i, section := range []struct {
		title     string
		available bool
	}{
		{"ابهام‌های Swagger", data.swagger != ""},
		{"ابهام‌های API Doc", data.apiDoc != ""},
		{"مغایرت‌های میان دو منبع", data.swagger != "" && data.apiDoc != ""},
	} {
		b.WriteString("<section><h2>" + section.title + "</h2>")
		switch {
		case !section.available:
			b.WriteString(`<p class="empty">بررسی نشده · منبع لازم برای این بخش ارائه نشده است.</p>`)
		case len(groups[i]) == 0:
			b.WriteString(`<p class="empty">در شواهد ثبت‌شدهٔ این تحلیل، موردی برای این بخش گزارش نشده است.</p>`)
		default:
			b.WriteString(`<div class="scroll"><table class="evidence"><thead><tr><th scope="col">ردیف</th><th>سرویس و فیلد</th><th>شرح ابهام</th><th>شاهد Swagger</th><th>شاهد API Doc</th><th>سؤال برای رفع ابهام</th></tr></thead><tbody>`)
			for _, row := range groups[i] {
				ordinal++
				title := escape(firstScopeValue(row.service, "در سطح منبع"))
				if link := targets.link(row.operation); link != "" {
					title = `<a href="` + escape(link) + `" target="_blank" rel="noopener noreferrer">` + title + `</a>`
				}
				if row.operation != "" {
					title += "<br><bdi dir=\"ltr\">" + escape(row.operation) + "</bdi>"
				}
				if row.field != "" {
					title += "<br><bdi dir=\"ltr\">" + escape(row.field) + "</bdi>"
				}
				fmt.Fprintf(&b, "<tr><td>%d</td><td>%s</td><td>%s</td><td><bdi>%s</bdi></td><td><bdi>%s</bdi></td><td>%s</td></tr>", ordinal, title, escape(swaggerWording(row.description)), escape(firstScopeValue(row.swagger, "—")), escape(firstScopeValue(row.apiDoc, "—")), escape(swaggerWording(row.question)))
			}
			b.WriteString("</tbody></table></div>")
		}
		b.WriteString("</section>")
	}
	b.WriteString("</main></body></html>")
	return styleReportHTML(b.String(), style, targets)
}

func (a *App) writeAmbiguityReport(w http.ResponseWriter, r *http.Request, u *User, id int) {
	if !a.enforceWorkspaceRequest(w, r, u) {
		return
	}
	data, ok := a.ambiguityReportSnapshot(id, u)
	if !ok {
		jsonError(w, 404, "مستند ابهامات در دسترس نیست")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", `attachment; filename="Analysis_Ambiguities.html"`)
	}
	_, _ = fmt.Fprint(w, renderAmbiguityReport(data, requestedExportStyle(r), a.swaggerTeamTargets(r, data.team)))
}

func swaggerWording(text string) string {
	return strings.NewReplacer("سوئگر Swagger", "سوئگر", "Swagger سوئگر", "سوئگر").Replace(strings.ReplaceAll(text, "قرارداد", "سوئگر"))
}

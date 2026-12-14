package main

// Confluence-reference documentation renderer. This is a presentation-only
// boundary. The deterministic/semantic analysis model is never mutated here.
import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Titles and sequence were transcribed from the supplied 197-page Confluence
// PDF, not inferred from an arbitrary API document.
var confluenceSectionOrder = []string{
	"شرح مختصر", "اطلاعات کلی سرویس", "پارامترهای ورودی", "پارامترهای خروجی",
	"سرویس Enum", "کانفیگ‌ها", "اعتبارسنجی پارامترهای ورودی", "کنترل‌ها",
	"پیش‌نیاز", "نیازمندی‌های خاص", "رابط کاربری سامانه فعلی", "رابط کاربری UI/UX",
	"نمونه ورودی سرویس", "نمونه خروجی موفق سرویس", "نمونه خروجی ناموفق سرویس",
}

func docMeaningful(v string) string {
	v = strings.TrimSpace(v)
	switch strings.ToLower(v) {
	case "unknown", "null", "n/a", "undefined", "unspecified", "not specified", "نامشخص", "-":
		return ""
	}
	return v
}

// UI labels are authoritative only when substantiated; missing labels are
// translated from unambiguous banking vocabulary, never emitted as "فیلد id".
func isPersianText(v string) bool {
	for _, r := range v {
		if (r >= 0x0600 && r <= 0x06FF) || (r >= 0x0750 && r <= 0x077F) {
			return true
		}
	}
	return false
}
func persianFullName(v string) string {
	if strings.Contains(v, "@") || len(strings.Fields(v)) < 2 {
		return ""
	}
	name, valid := validatePersianPersonName(v)
	if !valid {
		return ""
	}
	return name
}
func docFallbackFaLabel(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	normalized := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(name, "_", ""), "-", ""))
	if i := strings.LastIndex(normalized, "."); i >= 0 {
		normalized = normalized[i+1:]
	}
	labels := map[string]string{
		"id": "شناسه", "revokeDescription": "دلیل ابطال", "revokedescription": "دلیل ابطال", "facilityaccountid": "شناسه پرونده تسهیلاتی", "facilitypaymentid": "شناسه پرداخت تسهیلاتی", "accountnumber": "شماره حساب", "customernumber": "شماره مشتری", "filenumber": "شماره پرونده", "branchname": "نام شعبه", "branchcode": "کد شعبه", "brandid": "شناسه برند", "paystate": "وضعیت پرداخت", "amount": "مبلغ", "status": "وضعیت", "state": "وضعیت", "message": "پیام", "issuccess": "موفقیت عملیات", "rscode": "کد پاسخ", "resultdata": "اطلاعات نتیجه", "description": "توضیحات", "reason": "دلیل", "date": "تاریخ", "fromdate": "تاریخ شروع", "todate": "تاریخ پایان", "page": "شماره صفحه", "maxrow": "تعداد نتایج", "count": "تعداد", "timestamp": "مهر زمانی", "referencenumber": "شماره مرجع", "errorlist": "فهرست خطاها", "code": "کد خطا", "issuer": "صادرکننده خطا", "technicalmessage": "پیام فنی", "path": "مسیر", "details": "جزئیات", "chunks": "بخش‌های پردازش", "chunknumber": "شماره بخش", "startindex": "اندیس شروع", "endindex": "اندیس پایان", "recordcount": "تعداد رکورد", "totalrecords": "تعداد کل رکوردها", "successcount": "تعداد موفق", "failurecount": "تعداد ناموفق", "results": "نتایج", "errors": "خطاها", "items": "آیتم‌ها", "pagenumber": "شماره صفحه", "pagesize": "تعداد رکورد صفحه", "totalcount": "تعداد کل", "uuid": "شناسه یکتا", "identifier": "شناسه کاری", "datetime": "تاریخ و زمان", "servicename": "نام سرویس مقصد", "endpoint": "آدرس سرویس مقصد", "response": "پاسخ", "strategytype": "روش پردازش", "filetype": "نوع فایل", "parameters": "پارامترهای تکمیلی", "data": "داده", "template": "قالب",
	}
	if label, ok := labels[normalized]; ok {
		return label
	}
	if strings.HasSuffix(normalized, "id") {
		if subject := docTermFa(strings.TrimSuffix(normalized, "id")); subject != "" {
			return "شناسه " + subject
		}
		return "شناسه"
	}
	if strings.HasSuffix(normalized, "number") {
		if subject := docTermFa(strings.TrimSuffix(normalized, "number")); subject != "" {
			return "شماره " + subject
		}
		return "شماره"
	}
	if strings.HasSuffix(normalized, "date") {
		if subject := docTermFa(strings.TrimSuffix(normalized, "date")); subject != "" {
			return "تاریخ " + subject
		}
		return "تاریخ"
	}
	// Unverified names are not arbitrarily translated into false business terms.
	return ""
}
func docTermFa(v string) string {
	terms := map[string]string{"facilityaccount": "پرونده تسهیلاتی", "facility": "تسهیلات", "customer": "مشتری", "payment": "پرداخت", "branch": "شعبه", "account": "حساب", "card": "کارت", "profile": "پروفایل", "request": "درخواست", "contract": "سوئگر"}
	if t := terms[v]; t != "" {
		return t
	}
	return ""
}
func docAuthorName(a, s map[string]any) string {
	for _, v := range []string{pstr(a, "generatedByFullName", "authorFullName"), pstr(s, "authorFullName", "author")} {
		if name := persianFullName(v); name != "" {
			return name
		}
	}
	// Do not publish email as a person's full name, and do not invent their identity.
	return ""
}
func docUsecaseService(a, s map[string]any) string {
	usecase := docMeaningful(pstr(a, "sourceUseCaseTitle", "businessTitle", "businessName"))
	if usecase == "" {
		usecase = docMeaningful(pstr(s, "useCaseName"))
	}
	svc := docMeaningful(pstr(s, "businessName", "technicalName"))
	if usecase == "" {
		return svc
	}
	if svc == "" || strings.EqualFold(usecase, svc) {
		return usecase
	}
	return usecase + " - " + svc
}
func docShortSummary(a, s map[string]any) string {
	if purpose := pstr(s, "documentedPurpose"); purpose != "" {
		return purpose
	}
	title := docMeaningful(pstr(s, "businessName", "technicalName"))
	title = strings.TrimSpace(strings.TrimPrefix(title, "سرویس "))
	if title == "" {
		return ""
	}
	// Descriptive intent is derived from the documented service name; no additional
	// technical behavior or required fields are invented.
	if strings.HasPrefix(title, "ابطال ") {
		return "این سرویس برای " + title + " استفاده می‌شود."
	}
	if strings.HasPrefix(title, "دریافت ") || strings.HasPrefix(title, "جستجو ") || strings.HasPrefix(title, "جست‌وجو ") || strings.HasPrefix(title, "مشاهده ") || strings.HasPrefix(title, "لغو ") || strings.HasPrefix(title, "چاپ ") {
		return "این سرویس عملیات «" + title + "» را بر اساس سوئگر تعریف‌شده انجام می‌دهد."
	}
	return "این سرویس وظیفه «" + title + "» را در فرایند مربوط انجام می‌دهد."
}
func docUIName(a, s, field map[string]any) string {
	name := pstr(field, "technicalName")
	if pstr(a, "sourceKind") == "SWAGGER" {
		if label := pstr(field, "swaggerPersianName"); label != "" {
			return label
		}
		if label := firstScopeValue(pstr(field, "suggestedPersianName"), docFallbackFaLabel(name)); label != "" {
			return label + " (پیشنهادی)"
		}
		return "نام فارسی نامشخص"
	}

	for _, key := range []string{"uiImageLabel", "uiEvidenceLabel", "uiLabel"} {
		if v := docMeaningful(pstr(field, key)); isPersianText(v) {
			return v
		}
	}
	exact := []string{}
	unspecified := []string{}
	for _, raw := range asSlice(a["uiFields"]) {
		ui := anyMap(raw)
		if !strings.EqualFold(pstr(ui, "technicalName"), name) {
			continue
		}
		label := docMeaningful(pstr(ui, "uiImageLabel", "uiEvidenceLabel", "businessLabel"))
		if !isPersianText(label) {
			continue
		}
		service := pstr(ui, "serviceRef", "serviceId")
		if service == pstr(s, "serviceId") && service != "" {
			exact = append(exact, label)
			continue
		}
		if service != "" {
			continue
		}
		if pstr(ui, "uiImageLabel", "uiEvidenceLabel") != "" || pstr(ui, "evidence") != "" {
			unspecified = append(unspecified, label)
		}
	}
	if len(exact) == 1 {
		return exact[0]
	}
	if len(exact) == 0 && len(unspecified) == 1 {
		return unspecified[0]
	}
	for _, v := range []string{pstr(anyMap(field["documentContract"]), "uiLabel", "sourceLabel", "businessLabel"), pstr(field, "businessLabel")} {
		v = docMeaningful(v)
		if isPersianText(v) && !strings.HasPrefix(v, "فیلد ") {
			return v
		}
	}
	if label := pstr(field, "swaggerPersianName"); label != "" {
		return label
	}
	return docFallbackFaLabel(name)
}

var docRouteVersion = regexp.MustCompile(`(?i)^v[0-9]+(?:\.[0-9]+)*$`)

// The Confluence table separates the routing prefix from the service route.
// An OpenAPI operationId is a separate identifier and does not belong here.
func docServiceRoute(s map[string]any) (base, name string) {
	routes := []string{pstr(anyMap(s["effectiveContract"]), "endpoint"), pstr(s, "sourceEndpoint")}
	for _, raw := range routes {
		raw = docMeaningful(raw)
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		path := u.Path
		if u.RawPath != "" {
			path = u.RawPath
		}
		path = strings.Trim(path, "/")
		path, _ = strings.CutPrefix(path, "swagger-ui/")
		if path == "" || path == "index.html" {
			continue
		}
		parts := strings.Split(path, "/")
		prefix := 0
		for i, part := range parts {
			if docRouteVersion.MatchString(part) {
				prefix = i + 1
				break
			}
			switch strings.ToLower(part) {
			case "api", "rest":
				prefix = i + 1
			}
		}
		if prefix == 0 {
			return "/" + path, firstScopeValue(pstr(s, "businessName", "technicalName"), path)
		}
		return strings.Join(parts[:prefix], "/") + "/", strings.Join(parts[prefix:], "/")
	}
	return "", ""
}

func docFieldValues(a, s, f map[string]any) string {
	if n := docMeaningful(fieldEnumName(a, f)); n != "" {
		return documentedEnumName(n)
	}
	if values := asSlice(f["enumValues"]); len(values) > 0 {
		var names []string
		for _, v := range values {
			names = append(names, fmt.Sprint(v))
		}
		return strings.Join(names, "، ")
	}
	dc := anyMap(f["documentContract"])
	for _, v := range []string{pstr(f, "sourceValues", "values"), pstr(dc, "values", "referenceServiceName")} {
		if v = docMeaningful(v); v != "" {
			return resolveServiceNames(a, v)
		}
	}
	return ""
}
func docFieldType(f map[string]any) string {
	if v := docMeaningful(pstr(anyMap(f["effectiveContract"]), "dataType")); v != "" {
		return v
	}
	return docMeaningful(pstr(anyMap(f["documentContract"]), "dataType", "sourceType"))
}
func docRequired(f map[string]any) string {
	dc := anyMap(f["documentContract"])
	switch {
	case asBool(f["reviewedRequired"]):
		return reportRequiredLabel(asBool(anyMap(f["effectiveContract"])["required"]))
	case asBool(dc["requiredKnown"]):
		return reportRequiredLabel(asBool(dc["required"]))
	default:
		if required, exists := anyMap(f["effectiveContract"])["required"]; exists {
			return reportRequiredLabel(asBool(required))
		}
	}
	return "نامشخص"
}

func reportRequiredLabel(required bool) string {
	if required {
		return "اجباری"
	}
	return "اختیاری"
}

func docFieldValidation(f map[string]any) string {
	dc := anyMap(f["documentContract"])
	src := anyMap(f["sourceTableEvidence"])
	bits := []string{}
	for _, v := range []string{pstr(src, "validation"), pstr(dc, "validation")} {
		v = docMeaningful(v)
		if v != "" {
			unique := true
			for _, b := range bits {
				if b == v {
					unique = false
				}
			}
			if unique {
				bits = append(bits, v)
			}
		}
	}
	return strings.Join(fieldNoteLines(strings.Join(bits, "\n")), "\n")
}
func docFieldDescription(a map[string]any, f map[string]any) string {
	dc := anyMap(f["documentContract"])
	src := anyMap(f["sourceTableEvidence"])
	// Descriptions and conditions are distinct. Do not duplicate full business
	// paragraphs in every field's documentation cell.
	for _, v := range []string{pstr(src, "description"), pstr(dc, "description"), pstr(f, "description")} {
		v = docMeaningful(v)
		if v == "" || len([]rune(v)) > 260 {
			continue
		}
		if isPersianText(v) {
			return resolveServiceNames(a, v)
		}
		if meaningful := persianFieldExplanation(pstr(f, "technicalName"), v); meaningful != "" {
			return meaningful
		}
	}
	return persianFieldExplanation(pstr(f, "technicalName"), "")
}
func docInputRows(a, s map[string]any) [][]string {
	rows := [][]string{}
	for i, x := range documentedInputFields(s) {
		f := anyMap(x)
		typ := docFieldType(f)
		if d := docMeaningful(pstr(anyMap(f["documentContract"]), "defaultValue")); d != "" {
			typ += " / " + d
		}
		rows = append(rows, []string{fmt.Sprint(i + 1), docUIName(a, s, f), reportFieldName(f), docRequired(f), docFieldValues(a, s, f), typ, inputFieldExplanation(a, s, f)})
	}
	return rows
}
func docOutputRows(a, s map[string]any) [][]string {
	rows := [][]string{}
	for i, x := range asSlice(s["responseFields"]) {
		f := anyMap(x)
		rows = append(rows, []string{fmt.Sprint(i + 1), docUIName(a, s, f), pstr(f, "technicalName"), docFieldType(f), reportFieldExplanation(a, f, s)})
	}
	if asBool(s["documentedSearch"]) {
		rows = append(rows, []string{"", "عملیات", "", "", gridActionDescription(s)})
	}
	return rows
}
func docEnumRows(a, s map[string]any) [][]string {
	var fields []string
	for _, side := range []string{"requestFields", "responseFields"} {
		fieldRows := asSlice(s[side])
		if side == "requestFields" {
			fieldRows = publishedRequestFields(s)
		}
		for _, raw := range fieldRows {
			if field := pstr(anyMap(raw), "technicalName"); field != "" && !containsRef(fields, field) {
				fields = append(fields, field)
			}
		}
	}
	var rows [][]string
	for _, raw := range asSlice(a["enums"]) {
		e := anyMap(raw)
		var matched []string
		for _, ref := range stringSlice(e["fieldRefs"]) {
			if prefix, field, scoped := strings.Cut(ref, "."); scoped && (asBool(a["enumReferencesScoped"]) || serviceRefIsKnown(a, prefix)) {
				if s != nil && prefix != pstr(s, "serviceId") {
					continue
				}
				ref = field
			}
			if s == nil {
				if ref != "" && !containsRef(matched, ref) {
					matched = append(matched, ref)
				}
				continue
			}
			match := ""
			for _, candidate := range fields {
				if strings.EqualFold(ref, candidate) || strings.HasSuffix(strings.ToLower(ref), "."+strings.ToLower(candidate)) {
					if len(candidate) > len(match) {
						match = candidate
					}
				}
			}
			if match != "" && !containsRef(matched, match) {
				matched = append(matched, match)
			}
		}
		if s != nil && len(matched) == 0 {
			continue
		}
		name, field := pstr(e, "name"), strings.Join(matched, "، ")
		values := asSlice(e["values"])
		if len(values) == 0 && s != nil {
			rows = append(rows, []string{name, field, "", ""})
		}
		for _, item := range values {
			v := anyMap(item)
			rows = append(rows, []string{name, field, pstr(v, "description"), publishedEnumValue(v)})
		}
	}
	return rows
}
func docConfigRows(a, s map[string]any) [][]string {
	out := [][]string{}
	seen := map[string]bool{}
	appendConfig := func(m map[string]any) {
		name := pstr(m, "name")
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		out = append(out, []string{name, pstr(m, "description"), pstr(m, "condition")})
	}
	for _, raw := range publishedRequestFields(s) {
		for _, cfg := range asSlice(anyMap(raw)["documentConfigRefs"]) {
			appendConfig(anyMap(cfg))
		}
	}
	for _, raw := range asSlice(a["configs"]) {
		m := anyMap(raw)
		if pstr(s, "serviceId") != "" && pstr(m, "serviceRef", "serviceId") == pstr(s, "serviceId") {
			appendConfig(m)
		}
	}
	return out
}

func docValidationRows(a, s map[string]any) [][]string {
	rows := [][]string{}
	known := map[string]bool{}
	for _, raw := range publishedRequestFields(s) {
		f := anyMap(raw)
		v := docFieldValidation(f)
		if v == "" {
			v = swaggerValidationNotes(a, f)
		}
		v = formalTechnicalNotes(a, v)
		if v == "" {
			continue
		}
		n := docUIName(a, s, f)
		rows = append(rows, []string{n, v, pstr(f, "technicalName")})
		known[pstr(f, "technicalName")] = true
	}
	for _, raw := range asSlice(a["businessRules"]) {
		r := anyMap(raw)
		if !containsRef(r["serviceRefs"], pstr(s, "serviceId")) {
			continue
		}
		if typ := strings.ToUpper(pstr(r, "ruleType")); !strings.Contains(typ, "VALID") && !strings.Contains(typ, "CONSTRAINT") {
			continue
		}
		stmt := strings.Join(fieldNoteLines(docMeaningful(pstr(r, "statement"))), "\n")
		if stmt != "" {
			rows = append(rows, []string{strings.Join(stringSlice(r["fieldRefs"]), "، "), resolveServiceNames(a, formalTechnicalNotes(a, stmt)), formalTechnicalNotes(a, pstr(r, "condition"))})
		}
	}
	_ = known
	return rows
}
func docControlRows(a, s map[string]any) [][]string {
	rows := [][]string{}
	for _, raw := range publishedRequestFields(s) {
		f := anyMap(raw)
		key := pstr(f, "technicalName")
		for _, uv := range asSlice(a["uiFields"]) {
			u := anyMap(uv)
			if pstr(u, "technicalName") != key {
				continue
			}
			sr := pstr(u, "serviceRef", "serviceId")
			if sr != "" && sr != pstr(s, "serviceId") {
				continue
			}
			ctrl := docMeaningful(pstr(u, "controlType"))
			if ctrl != "" {
				rows = append(rows, []string{docUIName(a, s, f), ctrl, docMeaningful(pstr(u, "note", "description"))})
			}
			break
		}
	}
	return rows
}
func docRelatedImages(a, s map[string]any) []any { return selectedServiceImages(a, s) }
func docTextLTR(value string) bool {
	var latin bool
	for _, r := range value {
		if (r >= 0x0600 && r <= 0x08ff) || (r >= 0xfb50 && r <= 0xfeff) {
			return false
		}
		if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' {
			latin = true
		}
	}
	return latin
}
func confCell(v string) string { return htmlEscape(v) }
func confTableHTML(headers []string, rows [][]string) string {
	return confTableCellsHTML(headers, rows, nil)
}
func confTableCellsHTML(headers []string, rows [][]string, render func(int, int, string) string) string {
	if !hasMeaningfulTableRows(rows) {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<table><thead><tr>`)
	for _, v := range headers {
		dir := "rtl"
		if docTextLTR(v) {
			dir = "ltr"
		}
		b.WriteString(`<th dir="` + dir + `">` + confCell(v) + `</th>`)
	}
	b.WriteString(`</tr></thead><tbody>`)
	for i, row := range rows {
		b.WriteString(`<tr>`)
		for j, v := range row {
			dir := "rtl"
			if docTextLTR(v) {
				dir = "ltr"
			}
			value := confCell(v)
			if render != nil {
				value = render(i, j, v)
			}
			b.WriteString(`<td dir="` + dir + `">` + value + `</td>`)
		}
		b.WriteString(`</tr>`)
	}
	b.WriteString(`</tbody></table>`)
	return b.String()
}
func confHeadingHTML(t string) string { return `<h2>` + confCell(t) + `</h2>` }
func confEmptyNote(text string) string {
	return `<div class="section-note">` + confCell(text) + `</div>`
}
func confMethodBadge(method string) string {
	cls := "method-other"
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case "GET":
		cls = "method-get"
	case "POST":
		cls = "method-post"
	case "PUT":
		cls = "method-put"
	case "DELETE":
		cls = "method-delete"
	case "PATCH":
		cls = "method-patch"
	}
	return `<span class="method-chip ` + cls + `">` + confCell(strings.ToUpper(strings.TrimSpace(method))) + `</span>`
}
func confInfoTableHTML(serviceName, base, method string) string {
	return `<table class="service-info-table"><thead><tr><th>نوع سرویس</th><th>آدرس سرویس</th><th>نام سرویس</th></tr></thead><tbody><tr><td>` + confMethodBadge(method) + `</td><td dir="ltr">` + confCell(base) + `</td><td dir="ltr">` + confCell(serviceName) + `</td></tr></tbody></table>`
}
func confluenceServiceHTML(a, s map[string]any, baseDir string) string {
	c := anyMap(s["effectiveContract"])
	title := pstr(s, "businessName", "technicalName")
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="fa" dir="rtl"><head><meta charset="utf-8"><title>` + confCell(title) + `</title><style>
 @page{size:A4;margin:18mm 17mm}
.paa-confluence-doc{margin:0 auto;max-width:980px;padding:24px;color:#0D2F22;background:#fff;font:14px/1.95 Vazirmatn,Tahoma,sans-serif}
.paa-confluence-doc table{width:100%;border-collapse:collapse;table-layout:fixed;margin:8px 0 20px}
.paa-confluence-doc th,.paa-confluence-doc td{border:1px solid #d6e4dc;padding:8px;text-align:center;vertical-align:middle;overflow-wrap:anywhere;white-space:pre-line}
.paa-confluence-doc th{background:#006839;color:white;font-weight:700}
.paa-confluence-doc tbody tr:nth-child(even){background:#F1F7F3}
.paa-confluence-doc h1,.paa-confluence-doc h2,.paa-confluence-doc h3{text-align:right;color:#006839}
.paa-confluence-doc h2{border-bottom:1px solid #F0851F;margin:24px 0 12px}
.paa-confluence-doc .topline{border-top:4px solid #006839;border-bottom:2px solid #F0851F;padding:6px 0;margin-bottom:16px}
.paa-confluence-doc pre{direction:ltr;unicode-bidi:isolate;text-align:left;background:#F1F7F3;padding:12px;white-space:pre-wrap;overflow-wrap:anywhere}
.paa-confluence-doc a{color:#006839;text-decoration:underline}
.paa-confluence-doc .method-chip{font-weight:bold;padding:3px 8px;border-radius:12px;background:#F1F7F3}
.paa-confluence-doc .method-get{color:#0d63ad;background:#d8f1ff}
.paa-confluence-doc .figure img{max-width:100%;height:auto}
.paa-confluence-doc .io-input th:first-child,.paa-confluence-doc .io-output th:first-child{width:6%}
@media print{
 .paa-confluence-doc{max-width:none;padding:0}
 .paa-confluence-doc thead{display:table-header-group}
 .paa-confluence-doc .figure,.paa-confluence-doc .field-rule-line{break-inside:avoid}
 .paa-confluence-doc .io-input th:last-child{width:30%}
 .paa-confluence-doc .io-output th:last-child{width:38%}
 .paa-confluence-doc td{line-height:1.55;vertical-align:top!important}
}
 </style></head><body><main class="paa-confluence-doc" lang="fa" dir="rtl" style="direction:rtl;text-align:right;font-family:Vazirmatn,Tahoma,sans-serif;color:#0D2F22;background:#FFFFFF"><div class="topline">` + confCell(pstr(a, "sourceUseCaseTitle", "businessTitle", "businessName")) + ` — مستند سرویس‌های پیشخوان</div><h1>` + confCell(title) + `</h1>`)
	if asBool(s["assistantDocumentEdit"]) {
		b.WriteString(`<p class="section-note">این سرویس به درخواست کاربر به مستند افزوده شده و نیازمند تطبیق با سوئگر است.</p>`)
	}
	b.WriteString(confTableHTML([]string{"نگارنده", "شرح"}, [][]string{{docAuthorName(a, s), docUsecaseService(a, s)}}))
	b.WriteString(confHeadingHTML(confluenceSectionOrder[0]) + `<div class="intro"><h3>شرح</h3><p>` + confCell(docShortSummary(a, s)) + `</p></div>`)
	b.WriteString(confHeadingHTML(confluenceSectionOrder[1]))
	base, serviceName := docServiceRoute(s)
	b.WriteString(confInfoTableHTML(serviceName, base, pstr(c, "method")))
	b.WriteString(confHeadingHTML(confluenceSectionOrder[2]) + strings.Replace(confInputTableHTML(a, s), `<table>`, `<table class="io-input">`, 1))
	b.WriteString(confHeadingHTML(confluenceSectionOrder[3]) + strings.Replace(confTableCellsHTML([]string{"ردیف", "نام فارسی", "معادل لاتین", "نوع", "توضیحات"}, docOutputRows(a, s), func(_, column int, value string) string {
		if column == 4 {
			return htmlFieldRules(value)
		}
		return confCell(value)
	}), `<table>`, `<table class="io-output">`, 1))
	b.WriteString(confHeadingHTML(confluenceSectionOrder[4]))
	for _, route := range reportEnumRoutes(a, s) {
		b.WriteString(`<p><bdi>` + confCell(route) + `</bdi></p>`)
	}
	b.WriteString(enumReportHTML(docEnumRows(a, s)))
	b.WriteString(confHeadingHTML(confluenceSectionOrder[5]) + confTableHTML([]string{"نام کانفیگ", "توضیح کانفیگ", "منطق پیاده‌سازی"}, docConfigRows(a, s)))
	b.WriteString(confHeadingHTML(confluenceSectionOrder[6]) + confTableHTML([]string{"فیلد", "شرح خطا", "شرایط"}, docValidationRows(a, s)))
	b.WriteString(confHeadingHTML(confluenceSectionOrder[7]) + confTableHTML([]string{"فیلد", "کنترل", "نکته"}, docControlRows(a, s)))
	b.WriteString(confHeadingHTML(confluenceSectionOrder[8]))
	b.WriteString(confHeadingHTML(confluenceSectionOrder[9]))
	for i, title := range confluenceSectionOrder[10:12] {
		b.WriteString(confHeadingHTML(title))
		count := 0
		for _, raw := range docRelatedImages(a, s) {
			im := anyMap(raw)
			uploaded := strings.Contains(pstr(im, "source"), "بارگذاری‌شده") && !asBool(im["currentUI"])
			if (i == 0 && uploaded) || (i == 1 && !uploaded) {
				continue
			}
			if p := pstr(im, "path"); p != "" {
				count++
				b.WriteString(`<figure class="figure"><img alt="تصویر مرتبط با سرویس" src="` + confCell(evidenceImageSrc(p, baseDir)) + `"></figure>`)
			}
		}
		_ = count
	}
	b.WriteString(confHeadingHTML(confluenceSectionOrder[12]) + `<p class="sample-note">نمونه زیر بر اساس پارامترهای ورودی مستند و با مقادیر مجازی تولید شده است.</p><pre>` + confCell(mockJSONString(documentedInputFields(s))) + `</pre>`)
	b.WriteString(confHeadingHTML(confluenceSectionOrder[13]) + `<pre>` + confCell(displayResponseSample(s, true)) + `</pre>`)
	b.WriteString(confHeadingHTML(confluenceSectionOrder[14]) + `<pre>` + confCell(displayResponseSample(s, false)) + `</pre>`)
	b.WriteString(`</main></body></html>`)
	return inlineConfluenceDocument(b.String())
}
func confluenceDOCXBody(a, s map[string]any) string {
	c := anyMap(s["effectiveContract"])
	var b strings.Builder
	b.WriteString(docxTitle(pstr(s, "businessName", "technicalName")))
	if caption := visualCoverageCaption(a); caption != "" {
		b.WriteString(docxP(caption, "", false, false))
	}
	b.WriteString(docxTable([]string{"نگارنده", "شرح"}, [][]string{{docAuthorName(a, s), docUsecaseService(a, s)}}))
	b.WriteString(docxP(confluenceSectionOrder[0], "Heading1", false, true))
	b.WriteString(docxTable([]string{"شرح"}, [][]string{{docShortSummary(a, s)}}))
	b.WriteString(docxP(confluenceSectionOrder[1], "Heading1", false, true))
	base, serviceName := docServiceRoute(s)
	b.WriteString(docxTable([]string{"نوع سرویس", "آدرس سرویس", "نام سرویس"}, [][]string{{pstr(c, "method"), base, serviceName}}))
	b.WriteString(docxP(confluenceSectionOrder[2], "Heading1", false, true))
	b.WriteString(confInputTableDOCX(a, s))
	b.WriteString(docxP(confluenceSectionOrder[3], "Heading1", false, true))
	b.WriteString(docxTable([]string{"ردیف", "نام فارسی", "معادل لاتین", "نوع", "توضیحات"}, docOutputRows(a, s)))
	b.WriteString(docxP(confluenceSectionOrder[4], "Heading1", false, true))
	for _, route := range reportEnumRoutes(a, s) {
		b.WriteString(docxP(route, "", true, false))
	}
	b.WriteString(enumReportDOCX(docEnumRows(a, s)))
	b.WriteString(docxP(confluenceSectionOrder[5], "Heading1", false, true))
	b.WriteString(docxTable([]string{"نام کانفیگ", "توضیح کانفیگ", "منطق پیاده‌سازی"}, docConfigRows(a, s)))
	b.WriteString(docxP(confluenceSectionOrder[6], "Heading1", false, true))
	b.WriteString(docxTable([]string{"فیلد", "شرح خطا", "شرایط"}, docValidationRows(a, s)))
	b.WriteString(docxP(confluenceSectionOrder[7], "Heading1", false, true))
	b.WriteString(docxTable([]string{"فیلد", "کنترل", "نکته"}, docControlRows(a, s)))
	for _, title := range confluenceSectionOrder[8:12] {
		b.WriteString(docxP(title, "Heading1", false, true))
		if title == "رابط کاربری سامانه فعلی" {
			b.WriteString("<!--PAA_SOURCE_IMAGES-->")
		}
		if title == "رابط کاربری UI/UX" {
			b.WriteString("<!--PAA_UI_IMAGES-->")
		}
	}
	b.WriteString(docxP(confluenceSectionOrder[12], "Heading1", false, true))
	b.WriteString(docxJSONBlock(mockJSONString(documentedInputFields(s))))
	b.WriteString(docxP(confluenceSectionOrder[13], "Heading1", false, true))
	b.WriteString(docxResponseSample(s, true))
	b.WriteString(docxP(confluenceSectionOrder[14], "Heading1", false, true))
	b.WriteString(docxResponseSample(s, false))
	return b.String()
}

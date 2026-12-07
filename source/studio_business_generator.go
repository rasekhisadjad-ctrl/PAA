package main

// BRDP business-oriented generation replaces the legacy endpoint-per-feature generator.
// Analysis, Swagger parsing and the persisted analysis model are intentionally untouched.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type BFFMapping struct {
	BusinessID   int                   `json:"businessId"`
	Folder       string                `json:"folder"`
	ParentFolder string                `json:"parentFolder"`
	Services     map[string]BFFService `json:"services"`
}
type BFFService struct {
	Method            string        `json:"method"`
	Endpoint          string        `json:"endpoint"`
	ServiceExpression string        `json:"serviceExpression"`
	ResultItemsPath   string        `json:"resultItemsPath"`
	ResultCountPath   string        `json:"resultCountPath"`
	Fields            []StudioField `json:"fields"`
	RequestFields     []StudioField `json:"requestFields"`
	RowKey            string        `json:"rowKey"`
	PageNumberParam   string        `json:"pageNumberParam"`
	PageSizeParam     string        `json:"pageSizeParam"`
}

var dsServiceExpression = regexp.MustCompile(`^Services\.[A-Za-z][A-Za-z0-9_]*\.[A-Z][A-Z0-9_]*$`)

func osReadBFFResource(a *App, owner int, id string) ([]byte, error) {
	return os.ReadFile(filepath.Join(dsSettingsDir(a), "resources", strconv.Itoa(owner), id))
}
func dsBFFMappingFromResources(a *App, owner, businessID int) (BFFMapping, string) {
	// A BFF mapping is never inferred from the team Swagger. Only explicit, uploaded mappings count.
	for _, r := range dsResources(a) {
		if r.Owner != owner || !r.Active || r.Kind != "bff-mapping" {
			continue
		}
		// User files are kept in a dedicated directory; never execute uploaded source code.
		b, e := osReadBFFResource(a, owner, r.ID)
		if e != nil {
			continue
		}
		var m BFFMapping
		if json.Unmarshal(b, &m) == nil && m.BusinessID == businessID && len(m.Services) > 0 {
			return m, r.SHA256
		}
	}
	return BFFMapping{}, ""
}

func dsValidBFFMapping(m BFFMapping) error {
	if m.BusinessID <= 0 || len(m.Services) == 0 {
		return fmt.Errorf("شناسه بیزنس و سرویس‌های نگاشت BFF الزامی است")
	}
	if m.Folder != "" && dsSafeSlug(m.Folder) != m.Folder {
		return fmt.Errorf("نام پوشه باید kebab-case لاتین باشد")
	}
	if m.ParentFolder != "" && dsSafeSlug(m.ParentFolder) != m.ParentFolder {
		return fmt.Errorf("نام مسیر منوی والد باید kebab-case لاتین باشد")
	}

	for sid, s := range m.Services {
		if sid == "" || !dsServiceExpression.MatchString(s.ServiceExpression) {
			return fmt.Errorf("عبارت Services برای %s باید به Public API واقعی پروژه اشاره کند", sid)
		}
		switch strings.ToUpper(s.Method) {
		case "GET", "POST", "PUT", "PATCH", "DELETE":
		default:
			return fmt.Errorf("متد BFF نامعتبر %s", sid)
		}
		if !strings.HasPrefix(s.Endpoint, "/") {
			return fmt.Errorf("مسیر BFF برای %s معتبر نیست", sid)
		}
		if s.ResultItemsPath != "" && s.ResultItemsPath != "resultData.items" {
			return fmt.Errorf("برای %s ساختار خروجی باید با سوئگر واقعی BFF مستند شود؛ این مولد فعلاً فقط resultData.items را پشتیبانی می‌کند", sid)
		}
		if s.ResultCountPath != "" && s.ResultCountPath != "resultData.totalCount" {
			return fmt.Errorf("مسیر تعداد رکورد %s پشتیبانی نشده است", sid)
		}
		if s.ResultItemsPath == "resultData.items" {
			if s.ResultCountPath != "resultData.totalCount" || s.RowKey == "" || len(s.Fields) == 0 || len(s.RequestFields) == 0 || s.PageNumberParam == "" || s.PageSizeParam == "" {
				return fmt.Errorf("برای %s، سوئگر BFF باید شامل requestFields، fields، rowKey، pageNumberParam و pageSizeParam باشد", sid)
			}
			if !studioIdentifier.MatchString(s.RowKey) || !studioIdentifier.MatchString(s.PageNumberParam) || !studioIdentifier.MatchString(s.PageSizeParam) {
				return fmt.Errorf("نام فیلدهای BFF معتبر نیست")
			}
			found := false
			for _, f := range s.Fields {
				if !studioIdentifier.MatchString(f.Name) {
					return fmt.Errorf("نام فیلد خروجی نامعتبر است")
				}
				if f.Name == s.RowKey {
					found = true
				}
			}
			for _, f := range s.RequestFields {
				if !studioIdentifier.MatchString(f.Name) {
					return fmt.Errorf("نام ورودی BFF نامعتبر است")
				}
			}
			if !found {
				return fmt.Errorf("شناسه سطر در فیلدهای خروجی BFF وجود ندارد")
			}
		}
	}
	return nil
}
func dsFileBase(run AnalysisRun, svcs []map[string]any, bff BFFMapping) (string, string) {
	if bff.Folder != "" {
		return bff.Folder, "پوشه از نگاشت BFF تأییدشده دریافت شده است"
	}
	// Do not use serviceId-based folders. Derive one business-level name, mark as provisional.
	if v := dsSafeSlug(pstr(run.Analysis, "businessSlug")); v != "service" {
		return v, "پوشه از مدل بیزنس دریافت شده است"
	}
	if len(svcs) > 0 {
		p := pstr(anyMap(svcs[0]["effectiveContract"]), "endpoint")
		seg := strings.Split(strings.Trim(p, "/"), "/")
		if len(seg) > 0 {
			last := dsSafeSlug(seg[len(seg)-1])
			if last != "service" {
				return last, "نام پوشه پیشنهادی از Endpoint استخراج شده؛ نیازمند تطبیق با نام بیزنس در Monorepo"
			}
		}
	}
	return "business-" + strconv.Itoa(run.BusinessID), "نام فنی بیزنس در منابع موجود نیست؛ پوشه پیشنهادی باید تأیید شود"
}
func dsBusinessRole(s map[string]any) string {
	name := strings.ToLower(dsFullName(s) + " " + pstr(s, "technicalName"))
	c := anyMap(s["effectiveContract"])
	method := strings.ToUpper(pstr(c, "method"))
	endpoint := strings.ToLower(pstr(c, "endpoint"))
	switch {
	case strings.Contains(name, "جست") || strings.Contains(name, "لیست") || strings.Contains(name, "search") || strings.Contains(name, "list") || (method == "GET" && (strings.Contains(endpoint, "search") || strings.Contains(endpoint, "page"))):
		return "search"
	case strings.Contains(name, "حذف") || strings.Contains(name, "delete") || method == "DELETE":
		return "delete"
	case strings.Contains(name, "ویرایش") || strings.Contains(name, "edit") || strings.Contains(name, "update") || method == "PUT" || method == "PATCH":
		return "edit"
	case strings.Contains(name, "افزود") || strings.Contains(name, "ایجاد") || strings.Contains(name, "ثبت") || strings.Contains(name, "create") || method == "POST":
		return "add"
	case strings.Contains(name, "مشاهده") || strings.Contains(name, "جزئیات") || strings.Contains(name, "detail") || strings.Contains(name, "view"):
		return "view"
	case strings.Contains(name, "تاریخچه") || strings.Contains(name, "گزارش") || strings.Contains(name, "report") || strings.Contains(name, "history"):
		return "report"
	case method == "GET":
		return "lookup"
	default:
		return "other"
	}
}
func dsBusinessTSName(s string) string {
	// Stable TS identifier without inventing a translated project symbol.
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '_' || r == ' ' })
	var b strings.Builder
	for _, p := range parts {
		if p != "" {
			b.WriteString(strings.ToUpper(p[:1]) + p[1:])
		}
	}
	if b.Len() == 0 {
		return "Business"
	}
	return b.String()
}
func dsFieldType(f StudioField) string {
	return studioSafeType(f.Type)
}
func dsUniqueFields(svcs []map[string]any, kind string) []StudioField {
	seen := map[string]bool{}
	var out []StudioField
	for _, s := range svcs {
		for _, f := range dsFieldList(s, kind) {
			if !seen[f.Name] {
				seen[f.Name] = true
				out = append(out, f)
			}
		}
	}
	return out
}
func dsBusinessPage(run AnalysisRun, svcs []map[string]any, folder string, bff BFFMapping) (string, []string, []string) {
	typeName := dsBusinessTSName(folder)
	var search map[string]any
	roleServices := map[string][]map[string]any{}
	for _, s := range svcs {
		role := dsBusinessRole(s)
		roleServices[role] = append(roleServices[role], s)
		if role == "search" && search == nil {
			search = s
		}
	}
	if search == nil && len(roleServices["lookup"]) > 0 {
		search = roleServices["lookup"][0]
	}
	notes := []string{}
	if search == nil {
		notes = append(notes, "در محدوده انتخاب‌شده سرویس جست‌وجو با سوئگر قابل استناد یافت نشد؛ جدول صرفاً اسکلت بیزنس است و نیازمند شناسایی سرویس جست‌وجوی واقعی است.")
	}
	var selected BFFService
	hasBFF := false
	if search != nil {
		selected, hasBFF = bff.Services[pstr(search, "serviceId")]
		hasBFF = hasBFF && selected.ResultItemsPath == "resultData.items" && selected.ResultCountPath == "resultData.totalCount" && strings.ToUpper(selected.Method) == "GET" && len(selected.RequestFields) > 0 && len(selected.Fields) > 0 && selected.RowKey != ""
	}
	if !hasBFF {
		notes = append(notes, "سوئگر BFF جست‌وجو تأیید نشده است؛ هیچ Endpoint تیم مبدأ و هیچ مسیر resultData.content به فرانت متصل نشده است.")
	}
	if hasBFF && len(selected.Fields) == 0 {
		notes = append(notes, "فیلدهای خروجی BFF مستند نشده‌اند؛ ستون‌های جدول باید تأیید شوند.")
	}
	rowFields := selected.Fields
	if len(rowFields) == 0 {
		rowFields = []StudioField{{Name: "id", Label: "شناسه", Type: "string"}}
	}
	searchFields := []StudioField{}
	if search != nil {
		if hasBFF {
			searchFields = selected.RequestFields
		} else {
			searchFields = dsFieldList(search, "requestFields")
		}
	}
	// Search parameters are optional UI filters even when the origin API requires an endpoint argument.
	var b strings.Builder
	b.WriteString("// BRDP business-first draft. Compare against active RULES.md and BFF contracts before merge.\n")
	b.WriteString("import { Content, FormGenerator, GenerativeTable, useTablePagination" + func() string {
		if hasBFF {
			return ", ErrorAlert"
		}
		return ""
	}() + " } from '@brdp/ui';\n")
	if hasBFF {
		b.WriteString("import { useState } from 'react';\n")
	}
	if hasBFF {
		b.WriteString("import { useGet } from '@brdp/engine';\nimport { Services } from '@/services/url';\n")
	}
	b.WriteString("\n")
	fmt.Fprintf(&b, "type %sSearchForm = {\n", typeName)
	for _, f := range searchFields {
		fmt.Fprintf(&b, "  %s?: %s;\n", f.Name, dsFieldType(f))
	}
	b.WriteString("};\n")
	fmt.Fprintf(&b, "export type %sRow = {\n", typeName)
	for _, f := range rowFields {
		fmt.Fprintf(&b, "  %s%s: %s;\n", f.Name, func() string {
			if f.Required {
				return ""
			}
			return "?"
		}(), dsFieldType(f))
	}
	b.WriteString("};\n")
	if hasBFF {
		fmt.Fprintf(&b, "type %sListResult = { items: %sRow[]; totalCount: number };\n", typeName, typeName)
	}
	fmt.Fprintf(&b, "\nexport const %sPage = () => {\n", typeName)
	if hasBFF {
		fmt.Fprintf(&b, "  const [filters, setFilters] = useState<%sSearchForm>();\n", typeName)
		b.WriteString("  const [searchRevision, setSearchRevision] = useState(0);\n")
		b.WriteString("  const { currentPage, PAGE_SIZE, tableFromIndex, tableConfig, resetPage } = useTablePagination();\n")
	} else {
		b.WriteString("  const { tableFromIndex, tableConfig, resetPage } = useTablePagination();\n")
	}
	if hasBFF {
		fmt.Fprintf(&b, "  const { data, isFetching, isLoading, error, reset } = useGet<%sListResult>(\n", typeName)
		fmt.Fprintf(&b, "    [%s, currentPage, PAGE_SIZE, filters, searchRevision],\n", dsTSQuote(folder+"-search"))
		fmt.Fprintf(&b, "    %s({ %s: currentPage, %s: PAGE_SIZE, ...filters }),\n", selected.ServiceExpression, selected.PageNumberParam, selected.PageSizeParam)
		b.WriteString("    { hasPagination: true, enable: filters !== undefined, raw: true },\n  );\n")
		b.WriteString("  const rows = data?.resultData?.items ?? [];\n  const total = data?.resultData?.totalCount ?? 0;\n")
	} else {
		b.WriteString("  // BLOCKED: supply and approve a BFF mapping before enabling backend calls.\n")
		fmt.Fprintf(&b, "  const rows: %sRow[] = [];\n", typeName)
		b.WriteString("  const total = 0;\n  const isFetching = false;\n  const isLoading = false;\n")
	}
	b.WriteString("  return (\n")
	fmt.Fprintf(&b, "    <Content title={%s}>\n", dsTSQuote(pstr(run.Analysis, "documentTitle")))
	if hasBFF {
		b.WriteString("      {error && <ErrorAlert errorMessage={String(error)} />}\n")
	}
	if !hasBFF {
		b.WriteString("      <p role=\"status\">اتصال BFF این بیزنس هنوز تأیید نشده است؛ این خروجی پیش‌نویس ساختاری است.</p>\n")
	}
	fmt.Fprintf(&b, "      <FormGenerator<%sSearchForm>\n", typeName)
	b.WriteString("        id=" + dsTSQuote(folder+"-search-form") + "\n        submitLabel=\"جست‌وجو\"\n        resetLabel=\"پاک کردن\"\n        isSubmitting={isLoading}\n")
	if hasBFF {
		b.WriteString("        onSubmit={(values) => { resetPage(); setFilters(values); setSearchRevision(x => x + 1); }}\n")
	} else {
		b.WriteString("        onSubmit={() => { resetPage(); /* BLOCKED: BFF contract required */ }}\n")
	}
	if hasBFF {
		b.WriteString("        onReset={() => { resetPage(); setFilters(undefined); reset(); }}\n")
	} else {
		b.WriteString("        onReset={() => { resetPage(); }}\n")
	}
	b.WriteString("        fields={[\n")
	for _, f := range searchFields {
		ctrl := "input"
		if dsFieldType(f) == "number" {
			ctrl = "numeric"
		}
		if dsFieldType(f) == "boolean" {
			ctrl = "checkbox"
		}
		fmt.Fprintf(&b, "          { name: %s, type: %s, label: %s },\n", dsTSQuote(f.Name), dsTSQuote(ctrl), dsTSQuote(f.Label))
	}
	b.WriteString("        ]}\n      />\n")
	fmt.Fprintf(&b, "      <GenerativeTable<%sRow>\n", typeName)
	b.WriteString("        id=" + dsTSQuote(folder+"-table") + "\n        rowKey=" + dsTSQuote(func() string {
		if hasBFF {
			return selected.RowKey
		}
		return rowFields[0].Name
	}()) + "\n")
	b.WriteString("        fromIndex={tableFromIndex}\n        pagination={tableConfig(total)}\n        loading={isFetching}\n        data={rows}\n        columns={[\n")
	for _, f := range rowFields {
		fmt.Fprintf(&b, "          { key: %s, dataIndex: %s, title: %s, align: 'center' },\n", dsTSQuote(f.Name), dsTSQuote(f.Name), dsTSQuote(f.Label))
	}
	b.WriteString("        ]}\n      />\n")
	b.WriteString("    </Content>\n  );\n};\n")
	for _, role := range []string{"add", "edit", "view", "delete", "report"} {
		if len(roleServices[role]) > 0 {
			notes = append(notes, "عملیات «"+role+"» شناسایی شد؛ Modal صرفاً پس از نگاشت و تأیید BFF مجاز به تولید اجرایی است.")
		}
	}
	return b.String(), notes, []string{typeName}
}
func dsBusinessFiles(run AnalysisRun, svcs []map[string]any, bff BFFMapping) (map[string][]byte, []string) {
	folder, source := dsFileBase(run, svcs, bff)
	page, notes, _ := dsBusinessPage(run, svcs, folder, bff)
	prefix := "src/pages/" + folder + "/"
	if bff.ParentFolder != "" {
		prefix = "src/pages/" + bff.ParentFolder + "/" + folder + "/"
	}
	files := map[string][]byte{prefix + folder + "-page.tsx": []byte(page)}
	notes = append(notes, source)
	roles := map[string][]string{}
	for _, s := range svcs {
		roles[dsBusinessRole(s)] = append(roles[dsBusinessRole(s)], pstr(s, "serviceId"))
	}
	for _, role := range []string{"add", "edit", "view", "delete", "report"} {
		if len(roles[role]) == 0 {
			continue
		}
		// Deliberately do not generate fake hook and fake action behavior when the BFF contract is unknown.
		content := fmt.Sprintf("# %s · %s Modal\n\nسرویس‌های مرتبط: %s\n\n> پیاده‌سازی اجرایی این عملیات تا تأیید سوئگر BFF، مجوزها، Validation و قواعد Review مسدود است.\n\nمرجع ساختار Modal: CMS/CCMS نمونه واقعی.\n", folder, role, strings.Join(roles[role], ", "))
		files[prefix+role+"-"+folder+"-modal.DEVELOPMENT.md"] = []byte(content)
	}
	manifest := map[string]any{"analysisId": run.ID, "businessId": run.BusinessID, "businessFolder": folder, "parentFolder": bff.ParentFolder, "generator": "business-first-v2", "serviceCount": len(svcs), "roles": roles, "bffMappingAvailable": len(bff.Services) > 0, "bffSearchVerified": strings.Contains(page, "useGet<"), "status": func() string {
		if strings.Contains(page, "useGet<") {
			return "REVIEW_REQUIRED_MONOREPO_BUILD"
		}
		return "BLOCKED_BFF_MAPPING"
	}(), "notes": notes, "sourceSwaggerIsNotBFF": true}
	raw, _ := json.MarshalIndent(manifest, "", "  ")
	files[prefix+"DEVELOPMENT_MANIFEST.json"] = raw
	files[prefix+"DEVELOPMENT_NOTES.md"] = []byte("# توسعه بیزنس " + folder + "\n\n- واحد توسعه **بیزنس** است، نه سرویس مجزا.\n- APIهای Swagger تیم مبدأ لزوماً سوئگر BFF نیستند.\n- خروجی BFF باید توسط تیم توسعه تأیید شود.\n- بدون تأیید BFF، کد به Git ارسال نشود.\n\n## موارد نیازمند بررسی\n\n- " + strings.Join(notes, "\n- ") + "\n")
	if bff.ParentFolder == "" {
		notes = append(notes, "دسته/منوی والد در ساختار فعلی Monorepo تأیید نشده است؛ مسیر واقعی باید مشخص شود.")
	}
	return files, notes
}

func dsSuggestedUX(svc map[string]any) string {
	var search []string
	for _, fv := range asSlice(svc["requestFields"]) {
		f := anyMap(fv)
		if !asBool(anyMap(f["effectiveContract"])["required"]) && len(search) >= 6 {
			continue
		}
		label := pstr(f, "businessLabel", "technicalName")
		search = append(search, label)
		if len(search) >= 8 {
			break
		}
	}
	var cols []string
	for _, fv := range asSlice(svc["responseFields"]) {
		f := anyMap(fv)
		cols = append(cols, pstr(f, "businessLabel", "technicalName"))
		if len(cols) >= 8 {
			break
		}
	}
	return "فرم پیشنهادی: ناحیه جست‌وجو با فیلدهای «" + strings.Join(search, "»، «") + "» و جدول نتایج با ستون‌های «" + strings.Join(cols, "»، «") + "»."
}

func dsPreviewOfStructure(run AnalysisRun, svcs []map[string]any, notes []string) string {
	// This preview provides value beyond Postman: integration readiness and traceability, not fake form execution.
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="fa" dir="rtl"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>آمادگی توسعه BRDP</title><style>body{font-family:Vazirmatn,"Segoe UI",Tahoma,sans-serif;background:#0b1220;color:#e7f1fc;padding:34px;line-height:1.9}main{max-width:950px;margin:auto}h1{color:#5be3c5}.panel{border:1px solid #34506b;border-radius:16px;background:#112038;padding:20px;margin:14px 0}code,bdi{unicode-bidi:isolate;direction:ltr;color:#a2dcff}strong{color:#91f0da}p{margin:.4rem 0}li{margin:.3rem 0}</style><main><h1>گزارش آمادگی توسعه بیزنس</h1><p>این صفحه برای بررسی ساختار و شواهد تولید است؛ جایگزین Postman یا پیش‌نمایش اجرایی Cockpit نیست.</p>`)
	fmt.Fprintf(&b, "<section class='panel'><strong>تحلیل</strong> #%d · <strong>تعداد سرویس</strong> %d</section>", run.ID, len(svcs))
	b.WriteString("<section class='panel'><strong>نقشه APIها به عملیات بیزنس</strong>")
	for _, s := range svcs {
		c := anyMap(s["effectiveContract"])
		fmt.Fprintf(&b, "<p>%s · %s — <bdi>%s %s</bdi></p>", escHTML(dsBusinessRole(s)), escHTML(dsFullName(s)), escHTML(pstr(c, "method")), escHTML(pstr(c, "endpoint")))
	}
	for _, s := range svcs {
		fmt.Fprintf(&b, "<section class='panel'><strong>UX پیشنهادی</strong><p>%s</p></section>", escHTML(dsSuggestedUX(s)))
	}
	b.WriteString("</section><section class='panel'><strong>موانع و اقدام‌های لازم</strong><ul>")
	for _, x := range notes {
		fmt.Fprintf(&b, "<li>%s</li>", escHTML(x))
	}
	b.WriteString("</ul></section></main></html>")
	return b.String()
}
func dsBusinessDocs(run AnalysisRun, svcs []map[string]any) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "# توسعه بیزنس — تحلیل %d\n\n", run.ID)
	b.WriteString("واحد پیاده‌سازی یک صفحه بیزنس است. هر سرویس در جریان همین صفحه نقش دارد؛ خروجی تیم مبدأ با BFF یکی فرض نمی‌شود.\n\n")
	for _, s := range svcs {
		b.WriteString("## UX پیشنهادی\n\n" + dsSuggestedUX(s) + "\n\n")
		b.WriteString(dsMarkdown(run, s))
		b.WriteString("\n---\n\n")
	}
	return []byte(b.String())
}
func dsSortedPaths(files map[string][]byte) []string {
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

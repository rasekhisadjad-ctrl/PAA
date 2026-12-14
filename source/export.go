package main

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func documentationBaseName(runID int) string {
	return fmt.Sprintf("Product_Analysis_Report_%d", runID)
}

func renderAllExports(a map[string]any, dir string, runID int) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	reportHTML := buildFullReportHTML(a, dir)
	base := documentationBaseName(runID)
	htmlPath := filepath.Join(dir, base+".html")
	if err := os.WriteFile(htmlPath, []byte(reportHTML), 0644); err != nil {
		return err
	}
	if err := writeDOCXReport(filepath.Join(dir, base+".docx"), a); err != nil {
		return err
	}
	if err := writeDeveloperMarkdown(a, dir, runID); err != nil {
		return err
	}
	return writeConfluenceQualityReport(a, dir)
}

func buildFullReportHTML(a map[string]any, baseDirs ...string) string {
	baseDir := ""
	if len(baseDirs) > 0 {
		baseDir = baseDirs[0]
	}

	css := `<style>
@page{size:A4;margin:16mm 14mm 18mm 14mm}
*{box-sizing:border-box}html,body{margin:0;padding:0;background:#eef3f8;color:#162238}
body{font-family:"B Nazanin","B_Nazanin","Nazanin","Noto Naskh Arabic",Tahoma,sans-serif;direction:rtl;text-align:right;line-height:1.9}
main{max-width:1120px;margin:24px auto;background:white;border:1px solid #d9e2ee;border-radius:18px;padding:34px}
.cover{min-height:900px;display:flex;flex-direction:column;align-items:center;justify-content:center;text-align:center;page-break-after:always;background:linear-gradient(160deg,#10223e,#16395e);color:white;border-radius:14px;padding:60px}
.cover h1{font-size:34px;margin:0 0 12px}.cover p{color:#d7e7f8;font-size:16px}.cover .meta{margin-top:36px;border-top:1px solid rgba(255,255,255,.3);padding-top:20px;width:70%;font-size:13px}
.section{page-break-before:always}.section:first-of-type{page-break-before:auto}
h1,h2,h3{color:#153b66;margin:0 0 12px;text-align:right}h1{font-size:28px}h2{font-size:21px;border-bottom:2px solid #e3eaf2;padding-bottom:8px}h3{font-size:16px}
p,li{font-size:15px}.muted{color:#6a7890}
.summary-grid{display:grid;grid-template-columns:repeat(3,1fr);gap:10px;margin:18px 0}.metric{border:1px solid #d8e1ec;border-radius:12px;padding:16px;text-align:center;background:#f8fbff}.metric strong{display:block;font-size:24px;color:#153b66}.metric span{font-size:12px;color:#617087}
table{width:100%;border-collapse:collapse;margin:14px 0 22px;direction:rtl}th,td{border:1px solid #cbd5e1;padding:9px 8px;text-align:center!important;vertical-align:middle!important;font-size:13px}th{background:#173958;color:white;font-weight:700}.code{direction:ltr;unicode-bidi:embed;font-family:Consolas,"Courier New",monospace;display:inline-block}.badge{display:inline-block;padding:2px 8px;border-radius:999px;background:#edf4fb;border:1px solid #cbd8e6;font-size:10px}.note{padding:12px 14px;border-radius:10px;background:#f4f8fc;border-right:4px solid #3d73a8;margin:10px 0}.warning{border-right-color:#bd7b17;background:#fff8ea}.ok{border-right-color:#248a66;background:#effaf6}.ltr{direction:ltr;text-align:left}
.card{border:1px solid #d8e1ec;border-radius:12px;padding:14px;margin:10px 0;background:#fbfdff}.split{display:grid;grid-template-columns:1fr 1fr;gap:14px}.small{font-size:10px}.page-break{page-break-before:always}
@media print{body{background:white}main{max-width:none;margin:0;border:0;border-radius:0;padding:0}.cover{border-radius:0}.no-print{display:none!important}}
</style>`
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="fa" dir="rtl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>گزارش تحلیل محصول</title>` + css + `</head><body><main>`)
	b.WriteString(`<section class="cover"><h1>گزارش جامع تحلیل محصول و سرویس</h1><p>خروجی ساختاریافته دستیار تحلیل محصول</p><div class="meta">نسخه مدل تحلیل: ` + html.EscapeString(pstr(a, "analysisModelVersion")) + `</div></section>`)
	sum := anyMap(a["analysisSummary"])
	if caption := visualCoverageCaption(a); caption != "" {
		b.WriteString(`<div class="note warning">` + html.EscapeString(caption) + `</div>`)
		for _, issue := range asSlice(a["analysisWarnings"]) {
			b.WriteString(`<p class="note warning">` + html.EscapeString(asString(issue)) + `</p>`)
		}
	}
	sources := "Swagger + API Doc"
	switch pstr(a, "sourceKind") {
	case "SWAGGER":
		sources = "Swagger"
	case "API_DOC":
		sources = "API Doc"
	case "BACKEND_CODE":
		sources = "کد بک‌اند"
	case "MULTI_SOURCE":
		sources = "منابع ثبت‌شده برای تحلیل، شامل کد بک‌اند"
	}

	b.WriteString(`<section><h1>خلاصه تحلیل</h1><p class="muted">این گزارش از داده‌های استخراج‌شده و تحلیل مبتنی بر شواهد تولید شده و سوئگر فنی مؤثر، سناریوها، قواعد، نگاشت‌ها، وابستگی‌ها و مغایرت‌ها را یکپارچه ارائه می‌کند. مرجع شواهد: ` + html.EscapeString(sources) + `.</p><div class="summary-grid">`)
	metrics := []struct{ k, l string }{{"servicesDetected", "سرویس"}, {"scenariosDetected", "سناریو"}, {"fieldsAnalyzed", "فیلد"}, {"semanticMappings", "نگاشت"}, {"dependencies", "وابستگی"}, {"autoResolvedConflicts", "مغایرت حل‌شده"}}
	for _, m := range metrics {
		b.WriteString(fmt.Sprintf(`<div class="metric"><strong>%v</strong><span>%s</span></div>`, sum[m.k], m.l))
	}
	b.WriteString(`</div>`)
	if coverage := anyMap(a["serviceCoverage"]); len(coverage) > 0 {
		b.WriteString(`<div class="note"><strong>پوشش عملیات مستند مبدأ:</strong> ` + fmt.Sprint(coverage["actual"]) + ` از ` + fmt.Sprint(coverage["expected"]) + ` عملیات مستقل`)
		if missing := asSlice(coverage["missing"]); len(missing) > 0 {
			b.WriteString(`<p>عملیات جاافتاده از مدل تحلیل:</p><ul>`)
			for _, op := range missing {
				m := anyMap(op)
				b.WriteString(`<li>` + html.EscapeString(pstr(m, "title")) + ` — <bdi class="code">` + html.EscapeString(pstr(m, "method")+" "+pstr(m, "endpoint")) + `</bdi></li>`)
			}
			b.WriteString(`</ul>`)
		}
		b.WriteString(`</div>`)
	}
	b.WriteString(`</section>`)

	// Services
	b.WriteString(`<section class="section"><h1>سرویس‌ها و سوئگر فنی مؤثر</h1>`)
	for i, v := range asSlice(a["services"]) {
		s := anyMap(v)
		c := anyMap(s["effectiveContract"])
		title := pstr(s, "businessName", "technicalName")
		if title == "" {
			title = fmt.Sprintf("سرویس %d", i+1)
		}
		b.WriteString(`<div class="card" id="service-section-` + fmt.Sprint(i+1) + `"><h2>` + html.EscapeString(title) + `</h2><p><span class="badge">` + html.EscapeString(pstr(s, "usageType")) + `</span> <span class="code">` + html.EscapeString(pstr(c, "method")+" "+pstr(c, "endpoint")) + `</span></p>`)
		b.WriteString(`<h3>پارامترهای ورودی و کنترل‌ها</h3>` + confInputTableHTML(a, s) + `<h3>پارامترهای خروجی</h3>` + serviceEvidenceFields(a, asSlice(s["responseFields"]), s))
		b.WriteString(`<h3>نمونه درخواست آزمایشی (JSON)</h3><pre class="ltr">` + html.EscapeString(mockJSONString(documentedInputFields(s))) + `</pre><h3>نمونه پاسخ موفق آزمایشی</h3><pre class="ltr">` + html.EscapeString(displayResponseSample(s, true)) + `</pre><h3>نمونه پاسخ ناموفق آزمایشی</h3><pre class="ltr">` + html.EscapeString(displayResponseSample(s, false)) + `</pre><p class="muted">تمام مثال‌ها داده مجازی بوده و نمونه اجرای واقعی نیستند.</p></div>`)
	}
	b.WriteString(`</section>`)

	b.WriteString(`<section class="section"><h1>سناریوها و قواعد اعتبارسنجی</h1>`)
	if len(asSlice(a["scenarios"])) == 0 {
		b.WriteString(`<div class="note">سناریوی قابل اتکایی از شواهد موجود استخراج نشده است.</div>`)
	}
	for _, v := range asSlice(a["scenarios"]) {
		m := anyMap(v)
		b.WriteString(`<div class="card"><h2>` + html.EscapeString(pstr(m, "name")) + `</h2><p>` + html.EscapeString(pstr(m, "description")) + `</p>`)
		for _, cv := range asSlice(m["constraints"]) {
			c := anyMap(cv)
			b.WriteString(`<div class="note"><b>` + html.EscapeString(pstr(c, "type")) + `</b> - ` + html.EscapeString(strings.Join(stringSlice(c["fieldRefs"]), "، ")) + `<br><span class="small">` + html.EscapeString(pstr(c, "message")) + `</span></div>`)
		}
		b.WriteString(`</div>`)
	}
	b.WriteString(`</section>`)

	b.WriteString(`<section class="section"><h1>مدل رابط کاربری و قواعد بیزنسی</h1><h2>فیلدهای رابط کاربری</h2>` + uiFieldsHTML(asSlice(a["uiFields"])) + `<h2>قواعد بیزنسی و UI</h2>`)
	for _, v := range asSlice(a["businessRules"]) {
		m := anyMap(v)
		b.WriteString(`<div class="card"><span class="badge">` + html.EscapeString(pstr(m, "ruleType")) + `</span><p>` + html.EscapeString(pstr(m, "statement")) + `</p><span class="small">اطمینان: ` + fmt.Sprint(int(asFloat(m["confidence"])*100)) + `٪</span></div>`)
	}
	b.WriteString(`</section>`)

	b.WriteString(`<section class="section"><h1>نگاشت و جریان داده</h1><h2>Field Mapping</h2>` + mappingHTML(asSlice(a["fieldMappings"]), true) + `<h2>Dependency / Data Lineage</h2>` + mappingHTML(asSlice(a["dependencies"]), false) + `<h2>Transformation</h2>`)
	if len(asSlice(a["transformations"])) == 0 {
		b.WriteString(`<div class="note">Transformation تأییدشده‌ای از شواهد موجود استخراج نشده است.</div>`)
	} else {
		for _, v := range asSlice(a["transformations"]) {
			m := anyMap(v)
			b.WriteString(`<div class="card"><span class="code">` + html.EscapeString(pstr(m, "sourceFieldRef")) + `</span> ← <span class="code">` + html.EscapeString(pstr(m, "targetFieldRef")) + `</span><p>` + html.EscapeString(pstr(m, "expression")) + `</p></div>`)
		}
	}
	b.WriteString(`</section>`)

	b.WriteString(`<section class="section"><h1>مغایرت‌های Contract و نحوه حل</h1>` + conflictsHTML(visibleAnalysisConflicts(a)) + `</section>`)

	b.WriteString(`<section class="section"><h1>Aggregate Candidate</h1>`)
	if len(asSlice(a["aggregateCandidates"])) == 0 {
		b.WriteString(`<div class="note">Aggregate Candidate شناسایی نشده است.</div>`)
	}
	for _, v := range asSlice(a["aggregateCandidates"]) {
		m := anyMap(v)
		b.WriteString(`<div class="card"><h2>` + html.EscapeString(pstr(m, "name")) + `</h2><p>وضعیت: <b>` + html.EscapeString(pstr(m, "status")) + `</b></p><p>` + html.EscapeString(strings.Join(aggregateReasons(m), "؛ ")) + `</p><p>سرویس‌های مبنا: <span class="code">` + reportServiceReferenceLinks(a, stringSlice(m["serviceRefs"])) + `</span></p></div>`)
	}
	b.WriteString(`</section>`)

	b.WriteString(`<section class="section"><h1>ردیابی شواهد و مبنای تصمیم</h1>`)
	if len(asSlice(a["traceability"])) == 0 {
		b.WriteString(`<div class="note">ردیابی تفصیلی در خروجی AI ثبت نشده است.</div>`)
	}
	for _, v := range asSlice(a["traceability"]) {
		m := anyMap(v)
		b.WriteString(`<div class="card"><span class="badge">` + html.EscapeString(pstr(m, "classification")) + `</span><p>` + html.EscapeString(pstr(m, "statement")) + `</p><span class="small">اطمینان: ` + fmt.Sprint(int(asFloat(m["confidence"])*100)) + `٪</span></div>`)
	}
	b.WriteString(`</section>`)
	b.WriteString(`<section class="section"><h1>جداول Enum مستندشده</h1>`)
	for _, route := range reportEnumRoutes(a, nil) {
		b.WriteString(`<p><bdi>` + htmlEscape(route) + `</bdi></p>`)
	}
	b.WriteString(enumReportHTML(docEnumRows(a, nil)))
	b.WriteString(`<h1>Config های مستندشده</h1>`)
	if len(asSlice(a["configs"])) > 0 {
		b.WriteString(`<table><thead><tr><th>کلید</th><th>توضیحات</th><th>منطق پیاده‌سازی</th></tr></thead><tbody>`)
	}
	for _, v := range asSlice(a["configs"]) {
		m := anyMap(v)
		b.WriteString(`<tr><td><bdi>` + html.EscapeString(pstr(m, "name")) + `</bdi></td><td>` + html.EscapeString(pstr(m, "description")) + `</td><td>` + html.EscapeString(pstr(m, "condition")) + `</td></tr>`)
	}
	if len(asSlice(a["configs"])) > 0 {
		b.WriteString(`</tbody></table>`)
	}
	b.WriteString(`</section><section class="section"><h1>شواهد تصویری رابط کاربری</h1>`)
	for _, v := range asSlice(a["uiEvidenceImages"]) {
		m := anyMap(v)
		if p := pstr(m, "path"); strings.HasPrefix(p, "media/") {
			b.WriteString(`<figure style="page-break-inside:avoid"><img style="max-width:100%;max-height:500px;object-fit:contain" src="` + html.EscapeString(evidenceImageSrc(p, baseDir)) + `" alt="شاهد رابط کاربری"><figcaption>` + html.EscapeString(pstr(m, "source")) + `</figcaption></figure>`)
		}
	}
	if len(asSlice(a["uiEvidenceImages"])) == 0 {
		b.WriteString(`<p>تصویر مرتبط قابل اتکایی بارگذاری نشده است.</p>`)
	}
	b.WriteString(`</section></main></body></html>`)
	return resolveServiceNamesHTML(a, b.String())
}

func asFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	}
	return 0
}
func stringSlice(v any) []string {
	var out []string
	for _, x := range asSlice(v) {
		if s := asString(x); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func fieldsHTMLFull(items []any) string {
	if len(items) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<table><thead><tr><th>نام فنی</th><th>عنوان فارسی</th><th>نوع داده</th><th>اجباری</th><th>منبع سوئگر</th></tr></thead><tbody>`)
	for _, v := range items {
		m := anyMap(v)
		ec := anyMap(m["effectiveContract"])
		doc := anyMap(m["documentContract"])
		source := pstr(m, "evidenceSource")
		typ := pstr(ec, "dataType")
		required := "نامشخص"
		if source == "API_DOC_ONLY" {
			typ = pstr(doc, "dataType", "sourceType")
			source = "فقط API Doc؛ تأیید در Swagger انجام نشده"
			if asBool(doc["requiredKnown"]) {
				if asBool(doc["required"]) {
					required = "بله (مستند)"
				} else {
					required = "خیر (مستند)"
				}
			}
		} else {
			if typ == "" {
				typ = "نامشخص"
			}
			required = boolFA(asBool(ec["required"]))
			if source == "" {
				source = "Swagger"
			} else {
				source = "Swagger + API Doc"
			}
		}
		b.WriteString(`<tr><td><span class="code">` + html.EscapeString(pstr(m, "technicalName")) + `</span></td><td>` + html.EscapeString(pstr(m, "businessLabel")) + `</td><td>` + html.EscapeString(typ) + `</td><td>` + required + `</td><td>` + html.EscapeString(source) + `</td></tr>`)
	}
	b.WriteString(`</tbody></table>`)
	return b.String()
}
func uiFieldsHTML(items []any) string {
	if len(items) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<table><thead><tr><th>نام فنی</th><th>عنوان</th><th>کنترل</th><th>نمایش</th><th>قابل ویرایش</th><th>نقش</th><th>اطمینان</th></tr></thead><tbody>`)
	for _, v := range items {
		m := anyMap(v)
		b.WriteString(`<tr><td><span class="code">` + html.EscapeString(pstr(m, "technicalName")) + `</span></td><td>` + html.EscapeString(pstr(m, "businessLabel")) + `</td><td>` + html.EscapeString(pstr(m, "controlType")) + `</td><td>` + tristateFA(m["visible"]) + `</td><td>` + tristateFA(m["editable"]) + `</td><td>` + html.EscapeString(strings.Join(stringSlice(m["roles"]), ", ")) + `</td><td>` + fmt.Sprint(int(asFloat(m["confidence"])*100)) + `٪</td></tr>`)
	}
	b.WriteString(`</tbody></table>`)
	return b.String()
}
func mappingHTML(items []any, mapping bool) string {
	if len(items) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<table><thead><tr><th>مبدأ</th><th>مقصد</th><th>نوع</th><th>اطمینان</th></tr></thead><tbody>`)
	for _, v := range items {
		m := anyMap(v)
		var from, to map[string]any
		typ := ""
		if mapping {
			from = anyMap(m["source"])
			to = anyMap(m["target"])
			typ = pstr(m, "mappingType")
		} else {
			from = anyMap(m["from"])
			to = anyMap(m["to"])
			typ = pstr(m, "type")
		}
		b.WriteString(`<tr><td><span class="code">` + html.EscapeString(pstr(from, "serviceRef")+"."+pstr(from, "fieldRef")) + `</span></td><td><span class="code">` + html.EscapeString(pstr(to, "serviceRef")+"."+pstr(to, "fieldRef")) + `</span></td><td>` + html.EscapeString(typ) + `</td><td>` + fmt.Sprint(int(asFloat(m["confidence"])*100)) + `٪</td></tr>`)
	}
	b.WriteString(`</tbody></table>`)
	return b.String()
}
func conflictsHTML(items []any) string {
	if len(items) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<table><thead><tr><th>دسته</th><th>مرجع</th><th>API Doc</th><th>Swagger</th><th>سوئگر مؤثر</th><th>حل</th><th>توضیح</th><th>تصمیم تحلیلگر</th></tr></thead><tbody>`)
	for _, v := range items {
		m := anyMap(v)
		b.WriteString(`<tr><td>` + html.EscapeString(pstr(m, "category")) + `</td><td><span class="code">` + html.EscapeString(pstr(m, "targetRef")) + `</span></td><td>` + html.EscapeString(fmt.Sprint(m["apiDocValue"])) + `</td><td>` + html.EscapeString(fmt.Sprint(m["swaggerValue"])) + `</td><td>` + html.EscapeString(fmt.Sprint(m["effectiveValue"])) + `</td><td>` + html.EscapeString(pstr(m, "resolution")) + `</td><td>` + html.EscapeString(pstr(m, "comment")) + `</td><td>` + html.EscapeString(strings.TrimSpace(pstr(m, "reviewStatus")+" | "+pstr(m, "reviewComment")+" | "+fmt.Sprint(m["analystProposal"]))) + `</td></tr>`)
	}
	b.WriteString(`</tbody></table>`)
	return b.String()
}
func tristateFA(v any) string {
	if v == nil {
		return "نامشخص"
	}
	return boolFA(asBool(v))
}
func boolFA(v bool) string {
	if v {
		return "بله"
	}
	return "خیر"
}

func writeDOCXReport(path string, a map[string]any) error {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	write := func(name, content string) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write([]byte(content))
		return err
	}
	if err := write("[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="jpg" ContentType="image/jpeg"/><Default Extension="jpeg" ContentType="image/jpeg"/><Default Extension="png" ContentType="image/png"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/><Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/></Types>`); err != nil {
		return err
	}
	if err := write("_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`); err != nil {
		return err
	}
	// Use user-supplied UI evidence in the Word comprehensive report too.
	media := collectReportMedia(a, filepath.Dir(path))
	rels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`
	for i, im := range media {
		rels += fmt.Sprintf(`<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/%s"/>`, i+10, im.name)
	}
	rels += `</Relationships>`
	if err := write("word/_rels/document.xml.rels", rels); err != nil {
		return err
	}
	if err := write("word/styles.xml", docxStyles()); err != nil {
		return err
	}
	docXML := buildDOCXXML(a)
	if len(media) > 0 {
		var x strings.Builder
		x.WriteString(docxP("پیوست تصاویر شواهد رابط کاربری", "Heading1", false, false))
		for i, im := range media {
			x.WriteString(docxP(fmt.Sprintf("شاهد تصویری شماره %d", i+1), "", true, false))
			x.WriteString(docxInlineImage(fmt.Sprintf("rId%d", i+10), im.w, im.h, i+1))
			w, e := zw.Create("word/media/" + im.name)
			if e != nil {
				return e
			}
			if _, e = w.Write(im.data); e != nil {
				return e
			}
		}
		docXML = strings.Replace(docXML, "<w:sectPr>", x.String()+"<w:sectPr>", 1)
	}
	if err := write("word/document.xml", docXML); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0644)
}

func docxStyles() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:pPr><w:bidi/><w:jc w:val="right"/><w:spacing w:after="120" w:line="300" w:lineRule="auto"/></w:pPr><w:rPr><w:rFonts w:ascii="Vazirmatn" w:hAnsi="Vazirmatn" w:cs="Vazirmatn"/><w:sz w:val="26"/><w:szCs w:val="26"/></w:rPr></w:style><w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/><w:pPr><w:bidi/><w:jc w:val="right"/><w:keepNext/><w:pageBreakBefore/></w:pPr><w:rPr><w:b/><w:color w:val="086A50"/><w:sz w:val="38"/><w:szCs w:val="38"/></w:rPr></w:style><w:style w:type="paragraph" w:styleId="Heading2"><w:name w:val="heading 2"/><w:basedOn w:val="Normal"/><w:pPr><w:bidi/><w:jc w:val="right"/><w:keepNext/></w:pPr><w:rPr><w:b/><w:color w:val="086A50"/><w:sz w:val="32"/><w:szCs w:val="32"/></w:rPr></w:style></w:styles>`
}

func buildDOCXXML(a map[string]any) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	if caption := visualCoverageCaption(a); caption != "" {
		b.WriteString(docxP(caption, "", false, false))
		for _, issue := range asSlice(a["analysisWarnings"]) {
			b.WriteString(docxP(asString(issue), "", false, false))
		}
	}
	b.WriteString(docxP("گزارش جامع تحلیل محصول و سرویس", "", true, true))
	b.WriteString(docxP("خروجی ساختاریافته دستیار تحلیل محصول", "", true, false))
	b.WriteString(`<w:p><w:pPr><w:pageBreakBefore/></w:pPr></w:p>`)
	b.WriteString(docxP("خلاصه تحلیل", "Heading1", false, false))
	sum := anyMap(a["analysisSummary"])
	b.WriteString(docxTable([]string{"شاخص", "مقدار"}, [][]string{{"سرویس", fmt.Sprint(sum["servicesDetected"])}, {"سناریو", fmt.Sprint(sum["scenariosDetected"])}, {"فیلد", fmt.Sprint(sum["fieldsAnalyzed"])}, {"نگاشت", fmt.Sprint(sum["semanticMappings"])}, {"وابستگی", fmt.Sprint(sum["dependencies"])}, {"مغایرت حل‌شده", fmt.Sprint(sum["autoResolvedConflicts"])}}))
	b.WriteString(docxP("سرویس‌ها و سوئگر فنی مؤثر", "Heading1", false, false))
	for _, v := range asSlice(a["services"]) {
		s := anyMap(v)
		c := anyMap(s["effectiveContract"])
		b.WriteString(docxP(pstr(s, "businessName", "technicalName"), "Heading2", false, false))
		b.WriteString(docxP(pstr(c, "method")+" "+pstr(c, "endpoint"), "", false, false))
		b.WriteString(docxP("پارامترهای ورودی", "Heading2", false, false))
		b.WriteString(confInputTableDOCX(a, s))
		b.WriteString(docxP("نمونه درخواست آزمایشی", "Heading2", false, false))
		b.WriteString(docxJSONBlock(mockJSONString(documentedInputFields(s))))
		b.WriteString(docxP("پارامترهای خروجی", "Heading2", false, false))
		b.WriteString(docxEnhancedFieldTable(asSlice(s["responseFields"]), a, s))
		b.WriteString(docxP("نمونه خروجی موفق آزمایشی", "Heading2", false, false))
		b.WriteString(docxResponseSample(s, true))
		b.WriteString(docxP("نمونه خروجی ناموفق آزمایشی", "Heading2", false, false))
		b.WriteString(docxResponseSample(s, false))
	}
	b.WriteString(docxP("سناریوها و قواعد اعتبارسنجی", "Heading1", false, false))
	for _, v := range asSlice(a["scenarios"]) {
		m := anyMap(v)
		b.WriteString(docxP(pstr(m, "name"), "Heading2", false, false))
		b.WriteString(docxP(pstr(m, "description"), "", false, false))
		for _, cv := range asSlice(m["constraints"]) {
			c := anyMap(cv)
			b.WriteString(docxP(pstr(c, "type")+": "+strings.Join(stringSlice(c["fieldRefs"]), "، ")+" - "+pstr(c, "message"), "", false, false))
		}
	}
	b.WriteString(docxP("مدل رابط کاربری و قواعد بیزنسی", "Heading1", false, false))
	b.WriteString(docxTable([]string{"نام فنی", "عنوان", "کنترل", "قابل ویرایش", "نقش", "اطمینان"}, uiRows(asSlice(a["uiFields"]))))
	for _, v := range asSlice(a["businessRules"]) {
		m := anyMap(v)
		b.WriteString(docxP("["+pstr(m, "ruleType")+"] "+pstr(m, "statement"), "", false, false))
	}
	b.WriteString(docxP("نگاشت و جریان داده", "Heading1", false, false))
	b.WriteString(docxTable([]string{"مبدأ", "مقصد", "نوع", "اطمینان"}, mapRows(asSlice(a["fieldMappings"]), true)))
	b.WriteString(docxP("Dependency / Data Lineage", "Heading2", false, false))
	b.WriteString(docxTable([]string{"مبدأ", "مقصد", "نوع", "اطمینان"}, mapRows(asSlice(a["dependencies"]), false)))
	b.WriteString(docxP("مغایرت‌های Contract و نحوه حل", "Heading1", false, false))
	b.WriteString(docxTable([]string{"دسته", "مرجع", "API Doc", "Swagger", "سوئگر مؤثر", "حل", "توضیح", "تصمیم تحلیلگر"}, conflictRows(visibleAnalysisConflicts(a))))
	b.WriteString(docxP("Aggregate Candidate", "Heading1", false, false))
	for _, v := range asSlice(a["aggregateCandidates"]) {
		m := anyMap(v)
		b.WriteString(docxP(pstr(m, "name"), "Heading2", false, false))
		b.WriteString(docxP("وضعیت: "+pstr(m, "status"), "", false, false))
		b.WriteString(docxP(strings.Join(aggregateReasons(m), "؛ "), "", false, false))
	}
	b.WriteString(docxP("جدول Enum ها", "Heading1", false, false))
	for _, route := range reportEnumRoutes(a, nil) {
		b.WriteString(docxP(route, "", true, false))
	}
	b.WriteString(enumReportDOCX(docEnumRows(a, nil)))
	b.WriteString(docxP("جدول Config ها", "Heading1", false, false))
	var configRows [][]string
	for _, e := range asSlice(a["configs"]) {
		m := anyMap(e)
		configRows = append(configRows, []string{pstr(m, "name"), pstr(m, "description"), pstr(m, "condition")})
	}
	b.WriteString(docxTable([]string{"نام", "توضیح", "منطق"}, configRows))
	b.WriteString(docxP("شواهد تصویری", "Heading1", false, false))
	b.WriteString(docxP("در صورت وجود تصاویر بارگذاری‌شده، نسخه Word جامع نیز شواهد تصویری را در بخش پیوست دارد.", "", false, false))
	b.WriteString(docxP("ردیابی شواهد و مبنای تصمیم", "Heading1", false, false))
	for _, v := range asSlice(a["traceability"]) {
		m := anyMap(v)
		b.WriteString(docxP("["+pstr(m, "classification")+"] "+pstr(m, "statement"), "", false, false))
	}
	b.WriteString(`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="850" w:right="850" w:bottom="850" w:left="850"/><w:bidi/></w:sectPr></w:body></w:document>`)
	return b.String()
}
func xmlEsc(s string) string { return html.EscapeString(s) }
func docxP(text, style string, center, bold bool) string {
	jc := "right"
	if center {
		jc = "center"
	}
	sp := ""
	if style != "" {
		sp = `<w:pStyle w:val="` + style + `"/>`
	}
	bd := ""
	if bold {
		bd = "<w:b/>"
	}
	return `<w:p><w:pPr>` + sp + `<w:bidi/><w:jc w:val="` + jc + `"/></w:pPr><w:r><w:rPr><w:rtl/>` + bd + `<w:rFonts w:ascii="Vazirmatn" w:hAnsi="Vazirmatn" w:cs="Vazirmatn"/></w:rPr><w:t xml:space="preserve">` + xmlEsc(text) + `</w:t></w:r></w:p>`
}
func docxTable(headers []string, rows [][]string) string {
	return docxGroupedTable(headers, rows, nil)
}
func docxGroupedTable(headers []string, rows [][]string, spans [][2]int) string {
	if !hasMeaningfulTableRows(rows) {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="0" w:type="auto"/><w:bidiVisual/><w:tblBorders><w:top w:val="single" w:sz="4" w:color="B9D9CA"/><w:left w:val="single" w:sz="4" w:color="B9D9CA"/><w:bottom w:val="single" w:sz="4" w:color="B9D9CA"/><w:right w:val="single" w:sz="4" w:color="B9D9CA"/><w:insideH w:val="single" w:sz="4" w:color="D6E9E0"/><w:insideV w:val="single" w:sz="4" w:color="D6E9E0"/></w:tblBorders></w:tblPr><w:tblGrid/>`)
	b.WriteString(docxTR(headers, true))
	for i, r := range rows {
		if spans == nil {
			b.WriteString(docxTR(r, false))
		} else {
			b.WriteString(docxTR(r, false, spans[i]))
		}
	}
	b.WriteString(`</w:tbl>`)
	return b.String()
}
func docxCellText(s string) string {
	// Word table validation clauses are line-separated without affecting all other cells.
	if strings.Contains(s, "اعتبارسنجی:") || strings.Contains(s, "شرط:") || strings.Contains(s, "Enum:") || strings.Contains(s, "Config:") || strings.Contains(s, "کنترل رابط کاربری:") {
		s = strings.Join(fieldNoteLines(s), "\n")
	}
	if strings.Contains(s, "\n") {
		s = "• " + strings.ReplaceAll(s, "\n", "\n• ")
	}
	return strings.ReplaceAll(xmlEsc(s), "\n", `</w:t><w:br/><w:t xml:space="preserve">`)
}
func docxTR(cells []string, header bool, spans ...[2]int) string {
	var b strings.Builder
	b.WriteString(`<w:tr>`)
	if header {
		b.WriteString(`<w:trPr><w:tblHeader/><w:cantSplit/></w:trPr>`)
	}
	for i, c := range cells {
		merge := ""
		if len(spans) > 0 && i < 2 {
			switch span := spans[0][i]; {
			case span == 0:
				merge, c = `<w:vMerge/>`, ""
			case span > 1:
				merge = `<w:vMerge w:val="restart"/>`
			}
		}
		fill := ""
		if header {
			fill = `<w:shd w:fill="59D7A5"/>`
		}
		bd := ""
		color := "172033"
		if header {
			bd = "<w:b/>"
			color = "082C26"
		}
		bidi := `<w:bidi/><w:jc w:val="center"/>`
		rtl := `<w:rtl/>`
		if docTextLTR(c) {
			bidi = `<w:bidi w:val="0"/><w:jc w:val="center"/>`
			rtl = `<w:rtl w:val="0"/>`
		}
		b.WriteString(`<w:tc><w:tcPr>` + merge + fill + `<w:vAlign w:val="center"/>` + `</w:tcPr><w:p><w:pPr>` + bidi + `</w:pPr><w:r><w:rPr>` + rtl + bd + `<w:color w:val="` + color + `"/><w:rFonts w:ascii="Vazirmatn" w:hAnsi="Vazirmatn" w:cs="Vazirmatn"/><w:sz w:val="23"/><w:szCs w:val="23"/></w:rPr><w:t xml:space="preserve">` + docxCellText(c) + `</w:t></w:r></w:p></w:tc>`)
	}
	b.WriteString(`</w:tr>`)
	return b.String()
}
func docxFieldTable(items []any) string {
	var rows [][]string
	for _, v := range items {
		m := anyMap(v)
		ec := anyMap(m["effectiveContract"])
		rows = append(rows, []string{pstr(m, "technicalName"), pstr(m, "businessLabel"), pstr(ec, "dataType"), pstr(ec, "format"), boolFA(asBool(ec["required"])), strings.Join(stringSlice(m["roles"]), ", ")})
	}
	return docxTable([]string{"نام فنی", "عنوان", "نوع", "فرمت", "اجباری", "نقش"}, rows)
}
func uiRows(items []any) [][]string {
	var rows [][]string
	for _, v := range items {
		m := anyMap(v)
		rows = append(rows, []string{pstr(m, "technicalName"), pstr(m, "businessLabel"), pstr(m, "controlType"), boolFA(asBool(m["editable"])), strings.Join(stringSlice(m["roles"]), ", "), fmt.Sprint(int(asFloat(m["confidence"])*100)) + "٪"})
	}
	return rows
}
func mapRows(items []any, mapping bool) [][]string {
	var rows [][]string
	for _, v := range items {
		m := anyMap(v)
		var f, t map[string]any
		typ := ""
		if mapping {
			f = anyMap(m["source"])
			t = anyMap(m["target"])
			typ = pstr(m, "mappingType")
		} else {
			f = anyMap(m["from"])
			t = anyMap(m["to"])
			typ = pstr(m, "type")
		}
		rows = append(rows, []string{pstr(f, "serviceRef") + "." + pstr(f, "fieldRef"), pstr(t, "serviceRef") + "." + pstr(t, "fieldRef"), typ, fmt.Sprint(int(asFloat(m["confidence"])*100)) + "٪"})
	}
	return rows
}
func conflictRows(items []any) [][]string {
	var rows [][]string
	for _, v := range items {
		m := anyMap(v)
		rows = append(rows, []string{pstr(m, "category"), pstr(m, "targetRef"), fmt.Sprint(m["apiDocValue"]), fmt.Sprint(m["swaggerValue"]), fmt.Sprint(m["effectiveValue"]), pstr(m, "resolution"), pstr(m, "comment"), strings.TrimSpace(pstr(m, "reviewStatus") + " | " + pstr(m, "reviewComment") + " | " + fmt.Sprint(m["analystProposal"]))})
	}
	return rows
}

func renderPDFWithBrowser(htmlPath, pdfPath string) error {
	return renderPDFWithBrowserContext(context.Background(), htmlPath, pdfPath)
}
func renderPDFWithBrowserContext(parent context.Context, htmlPath, pdfPath string) error {
	browser := findChromiumBrowser()
	if browser == "" {
		return errors.New("برای خروجی PDF مرورگر Microsoft Edge یا Google Chrome پیدا نشد")
	}
	abs, _ := filepath.Abs(htmlPath)
	url := "file:///" + filepath.ToSlash(abs)
	args := []string{"--headless", "--disable-gpu", "--no-pdf-header-footer", "--print-to-pdf=" + pdfPath, url}
	if runtime.GOOS != "windows" {
		args = append([]string{"--no-sandbox"}, args...)
	}
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, browser, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return errors.New("PDF export timed out while invoking the browser print engine")
		}
		return fmt.Errorf("PDF export failed: %w - %s", err, stderr.String())
	}
	st, err := os.Stat(pdfPath)
	if err != nil || st.Size() < 1000 {
		return errors.New("PDF export produced no valid file")
	}
	return nil
}
func findChromiumBrowser() string {
	var candidates []string
	if runtime.GOOS == "windows" {
		for _, base := range []string{os.Getenv("PROGRAMFILES(X86)"), os.Getenv("PROGRAMFILES"), os.Getenv("LOCALAPPDATA")} {
			if base != "" {
				candidates = append(candidates, filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"), filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"))
			}
		}
		candidates = append(candidates, "msedge.exe", "chrome.exe")
	} else {
		candidates = []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable"}
	}
	for _, c := range candidates {
		if strings.Contains(c, string(os.PathSeparator)) {
			if _, err := os.Stat(c); err == nil {
				return c
			}
		} else if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	return ""
}

func reportServiceReferenceLinks(a map[string]any, refs []string) string {
	var links []string
	for _, ref := range refs {
		label := html.EscapeString(serviceDisplayName(a, ref))
		for i, item := range asSlice(a["services"]) {
			if strings.EqualFold(pstr(anyMap(item), "serviceId"), ref) {
				label = fmt.Sprintf(`<a href="#service-section-%d">%s</a>`, i+1, label)
				break
			}
		}
		links = append(links, label)
	}
	return strings.Join(links, "، ")
}

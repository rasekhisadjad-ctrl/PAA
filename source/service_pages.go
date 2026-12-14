package main

import (
	"fmt"
	"strings"
)

const servicePageCSS = `<style>
:root{color-scheme:light}*{box-sizing:border-box}body{margin:0;padding:36px 20px;background:#eef3fa;color:#1b2b41;font-family:"B Nazanin","B_Nazanin","Nazanin","Noto Naskh Arabic",Tahoma,sans-serif;direction:rtl;line-height:1.95;text-align:right}
main{max-width:1080px;margin:auto;padding:38px;background:white;border:1px solid #d8e1ee;border-radius:18px;box-shadow:0 18px 40px #10294913}header{padding-bottom:24px;border-bottom:2px solid #d9e6f7;margin-bottom:28px}
h1,h2{color:#153c66;text-align:right}h1{font-size:24px;margin:0 0 10px}h2{font-size:17px;margin:30px 0 12px}.muted{color:#65778f}p{font-size:13px;margin:8px 0}
code,bdi{direction:ltr;unicode-bidi:isolate}code{display:inline-block;font-family:Consolas,monospace;border-radius:5px;background:#edf3fa;padding:2px 7px;font-size:12px}
.pill{display:inline-block;border:1px solid #a9c9df;background:#eaf3f9;border-radius:25px;padding:1px 12px;font-size:11px;margin:4px}
.note{border-radius:10px;padding:12px 16px;background:#eef7ff;border-right:4px solid #3974bb;margin:12px 0;font-size:12px}
.caution{border-right-color:#e29a24;background:#fff9ea}.fact{border-right-color:#2aa882;background:#eafaf4}table{width:100%;border-collapse:collapse;table-layout:fixed;margin:8px 0 25px}th,td{padding:9px 7px;border:1px solid #cfdaea;text-align:center!important;vertical-align:middle!important;overflow-wrap:anywhere;font-size:11px}th{background:#1a426d;color:white;font-weight:700}
article{border:1px solid #d8e5ef;border-radius:12px;margin:9px 0;padding:12px 16px;background:#fbfdff}.small{font-size:11px;color:#697991}footer{border-top:1px solid #d5dfea;margin-top:32px;padding-top:15px;color:#8290a3;font-size:11px}
@media print{body{background:white;padding:0}main{padding:0;border:0;box-shadow:none}table{page-break-inside:auto}tr,article{page-break-inside:avoid}}
</style>`

func servicePageHTML(base map[string]any, svc map[string]any) string {
	c := anyMap(svc["effectiveContract"])
	ref := pstr(svc, "serviceId")
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="fa" dir="rtl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>` + htmlEscape(pstr(svc, "businessName")) + `</title>` + servicePageCSS + `</head><body><main>`)
	b.WriteString(`<header><div class="muted">دستیار تحلیل محصول • مستند مستقل سرویس • ` + htmlEscape(ref) + `</div><h1>` + htmlEscape(pstr(svc, "businessName", "technicalName")) + `</h1><code>` + htmlEscape(pstr(c, "method")+" "+pstr(c, "endpoint")) + `</code><p class="muted">شناسه عملیات: <code>` + htmlEscape(pstr(c, "operationId")) + `</code></p></header>`)
	b.WriteString(`<div class="note fact">مرجع فنی سوئگر، Swagger است. مواردی که فقط در API Doc یافت شده‌اند با برچسب مستقل نمایش داده شده‌اند و تأیید فنی تلقی نمی‌شوند.</div>`)
	b.WriteString(`<h2>سوئگر ورودی و اعتبارسنجی</h2>` + fieldsHTMLFull(asSlice(svc["requestFields"])))
	b.WriteString(`<h2>سوئگر خروجی</h2>` + fieldsHTMLFull(asSlice(svc["responseFields"])))
	b.WriteString(`<h2>سناریوهای مستند مرتبط</h2>`)
	n := 0
	for _, v := range asSlice(base["scenarios"]) {
		m := anyMap(v)
		if !containsRef(m["serviceRefs"], ref) {
			continue
		}
		n++
		b.WriteString(`<article><strong>` + htmlEscape(pstr(m, "name")) + `</strong><p>` + htmlEscape(pstr(m, "description")) + `</p><span class="small">شناسه: ` + htmlEscape(pstr(m, "scenarioId")) + ` • مبنا: مستند / شواهد</span></article>`)
	}
	if n == 0 {
		b.WriteString(`<div class="note caution">سناریوی اختصاصیِ مستند و قابل انتساب به این سرویس ثبت نشده است؛ این بخش نیازمند تکمیل شواهد یا بررسی تحلیلگر است.</div>`)
	}
	b.WriteString(`<h2>نگاشت‌های ورودی و رابط کاربری</h2>`)
	var relevantMappings []any
	for _, v := range asSlice(base["fieldMappings"]) {
		m := anyMap(v)
		src := anyMap(m["source"])
		dst := anyMap(m["target"])
		if pstr(src, "serviceRef", "uiModelRef") == ref || pstr(dst, "serviceRef", "uiModelRef") == ref {
			relevantMappings = append(relevantMappings, m)
		}
	}
	if len(relevantMappings) > 0 {
		b.WriteString(mappingHTML(relevantMappings, true))
	} else {
		b.WriteString(`<div class="note">نگاشت مبتنی بر شواهد در دسترس نیست.</div>`)
	}
	b.WriteString(`<h2>مغایرت‌های سوئگر و تصمیمات باز</h2>`)
	var relatedConflicts []any
	for _, v := range asSlice(base["conflicts"]) {
		m := anyMap(v)
		if strings.HasPrefix(pstr(m, "targetRef"), ref) {
			relatedConflicts = append(relatedConflicts, m)
		}
	}
	if len(relatedConflicts) > 0 {
		b.WriteString(conflictsHTML(relatedConflicts))
	} else {
		b.WriteString(`<div class="note fact">مغایرتی در شواهد بررسی‌شده ثبت نشده است.</div>`)
	}
	b.WriteString(`<h2>وضعیت تکمیل تحلیل</h2>`)
	if caption := visualCoverageCaption(base); caption != "" {
		b.WriteString(`<div class="note caution">` + htmlEscape(caption) + `</div>`)
	}
	if len(asSlice(base["analysisWarnings"])) > 0 {
		b.WriteString(`<div class="note caution">تحلیل دارای هشدارهای اجرایی یا محدودیت شواهد است. برای استفاده نهایی، هشدارهای گزارش جامع و Review بررسی شوند.</div>`)
	} else {
		b.WriteString(`<div class="note">خروجی براساس شواهد خوانده‌شده تدوین شده است و جایگزین اجرای تست واقعی سرویس نیست.</div>`)
	}
	b.WriteString(`<footer>مستند تولیدشده به‌صورت خودکار • عدم تأیید خودکار رفتارِ اثبات‌نشده • ` + htmlEscape(fmt.Sprint(base["analysisRunId"])) + `</footer></main></body></html>`)
	return b.String()
}
func containsRef(raw any, ref string) bool {
	for _, v := range asSlice(raw) {
		if asString(v) == ref {
			return true
		}
	}
	return false
}

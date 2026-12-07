package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

func swaggerUserError(raw string, status int) string {
	if raw == "" {
		return ""
	}
	text := strings.ToLower(raw)
	if status == 0 {
		_, code, ok := strings.Cut(text, "swagger http ")
		if ok {
			fields := strings.Fields(code)
			if len(fields) > 0 {
				status, _ = strconv.Atoi(fields[0])
			}
		}
	}
	switch {
	case status == 401 || status == 403 || strings.Contains(text, "sso"):
		return "دسترسی به منبع Swagger تأیید نشد. تنظیمات ورود منبع را بررسی کنید."
	case strings.Contains(text, "timeout") || strings.Contains(text, "deadline exceeded"):
		return "مهلت دریافت پاسخ Swagger تمام شد. پس از بررسی اتصال به شبکهٔ سازمانی، دوباره تلاش کنید."
	case strings.Contains(text, "certificate") || strings.Contains(text, "tls") || strings.Contains(text, "x509"):
		return "اعتبار گواهی اتصال Swagger تأیید نشد. تنظیمات گواهی منبع را بررسی کنید."
	case strings.Contains(text, "no such host") || strings.Contains(text, "connection refused") || strings.Contains(text, "network is unreachable"):
		return "ارتباط با سرور Swagger برقرار نشد. اتصال شبکه و نشانی منبع را بررسی کنید."
	case status == 404:
		return "فایل Swagger در نشانی تنظیم‌شده پیدا نشد."
	case status == 429:
		return "سرور Swagger تعداد درخواست‌ها را محدود کرده است. کمی بعد دوباره بررسی کنید."
	case status >= 500:
		return "سرور Swagger موقتاً پاسخ مناسب نمی‌دهد. کمی بعد دوباره بررسی کنید."
	case strings.Contains(text, "json") || strings.Contains(text, "openapi") || strings.Contains(raw, "نسخه تجمیعی"):
		return "سوئگر قابل خواندن یا ادغام نیست. فایل OpenAPI منبع را بررسی کنید."
	default:
		return "دریافت Swagger کامل نشد. نشانی و تنظیمات منبع را بررسی و دوباره تلاش کنید."
	}
}

type swaggerDisplayRow struct {
	SwaggerMonitorFieldChange
	Name          string `json:"fieldName"`
	Side          string `json:"sideLabel"`
	Label         string `json:"kindLabel"`
	Previous      string `json:"previousLabel"`
	Current       string `json:"currentLabel"`
	Compatibility string `json:"compatibilityLabel"`
}

var swaggerKindLabels = map[string]string{
	"PARAMETER_LOCATION_CHANGED": "محل ارسال پارامتر تغییر کرد", "QUERY_SERIALIZATION_CHANGED": "قالب ارسال پارامتر Query تغییر کرد",
	"OPERATION_MAPPED": "نگاشت دستی عملیات", "OPERATION_ADDED": "سرویس اضافه شد", "OPERATION_REMOVED": "سرویس حذف شد",
	"SOURCE_DEFINITION_CHANGED": "تعریف منبع تغییر کرد", "FIELD_ADDED": "فیلد اضافه شد", "FIELD_REMOVED": "فیلد حذف شد", "FIELD_CHANGED": "مشخصات فیلد تغییر کرد",
}
var swaggerSignatureLabels = []struct{ key, title string }{
	{"type", "نوع"}, {"required", "اجباری"}, {"format", "قالب"}, {"nullable", "پذیرش مقدار تهی"}, {"enum", "مقادیر مجاز"},
	{"default", "مقدار پیش‌فرض"}, {"minimum", "حداقل"}, {"maximum", "حداکثر"}, {"minLength", "حداقل طول"},
	{"maxLength", "حداکثر طول"}, {"pattern", "الگو"},
	{"queryStyle", "شیوهٔ ارسال Query"}, {"queryExplode", "ارسال مقادیر جداگانه"}, {"queryMediaType", "نوع محتوای پارامتر Query"}, {"queryAllowReserved", "ارسال نویسه‌های رزروشده"},
}

func swaggerFieldName(path string) string {
	if path == "" {
		return ""
	}
	// The media type contains a slash and may contain a dot. Remove that prefix
	// before resolving the last property in the actual field path.
	parts := strings.SplitN(path, "/", 5)
	if len(parts) >= 4 && (parts[0] == "response" || (parts[0] == "request" && parts[1] == "body")) {
		if len(parts) == 5 && !strings.Contains(parts[3], ".") && (strings.HasPrefix(parts[4], "oneOf/") || strings.HasPrefix(parts[4], "anyOf/") || strings.HasPrefix(parts[4], "allOf/")) {
			if pos := strings.Index(parts[4], "."); pos >= 0 {
				path = parts[4][pos+1:]
			} else {
				return "ریشهٔ سناریو"
			}
		} else if pos := strings.Index(parts[3], "."); pos >= 0 {
			path = parts[3][pos+1:]
			if len(parts) == 5 && !strings.HasPrefix(parts[4], "allOf/") && !strings.HasPrefix(parts[4], "oneOf/") && !strings.HasPrefix(parts[4], "anyOf/") {
				path += "/" + parts[4]
			}
		} else {
			return "ریشهٔ بدنه"
		}
	}
	if i := strings.LastIndexAny(path, "./"); i >= 0 {
		path = path[i+1:]
	}
	path = strings.TrimSuffix(path, "[]")
	if path == "" {
		return "ریشهٔ بدنه"
	}
	return path
}

func swaggerSignatureText(raw string) string {
	if raw == "" {
		return "—"
	}
	var values map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &values) != nil || values == nil {
		switch {
		case strings.HasPrefix(raw, "missing-ref:"):
			return "تعریف مرجع پیدا نشد"
		case strings.HasPrefix(raw, "external-ref:"):
			return "تعریف به مرجع بیرونی وابسته است"
		default:
			return raw
		}
	}
	labels := []string{}
	for _, item := range swaggerSignatureLabels {
		v := values[item.key]
		if len(v) == 0 || string(v) == "null" || string(v) == `""` {
			continue
		}
		label := string(v)
		if item.key == "enum" {
			var members []json.RawMessage
			if json.Unmarshal(v, &members) == nil {
				labels = append(labels, swaggerEnumLines(item.title, members)...)
				continue
			}
		}
		if item.key == "required" {
			switch label {
			case "true":
				labels = append(labels, "الزامی")
			case "false":
				labels = append(labels, "اختیاری")
			}
			continue
		}
		switch label {
		case "true":
			label = "بله"
		case "false":
			label = "خیر"
		default:
			var s string
			if json.Unmarshal(v, &s) == nil {
				label = s
			}
		}
		labels = append(labels, fmt.Sprintf("%s: %s", item.title, label))
	}
	if len(labels) == 0 {
		return "مشخصات قابل نمایش ثبت نشده"
	}
	return strings.Join(labels, "\n")
}

func presentSwaggerChange(c SwaggerMonitorFieldChange) swaggerDisplayRow {
	label := swaggerKindLabels[c.Kind]
	if label == "" {
		label = "تغییر سوئگر"
	}
	name := c.FieldName
	if name == "" {
		name = swaggerFieldName(c.Field)
	}
	location := c.Location
	if location == "" {
		location, _, _ = strings.Cut(c.Field, "/")
	}
	side := "عملیات"
	switch location {
	case "request":
		side = "ورودی"
		for segment, title := range map[string]string{"query": "پارامتر جست‌وجو", "path": "پارامتر مسیر", "header": "هدر درخواست", "cookie": "کوکی", "body": "بدنهٔ درخواست"} {
			if strings.HasPrefix(c.Field, "request/"+segment+"/") {
				side = title
				break
			}
		}
	case "response":
		side = "خروجی"
	}
	compatibility := "اطلاع‌رسانی"
	if c.Breaking {
		compatibility = "نیازمند بررسی سازگاری"
	}
	previous, current := swaggerSignatureDelta(c.Before, c.After)
	return swaggerDisplayRow{c, name, side, label, previous, current, compatibility}
}

func swaggerPersianTitle(value map[string]any) string {
	for _, key := range []string{"x-title-fa", "x-persian-name", "x-display-name-fa", "title"} {
		if title := strings.TrimSpace(pstr(value, key)); title != "" && strings.ContainsFunc(title, func(r rune) bool { return unicode.Is(unicode.Arabic, r) }) {
			return title
		}
	}
	return ""
}

type swaggerReportColumn struct {
	title string
	key   string
	value func(swaggerDisplayRow) string
}

var swaggerReportColumns = []swaggerReportColumn{
	{"سرویس و متد", "operation", func(r swaggerDisplayRow) string { return r.Operation }},
	{"نوع تغییر", "kindLabel", func(r swaggerDisplayRow) string { return r.Label }},
	{"محل تغییر", "sideLabel", func(r swaggerDisplayRow) string { return r.Side }},
	{"نام فنی فیلد", "fieldName", func(r swaggerDisplayRow) string { return r.Name }},
	{"عنوان فارسی فیلد", "fieldTitleFa", func(r swaggerDisplayRow) string { return r.FieldTitleFa }},
	{"مسیر فیلد", "field", func(r swaggerDisplayRow) string { return r.Field }},
	{"قبل", "previousLabel", func(r swaggerDisplayRow) string { return r.Previous }},
	{"بعد", "currentLabel", func(r swaggerDisplayRow) string { return r.Current }},
	{"سازگاری", "compatibilityLabel", func(r swaggerDisplayRow) string { return r.Compatibility }},
}

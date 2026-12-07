package main

import "strings"

func swaggerPDFWarning(snap SwaggerSnapshot, sanitized bool) string {
	if strings.HasPrefix(snap.OpenAPIVersion, "PDF explicit methods/paths") {
		return "PDF ثبت شد، ولی فقط متدها و مسیرهای صریح استخراج شده‌اند. سوئگر ورودی/خروجی و Schema باید با OpenAPI اصلی تطبیق و تأیید شود"
	}
	return swaggerImportWarning(sanitized)
}

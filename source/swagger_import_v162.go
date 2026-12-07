package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

// swaggerImportPreflight protects the active team Swagger while handling exports
// copied from web-based editors. A complete OpenAPI JSON object may be followed
// by UI chrome or other non-JSON text; only that trailing text is removed.
// Truncated JSON, a second JSON document and non-OpenAPI content are rejected.
// The original JSON bytes are preserved so request/response/schema data do not change.
func swaggerImportPreflight(path string) (sanitized bool, discarded int, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, 0, err
	}
	source := bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}))
	if len(source) == 0 {
		return false, 0, errors.New("فایل Swagger خالی است")
	}
	if source[0] != '{' && source[0] != '[' {
		return false, 0, nil // Preserve supported YAML/PDF/DOCX/plain-text paths.
	}
	decoder := json.NewDecoder(bytes.NewReader(source))
	var document json.RawMessage
	if err := decoder.Decode(&document); err != nil {
		return false, 0, fmt.Errorf("ساختار JSON فایل Swagger ناقص یا نامعتبر است؛ خطا: %v", err)
	}
	var openapi struct {
		OpenAPI string                     `json:"openapi"`
		Swagger string                     `json:"swagger"`
		Paths   map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(document, &openapi); err != nil || (openapi.OpenAPI == "" && openapi.Swagger == "") || len(openapi.Paths) == 0 {
		return false, 0, errors.New("فایل JSON شامل ساختار معتبر OpenAPI/Swagger و بخش paths نیست")
	}
	tail := bytes.TrimSpace(source[decoder.InputOffset():])
	if len(tail) == 0 {
		return false, 0, nil
	}
	if tail[0] == '{' || tail[0] == '[' {
		return false, 0, errors.New("پس از پایان OpenAPI یک سند JSON دیگر شناسایی شد. فقط یک Swagger کامل بارگذاری کنید؛ نسخه فعال تغییر نکرد")
	}
	if len(tail) > 64<<10 {
		return false, 0, errors.New("متن اضافی بعد از Swagger بیش از حد بزرگ است. لطفاً خروجی اصلی OpenAPI را بارگذاری کنید؛ نسخه فعال تغییر نکرد")
	}
	cleaned := append(append([]byte(nil), document...), '\n')
	if err := os.WriteFile(path, cleaned, 0600); err != nil {
		return false, 0, err
	}
	return true, len(tail), nil
}

func swaggerImportWarning(sanitized bool) string {
	if sanitized {
		return "JSON معتبر OpenAPI ثبت شد. متن نامرتبط پس از پایان Swagger حذف شد و ساختار سرویس‌ها بدون تغییر باقی ماند."
	}
	return ""
}

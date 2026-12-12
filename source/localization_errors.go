package main

import (
	"net/http"
	"strings"
)

func publicIssue(detail string) string {
	text := strings.ToLower(detail)
	oauth := strings.Contains(text, "chatgpt token refresh") || strings.Contains(text, "/oauth/token")
	ai := oauth || hasIssueText(text, "ai provider", "openai", "هوش مصنوعی", "مدل‌های ai", "model", "provider", "بازبین مستقل")
	timeout := hasIssueText(text, "deadline exceeded", "timed out", "timeout", "http 408", "http 504", "مهلت پاسخ")
	refused := hasIssueText(text, "connection refused", "actively refused")
	dns := hasIssueText(text, "no such host", "temporary failure in name resolution", "lookup failed")
	tls := hasIssueText(text, "x509:", "certificate signed by", "tls handshake", "certificate verify failed")
	network := refused || dns || tls || hasIssueText(text, "dial tcp", "connectex:", "network is unreachable", "connection reset", "transport_or_timeout", "خطا در شبکه")
	switch {
	case hasIssueText(text, "there is not enough space on the disk", "the disk is full", "no space left on device"):
		return "STORAGE_FULL"
	case oauth && timeout:
		return "AI_OAUTH_TIMEOUT"
	case oauth && network:
		return "AI_OAUTH_NETWORK"
	case hasIssueText(text, "response.incomplete", "incomplete_details", "max_output_tokens", "incomplete_output", "خروجی ناقص", "سقف خروجی"):
		return "AI_INCOMPLETE"
	case hasIssueText(text, "invalid ai json", "invalid_model_json", "did not return a json", "پاسخ مدل با ساختار json"):
		return "AI_RESPONSE"
	case hasIssueText(text, "http 429", "rate_limit", "rate limit", "insufficient_quota"):
		return "RATE_LIMIT"
	case ai && hasIssueText(text, "http 403", "model_not_found", "permission denied"):
		return "AI_PERMISSION"
	case ai && hasIssueText(text, "http 401", "unauthorized", "invalid_grant", "invalid_api_key", "token expired", "auth_or_permission"):
		return "AI_AUTH"
	case ai && hasIssueText(text, "http 400", "http 422", "invalid_request"):
		return "AI_REQUEST"
	case timeout:
		return "TIMEOUT"
	case refused:
		return "NETWORK_REFUSED"
	case dns:
		return "NETWORK_DNS"
	case tls:
		return "NETWORK_TLS"
	case network:
		return "NETWORK"
	case hasIssueText(text, "http 500", "http 502", "http 503", "provider_http_5xx", "سرویس مقصد خطای 5xx"):
		return "UPSTREAM"
	case hasIssueText(text, "invalid zip", "not a valid zip", "word/document.xml", "document is encrypted"):
		return "SOURCE_DOCX"
	case hasIssueText(text, "swagger parsing failed", "zero detected endpoints", "swagger file is missing"):
		return "SOURCE_SWAGGER"
	case hasIssueText(text, "متن قابل تحلیل کافی ندارد", "فایل مستند فعلی", "api doc file is missing"):
		return "SOURCE_DOC"
	case hasIssueText(text, "دامنهٔ بخش در مستند", "سرویس انتخاب‌شده در نسخه", "selected swagger section or operation"):
		return "ANALYSIS_SCOPE"
	case strings.Contains(text, "analysis dependencies are missing"):
		return "ANALYSIS_PREREQUISITE"
	case hasIssueText(text, "documentation rendering failed", "export rendering failed"):
		return "OUTPUT_GENERATION"
	case hasIssueText(text, "هیچ مدل ai", "no ai model", "missing ai model"):
		return "AI_MODEL"
	case oauth || strings.HasPrefix(text, "ai provider"):
		return "AI_CONNECTION"
	}
	return ""
}

func hasIssueText(text string, candidates ...string) bool {
	for _, candidate := range candidates {
		if strings.Contains(text, candidate) {
			return true
		}
	}
	return false
}

// Technical exports use a limited vocabulary. Legacy provider or document
// messages may embed credentials, machine names, or customer content.
func publicDiagnostic(detail string) string {
	if detail == "" {
		return ""
	}
	code := publicIssue(detail)
	if code == "" {
		code = "UNCLASSIFIED"
	}
	if code == "AI_OAUTH_NETWORK" && hasIssueText(strings.ToLower(detail), "connection refused", "actively refused") {
		code += " · TCP_CONNECTION_REFUSED"
	}
	if status := aiDiagnosticStatusPattern.FindStringSubmatch(detail); len(status) == 2 {
		return code + " · HTTP " + status[1]
	}
	return code
}

func localizedErrorResponse(w http.ResponseWriter, status int, detail string) {
	result := map[string]any{"detail": detail}
	for _, msg := range []struct{ prefix, key string }{
		{"پیش‌استخراج ساختاری مستند ممکن نیست: ", "source_preview_failed"},
		{"شناسایی سرویس برای تحلیل انتخابی ممکن نیست: ", "source_scope_inspection_failed"},
		{"مستند فعال «", "source_invalid"},
		{"Swagger parsing failed: ", "swagger_parse_failed"},
		{"API Doc file is missing: ", "source_file_missing"},
		{"Swagger file is missing: ", "swagger_file_missing"},
	} {
		if strings.HasPrefix(detail, msg.prefix) {
			result["messageKey"] = msg.key
			result["detail"], _, _ = strings.Cut(msg.prefix, ": ")
			break
		}
	}
	if code := publicIssue(detail); code != "" && (result["messageKey"] == nil || code == "SOURCE_DOCX") {
		result["issueCode"] = code
		result["detail"] = publicDiagnostic(detail)
	}
	jsonWrite(w, status, result)
}

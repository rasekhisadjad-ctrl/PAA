package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// These classifications describe the locally observed failure; they do not claim
// provider fault unless the HTTP response itself identifies one.
func aiFailureClass(err error) string {
	if err == nil {
		return "UNKNOWN"
	}
	var inc incompleteAIError
	if errors.As(err, &inc) {
		return "INCOMPLETE_OUTPUT"
	}
	var tr transientAIError
	if errors.As(err, &tr) {
		if strings.Contains(tr.message, "HTTP 429") {
			return "RATE_LIMIT"
		}
		if strings.Contains(tr.message, "HTTP 5") {
			return "PROVIDER_HTTP_5XX"
		}
		if strings.Contains(tr.message, "HTTP 408") {
			return "HTTP_TIMEOUT"
		}
		if strings.Contains(tr.message, "HTTP 409") {
			return "PROVIDER_CONFLICT"
		}
		return "TRANSPORT_OR_TIMEOUT"
	}
	var ne net.Error
	if errors.As(err, &ne) || errors.Is(err, context.DeadlineExceeded) {
		return "TRANSPORT_OR_TIMEOUT"
	}
	m := strings.ToLower(err.Error())
	if strings.Contains(m, "invalid ai json") || strings.Contains(m, "did not return a json") || strings.Contains(m, "پاسخ json") {
		return "INVALID_MODEL_JSON"
	}
	if strings.Contains(m, "http 401") || strings.Contains(m, "http 403") {
		return "AUTH_OR_PERMISSION"
	}
	if strings.Contains(m, "http 400") || strings.Contains(m, "http 422") {
		return "INVALID_REQUEST"
	}
	if strings.Contains(m, "http ") {
		return "PROVIDER_HTTP_ERROR"
	}
	if strings.Contains(m, "خالی") || strings.Contains(m, "empty") {
		return "EMPTY_MODEL_OUTPUT"
	}
	return "MODEL_OR_PROTOCOL_ERROR"
}
func semanticCheckpointProgress(done, total int) int {
	if total <= 0 {
		return 87
	}
	if done < 0 {
		done = 0
	}
	if done > total {
		done = total
	}
	return 58 + (29*done)/total
}

// Retain only metadata that cannot expose credentials or document content.
var aiDiagnosticStatusPattern = regexp.MustCompile(`(?i)\bHTTP\s+(\d{3})\b`)

func recordAIChunkFailure(base map[string]any, runID int, key string, err error, elapsed ...time.Duration) {
	// Redacted diagnostic records: no tokens, prompts, request headers or full payloads.
	kind := aiFailureClass(err)
	d := anyMap(base["aiChunkDiagnostics"])
	// anyMap(nil) returns an empty map, not nil; always reattach for persistence.
	base["aiChunkDiagnostics"] = d
	entry := map[string]any{"category": kind, "summary": publicAISummary(err), "recordedAt": nowISO(),
		"retryable": kind == "RATE_LIMIT" || kind == "PROVIDER_HTTP_5XX" || kind == "TRANSPORT_OR_TIMEOUT" || kind == "HTTP_TIMEOUT"}
	if len(elapsed) > 0 {
		entry["elapsedMs"] = int(elapsed[0].Milliseconds())
	}
	if err != nil {
		if matches := aiDiagnosticStatusPattern.FindStringSubmatch(err.Error()); len(matches) > 1 {
			if code, parseErr := strconv.Atoi(matches[1]); parseErr == nil {
				entry["httpStatus"] = code
				if code == 408 || code == 429 || code >= 500 {
					entry["retryable"] = true
				}
			}
		}
	}
	d[key] = entry
	log.Printf("analysis run=%d ai_part=%s failure_category=%s elapsed_ms=%v", runID, key, kind, entry["elapsedMs"])
}
func classifyHTTPStatus(code int, message string) error {
	err := fmt.Errorf("HTTP %d: %s", code, truncate(message, 250))
	if code == http.StatusRequestTimeout || code == http.StatusConflict || code == http.StatusTooManyRequests || code >= 500 {
		return transientAIError{message: err.Error()}
	}
	return err
}

// UI-safe diagnostics never include provider response bodies, personal keys, or document text.
func publicAISummary(err error) string {
	switch aiFailureClass(err) {
	case "INVALID_MODEL_JSON":
		return "پاسخ مدل با ساختار JSON مورد انتظار سازگار نبود"
	case "INCOMPLETE_OUTPUT":
		return "مدل پاسخ را کامل نکرد یا به سقف خروجی رسید"
	case "RATE_LIMIT":
		return "محدودیت ظرفیت درخواست HTTP 429"
	case "PROVIDER_HTTP_5XX":
		return "سرویس مقصد خطای 5xx برگرداند"
	case "TRANSPORT_OR_TIMEOUT", "HTTP_TIMEOUT":
		return "خطا در شبکه، جریان پاسخ یا مهلت پاسخ‌دهی"
	case "AUTH_OR_PERMISSION":
		return "عدم اعتبار مجوز یا توکن؛ تنظیمات اتصال را بررسی کنید"
	case "INVALID_REQUEST":
		return "درخواست یا تنظیمات مدل توسط سرویس مقصد پذیرفته نشد"
	case "EMPTY_MODEL_OUTPUT":
		return "مدل پاسخ متنی قابل استخراج نداد"
	default:
		return "پاسخ مدل کامل یا معتبر نبود؛ برای تشخیص قطعی‌تر، خطای سرور را بررسی کنید"
	}
}

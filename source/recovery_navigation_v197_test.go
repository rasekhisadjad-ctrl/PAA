package main

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestV197RetryOnlyTransientCategories(t *testing.T) {
	for _, tc := range []struct {
		e    error
		want bool
	}{
		{transientAIError{message: "HTTP 503 temporary"}, true},
		{transientAIError{message: "context deadline exceeded"}, true},
		{incompleteAIError{reason: "max_output_tokens"}, false},
		{errors.New("invalid AI JSON: eof"), false},
		{errors.New("HTTP 401 unauthorized"), false},
	} {
		if got := isAutoRetryableAIError(tc.e); got != tc.want {
			t.Fatalf("%v retry %v, want %v", tc.e, got, tc.want)
		}
	}
}
func TestV197TransportTimeoutAndSwaggerAutoStillPresent(t *testing.T) {
	if analysisRequestTimeout < 8*time.Minute {
		t.Fatal("large streaming responses must have sufficient time")
	}
	raw, e := os.ReadFile("web/swagger_monitor.js")
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(string(raw), "بررسی زمان‌بندی‌شده Swagger در اجرای عادی این نسخه متوقف است") {
		t.Fatal("stale, misleading swagger-disabled banner")
	}
	if !strings.Contains(string(raw), "paaSwaggerPollNotifications") {
		t.Fatal("swagger notifications removed")
	}
	raw, e = os.ReadFile("web/app.js")
	if e != nil {
		t.Fatal(e)
	}
	for _, s := range []string{"const r=obj(await get(`/analysis/${id}`))", "در حال بازکردن تحلیل"} {
		if !strings.Contains(string(raw), s) {
			t.Errorf("missing %s", s)
		}
	}
}

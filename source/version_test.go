package main

import (
	"encoding/json"
	"net/http/httptest"
	"regexp"
	"testing"
)

func TestApplicationVersionSource(t *testing.T) {
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(appVersion) {
		t.Fatalf("invalid embedded version %q", appVersion)
	}
	app := testApp(t, false)
	rec := httptest.NewRecorder()
	app.routes().ServeHTTP(rec, httptest.NewRequest("GET", "/api/health", nil))
	var health map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &health); err != nil {
		t.Fatal(err)
	}
	if rec.Code != 200 || health["version"] != appVersion {
		t.Fatalf("health version differs from embedded source: %s", rec.Body.String())
	}
}

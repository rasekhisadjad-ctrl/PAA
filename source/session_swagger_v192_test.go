package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestV192SessionSurvivesIdleAndOldExpiryUntilManualLogout(t *testing.T) {
	s, a, token := v190Fixture(t)
	s.mu.Lock()
	for i := range s.state.Sessions {
		if s.state.Sessions[i].Token == token {
			s.state.Sessions[i].LastActivityAt = time.Now().Add(-72 * time.Hour).UTC().Format(time.RFC3339)
			s.state.Sessions[i].ExpiresAt = time.Now().Add(-24 * time.Hour).UTC().Format(time.RFC3339)
		}
	}
	s.mu.Unlock()
	for _, interactive := range []bool{false, true} {
		if _, ok := s.authenticateWorkspaceToken(token, interactive); !ok {
			t.Fatal("old timestamp must not invalidate user session")
		}
	}
	// Authorized Swagger export endpoint must work with old session timestamps.
	s.mu.Lock()
	s.state.SwaggerMonitorEvents = append(s.state.SwaggerMonitorEvents, SwaggerMonitorEvent{ID: 88, TeamID: 10, SourceName: "CMS", Changes: []SwaggerMonitorFieldChange{{Operation: "GET /v3/example", Kind: "FIELD_ADDED", Field: "response/title", After: "string"}}})
	s.mu.Unlock()
	for _, f := range []string{"html", "csv", "md", "json"} {
		req := httptest.NewRequest("GET", "/api/swagger-monitor/events/88/download?format="+f, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		a.routes().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("download %s returned %d: %s", f, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Header().Get("Content-Disposition"), "attachment") {
			t.Fatalf("file format %s missing attachment header", f)
		}
	}
	req := httptest.NewRequest("POST", "/api/auth/logout", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	a.routes().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("logout returned %d: %s", rec.Code, rec.Body.String())
	}
	if _, ok := s.authenticateWorkspaceToken(token, false); ok {
		t.Fatal("explicit logout must revoke token")
	}
}

func TestV192HTMLDiffReportVirtualizedAndEscaped(t *testing.T) {
	evt := SwaggerMonitorEvent{ID: 89, TeamID: 10, SourceName: "CMS", Changes: make([]SwaggerMonitorFieldChange, 73000)}
	evt.Changes[0] = SwaggerMonitorFieldChange{Operation: "GET /test", Kind: "FIELD_ADDED", Field: "response/title", Before: "</script><img src=x onerror=alert(1)>", After: "valid"}
	html := string(swaggerReportHTML(evt))
	if len(html) == 0 || !strings.Contains(html, "changes-json") || !strings.Contains(html, "filtered.slice(page*size") {
		t.Fatal("report missing virtual paging")
	}
	if strings.Count(html, "<tr>") > 3 {
		t.Fatal("large report eagerly rendered all HTML table rows")
	}
	if strings.Contains(html, "</script><img src=x") {
		t.Fatal("embedded data not escaped")
	}
	if !strings.Contains(html, `\u003c/script\u003e`) {
		t.Fatal("JSON HTML context escaping absent")
	}
}

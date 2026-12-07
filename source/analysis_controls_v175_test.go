package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestV175EnterpriseResetOnNewLogin(t *testing.T) {
	a := testApp(t, false)
	s := a.store
	s.mu.Lock()
	hash, salt := hashPasswordV4("test-password123")
	s.state.Users = append(s.state.Users, User{ID: 77, Email: "worker@example.com", Role: "ADMIN", Active: true, PasswordScheme: "PBKDF2", PasswordHash: hash, Salt: salt})
	s.state.AIConnections = []AIConnection{
		{ID: 101, UserID: 77, Provider: "DOTIN_ENTERPRISE", Mode: "ENTERPRISE_CHAT", Model: "assistance-model", Status: "CONNECTED", IsDefault: false},
		{ID: 102, UserID: 77, Provider: "OPENAI", Mode: "API_KEY", Model: "gpt-model", Status: "CONNECTED", IsDefault: true},
	}
	s.mu.Unlock()
	w := httptest.NewRecorder()
	a.handleLogin(w, httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(`{"email":"worker@example.com","password":"test-password123"}`)))
	if w.Code != 200 {
		t.Fatalf("login: %d %s", w.Code, w.Body.String())
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.state.AIConnections[0].IsDefault || s.state.AIConnections[1].IsDefault {
		t.Fatal("new session must choose connected enterprise AI")
	}
}
func TestV175PausedRunAndCancelCannotBeOverwritten(t *testing.T) {
	a := testApp(t, false)
	a.store.mu.Lock()
	a.store.state.Runs = append(a.store.state.Runs, AnalysisRun{ID: 300, TeamID: 40, UserID: 5, Status: "RUNNING", Progress: 59, Analysis: map[string]any{}})
	a.store.mu.Unlock()
	r := httptest.NewRequest(http.MethodPost, "/api/analysis/300/pause", nil)
	r.SetPathValue("id", "300")
	w := httptest.NewRecorder()
	a.handleAnalysisJobControl(w, r, &User{ID: 5, Role: "ADMIN"}, "pause")
	if w.Code != 200 {
		t.Fatalf("pause: %d %s", w.Code, w.Body.String())
	}
	a.updateRun(300, func(x *AnalysisRun) { x.Status = "COMPLETED"; x.Progress = 100 })
	a.store.mu.RLock()
	paused := *a.store.runByIDLocked(300)
	a.store.mu.RUnlock()
	if paused.Status != "PAUSED" || paused.Progress != 59 {
		t.Fatalf("paused worker wrote completion: %+v", paused)
	}
	r = httptest.NewRequest(http.MethodPost, "/api/analysis/300/cancel", nil)
	r.SetPathValue("id", "300")
	w = httptest.NewRecorder()
	a.handleAnalysisJobControl(w, r, &User{ID: 5, Role: "ADMIN"}, "cancel")
	if w.Code != 409 {
		t.Fatalf("cannot cancel paused run without explicit resume, got %d", w.Code)
	}
}
func TestV175CancelAndDiagnosticExportIsRedacted(t *testing.T) {
	a := testApp(t, false)
	a.store.mu.Lock()
	a.store.state.Runs = append(a.store.state.Runs, AnalysisRun{ID: 301, TeamID: 40, UserID: 5, Status: "RUNNING", Progress: 58})
	a.store.mu.Unlock()
	r := httptest.NewRequest("POST", "/api/analysis/301/cancel", nil)
	r.SetPathValue("id", "301")
	w := httptest.NewRecorder()
	a.handleAnalysisJobControl(w, r, &User{ID: 5, Role: "ADMIN"}, "cancel")
	if w.Code != 200 {
		t.Fatalf("cancel: %d %s", w.Code, w.Body.String())
	}
	a.updateRun(301, func(x *AnalysisRun) { x.Status = "COMPLETED"; x.Progress = 100 })
	a.store.mu.RLock()
	run := *a.store.runByIDLocked(301)
	a.store.mu.RUnlock()
	if run.Status != "CANCELLED" || run.Progress != 58 {
		t.Fatalf("cancel ignored: %+v", run)
	}
	a.store.mu.Lock()
	raw := a.store.runByIDLocked(301)
	raw.Status = "AI_INTERRUPTED"
	raw.AIProvider = "OPENAI"
	raw.AIModel = "gpt-x"
	raw.Analysis = map[string]any{"aiChunkDiagnostics": map[string]any{"DOC:0": map[string]any{"category": "TRANSPORT_OR_TIMEOUT", "summary": "Timeout", "secret": "NEVER_EXPORT_THIS"}}, "sensitive": "NEVER_EXPORT_THIS"}
	a.store.mu.Unlock()
	r = httptest.NewRequest("GET", "/api/analysis/301/technical-log", nil)
	r.SetPathValue("id", "301")
	w = httptest.NewRecorder()
	a.handleAnalysisTechnicalLog(w, r, &User{ID: 5, Role: "ADMIN"})
	if w.Code != 200 {
		t.Fatalf("technical log status %d: %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "NEVER_EXPORT_THIS") {
		t.Fatal("secret data leaked in exported diagnostics")
	}
	var report map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report["model"] != "gpt-x" {
		t.Fatalf("model attribution unavailable: %v", report)
	}
	r = httptest.NewRequest("GET", "/api/analysis/301/technical-log", nil)
	r.SetPathValue("id", "301")
	w = httptest.NewRecorder()
	a.handleAnalysisTechnicalLog(w, r, &User{ID: 6, Role: "ANALYST"})
	if w.Code != 403 {
		t.Fatalf("wrong owner could download diagnostics: %d", w.Code)
	}
}

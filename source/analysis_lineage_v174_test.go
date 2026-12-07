package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV174DuplicateInterruptedRunReusedByStart(t *testing.T) {
	app := testApp(t, false)
	source := filepath.Join(t.TempDir(), "doc.txt")
	if err := os.WriteFile(source, []byte(strings.Repeat("متن قرارداد سرویس و قواعد کسب‌وکار ", 8)), 0600); err != nil {
		t.Fatal(err)
	}
	s := app.store
	s.mu.Lock()
	s.state.Teams = []Team{{ID: 2, Name: "CMS"}}
	s.state.Businesses = []BusinessNode{{ID: 3, TeamID: 2, Name: "Service", Status: "ACTIVE"}}
	s.state.Swagger = []SwaggerVersion{{ID: 4, TeamID: 2, EndpointCount: 2, IsCurrent: true}}
	s.state.Sources = []BusinessSource{{ID: 5, BusinessID: 3, SourceType: "API_DOC", IsCurrent: true, Path: source, Filename: "doc.txt"}}
	s.state.AIConnections = []AIConnection{{ID: 6, UserID: 1, Provider: "DOTIN_ENTERPRISE", Mode: "ENTERPRISE_CHAT", Model: "enterprise-model", Status: "CONNECTED", IsDefault: true}}
	s.state.Runs = []AnalysisRun{{ID: 40, TeamID: 2, BusinessID: 3, UserID: 1, SwaggerVersionID: 4, APIDocSourceID: 5, AIConnectionID: 6, Status: "AI_INTERRUPTED", Analysis: map[string]any{"aiRecovery": map[string]any{"retryable": true}}}}
	s.mu.Unlock()
	req := httptest.NewRequest(http.MethodPost, "/api/analysis/business/3/run", strings.NewReader(`{"selectedServiceKey":""}`))
	req.SetPathValue("id", "3")
	recorder := httptest.NewRecorder()
	app.handleAnalysisStart(recorder, req, &User{ID: 1, Role: "ADMIN"})
	if recorder.Code != 200 {
		t.Fatalf("got %d %s", recorder.Code, recorder.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["id"] != float64(40) || body["reused"] != true || body["requiresRecovery"] != true {
		t.Fatalf("wrong response %v", body)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.state.Runs) != 1 || s.state.Runs[0].Status != "AI_INTERRUPTED" {
		t.Fatalf("duplicate or overwritten run: %+v", s.state.Runs)
	}
}

func TestV174StartupClosesStaleAndSupersededRuns(t *testing.T) {
	app := testApp(t, false)
	s := app.store
	s.mu.Lock()
	s.state.Runs = []AnalysisRun{
		{ID: 10, TeamID: 1, BusinessID: 2, UserID: 4, APIDocSourceID: 5, SwaggerVersionID: 6, Status: "RUNNING", Progress: 75, CreatedAt: "2026-10-27T09:00:00Z"},
		{ID: 11, TeamID: 1, BusinessID: 2, UserID: 4, APIDocSourceID: 5, SwaggerVersionID: 6, Status: "COMPLETED", Progress: 100, CreatedAt: "2026-10-27T09:02:00Z"},
		{ID: 12, TeamID: 1, BusinessID: 3, UserID: 4, APIDocSourceID: 5, SwaggerVersionID: 6, Status: "RUNNING", Progress: 67, Analysis: map[string]any{"aiSemanticCheckpoint": map[string]any{"DOC:0": true}}},
		{ID: 13, TeamID: 1, BusinessID: 4, UserID: 4, APIDocSourceID: 5, SwaggerVersionID: 6, Status: "QUEUED", Progress: 0},
	}
	if err := s.saveLocked(); err != nil {
		t.Fatal(err)
	}
	s.mu.Unlock()
	loaded, err := NewStore(app.root)
	if err != nil {
		t.Fatal(err)
	}
	loaded.mu.RLock()
	defer loaded.mu.RUnlock()
	older := loaded.runByIDLocked(10)
	if !older.Archived || older.Status != "SUPERSEDED" || older.SupersededByRunID != 11 {
		t.Fatalf("stale duplicate remains: %+v", older)
	}
	resume := loaded.runByIDLocked(12)
	if resume.Status != "AI_INTERRUPTED" || !asBool(anyMap(resume.Analysis["aiRecovery"])["retryable"]) {
		t.Fatalf("not recovered %+v", resume)
	}
	if loaded.runByIDLocked(13).Status != "FAILED" {
		t.Fatal("stale queued run shown active")
	}
}

func TestV174ProviderSnapshotImmutableAndSwitchHistory(t *testing.T) {
	a := testApp(t, false)
	s := a.store
	s.mu.Lock()
	enterprise := &AIConnection{ID: 1, UserID: 7, Provider: "DOTIN_ENTERPRISE", Mode: "ENTERPRISE_CHAT", Label: "داتین", Model: "enterprise-v1"}
	personal := &AIConnection{ID: 2, UserID: 7, Provider: "OPENAI", Mode: "API_KEY", Label: "ChatGPT", Model: "gpt-x"}
	run := AnalysisRun{ID: 33}
	s.pinRunAILocked(&run, enterprise, "START")
	enterprise.Model = "enterprise-v2" // unrelated settings change should not rewrite run
	s.pinRunAILocked(&run, personal, "PROVIDER_SWITCH")
	if len(run.AIModelHistory) != 2 || run.AIModelHistory[0].Model != "enterprise-v1" || run.AIModelHistory[1].Model != "gpt-x" {
		t.Fatalf("history was lost %+v", run.AIModelHistory)
	}
	s.mu.Unlock()
	encoded, err := json.Marshal(run)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"aiProvider", "aiModel", "aiModelHistory"} {
		if !strings.Contains(string(encoded), f) {
			t.Fatalf("missing %s", f)
		}
	}
	if strings.Contains(string(encoded), "EncAccess") || strings.Contains(string(encoded), "secret") {
		t.Fatal("sensitive attribution")
	}
}

func TestV174SupercedeOnlySameOwnerAndVersions(t *testing.T) {
	s := &Store{}
	same := AnalysisRun{ID: 20, TeamID: 1, BusinessID: 2, UserID: 3, APIDocSourceID: 4, SwaggerVersionID: 5, Status: "COMPLETED"}
	s.state.Runs = []AnalysisRun{
		{ID: 10, TeamID: 1, BusinessID: 2, UserID: 3, APIDocSourceID: 4, SwaggerVersionID: 5, Status: "RUNNING"},
		{ID: 11, TeamID: 1, BusinessID: 2, UserID: 4, APIDocSourceID: 4, SwaggerVersionID: 5, Status: "RUNNING"},
		{ID: 12, TeamID: 1, BusinessID: 2, UserID: 3, APIDocSourceID: 4, SwaggerVersionID: 6, Status: "RUNNING"},
	}
	s.supersedeEarlierPendingLocked(same)
	if s.state.Runs[0].Status != "SUPERSEDED" || s.state.Runs[1].Status != "RUNNING" || s.state.Runs[2].Status != "RUNNING" {
		t.Fatalf("different owner/version changed %+v", s.state.Runs)
	}
}

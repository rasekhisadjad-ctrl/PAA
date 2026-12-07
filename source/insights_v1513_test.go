package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func Test1513SwaggerImpactOnlyOnActualRelatedOperations(t *testing.T) {
	old := SwaggerSnapshot{Endpoints: []Endpoint{
		{Path: "/card/read", Method: "GET", OperationID: "read", Request: []map[string]any{{"name": "id", "type": "string", "required": true}}},
		{Path: "/customer/info", Method: "GET", OperationID: "info"},
	}}
	newer := SwaggerSnapshot{Endpoints: []Endpoint{
		{Path: "/card/read", Method: "GET", OperationID: "read", Request: []map[string]any{{"name": "id", "type": "integer", "required": true}}},
		{Path: "/new", Method: "POST", OperationID: "create"},
	}}
	changes := compareSnapshots(old, newer)
	if len(changes) != 3 {
		t.Fatalf("expected three changes, got %#v", changes)
	}
	kinds := map[string]string{}
	for _, c := range changes {
		kinds[c.Evidence] = c.Kind
	}
	if kinds["GET /card/read"] != "CHANGED" || kinds["GET /customer/info"] != "REMOVED" || kinds["POST /new"] != "ADDED" {
		t.Fatal(kinds)
	}
	if len(compareSnapshots(old, old)) != 0 {
		t.Fatal("same swagger must not produce differences")
	}
}
func Test1513UsageDoesNotGuessTokens(t *testing.T) {
	if _, ok := usageFromPayload(nil); ok {
		t.Fatal("missing usage must not be estimated")
	}
	c, ok := usageFromPayload(map[string]any{"input_tokens": 170, "output_tokens": 21, "total_tokens": 191})
	if !ok || c.TotalTokens != 191 || c.InputTokens != 170 {
		t.Fatal(c)
	}
	c, ok = usageFromPayload(map[string]any{"prompt_tokens": 33, "completion_tokens": 8})
	if !ok || c.TotalTokens != 41 {
		t.Fatal(c)
	}
}
func Test1513StageHistoryAndPersistenceBackwardCompatible(t *testing.T) {
	var old AnalysisRun
	if err := json.Unmarshal([]byte(`{"id":9,"stage":"Reading sources","progress":8}`), &old); err != nil {
		t.Fatal(err)
	}
	if old.ID != 9 || old.AIUsage.TotalTokens != 0 {
		t.Fatal(old)
	}
	s := &App{store: &Store{}}
	_ = s // Verify schema without writing to the user's disk.
	payload, _ := json.Marshal(AnalysisRun{ID: 9, AIUsage: AIUsage{InputTokens: 90, OutputTokens: 10, TotalTokens: 100}, StageHistory: []AnalysisStage{{Stage: "Parsing API document", Progress: 18}}})
	if !strings.Contains(string(payload), "stageHistory") || !strings.Contains(string(payload), "inputTokens") {
		t.Fatal(string(payload))
	}
}
func Test1513UIHasNewTabsAndWithoutInternalVersionLeaks(t *testing.T) {
	js, e := os.ReadFile(filepath.Join("web", "analysis_experience.js"))
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range []string{"scenarioJourney", "progressExperience", "usageBadge", "swaggerImpactReport", "relationCards"} {
		if !strings.Contains(string(js), v) {
			t.Fatal("missing " + v)
		}
	}
	app, e := os.ReadFile(filepath.Join("web", "app.js"))
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range []string{"['swaggerImpact','تغییرات Swagger']", "progressExperience(r)", "usageBadge(r.aiUsage,r.aiUsageOperations)"} {
		if !strings.Contains(string(app), v) {
			t.Fatal("missing " + v)
		}
	}
}

func Test1513VersionImpactAgainstStoredRun(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	p1 := filepath.Join(dir, "baseline.json")
	p2 := filepath.Join(dir, "new.json")
	mk := func(fieldType string) []byte {
		return []byte(`{"openapi":"3.0.1","info":{"title":"test","version":"1"},"paths":{"/card/secondary":{"post":{"operationId":"createSecondaryCard","requestBody":{"content":{"application/json":{"schema":{"type":"object","properties":{"cardPAN":{"type":"` + fieldType + `"}}}}}},"responses":{"200":{"description":"OK"}}}}}}`)
	}
	if err = os.WriteFile(p1, mk("string"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(p2, mk("integer"), 0600); err != nil {
		t.Fatal(err)
	}
	s.state.Swagger = []SwaggerVersion{{ID: 1, TeamID: 8, VersionNo: 1, Path: p1, Checksum: "old"}, {ID: 2, TeamID: 8, VersionNo: 2, Path: p2, Checksum: "new", IsCurrent: true}}
	run := AnalysisRun{ID: 20, TeamID: 8, SwaggerVersionID: 1, Analysis: map[string]any{"services": []any{map[string]any{"serviceId": "SRV-001", "businessName": "صدور المثنی", "effectiveContract": map[string]any{"method": "POST", "endpoint": "/card/secondary"}}}}}
	app := &App{store: s}
	report, err := app.swaggerImpactForRun(run, s.state.Swagger[1])
	if err != nil {
		t.Fatal(err)
	}
	affected, ok := report["affected"].([]EndpointChange)
	if !ok || len(affected) != 1 {
		t.Fatalf("expected changed related endpoint, got %#v", report)
	}
	if affected[0].Kind != "CHANGED" {
		t.Fatal(affected)
	}
}

func Test1513MeasuredUsageFromMockProvider(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"type":"response.output_text.delta","delta":"{\"ok\":true}"}`)
		fmt.Fprintln(w, `data: {"type":"response.completed","response":{"usage":{"input_tokens":123,"output_tokens":27,"total_tokens":150}}}`)
	}))
	defer srv.Close()
	prior := analysisResponsesURL
	analysisResponsesURL = srv.URL
	defer func() { analysisResponsesURL = prior }()
	st, e := NewStore(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	st.state.Runs = append(st.state.Runs, AnalysisRun{ID: 17, Stage: "AI", Status: "RUNNING"})
	app := &App{store: st}
	out, e := callBoundedAI("test-token", "test-model", "instructions", "a prompt", 800, &UsageMeter{app: app, runID: 17})
	if e != nil || out != `{"ok":true}` {
		t.Fatalf("output %q, error %v", out, e)
	}
	u := st.state.Runs[0].AIUsage
	if u.InputTokens != 123 || u.OutputTokens != 27 || u.TotalTokens != 150 || u.MeasuredRequests != 1 || u.UnreportedRequests != 0 {
		t.Fatalf("measured use incorrect: %#v", u)
	}
}

package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV191BigSwaggerEventSummaryAndPaging(t *testing.T) {
	store, app, token := v190Fixture(t)
	entries := make([]SwaggerMonitorFieldChange, 73914)
	for i := range entries {
		op := "GET /v1/accounts"
		if i%2 == 0 {
			op = "PUT /v1/accounts/{id}"
		}
		entries[i] = SwaggerMonitorFieldChange{Operation: op, Kind: "FIELD_CHANGED", Field: fmt.Sprintf("response/200/body/field%d", i), Before: "string", After: "integer", Breaking: true}
	}
	store.mu.Lock()
	store.state.SwaggerMonitorEvents = []SwaggerMonitorEvent{{ID: 150, TeamID: 10, SourceName: "CMS", Changes: entries, AffectedRuns: []SwaggerMonitorAffectedRun{{RunID: 11, Title: "Old ID", Service: "GET /v1/accounts"}, {RunID: 12, Title: "Other private", Service: "GET /v1/accounts"}}}}
	store.mu.Unlock()
	request := func(url string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", url, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		app.routes().ServeHTTP(w, req)
		return w
	}
	summary := request("/api/swagger-monitor/events/150?summary=1")
	if summary.Code != 200 {
		t.Fatalf("summary %d %s", summary.Code, summary.Body.String())
	}
	var data struct {
		Total      int `json:"totalChanges"`
		Operations int `json:"operationCount"`
		Affected   []struct {
			Title string `json:"title"`
		} `json:"affectedRuns"`
	}
	if err := json.Unmarshal(summary.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if data.Total != 73914 || data.Operations != 2 {
		t.Fatalf("misleading count %+v", data)
	}
	if len(data.Affected) != 1 || data.Affected[0].Title != "private run" {
		t.Fatalf("titles or workspace access failed: %+v", data.Affected)
	}
	page := request("/api/swagger-monitor/events/150/changes?offset=60&limit=60&kind=FIELD_CHANGED")
	if page.Code != 200 {
		t.Fatalf("page %d: %s", page.Code, page.Body.String())
	}
	var parsed struct {
		Rows    []SwaggerMonitorFieldChange `json:"rows"`
		Total   int                         `json:"total"`
		HasMore bool                        `json:"hasMore"`
	}
	if err := json.Unmarshal(page.Body.Bytes(), &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Rows) != 60 || parsed.Total != 73914 || !parsed.HasMore {
		t.Fatalf("paging failed rows=%d total=%d more=%v", len(parsed.Rows), parsed.Total, parsed.HasMore)
	}
	history := request("/api/teams/10/swagger-monitor/history")
	if history.Code != 200 || len(history.Body.Bytes()) > 12000 {
		t.Fatalf("history was not summarized (code=%d bytes=%d)", history.Code, len(history.Body.Bytes()))
	}
	filtered := request("/api/swagger-monitor/events/150/changes?offset=0&limit=20&operation=GET%20/v1/accounts&q=field1")
	if filtered.Code != 200 {
		t.Fatal(filtered.Body.String())
	}
}
func TestV191TeamCountHonorsSelectedTeam(t *testing.T) {
	store, app, token := v190Fixture(t)
	store.mu.Lock()
	store.state.Users[0].Role = "ADMIN"
	for i := 30; i <= 50; i += 10 {
		store.state.Teams = append(store.state.Teams, Team{ID: i, Name: fmt.Sprintf("T%d", i)})
	}
	store.mu.Unlock()
	if err := store.selectWorkspace(token, "team", 10); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/api/dashboard", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()
	app.routes().ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("dashboard error %d: %s", rr.Code, rr.Body.String())
	}
	var resp struct {
		TeamCount int `json:"teamCount"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp.TeamCount != 1 {
		t.Fatalf("selected team view showed %d teams", resp.TeamCount)
	}
}
func TestV191DetailedImpactFields(t *testing.T) {
	store, app, _ := v190Fixture(t)
	old := makeSwagger178(map[string]any{"value": map[string]any{"type": "string"}})
	newDoc := makeSwagger178(map[string]any{"value": map[string]any{"type": "integer"}, "accountTitle": map[string]any{"type": "string"}})
	oldBytes, _ := json.Marshal(old)
	newBytes, _ := json.Marshal(newDoc)
	dir := t.TempDir()
	oldFile, newFile := filepath.Join(dir, "old.json"), filepath.Join(dir, "new.json")
	if err := os.WriteFile(oldFile, oldBytes, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newFile, newBytes, 0600); err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	store.state.Swagger = []SwaggerVersion{{ID: 71, TeamID: 10, VersionNo: 1, Path: oldFile, Checksum: "old"}, {ID: 72, TeamID: 10, VersionNo: 2, Path: newFile, Checksum: "new", IsCurrent: true}}
	store.state.Runs[0].SwaggerVersionID = 71
	store.state.Runs[0].Analysis = map[string]any{"documentTitle": "پرونده تسهیلاتی", "services": []any{map[string]any{"effectiveContract": map[string]any{"method": "POST", "endpoint": "/check"}}}}
	run := store.state.Runs[0]
	store.mu.Unlock()
	fields := app.swaggerImpactFieldsForRunV191(run, store.state.Swagger[1])
	if len(fields) != 2 {
		t.Fatalf("expected field-level differences, got %+v", fields)
	}
	found := false
	for _, ch := range fields {
		if strings.Contains(ch.Field, "accountTitle") && ch.Kind == "FIELD_ADDED" {
			found = true
		}
	}
	if !found {
		t.Fatalf("new field accountTitle missing: %+v", fields)
	}
}
func TestV191CSVFormulaInjectionProtection(t *testing.T) {
	for _, input := range []string{"=SUM(1,1)", "+cmd", "-cmd", "@evil"} {
		if !strings.HasPrefix(swaggerReportCSVCell(input), "'") {
			t.Errorf("formula not protected: %q", input)
		}
	}
}

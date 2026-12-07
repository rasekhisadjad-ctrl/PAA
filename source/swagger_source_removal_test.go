package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestSwaggerSourceRemovalPreservesHistory(t *testing.T) {
	s, app, token := v190Fixture(t)
	s.state.SwaggerMonitorSources = []SwaggerMonitorSource{{ID: 80, TeamID: 10, Name: "CMS", Enabled: true, NextCheck: "now", EncToken: "placeholder"}}
	s.state.SwaggerMonitorEvents = []SwaggerMonitorEvent{{ID: 81, TeamID: 10, SourceID: 80}}
	s.state.Swagger = []SwaggerVersion{{ID: 82, TeamID: 10, IsCurrent: true}}
	do := func(method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		app.routes().ServeHTTP(w, req)
		return w
	}
	hasPermission := func(want bool) {
		t.Helper()
		w := do("GET", "/api/swagger-monitor")
		var response []struct{ CanDelete *bool }
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || len(response) != 1 || response[0].CanDelete == nil || *response[0].CanDelete != want {
			t.Fatalf("permission missing or incorrect: %s", w.Body.String())
		}
	}
	hasPermission(false)
	path := "/api/teams/10/swagger-monitor/80"
	if w := do("DELETE", path); w.Code != 403 {
		t.Fatalf("member delete status %d", w.Code)
	}
	s.state.Members[0].Role = "OWNER"
	hasPermission(true)
	for i := 0; i < 2; i++ {
		if w := do("DELETE", path); w.Code != 200 {
			t.Fatalf("owner delete: %d %s", w.Code, w.Body.String())
		}
	}
	blob, ok, err := s.sqliteReadState()
	var state State
	if !ok || err != nil || json.Unmarshal(blob, &state) != nil {
		t.Fatal("state not persisted")
	}
	src := state.SwaggerMonitorSources[0]
	if !src.Archived || src.Enabled || src.EncToken != "" || src.NextCheck != "" || len(state.Swagger) != 1 || len(state.SwaggerMonitorEvents) != 1 {
		t.Fatalf("source or history incorrect: %+v", src)
	}
	if w := do("GET", "/api/swagger-monitor"); w.Body.String() != "[]\n" {
		t.Fatalf("removed source still visible: %s", w.Body.String())
	}
}

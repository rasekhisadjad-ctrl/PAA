package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestAlignedRecordPresentation(t *testing.T) {
	for file, markers := range map[string][]string{
		"web/processing-time.js": {"return faDigits(", "paaProcessingPaint"},
		"web/record_layout.css":  {"--app-latin-font", "PAA Vazirmatn", "text-align: center", "vertical-align: middle", ".paa-history-grid", "@container"},
		"web/app.js":             {"function paaBusinessAnalysisHistory", "paa-history-record", "data-paa-history-progress"},
	} {
		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, marker := range markers {
			if !strings.Contains(string(body), marker) {
				t.Errorf("%s missing %q", file, marker)
			}
		}
	}
}

func TestSwaggerBellDismissal(t *testing.T) {
	s, app, personal := v190Fixture(t)
	s.mu.Lock()
	other := s.createSessionLocked(2)
	team := s.createSessionLocked(1)
	s.state.SwaggerMonitorEvents = []SwaggerMonitorEvent{
		{ID: 51, TeamID: 10, Kind: swaggerUnavailableEvent},
		{ID: 52, TeamID: 10},
		{ID: 53, TeamID: 20, Kind: swaggerUnavailableEvent},
		{ID: 54, TeamID: 10, Kind: swaggerRecoveredEvent},
	}
	s.mu.Unlock()
	if err := s.selectWorkspace(team, "team", 10); err != nil {
		t.Fatal(err)
	}
	clear := func(token, payload string, want int) {
		t.Helper()
		code, body := dsReq(t, app, "POST", "/api/swagger-monitor/notifications/clear", token, payload)
		if code != want {
			t.Fatalf("clear: got %d want %d: %s", code, want, body)
		}
	}
	list := func(token string) map[int]bool {
		t.Helper()
		code, body := dsReq(t, app, "GET", "/api/swagger-monitor/events?grouped=1&full=1", token, "")
		if code != 200 {
			t.Fatalf("list: %d %s", code, body)
		}
		var rows []struct {
			ID            int  `json:"id"`
			BellDismissed bool `json:"bellDismissed"`
		}
		if err := json.Unmarshal(body, &rows); err != nil {
			t.Fatal(err)
		}
		result := map[int]bool{}
		for _, row := range rows {
			result[row.ID] = row.BellDismissed
		}
		return result
	}
	clear(personal, `{"kind":"availability","throughId":51}`, 200)
	clear(personal, `{"kind":"availability","throughId":51}`, 200)
	if got := list(personal); len(got) != 3 || !got[51] || got[52] || got[54] {
		t.Fatalf("personal bell: %v", got)
	}
	if got := list(team); len(got) != 3 || got[51] {
		t.Fatalf("team bell: %v", got)
	}
	if got := list(other); len(got) != 3 || got[51] {
		t.Fatalf("other bell: %v", got)
	}
	clear(personal, `{"kind":"changes","throughId":52}`, 200)
	clear(personal, `{"kind":"unknown","throughId":54}`, 400)
	if got := list(personal); !got[51] || !got[52] || got[54] {
		t.Fatalf("after change clear: %v", got)
	}
	if got := s.state.SwaggerMonitorEvents; len(got) != 4 {
		t.Fatalf("shared history modified: %+v", got)
	}
	if len(s.state.SwaggerBellDismissals) != 2 {
		t.Fatalf("expected two persisted watermarks: %+v", s.state.SwaggerBellDismissals)
	}
	s.mu.RLock()
	snapshot, err := s.marshalSQLiteSnapshotLocked()
	s.mu.RUnlock()
	var restored State
	if err != nil || json.Unmarshal(snapshot, &restored) != nil || len(restored.SwaggerBellDismissals) != 2 {
		t.Fatalf("missing dismissal state in durable snapshot: %v", err)
	}
}

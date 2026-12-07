package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestApplicationListPaging(t *testing.T) {
	s, a, token := v190Fixture(t)
	for i := 0; i < 23; i++ {
		s.state.Runs = append(s.state.Runs, AnalysisRun{ID: 100 + i, TeamID: 10, UserID: 1, Status: "COMPLETED"})
	}
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/api/dashboard", 8},
		{"/api/dashboard?allRecent=1", 24},
	} {
		code, body := dsReq(t, a, "GET", tc.path, token, "")
		var result struct{ RecentRuns []struct{ ID int } }
		if code != 200 || json.Unmarshal(body, &result) != nil || len(result.RecentRuns) != tc.want || result.RecentRuns[0].ID != 122 {
			t.Fatalf("%s: %d %s", tc.path, code, body)
		}
	}
	for i := 1; i <= 165; i++ {
		s.state.SwaggerMonitorEvents = append(s.state.SwaggerMonitorEvents, SwaggerMonitorEvent{
			ID: i, TeamID: 10, Kind: swaggerUnavailableEvent,
		})
	}
	s.state.SwaggerMonitorEvents = append(s.state.SwaggerMonitorEvents, SwaggerMonitorEvent{ID: 166, TeamID: 20})
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/api/swagger-monitor/events?grouped=1", 150},
		{"/api/swagger-monitor/events?grouped=1&full=1&teamId=10", 165},
		{"/api/swagger-monitor/events?grouped=1&full=1&teamId=20", 0},
	} {
		code, body := dsReq(t, a, "GET", tc.path, token, "")
		var result []struct{ ID int }
		if code != 200 || json.Unmarshal(body, &result) != nil || len(result) != tc.want {
			t.Fatalf("notification scope %s: HTTP %d, got %d records", tc.path, code, len(result))
		}
	}
	for name, marker := range map[string]string{"web/list_pagination.js": "const paaListPageSize = 10", "web/app.js": "paa-swagger-version-history", "web/table_ux_v191.js": "paaIsAnalysisOutput"} {
		content, err := webFS.ReadFile(name)
		if err != nil || !strings.Contains(string(content), marker) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

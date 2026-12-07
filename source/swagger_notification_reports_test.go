package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestSwaggerNotificationReports(t *testing.T) {
	store, app, token := v190Fixture(t)
	start := time.Date(2025, 11, 10, 12, 0, 0, 0, time.UTC)
	store.state.SwaggerMonitorSources = []SwaggerMonitorSource{
		{ID: 51, TeamID: 10, Name: "Cards", Enabled: true},
		{ID: 52, TeamID: 10, Name: "Archived", Archived: true},
		{ID: 53, TeamID: 20, Name: "Private", Enabled: true},
		{ID: 54, TeamID: 10, Name: "Archived after recovery", Archived: true},
	}
	add := func(id, team, source int, minutes int, kind string, limited bool) {
		store.state.SwaggerMonitorEvents = append(store.state.SwaggerMonitorEvents, SwaggerMonitorEvent{
			ID: id, TeamID: team, SourceID: source, CreatedAt: start.Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339),
			Kind: kind, ComparisonRevision: swaggerComparisonRevision, ComparisonLimited: limited,
		})
	}
	add(60, 10, 51, -10, swaggerUnavailableEvent, false)
	add(62, 10, 51, 15, swaggerRecoveredEvent, false)
	add(63, 10, 51, 35, swaggerUnavailableEvent, false)
	add(64, 10, 51, 37, swaggerUnavailableEvent, false)
	add(65, 10, 51, 60, swaggerRecoveredEvent, false)
	add(66, 10, 51, 10, "", false)
	add(67, 10, 51, 20, "", true)
	add(68, 10, 51, 60, "", false)
	add(69, 10, 52, 10, swaggerUnavailableEvent, false)
	add(70, 20, 53, 10, swaggerUnavailableEvent, false)
	add(71, 10, 54, 59, swaggerUnavailableEvent, false)
	add(72, 10, 54, 65, swaggerRecoveredEvent, false)
	handler := app.routes()
	report := func(team, source, kind string, want int) []swaggerReportRow {
		t.Helper()
		params := url.Values{"teamId": {team}, "sourceId": {source}, "kind": {kind}, "from": {start.Format(time.RFC3339)}, "to": {start.Add(time.Hour).Format(time.RFC3339)}}
		r := httptest.NewRequest(http.MethodGet, "/api/swagger-monitor/reports?"+params.Encode(), nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("report: got %d, want %d: %s", w.Code, want, w.Body)
		}
		if want != 200 {
			return nil
		}
		var got struct{ Sources []swaggerReportRow }
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got.Sources
	}
	got := report("10", "", "availability", 200)
	if len(got) != 3 || got[0].Outages != 1 || got[0].Seconds != 40*60 || got[0].Restorations != 1 || !got[0].Unresolved ||
		got[1].Outages != 1 || got[1].Seconds != 0 || !got[1].Unresolved || got[2].Seconds != 60 || !got[2].Unresolved {
		t.Fatalf("unexpected availability report: %+v", got)
	}
	got = report("10", "51", "changes", 200)
	if len(got) != 1 || got[0].Updates != 1 || got[0].Limited != 1 {
		t.Fatalf("unexpected change report: %+v", got)
	}
	report("10", "53", "availability", 404)
	report("20", "", "availability", 403)
	report("10", "", "unknown", 400)
}

func TestSwaggerGroupedNotifications(t *testing.T) {
	store, app, token := v190Fixture(t)
	store.state.SwaggerMonitorEvents = []SwaggerMonitorEvent{{ID: 1, TeamID: 10}}
	for id := 2; id <= 170; id++ {
		store.state.SwaggerMonitorEvents = append(store.state.SwaggerMonitorEvents, SwaggerMonitorEvent{
			ID: id, TeamID: 10, Kind: swaggerUnavailableEvent,
		})
	}
	store.state.SwaggerMonitorEvents = append(store.state.SwaggerMonitorEvents, SwaggerMonitorEvent{ID: 171, TeamID: 20})
	r := httptest.NewRequest(http.MethodGet, "/api/swagger-monitor/events?grouped=1&teamId=10", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	app.routes().ServeHTTP(w, r)
	var events []struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &events); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || len(events) != 151 || events[0].ID != 170 || events[150].ID != 1 {
		t.Fatalf("both tabs should receive history within scope: status=%d rows=%d", w.Code, len(events))
	}
}

func TestSwaggerEnglishPresentationAssets(t *testing.T) {
	for file, snippets := range map[string][]string{
		"messages.js":      {"Swagger Availability", "Swagger Changes", "Cancelled at the user's request", "Your account is not authorized", "paaTeamLabel"},
		"assistant.js":     {"paaT(\"دستیار کاری\")", "paaProviderOption(connection)"},
		"enterprise_ui.js": {"paaT(c?.enterpriseDevVerifiedAt", "paaEnterpriseConnectionLabel"},
		"preferences.css":  {".paa-assistant-launch { left:auto", ".paa-workspace-entry,.paa-gateway)"},
	} {
		content, err := webFS.ReadFile("web/" + file)
		if err != nil {
			t.Fatal(err)
		}
		for _, snippet := range snippets {
			if !strings.Contains(string(content), snippet) {
				t.Errorf("%s lacks %q", file, snippet)
			}
		}
	}
}

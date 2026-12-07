package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSwagger179SharedEndpointOncePerBurstAndSeparateTeamEvents(t *testing.T) {
	payload := makeSwagger178(map[string]any{"value": map[string]any{"type": "string"}})
	requests := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(mustJSON178(payload))
	}))
	defer srv.Close()
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app := &App{store: store, swaggerDialOverride: (&net.Dialer{}).DialContext}
	store.mu.Lock()
	store.state.Teams = []Team{{ID: 11, Name: "CMS"}, {ID: 12, Name: "CCMS"}}
	store.state.SwaggerMonitorSources = []SwaggerMonitorSource{
		{ID: 100, TeamID: 11, Name: "Shared", URL: srv.URL, AuthMode: "NONE", TLSMode: "UNVERIFIED", Enabled: true, IntervalSeconds: 30},
		{ID: 101, TeamID: 12, Name: "Shared", URL: srv.URL, AuthMode: "NONE", TLSMode: "UNVERIFIED", Enabled: true, IntervalSeconds: 30},
	}
	store.mu.Unlock()
	for _, id := range []int{100, 101} {
		if _, err := app.swaggerMonitorFetch(id); err != nil {
			t.Fatal(err)
		}
	}
	if requests != 1 {
		t.Fatalf("shared endpoint downloaded %d times, want 1", requests)
	}
	payload = makeSwagger178(map[string]any{"value": map[string]any{"type": "integer"}})
	for _, id := range []int{100, 101} {
		if _, err := app.swaggerMonitorFetch(id); err != nil {
			t.Fatal(err)
		}
	}
	if requests != 2 {
		t.Fatalf("shared endpoint after changed source downloaded %d times, want 2", requests)
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	if len(store.state.SwaggerMonitorEvents) != 2 {
		t.Fatalf("expected event per team: %#v", store.state.SwaggerMonitorEvents)
	}
	for _, e := range store.state.SwaggerMonitorEvents {
		if len(e.SharedTeamIDs) != 2 || e.Attribution != "SHARED_SOURCE_REVIEW" || len(e.Changes) == 0 {
			t.Errorf("shared team change not labelled: %#v", e)
		}
	}
}
func TestSwagger179StartupRecheckAndLoginRespectSourceTLS(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app := &App{store: store}
	store.mu.Lock()
	store.state.Teams = []Team{{ID: 10, Name: "CMS"}, {ID: 20, Name: "BCP"}}
	store.state.Members = []TeamMember{{ID: 7, TeamID: 10, UserID: 9, Role: "MEMBER"}}
	store.state.SwaggerMonitorSources = []SwaggerMonitorSource{
		{ID: 11, TeamID: 10, URL: "https://cms.tps.ir/CMS/rest/v3/api-docs", TLSMode: "UNVERIFIED", AuthMode: "NONE", Enabled: true, IntervalSeconds: 3600, LastChecked: time.Now().Add(-time.Hour).Format(time.RFC3339Nano), NextCheck: time.Now().Add(time.Hour).Format(time.RFC3339Nano)},
		{ID: 12, TeamID: 20, URL: "https://some.tps.ir/v3/api-docs", TLSMode: "SYSTEM", AuthMode: "BEARER", Enabled: true, IntervalSeconds: 3600, NextCheck: time.Now().Add(time.Hour).Format(time.RFC3339Nano)},
	}
	store.mu.Unlock()
	app.swaggerMonitorLoginRecheck(9, "ANALYST")
	store.mu.RLock()
	first := store.state.SwaggerMonitorSources[0]
	second := store.state.SwaggerMonitorSources[1]
	store.mu.RUnlock()
	dt1, _ := time.Parse(time.RFC3339Nano, first.NextCheck)
	dt2, _ := time.Parse(time.RFC3339Nano, second.NextCheck)
	if dt1.After(time.Now().Add(10*time.Second)) || !dt2.After(time.Now().Add(30*time.Minute)) {
		t.Fatal("login recheck rescheduled wrong teams")
	}
	app.swaggerMonitorStartupRecheck()
	store.mu.RLock()
	defer store.mu.RUnlock()
	for _, s := range store.state.SwaggerMonitorSources {
		when, _ := time.Parse(time.RFC3339Nano, s.NextCheck)
		if when.After(time.Now().Add(20 * time.Second)) {
			t.Errorf("startup did not schedule immediate check: %v", s)
		}
	}
	if store.state.SwaggerMonitorSources[0].TLSMode != "UNVERIFIED" || store.state.SwaggerMonitorSources[1].TLSMode != "SYSTEM" {
		t.Fatal("startup must never change TLS settings")
	}
}
func TestSwagger179TeamHintExactIdentifierNotSubstring(t *testing.T) {
	doc := makeSwagger178(map[string]any{"value": map[string]any{"type": "string"}})
	ops := anyMap(anyMap(doc["paths"])["/check"])
	op := anyMap(ops["post"])
	op["tags"] = []any{"cms-jobs-controller"}
	teamList := []Team{{ID: 11, Name: "CMS", TitleFa: "سی‌ام‌اس"}, {ID: 12, Name: "CCMS", TitleFa: "سی‌سی‌ام‌اس"}}
	changes := []SwaggerMonitorFieldChange{{Operation: "POST /check", Kind: "FIELD_CHANGED"}}
	got := swaggerAnnotateTeamHints(changes, doc, nil, teamList, []int{11, 12})
	if got[0].TeamHint != "سی‌ام‌اس" {
		t.Fatalf("wrong team match: %#v", got)
	}
	op["tags"] = []any{"ccms-controller"}
	got = swaggerAnnotateTeamHints(changes, doc, nil, teamList, []int{11, 12})
	if got[0].TeamHint != "سی‌سی‌ام‌اس" {
		t.Fatalf("substring falsely matches CMS: %#v", got)
	}
}

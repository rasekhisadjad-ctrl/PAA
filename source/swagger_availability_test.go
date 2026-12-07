package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSwaggerOutagePersistsOnceUntilRecovery(t *testing.T) {
	var unavailable atomic.Bool
	doc := mustJSON178(makeSwagger178(map[string]any{"value": map[string]any{"type": "string"}}))
	remote := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if unavailable.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(doc)
	}))
	defer remote.Close()
	root := t.TempDir()
	store, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	store.state.Teams = append(store.state.Teams, Team{ID: 1, Name: "CMS", TitleFa: "تیم کارت"})
	store.state.SwaggerMonitorSources = append(store.state.SwaggerMonitorSources,
		SwaggerMonitorSource{ID: 2, TeamID: 1, Name: "CMS", URL: remote.URL, AuthMode: "NONE", TLSMode: "UNVERIFIED", IntervalSeconds: 900, Enabled: true})
	app := &App{store: store, root: root, swaggerDialOverride: (&net.Dialer{}).DialContext}
	check := func(failed bool) {
		t.Helper()
		before := time.Now()
		_, err := app.swaggerMonitorFetch(2)
		if (err != nil) != failed {
			t.Fatalf("want failed=%v, got %v", failed, err)
		}
		delay := 900 * time.Second
		if failed {
			delay = time.Minute
		}
		next, parseErr := time.Parse(time.RFC3339Nano, app.store.state.SwaggerMonitorSources[0].NextCheck)
		if parseErr != nil || next.Sub(before) < delay || next.Sub(time.Now()) > delay {
			t.Fatalf("next check %s with delay %v, error %v", next, delay, parseErr)
		}
	}
	check(false)
	unavailable.Store(true)
	check(true)
	check(true)
	if got := store.state.SwaggerMonitorEvents; len(got) != 1 || got[0].Kind != swaggerUnavailableEvent {
		t.Fatalf("want one outage: %+v", got)
	}
	bell := httptest.NewRecorder()
	app.swaggerMonitorEvents(bell, httptest.NewRequest(http.MethodGet, "/", nil), &User{ID: 9, Role: "ADMIN"})
	if body := bell.Body.String(); !strings.Contains(body, "تیم کارت") || !strings.Contains(body, swaggerUnavailableEvent) || !strings.Contains(body, `"read":false`) {
		t.Fatalf("event unavailable in bell: %s", body)
	}
	otherWorkspace := httptest.NewRecorder()
	app.swaggerMonitorEvents(otherWorkspace, httptest.NewRequest(http.MethodGet, "/", nil), &User{ID: 9, Role: "ADMIN", WorkspaceMode: "team", WorkspaceTeamID: 77})
	if strings.Contains(otherWorkspace.Body.String(), swaggerUnavailableEvent) {
		t.Fatal("outage exposed in a different team workspace")
	}
	reopened, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reopened.state.SwaggerMonitorSources[0].Unavailable || len(reopened.state.SwaggerMonitorEvents) != 1 {
		t.Fatal("outage not persisted")
	}
	app.store = reopened
	check(true)
	unavailable.Store(false)
	check(false)
	check(false)
	recovered := reopened.state.SwaggerMonitorEvents
	if len(recovered) != 2 || recovered[1].Kind != swaggerRecoveredEvent {
		t.Fatalf("want one recovery: %+v", recovered)
	}
	unavailable.Store(true)
	check(true)
	got := reopened.state.SwaggerMonitorEvents
	if len(got) != 3 || got[0].ID == got[2].ID || got[2].Kind != swaggerUnavailableEvent {
		t.Fatalf("a distinct outage should alert again: %+v", got)
	}
	history := httptest.NewRecorder()
	app.swaggerMonitorEvents(history, httptest.NewRequest(http.MethodGet, "/", nil), &User{ID: 9, Role: "ADMIN"})
	body := history.Body.String()
	if strings.Count(body, swaggerUnavailableEvent) != 2 || strings.Count(body, swaggerRecoveredEvent) != 1 ||
		strings.Index(body, swaggerUnavailableEvent) > strings.Index(body, swaggerRecoveredEvent) ||
		strings.Index(body, swaggerRecoveredEvent) > strings.LastIndex(body, swaggerUnavailableEvent) {
		t.Fatalf("notification history must preserve every transition, newest first: %s", body)
	}

}

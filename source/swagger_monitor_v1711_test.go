package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// All teams can save an unauthenticated HTTP contract URL without any
// per-team feature flag or acknowledgement checkbox.
func TestSwagger1711SaveHTTPGenericForMultipleTeamsWithoutConsent(t *testing.T) {
	root := t.TempDir()
	store, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	store.state.Teams = append(store.state.Teams, Team{ID: 21, Name: "team-one"}, Team{ID: 22, Name: "team-two"})
	store.mu.Unlock()
	app := &App{store: store, root: root}
	admin := &User{ID: 100, Role: "ADMIN"}
	for _, team := range []string{"21", "22"} {
		payload := map[string]any{
			"name": "Source A", "url": "http://10.100.7.205:30492/v3/api-docs",
			"authMode": "NONE", "tlsMode": "SYSTEM", "enabled": true,
			"intervalSeconds": 30,
		}
		data, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/teams/"+team+"/swagger-monitor", bytes.NewReader(data))
		req.SetPathValue("id", team)
		recorder := httptest.NewRecorder()
		app.swaggerMonitorSave(recorder, req, admin)
		if recorder.Code != 200 {
			t.Fatalf("team %s save failed: %d %s", team, recorder.Code, recorder.Body.String())
		}
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	if len(store.state.SwaggerMonitorSources) != 2 {
		t.Fatalf("want 2 sources got %d", len(store.state.SwaggerMonitorSources))
	}
	for _, src := range store.state.SwaggerMonitorSources {
		if src.URL != "http://10.100.7.205:30492/v3/api-docs" || !src.Enabled || src.IntervalSeconds != 30 {
			t.Errorf("bad source: %+v", src)
		}
	}
}

func TestSwagger1711SaveHTTPWithCredentialIsRejected(t *testing.T) {
	root := t.TempDir()
	store, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	store.state.Teams = append(store.state.Teams, Team{ID: 21, Name: "team"})
	store.mu.Unlock()
	app := &App{store: store, root: root}
	req := httptest.NewRequest(http.MethodPost, "/api/teams/21/swagger-monitor", strings.NewReader(`{"name":"X","url":"http://intranet.example/v3/api-docs","authMode":"BASIC","username":"x","password":"secret","tlsMode":"SYSTEM","enabled":true,"intervalSeconds":30}`))
	req.SetPathValue("id", "21")
	rec := httptest.NewRecorder()
	app.swaggerMonitorSave(rec, req, &User{ID: 1, Role: "ADMIN"})
	if rec.Code != 400 {
		t.Fatalf("unsafe credential save was accepted: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSwagger1711DirectJSONHTTPFetcher(t *testing.T) {
	doc := makeSwagger178(map[string]any{"value": map[string]any{"type": "string"}})
	httpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v3/api-docs" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(mustJSON178(doc))
	}))
	defer httpServer.Close()
	root := t.TempDir()
	store, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	app := &App{store: store, root: root, swaggerDialOverride: func(ctx context.Context, network, address string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, httpServer.Listener.Addr().String())
	}}
	store.mu.Lock()
	store.state.Teams = append(store.state.Teams, Team{ID: 42, Name: "Any team"})
	store.state.SwaggerMonitorSources = append(store.state.SwaggerMonitorSources, SwaggerMonitorSource{ID: 30, TeamID: 42, Name: "Direct OpenAPI", URL: "http://10.100.7.205:30492/v3/api-docs", AuthMode: "NONE", TLSMode: "SYSTEM", Enabled: true, IntervalSeconds: 30})
	store.mu.Unlock()
	result, err := app.swaggerMonitorFetch(30)
	if err != nil || result["status"] != "CREATED" {
		t.Fatalf("direct fetch failed: %v %v", result, err)
	}
	result, err = app.swaggerMonitorFetch(30)
	if err != nil || result["status"] != "UNCHANGED" {
		t.Fatalf("second fetch should be unchanged: %v %v", result, err)
	}
}

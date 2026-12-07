package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSwaggerAutomaticMonitorBackgroundFetch(t *testing.T) {
	contract := []byte(`{"openapi":"3.0.1","info":{"title":"Background","version":"1"},"paths":{"/ping":{"get":{"responses":{"200":{"description":"ok"}}}}}}`)
	remote := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(contract)
	}))
	defer remote.Close()
	root := t.TempDir()
	store, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	store.state.Teams = append(store.state.Teams, Team{ID: 1, Name: "DEV"})
	store.state.SwaggerMonitorSources = append(store.state.SwaggerMonitorSources, SwaggerMonitorSource{
		ID: 17, TeamID: 1, Name: "Scheduled", URL: remote.URL,
		Enabled: true, AuthMode: "NONE", TLSMode: "UNVERIFIED", IntervalSeconds: 30,
		NextCheck: time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano),
	})
	if err := store.saveLocked(); err != nil {
		store.mu.Unlock()
		t.Fatal(err)
	}
	store.mu.Unlock()
	app := &App{store: store, root: root, swaggerDialOverride: (&net.Dialer{}).DialContext}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	loopDone := make(chan struct{})
	go func() { defer close(loopDone); app.swaggerMonitorLoop(ctx) }()
	deadline := time.After(20 * time.Second)
	poll := time.NewTicker(100 * time.Millisecond)
	defer poll.Stop()
	for {
		select {
		case <-deadline:
			t.Fatal("automatic background monitoring did not fetch due Swagger source")
		case <-poll.C:
			store.mu.RLock()
			updated := len(store.state.Swagger) == 1 && store.state.SwaggerMonitorSources[0].LastChecked != ""
			store.mu.RUnlock()
			if updated {
				cancel()
				select {
				case <-loopDone:
				case <-time.After(2 * time.Second):
					t.Fatal("background loop did not stop")
				}
				return
			}
		}
	}
}

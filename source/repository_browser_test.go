package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// Test-only server: actual routes and disposable SQLite, no provider credentials.
func TestRepositoryBrowserFixture(t *testing.T) {
	output := os.Getenv("PAA_REPOSITORY_FIXTURE")
	if output == "" {
		t.Skip("repository browser driver opt-in")
	}
	s, app, _ := v190Fixture(t)
	app.root = t.TempDir()
	secret, err := app.encryptSecret("synthetic-browser-only")
	if err != nil {
		t.Fatal(err)
	}
	hash, salt := hashPasswordV4("FixturePass123")
	s.mu.Lock()
	s.state.Users[0].PasswordHash = hash
	s.state.Users[0].Salt = salt
	s.state.Users[0].PasswordScheme = "PBKDF2"
	s.state.Users[0].FullName = "Fixture Analyst"
	s.state.Runs = nil
	s.state.AIConnections = []AIConnection{{ID: 19, UserID: 1, Mode: "API_KEY", Provider: "OPENAI", Status: "CONNECTED", Model: "meeting", EncAccess: secret}}
	if err := s.saveLocked(); err != nil {
		s.mu.Unlock()
		t.Fatal(err)
	}
	s.mu.Unlock()
	// The only allowed provider here is a loopback fixture; no real calls.
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		request := string(raw)
		var reply string
		switch {
		case strings.Contains(request, "READ-ONLY review") && strings.Contains(request, "Fixture action evidence") && strings.Contains(request, "currentStatusCounts"):
			reply = "Fixture specialist draft."
		case strings.Contains(request, "Fixture writer input") && strings.Contains(request, "currentStatusCounts"):
			reply = "Fixture turn answer."
		default:
			t.Error("unexpected browser fixture request")
			http.Error(w, "unexpected fixture request", http.StatusBadRequest)
			return
		}
		time.Sleep(300 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"status":"completed","output_text":reply,"usage":map[string]int{"input_tokens":320,"output_tokens":50}})

	}))
	defer provider.Close()
	oldURL := analysisResponsesURL
	analysisResponsesURL = provider.URL
	defer func() { analysisResponsesURL = oldURL }()
	done := make(chan struct{})
	var stop sync.Once
	routes := app.routes()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/qa/stop" && r.Method == "POST" {
			stop.Do(func() { close(done) })
			w.WriteHeader(http.StatusNoContent)
			return
		}
		routes.ServeHTTP(w, r)
	}))
	defer server.Close()
	data, err := json.Marshal(map[string]string{"url": server.URL, "email": "alpha@company.test", "password": "FixturePass123"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, data, 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Minute):
		t.Fatal("browser driver did not finish")
	}
}

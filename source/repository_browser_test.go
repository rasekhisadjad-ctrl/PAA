package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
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
	hash, salt := hashPasswordV4("FixturePass123")
	s.mu.Lock()
	s.state.Users[0].PasswordHash = hash
	s.state.Users[0].Salt = salt
	s.state.Users[0].PasswordScheme = "PBKDF2"
	s.state.Users[0].FullName = "Fixture Analyst"
	s.state.Runs = nil
	s.state.AIConnections = nil
	if err := s.saveLocked(); err != nil {
		s.mu.Unlock()
		t.Fatal(err)
	}
	s.mu.Unlock()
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
	case <-time.After(3 * time.Minute):
		t.Fatal("browser driver did not finish")
	}
}

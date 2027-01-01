package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLocalLaunchGate(t *testing.T) {
	g := newLaunchGate()
	g.stage("SQLite")
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	if get("/api/health").Code != 503 || get("/api/meetings").Code != 503 {
		t.Fatal("API available before initialization")
	}
	select {
	case <-g.visited:
		t.Fatal("health probes do not count as a browser visit")
	default:
	}
	w := get("/")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "SQLite") || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("startup progress missing")
	}
	select {
	case <-g.visited:
	default:
		t.Fatal("no browser acknowledgement")
	}
	g.ready(testApp(t, false).routes())
	if get("/api/health").Code != 200 || !strings.Contains(get("/").Body.String(), "<html") {
		t.Fatal("real routes not served")
	}
}

func TestLocalLaunchIdentity(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/wrong/api/health":
			fmt.Fprint(w, `{"app":"other","version":"`+appVersion+`","status":"ok"}`)
		case "/redirect/api/health":
			http.Redirect(w, r, "/api/health", http.StatusFound)
		case "/old/api/health":
			fmt.Fprint(w, `{"app":"Product Analysis Agent","version":"old","status":"ok"}`)
		default:
			fmt.Fprint(w, `{"app":"Product Analysis Agent","version":"`+appVersion+`","status":"ok"}`)
		}
	}))
	defer s.Close()
	if !matchingServer(s.URL) || matchingServer(s.URL+"/wrong") || matchingServer(s.URL+"/redirect") || matchingServer(s.URL+"/old") {
		t.Fatal("invalid existing instance selection")
	}
}

func TestBrowserLaunchFallback(t *testing.T) {
	seen := make(chan struct{})
	blocked := make(chan struct{})
	defer close(blocked)
	if browserAcknowledged(seen, func() bool { <-blocked; return true }, 30*time.Millisecond) {
		t.Fatal("shell hang treated as success")
	}
	if browserAcknowledged(seen, func() bool { return false }, time.Second) {
		t.Fatal("shell failure treated as success")
	}
	if browserAcknowledged(seen, func() bool { return true }, 30*time.Millisecond) {
		t.Fatal("silent browser failure treated as success")
	}
	close(seen)
	if !browserAcknowledged(seen, func() bool { return true }, time.Second) {
		t.Fatal("browser visit ignored")
	}
}

func TestLegacyMediaStaysInProfile(t *testing.T) {
	root := t.TempDir()
	dest := filepath.Join(root, "profile")
	t.Setenv("PAA_DATA_HOME", dest)
	if err := os.MkdirAll(filepath.Join(root, "data", "media"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "data", "media", "test.wav"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := preparePersistentData(root)
	if err != nil || got != dest {
		t.Fatalf("profile migration: %q %v", got, err)
	}
	for _, folder := range []string{"data", "profile"} {
		b, err := os.ReadFile(filepath.Join(root, folder, "media", "test.wav"))
		if err != nil || string(b) != "fixture" {
			t.Fatal("media missing or modified")
		}
	}
}

func TestLegacyLookupIndex(t *testing.T) {
	dir := t.TempDir()
	s := &Store{dataDir: dir, root: dir}
	path := filepath.Join(dir, "Old.json")
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	var paths legacyFileIndex
	if paths.resolve(s, path, "Old.json") != path || paths != nil {
		t.Fatal("valid path triggered a directory walk")
	}
	if paths.resolve(s, "", "missing") != "" || paths == nil || paths.resolve(s, "", "OLD.JSON") != path {
		t.Fatal("fallback index failed")
	}
}

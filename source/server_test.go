package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func testApp(t *testing.T, legacy bool) *App {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "data"), 0755); err != nil {
		t.Fatal(err)
	}
	if legacy {
		old := map[string]any{"nextId": 10, "users": []any{map[string]any{"id": 1, "email": "old@example.com", "fullName": "Old User", "role": "ADMIN", "passwordHash": "deadbeef", "salt": "abc"}}, "teams": []any{map[string]any{"id": 2, "name": "CMS", "titleFa": "CMS"}}, "businesses": []any{}, "swaggerVersions": []any{}, "sources": []any{}}
		b, _ := json.Marshal(old)
		if err := os.WriteFile(filepath.Join(root, "data", "state.json"), b, 0644); err != nil {
			t.Fatal(err)
		}
	}
	s, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	return &App{store: s, root: root}
}

func TestLegacyAccountResetFlow(t *testing.T) {
	t.Setenv("PAA_ALLOW_LEGACY_LOCAL_RESET", "1")
	a := testApp(t, true)
	h := a.routes()
	body := bytes.NewBufferString(`{"email":"old@example.com","password":"whatever123"}`)
	r := httptest.NewRequest("POST", "/api/auth/login", body)
	r.RemoteAddr = "127.0.0.1:54321"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 428 {
		t.Fatalf("expected 428, got %d: %s", w.Code, w.Body.String())
	}
	body = bytes.NewBufferString(`{"email":"old@example.com","password":"newpassword123"}`)
	r = httptest.NewRequest("POST", "/api/auth/legacy-reset", body)
	r.RemoteAddr = "127.0.0.1:54321"
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 410 {
		t.Fatalf("legacy endpoint must not reset without verified proof: %d %s", w.Code, w.Body.String())
	}
}

func TestAnalysisRequiresAIProvider(t *testing.T) {
	a := testApp(t, false)
	s := a.store
	s.mu.Lock()
	hsh, salt := hashPasswordV4("password123")
	u := User{ID: s.nextIDLocked(), Email: "u@example.com", FullName: "U", Role: "ADMIN", PasswordScheme: "PBKDF2", PasswordHash: hsh, Salt: salt, Active: true, CreatedAt: nowISO()}
	s.state.Users = append(s.state.Users, u)
	tok := s.createSessionLocked(u.ID)
	team := Team{ID: s.nextIDLocked(), Name: "T", CreatedBy: u.ID, CreatedAt: nowISO()}
	s.state.Teams = append(s.state.Teams, team)
	b := BusinessNode{ID: s.nextIDLocked(), TeamID: team.ID, Name: "B", NodeType: "SUBMENU", Status: "ACTIVE", CreatedBy: u.ID, CreatedAt: nowISO()}
	s.state.Businesses = append(s.state.Businesses, b)
	s.state.Members = append(s.state.Members, TeamMember{ID: s.nextIDLocked(), TeamID: team.ID, UserID: u.ID, Role: "OWNER"})
	sw := SwaggerVersion{ID: s.nextIDLocked(), TeamID: team.ID, VersionNo: 1, Filename: "s.json", Path: "missing", EndpointCount: 1, IsCurrent: true, CreatedAt: nowISO()}
	s.state.Swagger = append(s.state.Swagger, sw)
	src := BusinessSource{ID: s.nextIDLocked(), BusinessID: b.ID, SourceType: "API_DOC", VersionNo: 1, Filename: "a.docx", Path: "missing", IsCurrent: true, CreatedAt: nowISO()}
	s.state.Sources = append(s.state.Sources, src)
	_ = s.saveLocked()
	s.mu.Unlock()
	r := httptest.NewRequest("POST", "/api/analysis/business/"+itoa(b.ID)+"/run", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	r.RemoteAddr = "127.0.0.1:1"
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
	if !bytes.Contains(w.Body.Bytes(), []byte("AI Provider")) {
		t.Fatalf("expected AI provider message: %s", w.Body.String())
	}
}

func itoa(i int) string { b, _ := json.Marshal(i); return string(b) }

package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOriginalV1ScryptLoginMigrates(t *testing.T) {
	root := t.TempDir()
	s, _ := NewStore(root)
	s.mu.Lock()
	s.state.Users = append(s.state.Users, User{ID: 1, Email: "old@example.com", Role: "ADMIN", PasswordHash: "scrypt$MDEyMzQ1Njc4OWFiY2RlZg==$58uU5PVTKQ1KAOeayVeJMUBvqqQDJqvH4x3papGrOc0=", PasswordScheme: "SCRYPT_V1", Active: true, CreatedAt: nowISO()})
	s.state.NextID = 2
	_ = s.saveLocked()
	s.mu.Unlock()
	app := &App{store: s, root: root}
	b, _ := json.Marshal(map[string]string{"email": "old@example.com", "password": "CorrectPass123"})
	r := httptest.NewRequest("POST", "/api/auth/login", bytes.NewReader(b))
	r.RemoteAddr = "127.0.0.1:1"
	w := httptest.NewRecorder()
	app.routes().ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	u := s.userByEmailLocked("old@example.com")
	if u == nil || u.PasswordScheme != "PBKDF2" || !strings.HasPrefix(u.PasswordHash, "pbkdf2$") {
		t.Fatalf("%#v", u)
	}
}
func TestLocalRecoveryKeepsData(t *testing.T) {
	t.Setenv("PAA_ALLOW_LEGACY_LOCAL_RESET", "1")
	root := t.TempDir()
	s, _ := NewStore(root)
	h, sa := hashPasswordV4("OldPass123")
	s.mu.Lock()
	s.state.Users = append(s.state.Users, User{ID: 1, Email: "u@example.com", Role: "ADMIN", PasswordHash: h, Salt: sa, PasswordScheme: "PBKDF2", RecoveryCodeDigest: recoveryCodeDigest("fb0ba34330ac8d91d4d2d19c17809aee"), Active: true, CreatedAt: nowISO()})
	s.state.Teams = append(s.state.Teams, Team{ID: 2, Name: "CMS", CreatedAt: nowISO()})
	s.state.Businesses = append(s.state.Businesses, BusinessNode{ID: 3, TeamID: 2, Name: "B", NodeType: "MENU", Status: "ACTIVE", CreatedAt: nowISO()})
	s.state.NextID = 4
	_ = s.saveLocked()
	s.mu.Unlock()
	app := &App{store: s, root: root}
	b, _ := json.Marshal(map[string]string{"email": "u@example.com", "code": "fb0ba34330ac8d91d4d2d19c17809aee", "new_password": "NewPass123"})
	r := httptest.NewRequest("POST", "/api/auth/recovery-code", bytes.NewReader(b))
	r.RemoteAddr = "127.0.0.1:1"
	w := httptest.NewRecorder()
	app.routes().ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.state.Teams) != 1 || len(s.state.Businesses) != 1 {
		t.Fatal("data lost")
	}
}
func TestJSONCollectionsNeverNull(t *testing.T) {
	w := httptest.NewRecorder()
	jsonWrite(w, 200, map[string]any{"recentRuns": []AnalysisRun(nil), "services": []any(nil), "other": nil})
	b := w.Body.String()
	if strings.Contains(b, `"recentRuns":null`) || strings.Contains(b, `"services":null`) {
		t.Fatal(b)
	}
	if !strings.Contains(b, `"other":null`) {
		t.Fatal(b)
	}
}
func TestLegacySwaggerRepair(t *testing.T) {
	root := t.TempDir()
	s, _ := NewStore(root)
	p := filepath.Join(root, "swagger.json")
	_ = os.WriteFile(p, []byte(`{"openapi":"3.0.1","paths":{"/a":{"get":{"responses":{"200":{"description":"ok"}}}}}}`), 0644)
	s.mu.Lock()
	s.state.Teams = append(s.state.Teams, Team{ID: 1, Name: "T", CreatedAt: nowISO()})
	s.state.Swagger = append(s.state.Swagger, SwaggerVersion{ID: 2, TeamID: 1, VersionNo: 1, Filename: "swagger.json", Path: p, EndpointCount: 0, CreatedAt: nowISO()})
	s.repairSwaggerStateLocked()
	c := s.currentSwaggerLocked(1)
	s.mu.Unlock()
	if c == nil || c.EndpointCount != 1 || !c.IsCurrent {
		t.Fatalf("%#v", c)
	}
}

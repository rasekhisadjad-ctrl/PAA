package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdminPasswordResetSessionScope(t *testing.T) {
	s, a, adminToken := v190Fixture(t)
	s.mu.Lock()
	s.state.Users[0].Role = "ADMIN"
	adminSecondToken := s.createSessionLocked(1)
	targetToken := s.createSessionLocked(2)
	s.mu.Unlock()
	handler := a.routes()

	send := func(method, path, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	const password = "test-new-password"
	reset := func(target int, requiresLogin bool) {
		t.Helper()
		path := fmt.Sprintf("/api/admin/users/%d/reset-password", target)
		w := send(http.MethodPost, path, adminToken, `{"password":"`+password+`"}`)
		var result struct {
			OK            bool
			RequiresLogin *bool
		}
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil ||
			!result.OK || result.RequiresLogin == nil || *result.RequiresLogin != requiresLogin {
			t.Fatalf("reset %d: HTTP %d %s", target, w.Code, w.Body)
		}
	}
	reset(2, false)
	if w := send(http.MethodGet, "/api/admin/users", adminToken, ""); w.Code != http.StatusOK {
		t.Fatalf("administrator lost access after resetting another account: %d", w.Code)
	}
	if _, ok := s.authenticateWorkspaceToken(targetToken, false); ok {
		t.Fatal("password reset did not revoke the target's session")
	}
	reset(1, true)
	for _, token := range []string{adminToken, adminSecondToken} {
		if w := send(http.MethodGet, "/api/admin/users", token, ""); w.Code != http.StatusUnauthorized {
			t.Fatalf("previous administrator session should be revoked: %d", w.Code)
		}
	}
	if w := send(http.MethodPost, "/api/auth/login", "", `{"email":"alpha@company.test","password":"`+password+`"}`); w.Code != http.StatusOK {
		t.Fatalf("new password failed at login: HTTP %d %s", w.Code, w.Body)
	}
}

func TestAdminPasswordResetSaveFailure(t *testing.T) {
	s := &Store{dataDir: filepath.Join(t.TempDir(), "missing")}
	s.state.Users = []User{{ID: 1, Role: "ADMIN", Active: true, PasswordHash: "old", RecoveryCodeDigest: "previous"}}
	previous := s.state.Users[0]
	token := "admin-fixture-session"
	s.state.Sessions = []Session{{UserID: 1, Token: token}}
	a := &App{store: s}
	r := httptest.NewRequest(http.MethodPost, "/api/admin/users/1/reset-password", strings.NewReader(`{"password":"test-new-password"}`))
	r.SetPathValue("id", "1")
	w := httptest.NewRecorder()
	a.handleAdminUserResetPassword(w, r, &previous)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("failing save should return HTTP 500, got %d %s", w.Code, w.Body)
	}
	current := s.state.Users[0]
	if current.PasswordHash != previous.PasswordHash || current.PasswordScheme != previous.PasswordScheme ||
		current.RecoveryCodeDigest != previous.RecoveryCodeDigest || len(s.state.Sessions) != 1 || s.state.Sessions[0].Token != token {
		t.Fatal("failed save changed authentication state")
	}
}

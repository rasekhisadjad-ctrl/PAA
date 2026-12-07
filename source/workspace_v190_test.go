package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func v190Fixture(t *testing.T) (*Store, *App, string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("PAA_DATA_HOME", filepath.Join(root, "persist"))
	t.Setenv("PAA_SQLITE", "1")
	s, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.state.Users = []User{{ID: 1, Email: "alpha@company.test", Role: "ANALYST", Active: true}, {ID: 2, Email: "beta@company.test", Role: "ANALYST", Active: true}}
	s.state.Teams = []Team{{ID: 10, Name: "CMS"}, {ID: 20, Name: "BCP"}}
	s.state.Members = []TeamMember{{ID: 1, TeamID: 10, UserID: 1, Role: "MEMBER"}, {ID: 2, TeamID: 10, UserID: 2, Role: "MEMBER"}}
	s.state.Runs = []AnalysisRun{{ID: 11, UserID: 1, TeamID: 10, Status: "COMPLETED", WorkspaceMode: "personal", Analysis: map[string]any{"documentTitle": "private run"}}, {ID: 12, UserID: 2, TeamID: 10, Status: "COMPLETED", WorkspaceMode: "team", Analysis: map[string]any{"documentTitle": "team run"}}, {ID: 13, UserID: 2, TeamID: 20, Status: "COMPLETED", WorkspaceMode: "personal"}}
	s.state.AIConnections = []AIConnection{{ID: 17, UserID: 1, EncAccess: "CONFIDENTIAL-AI-SECRET"}}
	s.state.NextID = 50
	token := s.createSessionLocked(1)
	if err := s.saveLocked(); err != nil {
		t.Fatal(err)
	}
	s.mu.Unlock()
	a := &App{store: s}
	t.Cleanup(func() {
		if a.assistant != nil {
			a.assistant.db.close()
		}
		s.sqlite.close()
	})
	return s, a, token
}
func TestV192WorkspacesAndNoIdleLogout(t *testing.T) {
	s, a, token := v190Fixture(t)
	u, ok := s.authenticateWorkspaceToken(token, false)
	if !ok || u.WorkspaceMode != "personal" {
		t.Fatalf("default scope: %#v %v", u, ok)
	}
	if a.workspaceRunAllowed(u, s.state.Runs[1]) {
		t.Fatal("team run leaked into personal workspace")
	}
	if err := s.selectWorkspace(token, "team", 20); err == nil {
		t.Fatal("unauthorized team selection")
	}
	if err := s.selectWorkspace(token, "team", 10); err != nil {
		t.Fatal(err)
	}
	u, ok = s.authenticateWorkspaceToken(token, false)
	if !ok || u.WorkspaceMode != "team" || !a.workspaceRunAllowed(u, s.state.Runs[1]) || a.workspaceRunAllowed(u, s.state.Runs[0]) {
		t.Fatal("team workspace not isolated")
	}
	req := httptest.NewRequest("GET", "/api/analysis/11", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()
	_, ok = a.requireUser(rr, req)
	if ok || rr.Code != 404 {
		t.Fatalf("private analysis accessible in team: %d", rr.Code)
	}
	s.mu.Lock()
	for i := range s.state.Sessions {
		if s.state.Sessions[i].Token == token {
			s.state.Sessions[i].LastActivityAt = time.Now().Add(-12 * time.Minute).UTC().Format(time.RFC3339)
			s.state.Sessions[i].ExpiresAt = time.Now().Add(2 * time.Minute).UTC().Format(time.RFC3339)
		}
	}
	s.mu.Unlock()
	if _, ok = s.authenticateWorkspaceToken(token, false); !ok {
		t.Fatal("idle session must remain valid until explicit logout")
	}
	s.mu.Lock()
	s.state.Runs[0].Status = "RUNNING"
	s.mu.Unlock()
	if _, ok = s.authenticateWorkspaceToken(token, false); !ok {
		t.Fatal("active analysis should protect session")
	}
}
func TestV190ScopedBackupRestoreDoesNotExposeCredentials(t *testing.T) {
	s, a, token := v190Fixture(t)
	u, _ := s.authenticateWorkspaceToken(token, false)
	archive, count, err := a.createScopedBackup(u, "a strong password 123")
	if err != nil || count != 1 {
		t.Fatalf("export: count=%d err=%v", count, err)
	}
	if bytes.Contains(archive, []byte("CONFIDENTIAL-AI-SECRET")) {
		t.Fatal("credential leaked")
	}
	plain, err := decryptScope("a strong password 123", archive)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain), "CONFIDENTIAL-AI-SECRET") {
		t.Fatal("credential leaked in payload")
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	_ = form.WriteField("password", "a strong password 123")
	part, _ := form.CreateFormFile("file", "my.paaworkspace")
	_, _ = part.Write(archive)
	_ = form.Close()
	req := httptest.NewRequest("POST", "/api/database/workspace-restore", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()
	a.routes().ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("restore failed %d %s", rr.Code, rr.Body.String())
	}
	var result struct {
		Restored int `json:"restored"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &result)
	if result.Restored != 1 || len(s.state.Runs) != 4 {
		t.Fatalf("bad restore: %#v count=%d", result, len(s.state.Runs))
	}
	if s.state.Runs[3].ID == 11 || s.state.Runs[3].UserID != 1 {
		t.Fatal("restored run identity invalid")
	}
	if _, err := decryptScope("wrong password", archive); err == nil {
		t.Fatal("wrong password accepted")
	}
}
func TestV190SchemaMigrationAndPersistence(t *testing.T) {
	s, _, _ := v190Fixture(t)
	if s.sqliteStatus()["schemaVersion"] != 2 {
		t.Fatal("schema version not updated")
	}
	f := filepath.Join(s.dataDir, "paa.db")
	if info, err := os.Stat(f); err != nil || info.Size() == 0 {
		t.Fatal("SQLite missing")
	}
	stmt, err := s.sqlite.prepare("SELECT workspace_mode FROM paa_analysis_runs WHERE id=12")
	if err != nil {
		t.Fatal(err)
	}
	defer stmt.close()
	ok, err := stmt.step()
	if err != nil || !ok || stmt.columnValue(0) != "team" {
		t.Fatalf("workspace projection missing: %v %v", ok, err)
	}
}

var _ http.Handler

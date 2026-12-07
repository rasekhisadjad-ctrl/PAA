package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSQLitePersistenceWorkspaceConsoleAndBackupV180(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "permanent")
	t.Setenv("PAA_DATA_HOME", home)
	t.Setenv("PAA_SQLITE", "1")
	s, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.state.Users = []User{{ID: 1, Email: "a@example.com", FullName: "تحلیلگر اول", Role: "ANALYST", Active: true}, {ID: 2, Email: "b@example.com", FullName: "تحلیلگر دوم", Role: "ANALYST", Active: true}}
	s.state.Teams = []Team{{ID: 10, Name: "CMS"}, {ID: 20, Name: "BCP"}}
	s.state.Members = []TeamMember{{ID: 30, TeamID: 10, UserID: 1, Role: "MEMBER"}}
	s.state.Runs = []AnalysisRun{{ID: 40, UserID: 1, TeamID: 10, BusinessID: 11, Status: "COMPLETED", Progress: 100}, {ID: 41, UserID: 2, TeamID: 20, BusinessID: 21, Status: "FAILED", Progress: 10}}
	err = s.saveLocked()
	s.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(home, "paa.db")); err != nil {
		t.Fatal(err)
	}
	s.sqlite.close()
	s, err = NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.sqlite.close()
	if len(s.state.Runs) != 2 {
		t.Fatalf("reloaded runs=%d", len(s.state.Runs))
	}
	a := &App{store: s}
	out, err := a.queryUserReport(&s.state.Users[0], "SELECT id, status FROM analysis_runs ORDER BY id DESC", "personal", 0)
	if err != nil {
		t.Fatal(err)
	}
	if out["count"].(int) != 1 {
		t.Fatalf("leaked other user's runs: %v", out)
	}
	if _, err = a.queryUserReport(&s.state.Users[0], "SELECT id FROM analysis_runs", "team", 20); err == nil {
		t.Fatal("team access must fail")
	}
	if _, err = a.queryUserReport(&s.state.Users[0], "DELETE FROM analysis_runs", "personal", 0); err == nil {
		t.Fatal("destructive SQL must fail")
	}
	if _, err = a.queryUserReport(&s.state.Users[0], "SELECT * FROM paa_state", "personal", 0); err == nil {
		t.Fatal("raw credential state must not be available")
	}
	if _, err = os.Stat(filepath.Join(home, "state.json")); err == nil {
		t.Fatal("legacy JSON state must not remain after successful DB import")
	}
	path, err := s.createBackup()
	if err != nil {
		t.Fatal(err)
	}
	enc, err := os.ReadFile(filepath.Join(home, "backups", path))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(enc, []byte("تحلیلگر")) || bytes.Contains(enc, []byte("COMPLETED")) {
		t.Fatal("backup is not encrypted")
	}
	zr, err := inspectBackupArchive(home, enc)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range zr.File {
		if f.Name == "database/paa.db" {
			found = true
		}
	}
	if !found {
		t.Fatal("database missing from backup")
	}
}
func TestSQLiteOldDataMigrationV180(t *testing.T) {
	root := t.TempDir()
	legacy := filepath.Join(root, "data")
	target := filepath.Join(root, "profile")
	t.Setenv("PAA_DATA_HOME", target)
	t.Setenv("PAA_SQLITE", "1")
	if err := os.MkdirAll(filepath.Join(legacy, "storage", "swagger"), 0700); err != nil {
		t.Fatal(err)
	}
	oldDoc := filepath.Join(legacy, "storage", "swagger", "api.json")
	_ = os.WriteFile(oldDoc, []byte(`{"openapi":"3.0.1"}`), 0600)
	st := State{FormatVersion: 5, NextID: 10, Users: []User{{ID: 1, Email: "first@example.com", FullName: "مهاجرت", Role: "ADMIN", Active: true}}, Swagger: []SwaggerVersion{{ID: 3, TeamID: 2, Path: oldDoc, Filename: "api.json", VersionNo: 1}}}
	b, _ := json.Marshal(st)
	_ = os.WriteFile(filepath.Join(legacy, "state.json"), b, 0600)
	_ = os.WriteFile(filepath.Join(legacy, "app-secret.bin"), []byte("secret-demo-not-real"), 0600)
	dest, err := preparePersistentData(root)
	if err != nil {
		t.Fatal(err)
	}
	if dest != target {
		t.Fatal(dest)
	}
	s, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.sqlite.close()
	if len(s.state.Users) != 1 || len(s.state.Swagger) != 1 {
		t.Fatal("data was dropped")
	}
	if !strings.HasPrefix(s.state.Swagger[0].Path, target) {
		t.Fatalf("swagger path was not migrated: %s", s.state.Swagger[0].Path)
	}
	if _, err = os.Stat(filepath.Join(target, "app-secret.bin")); err != nil {
		t.Fatal("lost encryption key")
	}
	if _, err = os.Stat(filepath.Join(legacy, "state.json")); err != nil {
		t.Fatal("source data was altered")
	}
}
func TestBackupRestoreArchiveVerificationV180(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PAA_DATA_HOME", filepath.Join(root, "data-home"))
	t.Setenv("PAA_SQLITE", "1")
	s, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.sqlite.close()
	if err := os.MkdirAll(filepath.Join(s.dataDir, "storage"), 0700); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(s.dataDir, "storage", "sample.txt"), []byte("retained artifact"), 0600)
	name, err := s.createBackup()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(s.dataDir, "backups", name))
	if err != nil {
		t.Fatal(err)
	}
	z, err := inspectBackupArchive(s.dataDir, b)
	if err != nil {
		t.Fatal(err)
	}
	var yes bool
	for _, f := range z.File {
		if f.Name == "storage/sample.txt" {
			yes = true
		}
	}
	if !yes {
		t.Fatal("assets missing")
	}
	if _, err := inspectBackupArchive(s.dataDir, []byte("wrong")); err == nil {
		t.Fatal("invalid backup was accepted")
	}
	// Ensure the plain ZIP is not accidentally returned by the encryption layer.
	if _, err := zip.NewReader(bytes.NewReader(b), int64(len(b))); err == nil {
		t.Fatal("backup must not be an unencrypted ZIP")
	}
}

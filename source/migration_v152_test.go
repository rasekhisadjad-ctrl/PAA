package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRepairLegacyCurrentSwaggerAndSource(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(filepath.Join(data, "storage"), 0755); err != nil {
		t.Fatal(err)
	}

	swPath := filepath.Join(data, "storage", "swagger.json")
	sw := `{"openapi":"3.0.1","paths":{"/x":{"get":{"responses":{"200":{"description":"ok"}}}}}}`
	if err := os.WriteFile(swPath, []byte(sw), 0644); err != nil {
		t.Fatal(err)
	}
	docPath := filepath.Join(data, "storage", "a.docx")
	if err := os.WriteFile(docPath, []byte("dummy"), 0644); err != nil {
		t.Fatal(err)
	}

	state := State{
		FormatVersion: 4, NextID: 20, HostID: "test",
		Users:      []User{{ID: 1, Email: "a@b.com", Role: "ADMIN", Active: true, PasswordScheme: "PBKDF2", PasswordHash: "x", CreatedAt: nowISO()}},
		Teams:      []Team{{ID: 2, Name: "CMS", CreatedAt: nowISO()}},
		Businesses: []BusinessNode{{ID: 3, TeamID: 2, Name: "B", NodeType: "SUBMENU", Status: "ACTIVE", CreatedAt: nowISO()}},
		Swagger:    []SwaggerVersion{{ID: 4, TeamID: 2, VersionNo: 1, Filename: "swagger.json", Path: swPath, EndpointCount: 0, IsCurrent: false, CreatedAt: nowISO()}},
		Sources:    []BusinessSource{{ID: 5, BusinessID: 3, SourceType: "API_DOC", VersionNo: 1, Filename: "a.docx", Path: docPath, IsCurrent: false, CreatedAt: nowISO()}},
	}
	b, _ := json.Marshal(state)
	if err := os.WriteFile(filepath.Join(data, "state.json"), b, 0644); err != nil {
		t.Fatal(err)
	}
	s, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	cur := s.currentSwaggerLocked(2)
	if cur == nil {
		t.Fatal("expected repaired current swagger")
	}
	if cur.EndpointCount != 1 {
		t.Fatalf("endpoint count=%d", cur.EndpointCount)
	}
	if s.currentSourceLocked(3, "API_DOC") == nil {
		t.Fatal("expected repaired current API doc")
	}
	if s.state.FormatVersion != 5 {
		t.Fatalf("formatVersion=%d", s.state.FormatVersion)
	}
}

func TestRepairAIDefault(t *testing.T) {
	s := &Store{}
	s.state = State{FormatVersion: 5, AIConnections: []AIConnection{
		{ID: 1, UserID: 7, Status: "RECONNECT_REQUIRED", IsDefault: true},
		{ID: 2, UserID: 7, Status: "CONNECTED", IsDefault: false, UpdatedAt: "2026-01-01T00:00:00Z"},
	}}
	s.repairAIStateLocked()
	if !s.state.AIConnections[1].IsDefault {
		t.Fatal("connected AI should become default")
	}
	if s.state.AIConnections[0].IsDefault {
		t.Fatal("stale AI must not remain default")
	}
}

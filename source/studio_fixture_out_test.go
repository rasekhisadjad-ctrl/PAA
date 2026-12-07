package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDSV2OptionalVisualFixture(t *testing.T) {
	dir := os.Getenv("PAA_VISUAL_FIXTURE")
	if dir == "" {
		t.Skip("visual fixture not requested")
	}
	a, u, run, _ := dsFixture(t)
	raw, _ := os.ReadFile(filepath.Join(a.store.DataDir(), "state.json"))
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "data", "state.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	files, _, e := dsBuildAllFiles(a, run, nil, u.ID)
	if e != nil {
		t.Fatal(e)
	}
	for path, b := range files {
		file := filepath.Join(dir, "dev-fixture", filepath.FromSlash(path))
		if e := os.MkdirAll(filepath.Dir(file), 0755); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(file, b, 0644); e != nil {
			t.Fatal(e)
		}
	}
	info, _ := json.Marshal(map[string]any{"login": "studio-test@example.test", "password": "testpass123", "analysisId": run.ID})
	_ = os.WriteFile(filepath.Join(dir, "fixture-info.json"), info, 0600)
}

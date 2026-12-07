package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHintAndRepositoryInputs(t *testing.T) {
	for input, want := range map[string]string{
		"owner/repo": "owner/repo", "https://github.com/owner/repo.git": "owner/repo",
		"https://github.com.evil.example/a/b": "", "https://name@github.com/a/b": "", "https://github.com/a/b/tree/main": "",
	} {
		got, _ := canonicalGitHubRepository(input)
		if got != want {
			t.Fatalf("repository %q: got %q", input, got)
		}
	}
	file := filepath.Join(t.TempDir(), "hint.md")
	if err := os.WriteFile(file, []byte("# Route\nFocus on `/card/status`."), 0600); err != nil {
		t.Fatal(err)
	}
	if err := normalizeAnalysisHint(file, "hint.md"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(file)
	if !strings.Contains(string(data), "/card/status") {
		t.Fatalf("missing hint text: %q", data)
	}
	if got := discoveryDocumentHeading("", "Code: XYZ\nعنوان مستند: مدیریت پرونده اعتباری\nRevision 3"); got != "مدیریت پرونده اعتباری" {
		t.Fatal(got)
	}
}

func TestMonitoredSwaggerEvidence(t *testing.T) {
	v2 := `{"swagger":"2.0","paths":{"/cards":{"get":{"responses":{"200":{"schema":{"type":"object","properties":{"id":{"type":"string"}}}}}}}}}`
	var before, after map[string]any
	if err := json.Unmarshal([]byte(v2), &before); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(strings.Replace(v2, `"type":"string"`, `"type":"integer"`, 1)), &after); err != nil {
		t.Fatal(err)
	}
	rows, limited := diffMonitoredSwagger(before, after)
	if len(rows) != 1 || !strings.Contains(rows[0].Field, "id") || limited {
		t.Fatalf("Swagger 2 response diff: %+v limited=%v", rows, limited)
	}
	rows, limited = diffMonitoredSwagger(before, before)
	if len(rows) > 0 || limited {
		t.Fatal("identical snapshots produced a change")
	}
}

func TestLoginSwaggerAvailabilityFreshness(t *testing.T) {
	a := testApp(t, false)
	now := time.Now()
	a.store.state.SwaggerMonitorSources = []SwaggerMonitorSource{{ID: 1, TeamID: 2, Unavailable: true, Enabled: true, LastChecked: now.Add(-time.Hour).Format(time.RFC3339Nano)}}
	e := SwaggerMonitorEvent{SourceID: 1, TeamID: 2, Kind: swaggerUnavailableEvent}
	a.swaggerMonitorLoginRecheck(1, "ADMIN")
	if a.freshSwaggerAvailabilityLocked(e) {
		t.Fatal("stale outage displayed before fresh probe")
	}
	a.store.state.SwaggerMonitorSources[0].LastChecked = time.Now().Add(time.Second).Format(time.RFC3339Nano)
	if !a.freshSwaggerAvailabilityLocked(e) {
		t.Fatal("confirmed outage hidden")
	}
	a.store.state.SwaggerMonitorSources[0].Unavailable = false
	if a.freshSwaggerAvailabilityLocked(e) {
		t.Fatal("outdated outage displayed after recovery")
	}
}

func TestLongHintFileIsStoredAndAnalysisContextIsBounded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "long.md")
	hint := strings.Repeat("سرنخ مسیر مشترک ", 850) + "\nGET /card/details\n" + strings.Repeat("جزئیات مهم ", 200)
	if err := os.WriteFile(path, []byte(hint), 0600); err != nil {
		t.Fatal(err)
	}
	if err := normalizeAnalysisHint(path, "long.md"); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil || string(saved) != strings.TrimSpace(hint) {
		t.Fatalf("file was not kept: %v", err)
	}
	focus := focusAnalysisHint(string(saved), "GET /card/details")
	if len([]rune(focus)) > 8000 || !strings.Contains(focus, "GET /card/details") {
		t.Fatal("missing or oversized scoped passage")
	}
	if got := analysisHintMessage(analysisHintInputError{"پیام فارسی", "English message"}, false); got != "پیام فارسی" {
		t.Fatal(got)
	}
}

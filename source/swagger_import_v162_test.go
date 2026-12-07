package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const minimalOpenAPI = `{"openapi":"3.0.1","paths":{"/facilityAccount":{"get":{"operationId":"find"}}}}`

func TestSwaggerImportSanitizesBrowserTrailer(t *testing.T) {
	p := filepath.Join(t.TempDir(), "swagger.json")
	if err := os.WriteFile(p, []byte(minimalOpenAPI+"\r\nChat\r\nNew Chat\r\nAITOPIA\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	changed, removed, err := swaggerImportPreflight(p)
	if err != nil || !changed || removed <= 0 {
		t.Fatalf("changed=%t removed=%d err=%v", changed, removed, err)
	}
	snap, err := parseSwaggerFile(p)
	if err != nil || len(snap.Endpoints) != 1 {
		t.Fatalf("snapshot=%+v err=%v", snap, err)
	}
	raw, _ := os.ReadFile(p)
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "Chat") {
		t.Fatal("browser text retained")
	}
}

func TestSwaggerImportValidJSONUnchanged(t *testing.T) {
	p := filepath.Join(t.TempDir(), "swagger.json")
	if err := os.WriteFile(p, []byte(minimalOpenAPI), 0600); err != nil {
		t.Fatal(err)
	}
	changed, removed, err := swaggerImportPreflight(p)
	if err != nil || changed || removed != 0 {
		t.Fatalf("changed=%t removed=%d err=%v", changed, removed, err)
	}
	raw, _ := os.ReadFile(p)
	if string(raw) != minimalOpenAPI {
		t.Fatal("valid swagger changed")
	}
}

func TestSwaggerImportRejectsTruncatedAndConcatenated(t *testing.T) {
	for _, input := range []string{`{"openapi":"3.0.1","paths":`, minimalOpenAPI + "\n" + minimalOpenAPI} {
		p := filepath.Join(t.TempDir(), "bad.json")
		if err := os.WriteFile(p, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := swaggerImportPreflight(p); err == nil {
			t.Fatal("invalid file silently accepted")
		}
	}
}
func TestSwaggerImportRejectsNonOpenAPI(t *testing.T) {
	p := filepath.Join(t.TempDir(), "other.json")
	_ = os.WriteFile(p, []byte(`{"foo":1}`), 0600)
	if _, _, err := swaggerImportPreflight(p); err == nil {
		t.Fatal("expected OpenAPI error")
	}
}

func TestSwaggerImportRealCMSFixture(t *testing.T) {
	p := "/mnt/data/swagger.txt"
	if _, err := os.Stat(p); err != nil {
		t.Skip("optional user fixture not available")
	}
	in, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(t.TempDir(), "cms.json")
	_ = os.WriteFile(tmp, in, 0600)
	changed, removed, err := swaggerImportPreflight(tmp)
	if err != nil || !changed || removed <= 0 {
		t.Fatalf("sanitized=%t removed=%d err=%v", changed, removed, err)
	}
	snap, err := parseSwaggerFile(tmp)
	if err != nil || len(snap.Endpoints) < 266 {
		t.Fatalf("endpoint count=%d err=%v", len(snap.Endpoints), err)
	}
}

func TestSwaggerImportWrongFileExtensionsAndSameContent(t *testing.T) {
	original, err := os.ReadFile("/mnt/data/swagger.txt")
	if err != nil {
		t.Skip("user fixture is not available")
	}
	for _, ext := range []string{"txt", "json5", "YAML"} {
		t.Run(ext, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "swagger."+ext)
			if err := os.WriteFile(p, original, 0600); err != nil {
				t.Fatal(err)
			}
			changed, _, err := swaggerImportPreflight(p)
			if err != nil || !changed {
				t.Fatalf("changed=%v err=%v", changed, err)
			}
			snapshot, err := parseSwaggerFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if snapshot.OpenAPIVersion != "3.0.1" || len(snapshot.Endpoints) < 266 {
				t.Fatalf("version=%s endpoints=%d", snapshot.OpenAPIVersion, len(snapshot.Endpoints))
			}
		})
	}
}

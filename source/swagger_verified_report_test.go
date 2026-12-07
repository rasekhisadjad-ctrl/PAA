package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSwaggerHistoricalSourceVerification(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{store: s}
	dir := filepath.Join(s.DataDir(), "storage", "swagger-monitor", "10", "4")
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	schema := map[string]any{"type": "object", "properties": map[string]any{"nested": map[string]any{"type": "string"}}}
	old := makeSwagger178(map[string]any{"value": schema})
	newer := makeSwagger178(map[string]any{})
	emptySchema := anyMap(anyMap(anyMap(newer["components"])["schemas"])["Input"])
	delete(emptySchema, "required")
	emptySchema["additionalProperties"] = false
	write := func(doc map[string]any) string {
		raw, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		hash := fmt.Sprintf("%x", sha256.Sum256(raw))
		if err = os.WriteFile(filepath.Join(dir, hash+".json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
		return hash
	}
	beforeHash, afterHash := write(old), write(newer)
	s.state.Teams = []Team{{ID: 10, Name: "Test"}}
	s.state.Swagger = []SwaggerVersion{{ID: 11, TeamID: 10, Checksum: beforeHash}, {ID: 12, TeamID: 10, Checksum: afterHash}}
	legacy := SwaggerMonitorFieldChange{Operation: "PATCH /historical-only", Kind: "FIELD_REMOVED", Field: "request/body/application/json.old"}
	s.state.SwaggerMonitorEvents = []SwaggerMonitorEvent{{ID: 20, TeamID: 10, SourceID: 4, FromVersionID: 11, ToVersionID: 12, Changes: []SwaggerMonitorFieldChange{legacy}}, {ID: 21, TeamID: 10, SourceID: 5, FromVersionID: 11, ToVersionID: 12, Changes: []SwaggerMonitorFieldChange{legacy}}, {ID: 22, TeamID: 10, SourceID: 4, FromVersionID: 12, ToVersionID: 12, FromSourceChecksum: beforeHash, ToSourceChecksum: afterHash, Changes: []SwaggerMonitorFieldChange{legacy}}}
	summary := func(id int, query string) map[string]any {
		r := httptest.NewRequest("GET", "/test?"+query, nil)
		r.SetPathValue("id", fmt.Sprint(id))
		w := httptest.NewRecorder()
		a.swaggerMonitorEventSummary(w, r, &User{ID: 1, Role: "ADMIN"})
		var v map[string]any
		if w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, query := range []string{"", "includeNested=1"} {
		v := summary(20, query)
		want := float64(1)
		if query != "" {
			want = 2
		}
		if v["comparisonStatus"] != "VERIFIED" || v["verifiedTotal"] != float64(1) || v["totalChanges"] != want {
			t.Fatalf("summary %q: %#v", query, v)
		}
		operations := v["operations"].([]any)
		if len(operations) != 1 {
			t.Fatalf("operations: %#v", operations)
		}
		operation := operations[0].(map[string]any)
		if operation["operation"] != "POST /check" || operation["total"] != float64(1) || operation["verifiedTotal"] != float64(1) {
			t.Fatalf("operation card count changed with expansion: %#v", operation)
		}
	}
	if s.state.SwaggerMonitorEvents[0].Changes[0].Operation != legacy.Operation {
		t.Fatal("original evidence modified")
	}
	if v := summary(22, ""); v["comparisonStatus"] != "VERIFIED" || v["verifiedTotal"] != float64(1) {
		t.Fatalf("explicit source snapshots did not override the combined version: %#v", v)
	}
	v := summary(21, "")
	if v["comparisonStatus"] != "LEGACY_UNVERIFIED" || v["verifiedTotal"] != nil {
		t.Fatalf("missing snapshots: %#v", v)
	}
	operation := v["operations"].([]any)[0].(map[string]any)
	if operation["verifiedTotal"] != nil {
		t.Fatalf("unverified count: %#v", operation)
	}
	if err = os.WriteFile(filepath.Join(dir, afterHash+".json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	a = &App{store: s}
	v = summary(20, "")
	if v["comparisonStatus"] != "LEGACY_UNVERIFIED" || v["verifiedTotal"] != nil {
		t.Fatalf("checksum mismatch: %#v", v)
	}
}

func TestSwaggerSamePathDifferentMethods(t *testing.T) {
	old := makeSwagger178(map[string]any{"value": map[string]any{"type": "string"}})
	latest := makeSwagger178(map[string]any{"value": map[string]any{"type": "string"}})
	for _, doc := range []map[string]any{old, latest} {
		route := anyMap(anyMap(doc["paths"])["/check"])
		route["patch"] = route["post"]
		delete(route, "post")
	}
	anyMap(anyMap(latest["paths"])["/check"])["get"] = map[string]any{"responses": map[string]any{"200": map[string]any{"description": "Other method"}}}
	changes := diffSwaggerDocuments(old, latest)
	if len(changes) != 1 || changes[0].Operation != "GET /check" || changes[0].Kind != "OPERATION_ADDED" {
		t.Fatalf("separate methods were mixed: %#v", changes)
	}
}

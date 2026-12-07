package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func makeSwagger178(fields map[string]any) map[string]any {
	doc := map[string]any{}
	_ = json.Unmarshal([]byte(`{"openapi":"3.0.1","info":{"title":"Example","version":"1"},"paths":{"/check":{"post":{"requestBody":{"content":{"application/json":{"schema":{"$ref":"#/components/schemas/Input"}}}},"responses":{"200":{"description":"ok"}}}}},"components":{"schemas":{"Input":{"type":"object","required":["value"],"properties":{}}}}}`), &doc)
	schemas := anyMap(anyMap(doc["components"])["schemas"])
	anyMap(schemas["Input"])["properties"] = fields
	return doc
}
func TestSwaggerMonitorDiffNestedAndRequired(t *testing.T) {
	old := makeSwagger178(map[string]any{"value": map[string]any{"type": "string"}})
	newer := makeSwagger178(map[string]any{"value": map[string]any{"type": "integer"}, "extra": map[string]any{"type": "boolean"}})
	change := diffSwaggerDocuments(old, newer)
	if len(change) != 2 {
		t.Fatalf("want 2 field changes, got %#v", change)
	}
	found := false
	for _, item := range change {
		if strings.HasSuffix(item.Field, "value") && item.Kind == "FIELD_CHANGED" && item.Breaking {
			found = true
		}
	}
	if !found {
		t.Errorf("missing breaking field type change: %#v", change)
	}
	newer2 := makeSwagger178(map[string]any{"value": map[string]any{"type": "string"}, "extra": map[string]any{"type": "integer"}})
	if len(diffSwaggerDocuments(old, newer2)) != 1 {
		t.Error("expected new field only")
	}
}
func TestSwaggerMonitorMergeNamespace(t *testing.T) {
	a := makeSwagger178(map[string]any{"value": map[string]any{"type": "string"}})
	b := makeSwagger178(map[string]any{"value": map[string]any{"type": "integer"}})
	newPaths := map[string]any{}
	_ = json.Unmarshal([]byte(`{"/another":{"get":{"responses":{"200":{"content":{"application/json":{"schema":{"$ref":"#/components/schemas/Input"}}}}}}}}`), &newPaths)
	b["paths"] = newPaths
	merged, err := combineSwaggerContracts(map[int]map[string]any{4: a, 7: b})
	if err != nil {
		t.Fatal(err)
	}
	schemas := anyMap(anyMap(merged["components"])["schemas"])
	if schemas["source4__Input"] == nil || schemas["source7__Input"] == nil {
		t.Fatal("component definitions lost")
	}
	got := anyMap(anyMap(anyMap(anyMap(anyMap(anyMap(merged["paths"])["/another"])["get"])["responses"])["200"])["content"])["application/json"]
	if !strings.Contains(string(mustJSON178(got)), "source7__Input") {
		t.Fatalf("ref not rewritten: %#v", got)
	}
}
func mustJSON178(v any) []byte { b, _ := json.Marshal(v); return b }
func TestSwaggerMonitorMergeConflictingOperations(t *testing.T) {
	a := makeSwagger178(map[string]any{"value": map[string]any{"type": "string"}})
	b := makeSwagger178(map[string]any{"value": map[string]any{"type": "integer"}})
	// The operation reference points to distinct underlying contracts, so we
	// do not silently overwrite. The resulting schemas are kept distinct.
	merged, err := combineSwaggerContracts(map[int]map[string]any{1: a, 2: b})
	if err == nil || merged != nil {
		t.Fatalf("expected conflict, got %v", err)
	}
}
func TestSwaggerMonitorURLValidation(t *testing.T) {
	for _, u := range []string{"https://localhost/doc", "https://127.0.0.1/doc", "https://169.254.169.254/latest", "https://user:pw@docs.company.ir/openapi"} {
		if validSwaggerMonitorURL(u) == nil {
			t.Errorf("accepted unsafe URL: %s", u)
		}
	}
	if err := validSwaggerMonitorURL("https://cms.tps.ir/CMS/rest/v3/api-docs"); err != nil {
		t.Fatal(err)
	}
}
func TestSwaggerMonitorTLSIsolation(t *testing.T) {
	svr := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{}`))
	}))
	defer svr.Close()
	a := &App{swaggerDialOverride: (&net.Dialer{}).DialContext}
	secure, _ := a.monitorHTTPClient(SwaggerMonitorSource{TLSMode: "SYSTEM", AuthMode: "NONE", URL: svr.URL})
	if _, err := secure.Get(svr.URL); err == nil {
		t.Fatal("default TLS unexpectedly trusted test certificate")
	}
	allowed, _ := a.monitorHTTPClient(SwaggerMonitorSource{TLSMode: "UNVERIFIED", AuthMode: "NONE", URL: svr.URL})
	resp, err := allowed.Get(svr.URL)
	if err != nil {
		t.Fatalf("scoped exception failed: %v", err)
	}
	resp.Body.Close()
	if _, err := a.monitorHTTPClient(SwaggerMonitorSource{TLSMode: "UNVERIFIED", AuthMode: "BASIC", URL: svr.URL}); err == nil {
		t.Fatal("insecure Basic Auth must be rejected")
	}
}
func TestSwaggerMonitorFetchVersionDiffAndDedup(t *testing.T) {
	old := makeSwagger178(map[string]any{"value": map[string]any{"type": "string"}})
	newer := makeSwagger178(map[string]any{"value": map[string]any{"type": "integer"}})
	payload := old
	svr := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(mustJSON178(payload))
	}))
	defer svr.Close()
	root := t.TempDir()
	store, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	app := &App{store: store, root: root, swaggerDialOverride: (&net.Dialer{}).DialContext}
	store.mu.Lock()
	store.state.Teams = append(store.state.Teams, Team{ID: 1, Name: "CMS"})
	store.state.SwaggerMonitorSources = append(store.state.SwaggerMonitorSources, SwaggerMonitorSource{ID: 2, TeamID: 1, Name: "CMS", URL: svr.URL, AuthMode: "NONE", TLSMode: "UNVERIFIED", IntervalSeconds: 30, Enabled: true})
	_ = store.saveLocked()
	store.mu.Unlock()
	if x, err := app.swaggerMonitorFetch(2); err != nil || x["status"] != "CREATED" {
		t.Fatalf("first %v %v", x, err)
	}
	store.mu.RLock()
	if len(store.state.Swagger) != 1 {
		t.Errorf("initial swagger missing")
	}
	store.mu.RUnlock()
	payload = newer
	if x, err := app.swaggerMonitorFetch(2); err != nil || x["status"] != "CREATED" {
		t.Fatalf("updated %v %v", x, err)
	}
	if x, err := app.swaggerMonitorFetch(2); err != nil || x["status"] != "UNCHANGED" {
		t.Fatalf("repeat %v %v", x, err)
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	if len(store.state.Swagger) != 2 || len(store.state.SwaggerMonitorEvents) != 1 {
		t.Fatalf("duplicate version/event: %d, %d", len(store.state.Swagger), len(store.state.SwaggerMonitorEvents))
	}
	if len(store.state.SwaggerMonitorEvents[0].Changes) != 1 {
		t.Error("missing field level diff")
	}
	if _, err := os.Stat(store.state.Swagger[1].Path); err != nil {
		t.Fatal(err)
	}
}
func TestSwaggerMonitorRealCMSContractIfAvailable(t *testing.T) {
	path := os.Getenv("PAA_CMS_SWAGGER_FILE")
	if path == "" {
		t.Skip("real Swagger fixture not configured")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	ops := swaggerOperationMap(doc)
	if len(ops) < 200 {
		t.Errorf("expected full CMS contract; got %d", len(ops))
	}
	if len(flattenSwaggerFields(doc, ops["PUT /supportDepositProfile/{id}"])) < 5 {
		t.Error("failed to resolve real CMS request fields")
	}
}

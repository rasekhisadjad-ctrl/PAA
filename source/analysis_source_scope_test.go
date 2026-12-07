package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSwaggerOnlyScopes(t *testing.T) {
	a := Endpoint{Method: "GET", Path: "/a", Tags: []string{"cards", "customer"}}
	b := Endpoint{Method: "POST", Path: "/a", Tags: []string{"cards"}}
	c := Endpoint{Method: "GET", Path: "/c"}
	all := []Endpoint{a, b, c}
	for _, tc := range []struct {
		key   string
		count int
	}{
		{"swagger-tag:cards", 2}, {"swagger-tag:customer", 1}, {"swagger-untagged:", 1},
		{"GET /a", 1}, {"DELETE /a", 0}, {"swagger-tag:bad", 0}, {"", 0},
	} {
		if got := len(swaggerScopeOperations(all, tc.key)); got != tc.count {
			t.Errorf("%s: %d, want %d", tc.key, got, tc.count)
		}
	}
}

func TestSourceContractLabelAndTiming(t *testing.T) {
	snap, err := parseSwaggerBytes([]byte(`{"openapi":"3.0.0","paths":{"/cards/{id}":{"parameters":[{"name":"id","in":"path","x-title-fa":"شناسه کارت","schema":{"type":"string"}}],"get":{"tags":["cards"],"operationId":"readCard","parameters":[{"name":"q","in":"query","schema":{"type":"string"}}]}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	ep := snap.Endpoints[0]
	if len(ep.Request) != 2 || !asBool(anyMap(ep.Request[0]["effectiveContract"])["required"]) || asBool(anyMap(ep.Request[1]["effectiveContract"])["required"]) {
		t.Fatalf("unexpected parameters: %+v", ep.Request)
	}
	if got := docUIName(map[string]any{"sourceKind": "SWAGGER"}, nil, ep.Request[0]); got != "شناسه کارت" {
		t.Fatal(got)
	}
	svc, _ := reconcileServices([]Endpoint{ep}, snap)
	if got := analysisServiceFilename([]any{svc[0], svc[0]}, 2); got != "readCard-2" {
		t.Fatal(got)
	}
	run := AnalysisRun{StartedAt: "2026-01-10T10:00:00Z"}
	run.finishProcessing("2026-01-10T10:00:12Z")
	run.StartedAt = "2026-01-10T10:05:00Z"
	run.finishProcessing("2026-01-10T10:05:07Z")
	if got := run.processingSeconds(); got != 19 {
		t.Fatal(got)
	}
}

func TestSingleSourcePipeline(t *testing.T) {
	withMockResponses(t, func(w http.ResponseWriter, r *http.Request) {
		writeSSE(w, `{"scenarios":[],"businessRules":[],"dependencies":[]}`)
	})
	root := t.TempDir()
	st, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{store: st, root: root}
	key, err := a.encryptSecret("mock-key")
	if err != nil {
		t.Fatal(err)
	}
	sw := filepath.Join(root, "openapi.json")
	doc := filepath.Join(root, "api.txt")
	if err := os.WriteFile(sw, []byte(`{"openapi":"3.0.0","paths":{"/v1/cards":{"get":{"tags":["Cards"],"operationId":"listCards","summary":"List cards"}},"/v1/accounts":{"get":{"tags":["Accounts"],"operationId":"listAccounts","summary":"List accounts"}}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(doc, []byte("خدمت دریافت فهرست کارت‌های مشتری با این قرارداد در دسترس است.\nGET /v1/cards\nدرخواست شامل شماره مشتری است."), 0600); err != nil {
		t.Fatal(err)
	}
	st.mu.Lock()
	st.state.Swagger = append(st.state.Swagger, SwaggerVersion{ID: 1, Path: sw, Filename: "openapi.json"})
	st.state.Sources = append(st.state.Sources, BusinessSource{ID: 2, Path: doc, Filename: "api.txt"})
	st.state.AIConnections = append(st.state.AIConnections, AIConnection{ID: 3, UserID: 1, Mode: "API_KEY", Provider: "OPENAI", Model: "test-model", EncAccess: key})
	st.state.Runs = append(st.state.Runs,
		AnalysisRun{ID: 10, TeamID: 1, BusinessID: 1, UserID: 1, AIConnectionID: 3, SwaggerVersionID: 1, SelectedServiceKey: "swagger-tag:Cards", SelectedServiceTitle: "Cards", Status: "QUEUED"},
		AnalysisRun{ID: 11, TeamID: 1, BusinessID: 1, UserID: 1, AIConnectionID: 3, APIDocSourceID: 2, Status: "QUEUED"})
	st.mu.Unlock()
	for _, tc := range []struct {
		id   int
		kind string
	}{{10, "SWAGGER"}, {11, "API_DOC"}} {
		a.runAnalysis(tc.id)
		st.mu.RLock()
		run := *st.runByIDLocked(tc.id)
		st.mu.RUnlock()
		if run.Status == "FAILED" || run.DocumentationDir == "" || pstr(run.Analysis, "sourceKind") != tc.kind {
			t.Fatalf("%s execution failed: status=%s error=%s output=%s", tc.kind, run.Status, run.Error, run.DocumentationDir)
		}
		services := asSlice(run.Analysis["services"])
		if len(services) != 1 || pstr(anyMap(anyMap(services[0])["effectiveContract"]), "endpoint") != "/v1/cards" {
			t.Fatalf("%s: unexpected operations %+v", tc.kind, services)
		}
	}
}

func TestSwaggerSummaryAndResponseProjection(t *testing.T) {
	data := []byte(`{"swagger":"2.0","paths":{"/cards":{"get":{"tags":["Cards"],"responses":{"200":{"schema":{"type":"object","properties":{"resultData":{"type":"object","properties":{"itemsPerPage":{"type":"array","items":{"$ref":"#/definitions/Card"}},"totalCount":{"type":"integer"}}},"isSuccess":{"type":"boolean"}}}}}},"head":{"tags":["Cards"]}}},"definitions":{"Card":{"type":"object","properties":{"cardNumber":{"type":"string"},"nested":{"type":"object","properties":{"internalDetail":{"type":"string"}}}}}}}`)
	short, err := parseSwaggerBytesMode(data, true)
	if err != nil || len(short.Endpoints) != 2 || len(short.Endpoints[0].Response) != 0 {
		t.Fatalf("summary=%v error=%v", short, err)
	}
	preview, sections := swaggerScopePreview(short)
	if len(preview) != 2 || len(sections) != 1 || asInt(sections[0]["count"]) != 2 {
		t.Fatalf("preview=%v sections=%v", preview, sections)
	}
	full, err := parseSwaggerBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	services, _ := reconcileServices(swaggerScopeOperations(full.Endpoints, "GET /cards"), full)
	service := services[0]
	if len(asSlice(service["responseFields"])) != 7 {
		t.Fatalf("fields=%v", service["responseFields"])
	}
	projectSwaggerOnlyResponse(service)
	sample := mockResponseJSON(service, true)
	if len(asSlice(service["responseFields"])) != 6 || !strings.Contains(sample, "itemsPerPage") || !strings.Contains(sample, "totalCount") || strings.Contains(sample, "internalDetail") || strings.Contains(sample, "rsCode") || mockResponseJSON(service, false) != "" {
		t.Fatalf("unexpected projected response: %s", sample)
	}
}

func TestSwaggerWideNestedResponsePreservesSiblingFields(t *testing.T) {
	large := map[string]any{}
	for i := 0; i < maxFlattenedFields+10; i++ {
		large[fmt.Sprintf("detail%04d", i)] = map[string]any{"type": "string"}
	}
	schema := map[string]any{"type": "object", "properties": map[string]any{
		"first":    map[string]any{"type": "object", "properties": large},
		"status":   map[string]any{"type": "integer"},
		"internal": map[string]any{"type": "string", "writeOnly": true},
	}}
	service := map[string]any{"responseFields": flattenSchemaFields(schema, nil, "", false)}
	projectSwaggerOnlyResponse(service)
	fields := asSlice(service["responseFields"])
	if len(fields) != 2 || pstr(anyMap(fields[1]), "technicalName") != "status" || !asBool(anyMap(fields[0])["swaggerNestedShape"]) {
		t.Fatalf("unexpected root shape %v", fields)
	}
}

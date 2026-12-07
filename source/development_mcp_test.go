package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestDevelopmentMCPHandoff(t *testing.T) {
	token := strings.Repeat("a", 64)
	t.Setenv("PAA_DEV_MCP_TOKEN_SHA256", fmt.Sprintf("%x", sha256.Sum256([]byte(token))))
	t.Setenv("PAA_DEV_MCP_TEAM_IDS", "1")
	analysis := map[string]any{"services": []any{map[string]any{"businessName": "مشاهده زمان‌بند", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/jobs/{id}"}}}}
	s := &Store{state: State{
		Teams:      []Team{{ID: 1, Name: "OZONE", TitleFa: "اوزون"}, {ID: 2, Name: "BCP"}},
		Businesses: []BusinessNode{{ID: 3, TeamID: 1, Name: "زمان‌بند", NodeType: "USE_CASE"}, {ID: 4, TeamID: 2}},
		Runs: []AnalysisRun{
			{ID: 10, TeamID: 1, BusinessID: 3, WorkspaceMode: "team", Status: "COMPLETED", CompletedAt: "2026-11-29T23:59:59Z", Analysis: analysis},
			{ID: 11, TeamID: 2, BusinessID: 4, WorkspaceMode: "team", Status: "COMPLETED", Analysis: analysis},
			{ID: 12, TeamID: 1, BusinessID: 3, WorkspaceMode: "personal", Status: "COMPLETED", Analysis: analysis},
			{ID: 13, TeamID: 1, BusinessID: 3, WorkspaceMode: "team", Status: "AI_INTERRUPTED", Analysis: analysis},
			{ID: 14, TeamID: 1, BusinessID: 3, WorkspaceMode: "team", Status: "COMPLETED", Archived: true, Analysis: analysis},
		},
	}}
	app := &App{store: s}
	h := app.routes()
	request := func(method, key, origin string, params any) *httptest.ResponseRecorder {
		t.Helper()
		var payload []byte
		if method != "" {
			payload, _ = json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
		}
		r := httptest.NewRequest(http.MethodPost, "https://paa.test"+developmentMCPPath, bytes.NewReader(payload))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		if key != "" {
			r.Header.Set("Authorization", "Bearer "+key)
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	result := func(w *httptest.ResponseRecorder) map[string]any {
		t.Helper()
		var reply struct{ Result map[string]any }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &reply) != nil || reply.Result == nil {
			t.Fatalf("unexpected response %d %s", w.Code, w.Body.String())
		}
		return reply.Result
	}
	call := func(name string, args map[string]any) map[string]any {
		return result(request("tools/call", token, "", map[string]any{"name": name, "arguments": args}))
	}
	textContent := func(r map[string]any) map[string]any {
		t.Helper()
		var out map[string]any
		blocks := asSlice(r["content"])
		if len(blocks) != 1 || json.Unmarshal([]byte(pstr(anyMap(blocks[0]), "text")), &out) != nil {
			t.Fatalf("expected JSON content, got %#v", r)
		}
		return out
	}
	if w := request("initialize", "", "", nil); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := request("initialize", token, "https://other.test", nil); w.Code != 403 {
		t.Fatal(w.Code)
	}
	init := result(request("initialize", token, "", map[string]any{"protocolVersion": developmentMCPProtocol}))
	if init["protocolVersion"] != developmentMCPProtocol {
		t.Fatal(init)
	}
	if tools := result(request("tools/list", token, "", nil)); len(asSlice(tools["tools"])) != 5 {
		t.Fatal(tools)
	}
	rows := asSlice(textContent(call("paa_list_completed_analyses", nil))["analyses"])
	if len(rows) != 1 || asInt(anyMap(rows[0])["runId"]) != 10 {
		t.Fatal(rows)
	}
	for _, id := range []int{11, 12, 13, 14, 99} {
		if r := call("paa_list_analysis_files", map[string]any{"runId": id}); r["isError"] != true {
			t.Fatal(r)
		}
	}
	manifest := textContent(call("paa_list_analysis_files", map[string]any{"runId": 10}))
	revision := pstr(manifest, "revision")
	if len(revision) != 64 || len(asSlice(manifest["files"])) != 2 {
		t.Fatal(manifest)
	}
	args := map[string]any{"runId": 10, "revision": revision, "filename": "01-service.md"}
	file := call("paa_read_analysis_file", args)
	blocks := asSlice(file["content"])
	if len(blocks) != 1 {
		t.Fatal(file)
	}
	resource := anyMap(anyMap(blocks[0])["resource"])
	if resource["mimeType"] != "text/markdown" || !strings.Contains(pstr(resource, "text"), "GET /jobs/{id}") {
		t.Fatal(file)
	}
	args["filename"] = "../anything.md"
	if r := call("paa_read_analysis_file", args); r["isError"] != true {
		t.Fatal(r)
	}
	args["filename"] = "01-service.md"
	s.mu.Lock()
	analysis["testRevisionChange"] = true
	s.mu.Unlock()
	if r := call("paa_read_analysis_file", args); r["isError"] != true {
		t.Fatal(r)
	}
	filter := func(args map[string]any) []any {
		return asSlice(textContent(call("paa_search_analyses", args))["analyses"])
	}
	if rows := filter(map[string]any{"teamName": "OZoNe", "useCaseName": "زمان بند", "nodeType": "use_case", "completedFrom": "2026-11-29", "completedTo": "2026-11-29", "limit": 1}); len(rows) != 1 {
		t.Fatal(rows)
	}
	if rows := filter(map[string]any{"status": "AI_INTERRUPTED", "workspace": "team"}); len(rows) != 1 || asInt(anyMap(rows[0])["runId"]) != 13 {
		t.Fatal(rows)
	}
	if rows := filter(map[string]any{"teamName": "BCP", "status": "ALL"}); len(rows) != 0 {
		t.Fatal(rows)
	}
	page := textContent(call("paa_search_analyses", map[string]any{"status": "ALL", "limit": 1}))
	if asInt(page["nextBeforeRunId"]) != 13 || len(filter(map[string]any{"status": "ALL", "beforeRunId": 13})) != 1 {
		t.Fatal(page)
	}
	if r := call("paa_search_analyses", map[string]any{"completedTo": "2026-02-30"}); r["isError"] != true {
		t.Fatal(r)
	}
	t.Setenv("PAA_DEV_MCP_TEAM_IDS", "invalid")
	if w := request("initialize", token, "", nil); w.Code != 404 {
		t.Fatal(w.Code)
	}
}

func TestDevelopmentMCPPersonalShare(t *testing.T) {
	token := strings.Repeat("b", 64)
	t.Setenv("PAA_DEV_MCP_TOKEN_SHA256", fmt.Sprintf("%x", sha256.Sum256([]byte(token))))
	t.Setenv("PAA_DEV_MCP_TEAM_IDS", "")
	owner := User{ID: 2, Role: "ADMIN", Active: true, WorkspaceMode: "personal"}
	store := &Store{dataDir: t.TempDir(), state: State{
		Users: []User{owner, {ID: 3, Role: "ADMIN", Active: true}},
		Sessions: []Session{
			{UserID: 2, Token: "owner", WorkspaceMode: "personal", ExpiresAt: "2099-01-01T00:00:00Z", LastActivityAt: nowISO()},
			{UserID: 3, Token: "other", WorkspaceMode: "personal", ExpiresAt: "2099-01-01T00:00:00Z", LastActivityAt: nowISO()},
		},
		Teams:      []Team{{ID: 1, Name: "OZONE"}},
		Businesses: []BusinessNode{{ID: 4, TeamID: 1, Name: "جست‌وجوی زمان‌بند", NodeType: "USE_CASE"}},
		Runs: []AnalysisRun{{ID: 21, UserID: 2, TeamID: 1, BusinessID: 4, WorkspaceMode: "personal", Status: "COMPLETED",
			Analysis: map[string]any{"services": []any{map[string]any{"businessName": "مشاهده"}}}}},
	}}
	a := &App{store: store}
	routes := a.routes()
	update := func(key, payload string) int {
		r := httptest.NewRequest(http.MethodPut, "/api/analysis/21/development-share", strings.NewReader(payload))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, r)
		return w.Code
	}
	call := func(name, args string) string {
		r := httptest.NewRequest(http.MethodPost, developmentMCPPath, strings.NewReader(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, args)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("MCP status %d: %s", w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	manifest := func() string { return call("paa_list_analysis_files", `{"runId":21}`) }
	if !strings.Contains(manifest(), `"isError":true`) {
		t.Fatal("unshared personal analysis was available")
	}
	if status := update("other", `{"shared":true}`); status != 404 {
		t.Fatal(status)
	}
	if status := update("owner", `{"shared":true}`); status != 200 {
		t.Fatal(status)
	}
	if !strings.Contains(manifest(), "01-service.md") {
		t.Fatal("shared analysis files unavailable")
	}
	if !strings.Contains(call("paa_search_analyses", `{"teamName":"ozone","useCaseName":"زمان بند","workspace":"personal"}`), "زمان") {
		t.Fatal("shared analysis missing from search")
	}
	arc, err := a.scopedArchiveData(&owner)
	if err != nil || len(arc.Runs) != 1 || arc.Runs[0].DevelopmentShare != "" {
		t.Fatal("grant was exported", err)
	}
	store.state.Runs[0].Analysis["edited"] = true
	if !strings.Contains(manifest(), `"isError":true`) {
		t.Fatal("a changed revision was exposed automatically")
	}
	if status := update("owner", `{"shared":true}`); status != 200 {
		t.Fatal(status)
	}
	if status := update("owner", `{"shared":false}`); status != 200 {
		t.Fatal(status)
	}
	if !strings.Contains(manifest(), `"isError":true`) {
		t.Fatal("revoked grant remained visible")
	}
}

func TestDevelopmentMCPMultiFormat(t *testing.T) {
	token := strings.Repeat("c", 64)
	t.Setenv("PAA_DEV_MCP_TOKEN_SHA256", fmt.Sprintf("%x", sha256.Sum256([]byte(token))))
	t.Setenv("PAA_DEV_MCP_TEAM_IDS", "1")
	report := map[string]any{"services": []any{map[string]any{"businessName": "مشاهده زمان‌بند", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/jobs/{id}"}}}}
	a := &App{store: &Store{state: State{
		Teams:      []Team{{ID: 1, Name: "OZONE"}},
		Businesses: []BusinessNode{{ID: 5, TeamID: 1, Name: "زمان‌بند"}},
		Runs:       []AnalysisRun{{ID: 42, TeamID: 1, BusinessID: 5, WorkspaceMode: "team", Status: "COMPLETED", Analysis: report}},
	}}}
	teams := map[int]bool{1: true}
	raw, _ := json.Marshal(report)
	rev := developmentMCPRevision(raw)
	search, err := a.callDevelopmentMCP(teams, "paa_search_analyses", developmentMCPArgs{})
	if err != nil {
		t.Fatal(err)
	}
	found, _ := json.Marshal(search)
	if !bytes.Contains(found, []byte(rev)) || !bytes.Contains(found, []byte("availableFormats")) {
		t.Fatal(string(found))
	}
	for _, spec := range []struct {
		format, kind, bundle, mime string
		index                      int
	}{
		{"md", "report", "", "text/markdown", 0},
		{"html", "service", "", "text/html", 1},
		{"docx", "service", "", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", 1},
		{"html", "ambiguities", "", "text/html", 0},
		{"zip", "bundle", "md", "application/zip", 0},
	} {
		args := developmentMCPArgs{RunID: 42, Revision: rev, Format: spec.format, DocumentType: spec.kind, ServiceIndex: spec.index, BundleFormat: spec.bundle}
		result, err := a.callDevelopmentMCP(teams, "paa_get_analysis_document", args)
		if err != nil {
			t.Fatal(spec, err)
		}
		b, _ := json.Marshal(result)
		var decoded struct {
			Content []struct {
				Resource struct{ MimeType, Blob, Text string }
			}
		}
		if err := json.Unmarshal(b, &decoded); err != nil || len(decoded.Content) != 2 {
			t.Fatal(err)
		}
		resource := decoded.Content[1].Resource
		if resource.MimeType != spec.mime || (resource.Text == "" && resource.Blob == "") {
			t.Fatal(spec, resource.MimeType)
		}
		if resource.Blob != "" {
			contents, err := base64.StdEncoding.DecodeString(resource.Blob)
			if err != nil {
				t.Fatal(err)
			}
			z, err := zip.NewReader(bytes.NewReader(contents), int64(len(contents)))
			if err != nil || len(z.File) == 0 {
				t.Fatal(err)
			}
			if spec.format == "zip" && len(z.File) != 3 {
				t.Fatal(len(z.File))
			}
		}
		args.Revision = strings.Repeat("0", 64)
		if _, err := a.callDevelopmentMCP(teams, "paa_get_analysis_document", args); err == nil {
			t.Fatal("stale revision was accepted")
		}
	}
	if _, err := a.callDevelopmentMCP(nil, "paa_get_analysis_document", developmentMCPArgs{RunID: 42, Revision: rev, Format: "md"}); err == nil {
		t.Fatal("team scope bypass")
	}
	if _, err := a.callDevelopmentMCP(teams, "paa_get_analysis_document", developmentMCPArgs{RunID: 42, Revision: rev, Format: "md", DocumentType: "service", ServiceIndex: 9}); err == nil {
		t.Fatal("unknown service accepted")
	}
	t.Run("PDF without a browser", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("host browser discovery may use Windows install directories")
		}
		t.Setenv("PATH", t.TempDir())
		args := developmentMCPArgs{RunID: 42, Revision: rev, Format: "pdf"}
		if _, err := a.callDevelopmentMCP(teams, "paa_get_analysis_document", args); err == nil {
			t.Fatal("missing print engine should return an error")
		}
	})
	if os.Getenv("PAA_TEST_BROWSER_PDF") == "1" {
		result, err := a.callDevelopmentMCP(teams, "paa_get_analysis_document", developmentMCPArgs{RunID: 42, Revision: rev, Format: "pdf", DocumentType: "service", ServiceIndex: 1})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(result)
		if !bytes.Contains(raw, []byte("JVBER")) {
			t.Fatal("PDF signature missing")
		}
	}
}

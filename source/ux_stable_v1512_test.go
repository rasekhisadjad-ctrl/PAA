package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV1512CompatibleProviderDoesNotAlterOpenAIRoute(t *testing.T) {
	old := supportedCompatibleAI["GROQ"]
	defer func() { supportedCompatibleAI["GROQ"] = old }()
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("wrong provider URL %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("missing auth")
		}
		var body map[string]any
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
		}
		if body["model"] != "test-model" {
			t.Errorf("model mismatch")
		}
		if body["stream"] != false {
			t.Errorf("compatible transport should be nonstreaming")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"scenarios\":[]}"}}]}`))
	}))
	defer server.Close()
	supportedCompatibleAI["GROQ"] = server.URL + "/v1"
	tok := compatToken("GROQ", "test-key")
	result, e := callBoundedAI(tok, "test-model", "Return JSON", "analyze field", 320)
	if e != nil || !strings.Contains(result, "scenarios") {
		t.Fatalf("response: %q, err %v", result, e)
	}
	if calls != 1 {
		t.Errorf("requests: %d", calls)
	}
	if _, _, ok := decodeCompatToken("openai-api-key"); ok {
		t.Error("native OpenAI token reclassified as compatible")
	}
}
func TestV1512PerServiceImagesOnly(t *testing.T) {
	s1 := map[string]any{"serviceId": "S1"}
	s2 := map[string]any{"serviceId": "S2"}
	a := map[string]any{"services": []any{s1, s2}, "uiEvidenceImages": []any{map[string]any{"path": "media/one.png", "serviceRefs": []any{"S1"}}, map[string]any{"path": "media/two.png", "serviceRefs": []any{"S2"}}, map[string]any{"path": "media/unassigned.png"}}}
	if n := len(selectedServiceImages(a, s1)); n != 1 {
		t.Errorf("service 1 has %d images", n)
	}
	if n := len(selectedServiceImages(a, s2)); n != 1 {
		t.Errorf("service 2 has %d images", n)
	}
	a["services"] = []any{s1}
	if n := len(selectedServiceImages(a, s1)); n != 1 {
		t.Errorf("single-service doc must not include unassigned images, got %d", n)
	}
}
func TestV1512FieldControlsDontShowUnknown(t *testing.T) {
	a := map[string]any{"uiFields": []any{map[string]any{"technicalName": "cardPAN", "controlType": "UNKNOWN"}}}
	f := map[string]any{"technicalName": "cardPAN", "documentContract": map[string]any{}}
	if v := fieldLogicSummary(a, f); v != "" {
		t.Errorf("unknown should not show: %q", v)
	}
	a["uiFields"] = []any{map[string]any{"technicalName": "cardPAN", "controlType": "TEXT_INPUT"}}
	if v := fieldLogicSummary(a, f); !strings.Contains(v, "TEXT_INPUT") {
		t.Errorf("explicit control must be visible: %q", v)
	}
}
func TestV1512ArchiveKeepsStoredDocuments(t *testing.T) {
	dir := t.TempDir()
	store, e := NewStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	store.mu.Lock()
	store.state.Users = []User{{ID: 1, Role: "ADMIN", Active: true}}
	store.state.Teams = []Team{{ID: 2, Name: "CMS"}}
	store.state.Runs = []AnalysisRun{{ID: 30, TeamID: 2, BusinessID: 12, Status: "COMPLETED", DocumentationDir: filepath.Join(dir, "docs")}}
	e = store.saveLocked()
	store.mu.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	_ = os.MkdirAll(filepath.Join(dir, "docs"), 0755)
	_ = os.WriteFile(filepath.Join(dir, "docs", "kept.html"), []byte("ok"), 0644)
	app := &App{store: store, root: dir}
	rec := httptest.NewRecorder()
	request := httptest.NewRequest("DELETE", "/api/analysis/30", nil)
	request.SetPathValue("id", "30")
	app.handleAnalysisArchive(rec, request, &User{ID: 1, Role: "ADMIN"})
	if rec.Code != 200 {
		t.Errorf("archive status %d: %s", rec.Code, rec.Body.String())
	}
	store.mu.RLock()
	archived := store.runByIDLocked(30).Archived
	store.mu.RUnlock()
	if !archived {
		t.Error("run not archived")
	}
	if _, e = os.Stat(filepath.Join(dir, "docs", "kept.html")); e != nil {
		t.Errorf("documentation removed: %v", e)
	}
}

func TestV1512GenerateDocumentVisualFixture(t *testing.T) {
	out := os.Getenv("V1512_DOC_QA_PATH")
	if out == "" {
		t.Skip("visual QA optional output")
	}
	a := map[string]any{"services": []any{map[string]any{"serviceId": "SRV-001"}}, "uiFields": []any{map[string]any{"technicalName": "cardPAN", "controlType": "TEXT_INPUT"}}, "enums": []any{map[string]any{"name": "IssueSecondaryCardTypeEnum", "fieldRefs": []any{"issueSecondaryCardType"}, "values": []any{map[string]any{"value": "1", "description": "شماره جدید"}}}}, "configs": []any{}, "scenarios": []any{}, "businessRules": []any{}, "fieldMappings": []any{}, "dependencies": []any{}, "conflicts": []any{}}
	fields := []any{map[string]any{"technicalName": "cardPAN", "businessLabel": "شماره کارت", "effectiveContract": map[string]any{"dataType": "string", "required": true}, "documentContract": map[string]any{}}, map[string]any{"technicalName": "issueSecondaryCardType", "businessLabel": "نحوه صدور کارت المثنی", "effectiveContract": map[string]any{"dataType": "integer", "required": true}, "documentContract": map[string]any{"enumName": "IssueSecondaryCardTypeEnum"}}, map[string]any{"technicalName": "additionalField", "businessLabel": "اطلاعات تکمیلی", "effectiveContract": map[string]any{"dataType": "string", "required": false}}}
	svc := map[string]any{"serviceId": "SRV-001", "businessName": "سرویس درخواست المثنی نقدی", "effectiveContract": map[string]any{"method": "POST", "endpoint": "/CMS/rest/card/requests/secondary/cards", "operationId": "createSecondaryCard"}, "requestFields": fields, "responseFields": []any{map[string]any{"technicalName": "rsCode", "businessLabel": "کد نتیجه", "effectiveContract": map[string]any{"dataType": "string"}}}}
	if err := writeDOCXService(out, a, svc, filepath.Dir(out)); err != nil {
		t.Fatal(err)
	}
}

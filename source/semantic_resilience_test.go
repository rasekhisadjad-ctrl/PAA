package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func withMockResponses(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	svr := httptest.NewServer(handler)
	oldURL := analysisResponsesURL
	oldTimeout := analysisRequestTimeout
	analysisResponsesURL = svr.URL
	analysisRequestTimeout = 3 * time.Second
	t.Cleanup(func() { svr.Close(); analysisResponsesURL = oldURL; analysisRequestTimeout = oldTimeout })
}
func writeSSE(w http.ResponseWriter, text string) {
	w.Header().Set("Content-Type", "text/event-stream")
	delta, _ := json.Marshal(map[string]any{"type": "response.output_text.delta", "delta": text})
	_, _ = fmt.Fprintf(w, "data: %s\n\n", delta)
	_, _ = fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"response\":{}}\n\n")
}
func TestBoundedSemanticPreservesScenariosAndDoesNotSendHugeSwagger(t *testing.T) {
	calls := 0
	withMockResponses(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("bad request: %v", err)
			return
		}
		b, _ := json.Marshal(body)
		if len(b) > 50000 {
			t.Errorf("unbounded request body: %d", len(b))
		}
		if strings.Contains(string(b), "file_data") || strings.Contains(string(b), "swaggerEndpoints") {
			t.Errorf("unexpected complete source attachment")
		}
		calls++
		result := `{"scenarios":[{"name":"درخواست کارت المثنی","description":"ثبت درخواست با اعتبارسنجی","serviceRefs":["SRV-001"],"confidence":0.9}],"businessRules":[{"ruleType":"VALIDATION","statement":"ثبت درخواست نیازمند اطلاعات معتبر است","confidence":0.9}],"uiFields":[],"fieldMappings":[],"dependencies":[],"traceability":[]}`
		writeSSE(w, result)
	})
	st, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app := &App{store: st}
	base := map[string]any{"services": []any{map[string]any{"serviceId": "SRV-001", "businessName": "درخواست کارت المثنی", "effectiveContract": map[string]any{"method": "POST", "endpoint": "/card/update-card-request"}, "requestFields": []any{}}}, "scenarios": []any{}, "businessRules": []any{}}
	doc := strings.Repeat("کاربر درخواست المثنی کارت را ثبت می‌کند. بررسی وضعیت درخواست ضروری است.\n", 480)
	issues := app.analyzeSemanticInChunks(1, "test-key", "test-model", doc, base, 1, "")
	if len(issues) > 0 {
		t.Fatalf("unexpected issues: %v", issues)
	}
	if calls < 3 {
		t.Fatalf("expected multiple separate calls; got %d", calls)
	}
	if got := len(asSlice(base["scenarios"])); got != 1 {
		t.Errorf("scenario lost or duplicated: %d", got)
	}
	if got := len(asSlice(base["businessRules"])); got != 1 {
		t.Errorf("rule lost or duplicated: %d", got)
	}
}
func TestTimeoutDoesNotDiscardPreviousAnalysis(t *testing.T) {
	calls := 0
	withMockResponses(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			writeSSE(w, `{"scenarios":[{"name":"سناریوی مستند","description":"تایید اعتبار","confidence":0.95}]}`)
			return
		}
		http.Error(w, "rate limited", http.StatusForbidden)
	})
	st, _ := NewStore(t.TempDir())
	app := &App{store: st}
	base := map[string]any{"services": []any{map[string]any{"serviceId": "SRV-001", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/card/request"}}}, "scenarios": []any{}}
	issues := app.analyzeSemanticInChunks(1, "key", "model", "درخواست المثنی و اعتبارسنجی آنها باید انجام شود.", base, 1, "")
	if len(issues) == 0 {
		t.Fatal("expected warning for AI failure")
	}
	if len(asSlice(base["scenarios"])) != 1 {
		t.Fatalf("successful scenario was lost: %#v", base)
	}
	if len(asSlice(base["services"])) != 1 {
		t.Fatal("deterministic service was lost")
	}
}
func TestStreamingTimeoutTranslatedAndNoPartialSuccess(t *testing.T) {
	withMockResponses(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"{\"}")
	})
	_, err := callResponsesStreamOnce("key", map[string]any{"model": "test", "stream": true})
	if err == nil || !strings.Contains(err.Error(), "پایان") {
		t.Fatalf("unexpected incomplete-stream behavior: %v", err)
	}
}
func TestAICannotOverwriteSwaggerContract(t *testing.T) {
	base := map[string]any{"services": []any{map[string]any{"serviceId": "SRV-001", "effectiveContract": map[string]any{"method": "POST", "endpoint": "/card/real", "operationId": "real"}, "requestFields": []any{}}}}
	applyServiceEnrichments(base, map[string]any{"serviceEnrichments": []any{map[string]any{"serviceRef": "SRV-001", "swaggerEffectiveContract": map[string]any{"method": "DELETE", "endpoint": "/card/fabricated"}}}})
	contract := anyMap(anyMap(asSlice(base["services"])[0])["effectiveContract"])
	if contract["method"] != "POST" || contract["endpoint"] != "/card/real" {
		t.Fatalf("AI overwrote swagger: %+v", contract)
	}
	if len(asSlice(base["analysisWarnings"])) < 1 {
		t.Fatal("missing traceable discrepancy")
	}
}
func TestUserProvidedSourceSignatures(t *testing.T) {
	if _, err := os.Stat("/mnt/data/CMS_OpenAPI_recovered.json"); err != nil {
		t.Skip("uploaded fixture unavailable")
	}
	snap, err := parseSwaggerFile("/mnt/data/CMS_OpenAPI_recovered.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Endpoints) < 200 {
		t.Fatalf("unexpected endpoint count: %d", len(snap.Endpoints))
	}
	// An encrypted document cannot be meaningfully analyzed regardless of its extension.
	path := "/mnt/data/اصلاحیه-مستند درخواست المثنی(1).DOCX"
	if _, err = os.Stat(path); err == nil {
		_, err = extractAPIDocText(path)
		if err == nil || !strings.Contains(err.Error(), "EPFS") {
			t.Fatalf("must disclose protected input: %v", err)
		}
	}
}

func TestExplicitDocumentRulesRecoverWithoutAI(t *testing.T) {
	evidence := explicitDocumentEvidence("مستند:\nسناریو: ثبت درخواست کارت المثنی\nکاربر درخواست را ارسال می‌کند.\n\nاعتبارسنجی: ثبت درخواست فقط با شماره مشتری معتبر مجاز است\n")
	if len(asSlice(evidence["scenarios"])) != 1 || len(asSlice(evidence["businessRules"])) != 1 {
		t.Fatalf("labeled evidence lost: %v", evidence)
	}
	if len(asSlice(explicitDocumentEvidence("POST /card/update-card-request\n")["scenarios"])) != 0 {
		t.Fatal("endpoints alone must not manufacture scenarios")
	}
}

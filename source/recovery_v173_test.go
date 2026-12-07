package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestV173ClassificationSeparatesInvalidJSONFromConnectivity(t *testing.T) {
	checks := []struct {
		err  error
		kind string
	}{
		{errors.New("invalid AI JSON: unexpected EOF"), "INVALID_MODEL_JSON"},
		{transientAIError{message: "HTTP 429: too many requests"}, "RATE_LIMIT"},
		{transientAIError{message: "HTTP 503: service unavailable"}, "PROVIDER_HTTP_5XX"},
		{incompleteAIError{reason: "max_output_tokens"}, "INCOMPLETE_OUTPUT"},
		{errors.New("HTTP 401: unauthorized"), "AUTH_OR_PERMISSION"},
		{errors.New("پاسخ هوش مصنوعی خالی بود"), "EMPTY_MODEL_OUTPUT"},
	}
	for _, c := range checks {
		if got := aiFailureClass(c.err); got != c.kind {
			t.Errorf("%v got %s want %s", c.err, got, c.kind)
		}
	}
	if _, ok := classifyHTTPStatus(400, "invalid request").(transientAIError); ok {
		t.Fatal("400 must not be retried as network outage")
	}
	if _, ok := classifyHTTPStatus(503, "service unavailable").(transientAIError); !ok {
		t.Fatal("503 must be transient")
	}
}
func TestV173CheckpointProgress(t *testing.T) {
	for _, c := range []struct{ done, total, want int }{{0, 4, 58}, {1, 4, 65}, {2, 4, 72}, {4, 4, 87}, {8, 4, 87}} {
		if got := semanticCheckpointProgress(c.done, c.total); got != c.want {
			t.Fatalf("progress(%d,%d)=%d want %d", c.done, c.total, got, c.want)
		}
	}
}
func TestV173FailDoesNotMark100(t *testing.T) {
	app := testApp(t, false)
	app.store.mu.Lock()
	app.store.state.Runs = append(app.store.state.Runs, AnalysisRun{ID: 310, Status: "RUNNING", Progress: 72})
	app.store.mu.Unlock()
	app.failRun(310, errors.New("sample"))
	app.store.mu.RLock()
	run := app.store.runByIDLocked(310)
	progress, status := run.Progress, run.Status
	app.store.mu.RUnlock()
	if progress != 72 || status != "FAILED" {
		t.Fatalf("terminal failure progress=%d status=%s", progress, status)
	}
}
func TestV173RetryRejectsAnotherUserProvider(t *testing.T) {
	app := testApp(t, false)
	app.store.mu.Lock()
	app.store.state.Users = []User{{ID: 1, Role: "ADMIN", Active: true}, {ID: 2, Role: "ANALYST", Active: true}}
	app.store.state.Teams = []Team{{ID: 4, Name: "test"}}
	app.store.state.Members = []TeamMember{{ID: 1, TeamID: 4, UserID: 1}}
	app.store.state.AIConnections = []AIConnection{{ID: 14, UserID: 1, Provider: enterpriseProvider, Mode: "ENTERPRISE_CHAT", Model: "assistance-model", Status: "CONNECTED"}, {ID: 15, UserID: 2, Provider: "GROQ", Mode: "COMPATIBLE_API", Model: "x", Status: "CONNECTED"}}
	app.store.state.Runs = []AnalysisRun{{ID: 20, TeamID: 4, UserID: 1, AIConnectionID: 14, Status: "AI_INTERRUPTED", Analysis: map[string]any{"aiRecovery": map[string]any{"retryable": true}}}}
	app.store.mu.Unlock()
	data, _ := json.Marshal(map[string]int{"connection_id": 15})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/analysis/20/retry-ai", bytes.NewReader(data))
	req.SetPathValue("id", "20")
	app.handleAnalysisRetryAI(rec, req, &User{ID: 1, Role: "ADMIN"})
	if rec.Code != 409 {
		t.Fatalf("must reject others' connection, got %d: %s", rec.Code, rec.Body.String())
	}
	app.store.mu.RLock()
	run := app.store.runByIDLocked(20)
	id, st := run.AIConnectionID, run.Status
	app.store.mu.RUnlock()
	if id != 14 || st != "AI_INTERRUPTED" {
		t.Fatalf("unauthorized switch %d %s", id, st)
	}
}
func TestV173EmbeddedFontAndRecoveryUI(t *testing.T) {
	app := testApp(t, false)
	// Licensed font files are optional in distributable source bundles.
	// Full original Windows executable embeds its own app assets; when the
	// source contains the optional font, verify it is served correctly.
	if _, err := os.Stat("web/fonts/Vazirmatn-VariableFont_wght.ttf"); err == nil {
		rec := httptest.NewRecorder()
		app.routes().ServeHTTP(rec, httptest.NewRequest("GET", "/fonts/Vazirmatn-VariableFont_wght.ttf", nil))
		if rec.Code != 200 || rec.Body.Len() < 150000 {
			t.Fatalf("font not served: %d bytes=%d", rec.Code, rec.Body.Len())
		}
	} else {
		t.Log("optional local font asset absent; source fallback font will be used")
	}
	for _, x := range []struct{ name, contains string }{{"web/styles.css", "@font-face"}, {"web/app.js", "paaRetryAlternativeAI"}, {"web/analysis_experience.js", "مرحله ثبت‌شده"}} {
		file, err := os.ReadFile(x.name)
		if err != nil || !strings.Contains(string(file), x.contains) {
			t.Fatalf("missing %s in %s", x.contains, x.name)
		}
	}
}

func TestV173CompatibleOutputCapDoesNotBlindlyRetrySameTokenLimit(t *testing.T) {
	old := supportedCompatibleAI["GROQ"]
	defer func() { supportedCompatibleAI["GROQ"] = old }()
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"finish_reason":"length","message":{"content":"{\"scenarios\":[]}"}}]}`)
	}))
	defer upstream.Close()
	supportedCompatibleAI["GROQ"] = upstream.URL + "/v1"
	_, err := callBoundedAI(compatToken("GROQ", "fake"), "x", "s", "input", 8500)
	if err == nil || calls != 1 {
		t.Fatalf("compatible output cap must not cause duplicate request: calls=%d err=%v", calls, err)
	}
}
func TestV173EnterpriseSSETruncatedDoesNotAppearSuccessful(t *testing.T) {
	stream := `data: {"choices":[{"delta":{"content":"partial"}}]}` + "\n\n"
	_, err := readEnterpriseSSE(strings.NewReader(stream), nil)
	if err == nil || aiFailureClass(err) != "TRANSPORT_OR_TIMEOUT" {
		t.Fatalf("expected truncated transport error, got %v", err)
	}
	_ = time.Second
}

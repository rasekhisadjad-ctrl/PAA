package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV172RecoverOnlyFailedSemanticChunks(t *testing.T) {
	original := supportedCompatibleAI["GROQ"]
	defer func() { supportedCompatibleAI["GROQ"] = original }()
	count := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		w.Header().Set("Content-Type", "application/json")
		if count == 1 {
			fmt.Fprint(w, `{"choices":[{"message":{"content":"invalid-json"}}]}`)
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"scenarios\":[],\"businessRules\":[]}"}}]}`)
	}))
	defer server.Close()
	supportedCompatibleAI["GROQ"] = server.URL + "/v1"
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	store.state.Runs = append(store.state.Runs, AnalysisRun{ID: 22, BusinessID: 2, Stage: "semantic", Status: "RUNNING", Analysis: map[string]any{}})
	store.mu.Unlock()
	app := &App{store: store}
	svc := map[string]any{"serviceId": "S-1", "businessName": "سرویس آزمایش", "technicalName": "get", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/test"}, "requestFields": []any{}, "responseFields": []any{}}
	analysis := map[string]any{"services": []any{svc}}
	txt := "شرح مستند تحلیل سرویس نمونه برای اعتبارسنجی بازیابی بخش‌های تکمیل‌نشده در آزمون سیستم"
	errors := app.analyzeSemanticInChunks(22, compatToken("GROQ", "test"), "model", txt, analysis, 2, "")
	if len(errors) == 0 {
		t.Fatal("expected first semantic part to fail")
	}
	if len(anyMap(analysis["aiSemanticCheckpoint"])) != 1 {
		t.Fatalf("checkpoint=%v", analysis["aiSemanticCheckpoint"])
	}
	if count != 2 {
		t.Fatalf("initial calls=%d", count)
	}
	errors = app.analyzeSemanticInChunks(22, compatToken("GROQ", "test"), "model", txt, analysis, 2, "")
	if len(errors) != 0 {
		t.Fatalf("unexpected retry failures %v", errors)
	}
	if count != 3 {
		t.Fatalf("retry must call only failed chunk; calls=%d", count)
	}
	if len(anyMap(analysis["aiSemanticCheckpoint"])) != 2 {
		t.Fatal("checkpoint not complete")
	}
}

func TestV172RetryOwnershipAndReviewIsolation(t *testing.T) {
	app := testApp(t, false)
	st := app.store
	st.mu.Lock()
	st.state.Users = []User{{ID: 1, Role: "ADMIN", Active: true}, {ID: 2, Role: "ANALYST", Active: true}}
	st.state.Teams = []Team{{ID: 4, Name: "CMS"}}
	st.state.Members = []TeamMember{{ID: 1, TeamID: 4, UserID: 1}, {ID: 2, TeamID: 4, UserID: 2}}
	st.state.AIConnections = []AIConnection{{ID: 14, UserID: 1, Mode: "ENTERPRISE_CHAT", Model: "assistance-model"}}
	st.state.Runs = []AnalysisRun{{ID: 20, TeamID: 4, UserID: 1, AIConnectionID: 14, Status: "AI_INTERRUPTED", Analysis: map[string]any{"evidenceStatus": "PARTIAL_AI", "aiRecovery": map[string]any{"retryable": true}}}}
	st.state.Reviews = []ReviewDecision{{ID: 21, RunID: 20, DecisionKey: "DEC-AI-PARTIAL-20", Category: "SOURCE_QUALITY", Status: "OPEN"}, {ID: 22, RunID: 20, DecisionKey: "DEC-REAL-20", Category: "CONTRACT", Status: "OPEN"}}
	st.mu.Unlock()
	// Other users, including administrators, cannot resume using the author's token.
	other := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/analysis/20/retry-ai", nil)
	req.SetPathValue("id", "20")
	app.handleAnalysisRetryAI(other, req, &User{ID: 2, Role: "ADMIN"})
	if other.Code != 403 {
		t.Fatalf("must reject cross-user retry: %d", other.Code)
	}
	if got := st.runByIDLocked(20).Status; got != "AI_INTERRUPTED" {
		t.Fatal("unauthorized state mutation", got)
	}
	// A legacy partial run must hide the AI transport incident from human Review.
	record := httptest.NewRecorder()
	getreq := httptest.NewRequest("GET", "/api/analysis/20", nil)
	getreq.SetPathValue("id", "20")
	app.handleAnalysisGet(record, getreq, &User{ID: 1, Role: "ADMIN"})
	if record.Code != 200 {
		t.Fatalf("GET %d %s", record.Code, record.Body.String())
	}
	var response map[string]any
	if err := json.Unmarshal(record.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	reviews := asSlice(response["reviewItems"])
	if len(reviews) != 1 || pstr(anyMap(reviews[0]), "decisionKey") != "DEC-REAL-20" {
		t.Fatalf("review must show only genuine contract issues: %#v", reviews)
	}
}

func TestV172FloatingNavigationDismissAndRecoveryMarkup(t *testing.T) {
	src, e := os.ReadFile(filepath.Join("web", "analysis_floating.js"))
	if e != nil {
		t.Fatal(e)
	}
	for _, part := range []string{"/^\\/analysis\\/\\d+/", "paaDismissPopup", "بستن میانبر تحلیل", "AI_INTERRUPTED"} {
		if !strings.Contains(string(src), part) {
			t.Errorf("missing %s", part)
		}
	}
	src, e = os.ReadFile(filepath.Join("web", "app.js"))
	if e != nil {
		t.Fatal(e)
	}
	for _, part := range []string{"paaInterruptedAnalysisPanel", "retry-ai", "تلاش مجدد و ادامه تحلیل"} {
		if !strings.Contains(string(src), part) {
			t.Errorf("missing %s", part)
		}
	}
}

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestSemanticEvidenceSelection(t *testing.T) {
	service := func(name string) any { return map[string]any{"businessName": name} }
	doc := strings.Repeat("irrelevant opening\n", 500) + "سرويس كارت مجاز است\nشرط مستند کارت\n" + strings.Repeat("middle\n", 500) + "lateOperation needs explicit permission\n"
	services := []any{service("سرویس کارت"), service("lateOperation")}
	got := indexSemanticEvidence(doc).excerpt(services, 650)
	for _, want := range []string{"سرويس كارت", "lateOperation", "[line ", "partial evidence"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %s", want, got)
		}
	}
	if !utf8.ValidString(got) || utf8.RuneCountInString(got) > 650 {
		t.Fatal("invalid or unbounded excerpt", got)
	}
	if strings.Count(got, "سرويس كارت") != 1 {
		t.Fatal("overlapping windows duplicated evidence")
	}
	if len(got)*10 >= len(doc) {
		t.Fatal("fixture did not demonstrate bounded payload reduction")
	}
	if normalizeSemanticEvidence("كارت\u200cبانكي") != normalizeSemanticEvidence("کارت بانکی") {
		t.Fatal("Persian normalization mismatch")
	}
	fallback := indexSemanticEvidence(doc).excerpt([]any{service("not-found")}, 80)
	if !strings.Contains(fallback, "No matching") || utf8.RuneCountInString(fallback) > 80 {
		t.Fatal("unlabelled fallback", fallback)
	}
	if indexSemanticEvidence(doc).excerpt(services, 0) != "" {
		t.Fatal("zero budget ignored")
	}
	// Every original rune remains in the exhaustive document pass, independently
	// of retrieval. Reassemble the known 180-rune overlap on a single long line.
	full := strings.Repeat("ی", 18000) + "END"
	parts := splitEvidenceText(full, 9500)
	rebuilt := parts[0]
	for _, part := range parts[1:] {
		rebuilt += string([]rune(part)[180:])
	}
	if rebuilt != full {
		t.Fatal("exhaustive document coverage changed")
	}
}

func TestSemanticAdaptiveRecoveryResume(t *testing.T) {
	doc := strings.Repeat("document evidence ", 400)
	initialCalls, childCalls := 0, map[string]int{}
	recoverNow := false
	withMockResponses(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		messages := asSlice(body["input"])
		content := asSlice(anyMap(messages[0])["content"])
		var payload map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(pstr(anyMap(content[0]), "text"), "INPUT:\n")), &payload)
		excerpt := pstr(payload, "documentExcerpt")
		if utf8.RuneCountInString(excerpt) > 3200 {
			initialCalls++
			http.Error(w, "gateway timeout", http.StatusGatewayTimeout)
			return
		}
		childCalls[excerpt]++
		// Fail only the last, shorter child; all successful children must be
		// persisted and excluded from the next pass.
		if utf8.RuneCountInString(excerpt) < 2000 && !recoverNow {
			http.Error(w, "gateway timeout", http.StatusGatewayTimeout)
			return
		}
		writeSSE(w, fmt.Sprintf(`{"businessRules":[{"statement":%q}]}`, fmt.Sprintf("rule-%d", len(excerpt))))
	})
	app := testApp(t, false)
	app.store.state.Runs = []AnalysisRun{{ID: 987, Status: "RUNNING"}}
	base := map[string]any{"services": []any{}}
	issues := app.analyzeSemanticInChunks(987, "test", "model", doc, base, 1, "")
	if len(issues) == 0 || len(anyMap(base["aiSemanticCheckpoint"])) != 0 {
		t.Fatal("partial parent marked complete", issues, base)
	}
	if initialCalls != 1 {
		t.Fatal("nested heavy retries", initialCalls)
	}
	state := anyMap(anyMap(base["aiSemanticRecoveryCheckpoint"])["DOC:0"])
	if len(anyMap(state["completed"])) != 2 {
		t.Fatalf("successful children not retained: %#v", state)
	}
	stored := app.store.runByIDLocked(987).Analysis
	if len(anyMap(anyMap(anyMap(stored["aiSemanticRecoveryCheckpoint"])["DOC:0"])["completed"])) != 2 {
		t.Fatal("run did not retain child checkpoints")
	}
	// Roundtrip SQLite's JSON representation before resuming the old run.
	b, _ := json.Marshal(base)
	base = nil
	_ = json.Unmarshal(b, &base)
	recoverNow = true
	issues = app.analyzeSemanticInChunks(987, "test", "model", doc, base, 1, "")
	if len(issues) != 0 || anyMap(base["aiSemanticCheckpoint"])["DOC:0"] != true {
		t.Fatal("resume incomplete", issues)
	}
	if initialCalls != 1 {
		t.Fatal("resume repeated heavy parent")
	}
	for excerpt, calls := range childCalls {
		want := 1
		if utf8.RuneCountInString(excerpt) < 2000 {
			want = 2
		}
		if calls != want {
			t.Fatalf("child calls=%d want %d", calls, want)
		}
	}
	if asInt(anyMap(anyMap(base["aiSemanticRequestStats"])["DOC:0"])["attempts"]) != 5 {
		t.Fatal("request stats not retained")
	}
}

func TestSemanticServiceRecovery(t *testing.T) {
	var groups []int
	withMockResponses(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		content := asSlice(anyMap(asSlice(body["input"])[0])["content"])
		var payload map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(pstr(anyMap(content[0]), "text"), "INPUT:\n")), &payload)
		count := len(asSlice(payload["serviceContracts"]))
		groups = append(groups, count)
		if count > 1 {
			http.Error(w, "timeout", 504)
			return
		}
		writeSSE(w, `{"businessRules":[]}`)
	})
	app := testApp(t, false)
	services := []any{}
	for i := 0; i < 3; i++ {
		services = append(services, map[string]any{"serviceId": fmt.Sprint(i), "businessName": "service"})
	}
	base := map[string]any{"services": services}
	issues := app.analyzeSemanticInChunks(987, "test", "model", "", base, 1, "")
	if len(issues) != 0 || fmt.Sprint(groups) != "[3 1 1 1]" || anyMap(base["aiSemanticCheckpoint"])["SERVICE:0"] != true {
		t.Fatal("service recovery incorrect", groups, issues)
	}
}

func TestSemanticSingleAttemptStats(t *testing.T) {
	calls := 0
	withMockResponses(t, func(w http.ResponseWriter, r *http.Request) { calls++; http.Error(w, "timeout", 504) })
	base := map[string]any{}
	payload := map[string]any{"documentExcerpt": "private-fixture"}
	_, err := callSemanticOnce("test", "model", "instructions", payload, "DOC:0", base)
	stats := anyMap(anyMap(base["aiSemanticRequestStats"])["DOC:0"])
	b, _ := json.Marshal(payload)
	if err == nil || calls != 1 || asInt(stats["attempts"]) != 1 || asInt(stats["inputBytes"]) != len(b) || asBool(stats["lastSucceeded"]) {
		t.Fatal("invalid attempt stats", calls, stats, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = callSemanticOnce("test", "model", "instructions", payload, "DOC:0", base, &UsageMeter{ctx: ctx})
	if err == nil || calls != 1 {
		t.Fatal("cancelled call reached transport")
	}
	if semanticRetryDelay(transientAIError{retryAfter: 3 * time.Second}) != 3*time.Second || semanticRetryDelay(transientAIError{retryAfter: 90 * time.Second}) != 20*time.Second {
		t.Fatal("Retry-After bounds changed")
	}
	if waitSemanticRecovery(time.Hour, &UsageMeter{ctx: ctx}) {
		t.Fatal("cancel did not interrupt recovery backoff")
	}
}

func TestSemanticStatsPrivacy(t *testing.T) {
	app := testApp(t, false)
	app.store.state.Teams = []Team{{ID: 1}}
	app.store.state.Members = []TeamMember{{UserID: 1, TeamID: 1}}
	app.store.state.Runs = []AnalysisRun{{ID: 987, UserID: 1, TeamID: 1, Status: "AI_INTERRUPTED", Analysis: map[string]any{
		"aiSemanticRequestStats": map[string]any{"secret-key": map[string]any{"attempts": 1}, "DOC:0": map[string]any{"attempts": 2, "elapsedMs": 123, "inputBytes": 456, "lastSucceeded": false, "prompt": "private-document", "Authorization": "secret-value"}},
	}}}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/analysis/987/technical-log", nil)
	r.SetPathValue("id", "987")
	app.handleAnalysisTechnicalLog(w, r, &User{ID: 1, Role: "ADMIN"})
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, secret := range []string{"private-document", "secret-key", "secret-value", "Authorization"} {
		if strings.Contains(w.Body.String(), secret) {
			t.Fatal("diagnostic leak", secret)
		}
	}
	var report map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &report)
	if asInt(anyMap(anyMap(report["semanticRequestStats"])["DOC:0"])["inputBytes"]) != 456 {
		t.Fatal("numeric stats missing", w.Body.String())
	}
}

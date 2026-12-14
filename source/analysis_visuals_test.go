package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDocumentVisualAnalysisResume(t *testing.T) {
	dir := t.TempDir()
	images := extractDocumentVisuals(context.Background(), visualFixtureDOCX(t), dir)
	old := enterpriseEndpoint
	defer func() { enterpriseEndpoint = old }()
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if asInt(body["max_tokens"]) != 4096 {
			t.Error("vision stage budget lost")
		}
		w.Write([]byte(`{"choices":[{"finish_reason":"stop","message":{"content":"{\"readable\":true,\"transcription\":\"creditLimit\",\"observations\":\"fixture diagram\",\"limitations\":\"\"}"}}]}`))
	}))
	defer server.Close()
	enterpriseEndpoint = server.URL
	token, _ := makeEnterpriseToken("fixture", AIConnection{}, 1, "fixture")
	persisted := 0
	analyzeDocumentVisuals(context.Background(), token, "assistance-model", dir, images, func() { persisted++ })
	analyzeDocumentVisuals(context.Background(), token, "assistance-model", dir, images, func() { persisted++ })
	if requests != 1 || persisted != 1 || visualCoverage(images)["reviewed"] != 1 {
		t.Fatalf("repeated successful image or lost checkpoint: requests=%d persisted=%d coverage=%v", requests, persisted, visualCoverage(images))
	}
}

func TestVisualOutputCapRecovery(t *testing.T) {
	old := enterpriseEndpoint
	defer func() { enterpriseEndpoint = old }()
	parents, children := 0, 0
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		messages := asSlice(body["messages"])
		content := asSlice(anyMap(messages[1])["content"])
		text := pstr(anyMap(content[0]), "text")
		var payload map[string]any
		json.Unmarshal([]byte(strings.TrimPrefix(text, "INPUT:\n")), &payload)
		if utf8.RuneCountInString(pstr(payload, "documentExcerpt")) > 3200 {
			parents++
			w.Write([]byte(`{"choices":[{"finish_reason":"length","message":{"content":""}}]}`))
			return
		}
		children++
		w.Write([]byte(`{"choices":[{"finish_reason":"stop","message":{"content":"{\"businessRules\":[]}"}}]}`))
	}))
	defer provider.Close()
	enterpriseEndpoint = provider.URL
	token, _ := makeEnterpriseToken("fixture", AIConnection{}, 1, "fixture")
	app := testApp(t, false)
	app.store.state.Runs = []AnalysisRun{{ID: 987, Status: "RUNNING"}}
	base := map[string]any{"services": []any{}}
	issues := app.analyzeSemanticInChunks(987, token, "assistance-model", strings.Repeat("document evidence ", 400), base, 1, "")
	if len(issues) != 0 || parents != 1 || children != 3 || anyMap(base["aiSemanticCheckpoint"])["DOC:0"] != true {
		t.Fatalf("cap recovery did not shrink once: parents=%d children=%d issues=%v", parents, children, issues)
	}
}

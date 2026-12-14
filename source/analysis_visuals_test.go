package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDocumentVisualAnalysisResume(t *testing.T) {
	images := extractDocumentVisuals(context.Background(), visualFixtureDOCX(t), t.TempDir())
	// Re-extract into the directory used for the request.
	dir := t.TempDir()
	images = extractDocumentVisuals(context.Background(), visualFixtureDOCX(t), dir)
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

package main

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestEnterpriseQualitySettingsValidation(t *testing.T) {
	in := enterpriseSaveInput{}
	if !enterpriseInputValid(&in) || in.MaxTokens != 8500 || in.Temperature == nil || *in.Temperature != 0.1 {
		t.Fatalf("unsafe defaults: %+v", in)
	}
	for _, cap := range []int{-1, 255, 16001} {
		bad := in
		bad.MaxTokens = cap
		if enterpriseInputValid(&bad) {
			t.Fatalf("accepted cap %d", cap)
		}
	}
	for _, value := range []float64{-0.1, 1.1, math.NaN(), math.Inf(1)} {
		bad := in
		bad.Temperature = &value
		if enterpriseInputValid(&bad) {
			t.Fatalf("accepted temperature %v", value)
		}
	}
	zero := 0.0
	in.Temperature = &zero
	if !enterpriseInputValid(&in) {
		t.Fatal("explicit zero rejected")
	}
	c := enterpriseConnectionConfig(in)
	token, err := makeEnterpriseToken("fixture-only", c, 12, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	_, _, cfg, ok := decodeEnterpriseToken(token)
	if !ok || cfg.MaxTokens != 8500 || cfg.Temperature == nil || *cfg.Temperature != 0 {
		t.Fatal("settings lost in transport")
	}
}

func TestEnterpriseQualityWireSettings(t *testing.T) {
	old := enterpriseEndpoint
	defer func() { enterpriseEndpoint = old }()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Error("invalid request")
		}
		if asInt(body["max_tokens"]) != 64 || body["temperature"] != 0.0 || body["enable_thinking"] != true || body["reasoning_effort"] != "high" {
			t.Errorf("settings lost: %v", body)
		}
		encoded, _ := json.Marshal(body["messages"])
		if !strings.Contains(string(encoded), "image_url") {
			t.Error("image silently omitted")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"choices":[{"finish_reason":"length","message":{"content":""}}]}`))
	}))
	defer server.Close()
	enterpriseEndpoint = server.URL
	zero := 0.0
	token, _ := makeEnterpriseToken("fixture", AIConnection{EnterpriseMaxTokens: 4096, EnterpriseTemperature: &zero, EnterpriseThinking: true, EnterpriseReasoning: "high"}, 1, "fixture")
	_, err := compatibleChat(token, map[string]any{"model": "assistance-model", "max_output_tokens": 64, "input": []any{map[string]any{"role": "user", "content": []any{map[string]any{"type": "input_text", "text": "Read fixture"}, map[string]any{"type": "input_image", "image_url": "data:image/jpeg;base64,ZmFrZQ=="}}}}})
	if aiFailureClass(err) != "INCOMPLETE_OUTPUT" {
		t.Fatalf("cap stop accepted or misclassified: %v (%s)", err, aiFailureClass(err))
	}
	payload := map[string]any{}
	applyEnterpriseSettings(payload, enterpriseCallConfig{MaxTokens: 4096}, 8500, false)
	if asInt(payload["max_tokens"]) != 4096 {
		t.Fatal("user ceiling ignored")
	}
}

func TestEnterpriseQualitySettingsMarkup(t *testing.T) {
	b, err := os.ReadFile("web/enterprise_ui.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"ent-max-tokens", "ent-temperature", "ent-profile", "ent-setting-help", "aria-live", "paaEnterpriseHelp"} {
		if !strings.Contains(string(b), id) {
			t.Errorf("missing control/help %s", id)
		}
	}
}

func TestEnterpriseQualityPersonalPersistence(t *testing.T) {
	old := enterpriseEndpoint
	defer func() { enterpriseEndpoint = old }()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"choices":[{"message":{"content":"OK"},"finish_reason":"stop"}]}`))
	}))
	defer provider.Close()
	enterpriseEndpoint = provider.URL
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app := &App{store: store}
	for _, role := range []string{"ANALYST", "VIEWER"} {
		uid := 1
		if role == "VIEWER" {
			uid = 2
		}
		recorder := httptest.NewRecorder()
		app.handleEnterpriseSave(recorder, httptest.NewRequest("POST", "/api/ai/enterprise", strings.NewReader(`{"token":"synthetic-only","maxTokens":4096,"temperature":0,"profile":"custom"}`)), &User{ID: uid, Role: role})
		if recorder.Code != 200 {
			t.Fatalf("ordinary role %s cannot save: %d", role, recorder.Code)
		}
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	if len(store.state.AIConnections) != 2 {
		t.Fatal("connections not independent")
	}
	for _, c := range store.state.AIConnections {
		if c.EnterpriseMaxTokens != 4096 || c.EnterpriseTemperature == nil || *c.EnterpriseTemperature != 0 {
			t.Fatal("personal fields not persisted")
		}
	}
}

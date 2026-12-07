package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSandboxDiagnosticCategories(t *testing.T) {
	for raw, want := range map[string]string{
		"elevated Windows sandbox requires effective `:root` read access":         "SANDBOX_PROFILE_UNSUPPORTED",
		"only managed permission profiles can be enforced by the Windows sandbox": "SANDBOX_PROFILE_UNSUPPORTED",
		"The operation was canceled by the user (1223)":                           "SANDBOX_APPROVAL_CANCELLED",
		"logon failure 1385 secret fixture":                                       "SANDBOX_LOGON_POLICY",
		"unrecognized error with a secret fixture":                                "SANDBOX_SETUP_FAILED",
	} {
		code, detail := assistantSandboxDiagnostic(raw)
		if code != want || strings.Contains(detail, "secret fixture") {
			t.Fatalf("%s %s", code, detail)
		}
	}
}

func TestAssistantProviderTextWithoutCodex(t *testing.T) {
	t.Setenv("PAA_CODEX_PATH", filepath.Join(t.TempDir(), "unavailable"))
	s, a, token := v190Fixture(t)
	secret, e := a.encryptSecret("fixture-provider-key")
	if e != nil {
		t.Fatal(e)
	}
	s.mu.Lock()
	s.state.AIConnections = []AIConnection{{ID: 17, UserID: 1, Provider: "OPENAI", Mode: "API_KEY", Model: "fixture-model", Status: "CONNECTED", IsDefault: true, EncAccess: secret}}
	s.mu.Unlock()
	request := make(chan string, 1)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil || body["model"] != "fixture-model" || r.Header.Get("Authorization") != "Bearer fixture-provider-key" || body["tools"] != nil || body["store"] != false {
			t.Error("unexpected provider request", e)
		}
		raw, _ := json.Marshal(body["input"])
		request <- string(raw)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"output_text":"fixture reply","status":"completed"}`))
	}))
	defer backend.Close()
	original := analysisResponsesURL
	analysisResponsesURL = backend.URL
	defer func() { analysisResponsesURL = original }()
	code, raw := dsReq(t, a, "POST", "/api/assistant/conversations", token, "{}")
	var c assistantConversation
	if code != 201 && code != 200 {
		t.Fatal(code, string(raw))
	}
	if e = json.Unmarshal(raw, &c); e != nil || c.ID == "" {
		t.Fatal(string(raw), e)
	}
	route := "/api/assistant/conversations/" + c.ID
	code, _ = dsReq(t, a, "POST", route+"/send", token, `{"text":"wrong account","textConnectionId":18}`)
	if code != 409 {
		t.Fatal("wrong connection accepted", code)
	}
	code, _ = dsReq(t, a, "POST", route+"/send", token, `{"text":"no resources","textConnectionId":17,"resources":[{"kind":"analysis","id":"11"}]}`)
	if code != 400 {
		t.Fatal("PAA resource accepted", code)
	}
	code, raw = dsReq(t, a, "POST", route+"/send", token, `{"text":"hello fixture","textConnectionId":17}`)
	if code != 202 {
		t.Fatal(code, string(raw))
	}
	select {
	case input := <-request:
		if !strings.Contains(input, "hello fixture") {
			t.Fatal(input)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("provider not reached")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		code, raw = dsReq(t, a, "GET", route, token, "")
		if code == 200 && bytes.Contains(raw, []byte("fixture reply")) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("reply not persisted", string(raw))
}

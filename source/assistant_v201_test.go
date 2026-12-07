package main

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestV201SandboxFailure(t *testing.T) {
	raw := "error creating thread: windows unelevated restricted-token sandbox cannot enforce split filesystem read restrictions directly; refusing to run unsandboxed"
	if !assistantSandboxRejected(raw) || assistantSandboxRejected("invalid token") {
		t.Fatal("sandbox error detection")
	}
}
func TestV201PluginFallback(t *testing.T) {
	s, a, token := v190Fixture(t)
	mockAssistantRuntime(t, a)
	t.Setenv("PAA_TEST_PLUGIN_UNAVAILABLE", "1")
	u, _ := s.authenticateWorkspaceToken(token, false)
	c, err := a.assistantClient(u)
	if err != nil {
		t.Fatal(err)
	}
	cards, warnings, err := c.pluginCatalog(context.Background(), false)
	if err != nil || len(cards) != 1 || !cards[0].Installed || len(warnings) == 0 {
		t.Fatalf("fallback: %v %v %v", cards, warnings, err)
	}
}
func TestV201Composer(t *testing.T) {
	js, err := os.ReadFile("web/assistant.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"asHasDraft", "as-composer-row", "connectionId"} {
		if !strings.Contains(string(js), token) {
			t.Fatalf("missing %s", token)
		}
	}
	if strings.Contains(string(js), "Enter ارسال") {
		t.Fatal("old footer")
	}
}

func TestV201SandboxSetupProtocol(t *testing.T) {
	_, a, token := v190Fixture(t)
	mockAssistantRuntime(t, a)
	status, raw := dsReq(t, a, "GET", "/api/assistant/sandbox", token, "")
	if status != 200 || !strings.Contains(string(raw), `"status":"notConfigured"`) {
		t.Fatalf("readiness returned %d %s", status, raw)
	}
	status, raw = dsReq(t, a, "POST", "/api/assistant/sandbox/setup", token, "{}")
	if status != 200 || !strings.Contains(string(raw), `"started":true`) {
		t.Fatalf("setup returned %d %s", status, raw)
	}
	status, raw = dsReq(t, a, "GET", "/api/assistant/sandbox", token, "")
	if status != 200 || !strings.Contains(string(raw), `"pending":false`) || !strings.Contains(string(raw), "مجوز مدیر ویندوز") {
		t.Fatalf("setup completion returned %d %s", status, raw)
	}
}

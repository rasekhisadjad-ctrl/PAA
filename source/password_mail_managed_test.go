package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"testing"
)

type mailFixtureTransport func(*http.Request) (*http.Response, error)

func (f mailFixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestManagedPasswordMailRequest(t *testing.T) {
	cfg := mailSettings{Provider: "resend", From: "recovery@example.test", Password: "fixture-sending-key"}
	for _, status := range []int{http.StatusOK, http.StatusUnauthorized, http.StatusTooManyRequests} {
		client := &http.Client{Transport: mailFixtureTransport(func(r *http.Request) (*http.Response, error) {
			if r.Method != "POST" || r.URL.String() != "https://api.resend.com/emails" || r.Header.Get("Authorization") != "Bearer fixture-sending-key" {
				t.Fatal("managed mail request incorrect")
			}
			var msg struct {
				From, Subject, Text string
				To                  []string
			}
			if err := json.NewDecoder(r.Body).Decode(&msg); err != nil || msg.From != cfg.From || len(msg.To) != 1 || msg.To[0] != "recipient@example.test" || msg.Subject != "کد بازیابی رمز عبور" || msg.Text != "کد آزمایشی" {
				t.Fatalf("invalid message: %#v, %v", msg, err)
			}
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"id":"test","data":"fixture-sending-key"}`))}, nil
		})}
		err := sendManagedPasswordMail(context.Background(), client, cfg, "recipient@example.test", "کد آزمایشی")
		if (status == 200) != (err == nil) || (err != nil && strings.Contains(err.Error(), "fixture-sending-key")) {
			t.Fatalf("provider response %d: %v", status, err)
		}
	}
}

func TestManagedPasswordMailSettings(t *testing.T) {
	s, a, token := v190Fixture(t)
	s.mu.Lock()
	s.state.Users[0].Role = "ADMIN"
	s.mu.Unlock()
	t.Setenv("PAA_RESEND_API_KEY", "fixture-sending-key")
	t.Setenv("PAA_RESEND_FROM", "")
	status, out := assistantTestRequest(t, a, token, "GET", "/api/admin/mail-settings", nil)
	if status != 200 || out["provider"] != "resend" || out["configured"] != false {
		t.Fatal(status, out)
	}
	t.Setenv("PAA_RESEND_FROM", "recovery@example.test")
	a.resetMailSend = func(_ context.Context, c mailSettings, to, body string) error {
		if c.Provider != "resend" || c.Password != "fixture-sending-key" || !strings.Contains(body, "کد بازیابی") {
			t.Fatal("reset did not use managed config")
		}
		return nil
	}
	status, out = assistantTestRequest(t, a, token, "GET", "/api/admin/mail-settings", nil)
	encoded, _ := json.Marshal(out)
	if status != 200 || out["configured"] != true || out["provider"] != "resend" || strings.Contains(string(encoded), "fixture-sending-key") {
		t.Fatal(status, out)
	}
	status, _ = assistantTestRequest(t, a, token, "PUT", "/api/admin/mail-settings", map[string]any{})
	if status != 409 {
		t.Fatal("managed configuration can be overwritten", status)
	}
	s.mu.RLock()
	email := s.state.Users[0].Email
	s.mu.RUnlock()
	status, out = assistantTestRequest(t, a, "", "POST", "/api/auth/password-reset/request", map[string]any{"email": email})
	if status != 200 || out["challengeId"] == nil {
		t.Fatal(status, out)
	}
}

func TestSidebarRouteSelection(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js required for the sidebar tests")
	}
	if out, err := exec.Command(node, "--test", "tests/sidebar-navigation.test.cjs").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

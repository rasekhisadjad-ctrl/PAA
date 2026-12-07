package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func resetMailFixture(t *testing.T) (*App, string, *string) {
	t.Helper()
	s, a, token := v190Fixture(t)
	a.resetMailSend = func(_ context.Context, _ mailSettings, to, body string) error { return nil }
	cfg := mailSettings{Host: "127.0.0.1", Port: 2525, Mode: "local", From: "noreply@example.test"}
	if e := a.saveMailSettings(cfg); e != nil {
		t.Fatal(e)
	}
	s.mu.Lock()
	s.state.Users[0].Email = "reset@example.test"
	s.mu.Unlock()
	code := ""
	a.resetMailSend = func(_ context.Context, _ mailSettings, to, body string) error {
		if to != "reset@example.test" {
			t.Fatal("wrong recipient")
		}
		code = regexp.MustCompile(`[0-9]{6}`).FindString(body)
		return nil
	}
	return a, token, &code
}
func TestPasswordResetCodeLifecycle(t *testing.T) {
	a, token, code := resetMailFixture(t)
	request := func(email string) (int, map[string]any) {
		return assistantTestRequest(t, a, "", "POST", "/api/auth/password-reset/request", map[string]any{"email": email})
	}
	status, out := request("reset@example.test")
	if status != 200 || *code == "" || out["code"] != nil {
		t.Fatal("code request", status, out)
	}
	challenge := out["challengeId"].(string)
	confirm := func(value string) (int, map[string]any) {
		return assistantTestRequest(t, a, "", "POST", "/api/auth/password-reset/confirm", map[string]any{"email": "reset@example.test", "challengeId": challenge, "code": value, "new_password": "NewPass12345"})
	}
	if status, _ = confirm("0000000"); status == 200 {
		t.Fatal("wrong code accepted")
	}
	if status, out = confirm(*code); status != 200 || out["reset"] != true {
		t.Fatal("valid reset", status, out)
	}
	if status, _ = confirm(*code); status == 200 {
		t.Fatal("replayed code accepted")
	}
	if status, _ = assistantTestRequest(t, a, token, "GET", "/api/auth/me", nil); status != 401 {
		t.Fatal("old session still valid", status)
	}
	status, _ = assistantTestRequest(t, a, "", "POST", "/api/auth/login", map[string]any{"email": "reset@example.test", "password": "NewPass12345"})
	if status != 200 {
		t.Fatal("new password cannot log in", status)
	}
	// Unknown email must not return a different account-existence result.
	status, out = request("missing@example.test")
	if status != 200 || out["challengeId"] == nil {
		t.Fatal("account enumeration", status, out)
	}
	// Expiry is enforced server-side, independent of UI timers.
	a.resetMu.Lock()
	a.resetLimits = nil
	a.resetMu.Unlock()
	status, out = request("reset@example.test")
	if status != 200 {
		t.Fatal(status, out)
	}
	challenge = out["challengeId"].(string)
	a.resetMu.Lock()
	rec := a.resetCodes[challenge]
	rec.Expires = time.Now().Add(-time.Second)
	a.resetCodes[challenge] = rec
	a.resetMu.Unlock()
	if status, _ = confirm(*code); status == 200 {
		t.Fatal("expired code accepted")
	}
}
func TestPasswordResetSMTPAndConfiguration(t *testing.T) {
	s, a, token := v190Fixture(t)
	s.mu.Lock()
	s.state.Users[0].Role = "ADMIN"
	s.mu.Unlock()
	status, _ := assistantTestRequest(t, a, "", "POST", "/api/auth/password-reset/request", map[string]any{"email": "reset@example.test"})
	if status != 503 {
		t.Fatal("missing SMTP falsely accepted", status)
	}
	status, out := assistantTestRequest(t, a, token, "PUT", "/api/admin/mail-settings", map[string]any{"host": "smtp.example.test", "port": 587, "mode": "starttls", "from": "noreply@example.test", "username": "sender", "password": "private-test-secret"})
	if status != 200 {
		t.Fatal(status, out)
	}
	b, e := os.ReadFile(filepath.Join(a.store.DataDir(), "mail-settings.json"))
	if e != nil || strings.Contains(string(b), "private-test-secret") {
		t.Fatal("sender password not encrypted", e)
	}
	status, out = assistantTestRequest(t, a, token, "GET", "/api/admin/mail-settings", nil)
	b, _ = json.Marshal(out)
	if status != 200 || strings.Contains(string(b), "private-test-secret") || out["password"] != nil {
		t.Fatal("secret in public response")
	}
	status, _ = assistantTestRequest(t, a, token, "PUT", "/api/admin/mail-settings", map[string]any{"host": "different.example.test", "port": 587, "mode": "starttls", "from": "noreply@example.test", "username": "sender"})
	if status != 400 {
		t.Fatal("saved credential reused with different SMTP issuer", status)
	}
	w := httptest.NewRecorder()
	a.handleLocalRecovery(w, httptest.NewRequest("POST", "/api/auth/local-recovery", strings.NewReader(`{"email":"x@example.test","new_password":"NewPass123"}`)))
	if w.Code == 200 {
		t.Fatal("legacy bypass")
	}
}

func TestPasswordResetSMTPWireDelivery(t *testing.T) {
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	received := make(chan string, 1)
	go func() {
		conn, e := listener.Accept()
		if e != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		reader := bufio.NewReader(conn)
		_, _ = fmt.Fprint(conn, "220 fixture SMTP\r\n")
		for {
			line, e := reader.ReadString('\n')
			if e != nil {
				return
			}
			command := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(command, "EHLO"), strings.HasPrefix(command, "HELO"):
				_, _ = fmt.Fprint(conn, "250 fixture\r\n")
			case command == "DATA":
				_, _ = fmt.Fprint(conn, "354 send data\r\n")
				var body strings.Builder
				for {
					line, e = reader.ReadString('\n')
					if e != nil {
						return
					}
					if line == ".\r\n" {
						break
					}
					body.WriteString(line)
				}
				received <- body.String()
				_, _ = fmt.Fprint(conn, "250 queued\r\n")
			case command == "QUIT":
				_, _ = fmt.Fprint(conn, "221 bye\r\n")
				return
			default:
				_, _ = fmt.Fprint(conn, "250 OK\r\n")
			}
		}
	}()
	port := listener.Addr().(*net.TCPAddr).Port
	e = sendPasswordMail(context.Background(), mailSettings{Host: "127.0.0.1", Port: port, Mode: "local", From: "sender@example.test"}, "user@example.test", "کد بازیابی شما: 123456")
	if e != nil {
		t.Fatal("SMTP delivery failed", e)
	}
	select {
	case body := <-received:
		if !strings.Contains(body, "123456") || !strings.Contains(body, "To: user@example.test") {
			t.Fatal("SMTP message incorrect")
		}
	case <-time.After(time.Second):
		t.Fatal("SMTP did not receive mail")
	}
	if e = validateMailSettings(mailSettings{Host: "smtp.example.test", Port: 25, Mode: "local", From: "sender@example.test"}); e == nil {
		t.Fatal("remote plaintext SMTP allowed")
	}
}
func TestPasswordResetAttemptBudgetAndMailFailure(t *testing.T) {
	a, _, code := resetMailFixture(t)
	status, out := assistantTestRequest(t, a, "", "POST", "/api/auth/password-reset/request", map[string]any{"email": "reset@example.test"})
	if status != 200 {
		t.Fatal(status, out)
	}
	id := out["challengeId"].(string)
	actual := *code
	wrong := "111111"
	if actual == wrong {
		wrong = "222222"
	}
	for i := 0; i < 5; i++ {
		status, _ = assistantTestRequest(t, a, "", "POST", "/api/auth/password-reset/confirm", map[string]any{"email": "reset@example.test", "challengeId": id, "code": wrong, "new_password": "NewPass12345"})
		if status == 200 {
			t.Fatal("wrong code accepted")
		}
	}
	status, _ = assistantTestRequest(t, a, "", "POST", "/api/auth/password-reset/confirm", map[string]any{"email": "reset@example.test", "challengeId": id, "code": actual, "new_password": "NewPass12345"})
	if status == 200 {
		t.Fatal("attempt budget bypassed")
	}
	status, _ = assistantTestRequest(t, a, "", "POST", "/api/auth/password-reset/request", map[string]any{"email": "reset@example.test"})
	if status != 429 {
		t.Fatal("resend cooldown missing", status)
	}
	a.resetMu.Lock()
	a.resetLimits = nil
	a.resetMu.Unlock()
	a.resetMailSend = func(context.Context, mailSettings, string, string) error { return errors.New("fixture unavailable") }
	status, out = assistantTestRequest(t, a, "", "POST", "/api/auth/password-reset/request", map[string]any{"email": "reset@example.test"})
	if status != 503 || out["challengeId"] != nil {
		t.Fatal("mail failure falsely accepted", status, out)
	}
}

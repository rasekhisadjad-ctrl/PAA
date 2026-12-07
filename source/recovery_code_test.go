package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOfflineRecoveryCode(t *testing.T) {
	_, a, _ := v190Fixture(t)
	email := "new-recovery@example.test"
	register := `{"email":"` + email + `","first_name_fa":"سارا","last_name_fa":"احمدی","password":"first-test-password"}`
	status, raw := dsReq(t, a, "POST", "/api/auth/register", "", register)
	var out struct {
		Token        string
		RecoveryCode string
	}
	if err := json.Unmarshal(raw, &out); status != 200 || err != nil || len(out.RecoveryCode) != 32 || strings.Contains(string(raw), "recoveryCodeDigest") {
		t.Fatal(status, string(raw))
	}
	a.store.mu.RLock()
	u := a.store.userByEmailLocked(email)
	snapshot, err := a.store.marshalSQLiteSnapshotLocked()
	if err != nil || u.RecoveryCodeDigest != recoveryCodeDigest(out.RecoveryCode) || strings.Contains(string(snapshot), out.RecoveryCode) {
		a.store.mu.RUnlock()
		t.Fatal("recovery digest storage invalid")
	}
	a.store.mu.RUnlock()
	if code, _ := dsReq(t, a, "POST", "/api/auth/password-reset/request", "", `{"email":"`+email+`"}`); code != 410 {
		t.Fatal(code)
	}
	prev := out.RecoveryCode
	login := `{"email":"` + email + `","password":"first-test-password","renewRecoveryCode":true}`
	status, raw = dsReq(t, a, "POST", "/api/auth/login", "", login)
	if json.Unmarshal(raw, &out) != nil || status != 200 || out.RecoveryCode == prev || len(out.RecoveryCode) != 32 {
		t.Fatal(status, string(raw))
	}
	reset := func(code string) int {
		n, _ := dsReq(t, a, "POST", "/api/auth/recovery-code", "", `{"email":"`+email+`","code":"`+code+`","new_password":"second-test-password"}`)
		return n
	}
	if reset(prev) != 401 || reset(out.RecoveryCode) != 200 || reset(out.RecoveryCode) != 401 {
		t.Fatal("invalid, valid or replay behavior")
	}
	if code, _ := dsReq(t, a, "GET", "/api/auth/me", out.Token, ""); code != 401 {
		t.Fatal("old session usable", code)
	}
	if code, _ := dsReq(t, a, "POST", "/api/auth/login", "", `{"email":"`+email+`","password":"second-test-password"}`); code != 200 {
		t.Fatal("new password rejected", code)
	}
}

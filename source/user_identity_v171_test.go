package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func v171Request(a *App, method, path, token, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	return w
}

func v171JSON(t *testing.T, body string) map[string]any {
	t.Helper()
	var result map[string]any
	if err := json.Unmarshal([]byte(body), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestV171PersianUserCreationAndSession(t *testing.T) {
	a := testApp(t, false)
	invalid := v171Request(a, http.MethodPost, "/api/auth/register", "", `{"email":"admin@example.com","password":"securepass123","first_name_fa":"John","last_name_fa":"رضایی"}`)
	if invalid.Code != 422 {
		t.Fatalf("non-Persian identity accepted %d: %s", invalid.Code, invalid.Body)
	}
	missing := v171Request(a, http.MethodPost, "/api/auth/register", "", `{"email":"admin@example.com","password":"securepass123"}`)
	if missing.Code != 422 {
		t.Fatalf("empty identity accepted %d: %s", missing.Code, missing.Body)
	}
	registered := v171Request(a, http.MethodPost, "/api/auth/register", "", `{"email":"admin@example.com","password":"securepass123","first_name_fa":"سجاد","last_name_fa":"راسخی"}`)
	if registered.Code != 200 {
		t.Fatalf("registration failed %d %s", registered.Code, registered.Body)
	}
	info := v171JSON(t, registered.Body.String())
	tok, _ := info["token"].(string)
	if tok == "" {
		t.Fatal("session not issued")
	}
	myself := v171Request(a, http.MethodGet, "/api/auth/me", tok, "")
	if myself.Code != 200 || !strings.Contains(myself.Body.String(), "سجاد راسخی") {
		t.Fatalf("me %d %s", myself.Code, myself.Body)
	}
	// Self-edit has been removed from API as well as the sidebar.
	if w := v171Request(a, http.MethodPatch, "/api/auth/profile", tok, `{"full_name":"نام تستی"}`); w.Code != 404 {
		t.Fatalf("self edit still available: %d", w.Code)
	}

	create := v171Request(a, http.MethodPost, "/api/admin/users", tok, `{"email":"analyst@example.com","password":"securepass123","role":"ANALYST","first_name_fa":"مریم","last_name_fa":"محمدی"}`)
	if create.Code != 200 {
		t.Fatalf("admin user create failed: %d %s", create.Code, create.Body)
	}
	created := v171JSON(t, create.Body.String())
	if created["fullName"] != "مریم محمدی" || created["firstNameFa"] != "مریم" || created["lastNameFa"] != "محمدی" {
		t.Fatal("name incorrectly stored", created)
	}
	id := int(created["id"].(float64))
	// Invalid data does not mutate an existing account.
	badEdit := v171Request(a, http.MethodPatch, "/api/admin/users/"+itoa(id), tok, `{"first_name_fa":"Mary","last_name_fa":"محمدی"}`)
	if badEdit.Code != 422 {
		t.Fatalf("invalid admin edit accepted: %d", badEdit.Code)
	}
	edit := v171Request(a, http.MethodPatch, "/api/admin/users/"+itoa(id), tok, `{"first_name_fa":"زهرا","last_name_fa":"احمدی نژاد"}`)
	if edit.Code != 200 || !strings.Contains(edit.Body.String(), "زهرا احمدی نژاد") {
		t.Fatalf("admin edit failed %d %s", edit.Code, edit.Body)
	}
	list := v171Request(a, http.MethodGet, "/api/admin/users", tok, "")
	if list.Code != 200 || !strings.Contains(list.Body.String(), "زهرا احمدی نژاد") {
		t.Fatalf("admin list invalid: %d %s", list.Code, list.Body)
	}
	// Isolation: analyst cannot alter her own or another user's name.
	analyst := v171Request(a, http.MethodPost, "/api/auth/login", "", `{"email":"analyst@example.com","password":"securepass123"}`)
	if analyst.Code != 200 {
		t.Fatalf("analyst login %d", analyst.Code)
	}
	analystToken := v171JSON(t, analyst.Body.String())["token"].(string)
	denied := v171Request(a, http.MethodPatch, "/api/admin/users/"+itoa(id), analystToken, `{"first_name_fa":"ناهید","last_name_fa":"جعفری"}`)
	if denied.Code != 403 {
		t.Fatalf("non-admin could change name: %d", denied.Code)
	}
	// A corrected name is the source for author names in subsequent documentation.
	a.store.mu.RLock()
	owner := a.store.userByIDLocked(id)
	if owner == nil || docAuthorName(map[string]any{"generatedByFullName": owner.FullName}, map[string]any{}) != "زهرا احمدی نژاد" {
		t.Fatal("author did not use corrected Persian name")
	}
	a.store.mu.RUnlock()
}

func TestV171ExistingUsersKeepAccountsAndCanReceivePersianName(t *testing.T) {
	a := testApp(t, true)
	a.store.mu.Lock()
	u := a.store.userByIDLocked(1)
	if u == nil {
		t.Fatal("legacy account lost")
	}
	u.PasswordScheme = "PBKDF2"
	u.PasswordHash, u.Salt = hashPasswordV4("securepass123")
	u.NeedsPasswordReset = false
	tok := a.store.createSessionLocked(1)
	_ = a.store.saveLocked()
	a.store.mu.Unlock()
	before := v171Request(a, http.MethodGet, "/api/admin/users", tok, "")
	if before.Code != 200 || !strings.Contains(before.Body.String(), `"hasPersianName":false`) {
		t.Fatalf("legacy identity not flagged %d %s", before.Code, before.Body)
	}
	update := v171Request(a, http.MethodPatch, "/api/admin/users/1", tok, `{"first_name_fa":"مجتبی","last_name_fa":"رستمی"}`)
	if update.Code != 200 {
		t.Fatalf("legacy account update %d %s", update.Code, update.Body)
	}
	same := a.store.Snapshot()
	if len(same.Teams) != 1 || len(same.Users) != 1 || same.Users[0].Email != "old@example.com" || same.Users[0].FullName != "مجتبی رستمی" {
		t.Fatal("migration damaged legacy data", same.Users)
	}
}

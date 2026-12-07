package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAssistantWorkspaceFacts(t *testing.T) {
	s, a, token := v190Fixture(t)
	s.mu.Lock()
	s.state.Teams[0].TitleFa = "تیم پرداخت-کارت"
	s.state.Businesses = append(s.state.Businesses, BusinessNode{ID: 32, TeamID: 10, Name: "عملیات کارت", NodeType: "MENU"}, BusinessNode{ID: 33, TeamID: 20, Name: "منوی محرمانه", NodeType: "MENU"})
	s.state.Sources = append(s.state.Sources, BusinessSource{ID: 31, BusinessID: 32, Filename: "مستند بازیابی کارت.pdf"})
	s.state.Runs = append(s.state.Runs, AnalysisRun{ID: 76, TeamID: 10, UserID: 1, WorkspaceMode: "personal", APIDocSourceID: 31, CreatedAt: "2026-11-21T18:00:00Z", Status: "FAILED"})
	s.state.Swagger = append(s.state.Swagger, SwaggerVersion{ID: 88, TeamID: 10}, SwaggerVersion{ID: 89, TeamID: 10}, SwaggerVersion{ID: 90, TeamID: 20})
	s.mu.Unlock()
	u, _ := s.authenticateWorkspaceToken(token, false)
	for _, tc := range []struct{ prompt, want, exclude string }{
		{"چند تیم سوئگر دارن؟", "**1 تیم**", "BCP"},
		{"آخرین تحلیل چی بوده؟", "مستند بازیابی کارت", "تحلیل 76"},
		{"تحلیل ۷۶ چیه؟", "ناموفق", "تحلیل ۷۶"},
		{"چه تحلیل‌هایی از تیم کارت انجام شده؟", "مستند بازیابی کارت", "team run"},
		{"تیم کارت چه منوهایی داره؟", "عملیات کارت", "منوی محرمانه"},
	} {
		answer, ok := a.assistantWorkspaceAnswer(u, tc.prompt, nil)
		if !ok || !strings.Contains(answer, tc.want) || strings.Contains(answer, tc.exclude) {
			t.Fatalf("%q: %s", tc.prompt, answer)
		}
	}
	code, raw := dsReq(t, a, "GET", "/api/assistant/resources?kind=analysis&team=10&q=%DB%B7%DB%B6", token, "")
	if code != 200 || !bytes.Contains(raw, []byte("مستند بازیابی کارت")) || bytes.Contains(raw, []byte("تحلیل 76")) {
		t.Fatal(code, string(raw))
	}
	code, raw = dsReq(t, a, "GET", "/api/assistant/resources?kind=analysis&team=20", token, "")
	if code != 200 || strings.TrimSpace(string(raw)) != "[]" {
		t.Fatal(code, string(raw))
	}
}

func TestAssistantArchiveAndPrivate(t *testing.T) {
	_, a, token := v190Fixture(t)
	code, raw := dsReq(t, a, "POST", "/api/assistant/conversations", token, `{"title":"نگه‌داری گفتگو"}`)
	if code != 200 {
		t.Fatal(code, string(raw))
	}
	var c assistantConversation
	_ = json.Unmarshal(raw, &c)
	h, e := a.assistantHub()
	if e != nil {
		t.Fatal(e)
	}
	c.Messages = append(c.Messages, assistantMessage{ID: "answer", Role: "assistant", Text: "پاسخ محفوظ"})
	if e = h.saveConversation(&c); e != nil {
		t.Fatal(e)
	}
	route := "/api/assistant/conversations/" + c.ID
	for _, tc := range []struct{ data, view string }{
		{`{"archived":true}`, "archive"},
		{`{"title":"نام جدید"}`, "archive"},
		{`{"archived":false,"trashed":true}`, "trash"},
		{`{"trashed":false}`, ""},
	} {
		if code, raw := dsReq(t, a, "PATCH", route, token, tc.data); code != 200 {
			t.Fatal(code, string(raw))
		}
		if code, raw := dsReq(t, a, "GET", "/api/assistant/conversations?view="+tc.view, token, ""); code != 200 || !bytes.Contains(raw, []byte(c.ID)) {
			t.Fatal(code, string(raw))
		}
		if code, raw := dsReq(t, a, "GET", route, token, ""); code != 200 || !bytes.Contains(raw, []byte("پاسخ محفوظ")) {
			t.Fatal(code, string(raw))
		}
	}
	_, raw = dsReq(t, a, "POST", "/api/assistant/private", token, `{"chat":"`+c.ID+`","message":"answer"}`)
	if !bytes.Contains(raw, []byte("پاسخ محفوظ")) {
		t.Fatal(string(raw))
	}
}

func TestAssistantMessageTransferOnly(t *testing.T) {
	s, a, token := v190Fixture(t)
	code, raw := dsReq(t, a, "POST", "/api/assistant/conversations", token, `{}`)
	var c assistantConversation
	if code != 200 || json.Unmarshal(raw, &c) != nil {
		t.Fatal(code, string(raw))
	}
	u, _ := s.authenticateWorkspaceToken(token, false)
	work, err := a.assistantChatWork(u, &c)
	if err != nil {
		t.Fatal(err)
	}
	attachmentKey := assistantID()
	dir := filepath.Join(work, "saved", attachmentKey)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "0"), []byte("private bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	c.Messages = append(c.Messages, assistantMessage{ID: "question", Role: "user", Attachments: []string{"input.txt"}, AttachmentKey: attachmentKey})
	h, _ := a.assistantHub()
	if err := h.saveConversation(&c); err != nil {
		t.Fatal(err)
	}
	if code, _ := dsReq(t, a, "POST", "/api/assistant/private", token, `{"text":"raw input"}`); code != 400 {
		t.Fatal(code)
	}
	code, raw = dsReq(t, a, "POST", "/api/assistant/private", token, `{"chat":"`+c.ID+`","message":"question"}`)
	var item assistantSavedItem
	if code != 201 || json.Unmarshal(raw, &item) != nil || len(item.Files) != 1 {
		t.Fatal(code, string(raw))
	}
	download := "/api/assistant/private/" + item.ID + "/files/0"
	if code, raw = dsReq(t, a, "GET", download, token, ""); code != 200 || string(raw) != "private bytes" {
		t.Fatal(code, string(raw))
	}
	s.mu.Lock()
	other := s.createSessionLocked(2)
	s.mu.Unlock()
	if code, _ = dsReq(t, a, "GET", download, other, ""); code != 404 {
		t.Fatal(code)
	}
	if code, _ = dsReq(t, a, "POST", "/api/assistant/private", other, `{"chat":"`+c.ID+`","message":"question"}`); code != 404 {
		t.Fatal(code)
	}
}

func TestAssistantPrivateItemDelete(t *testing.T) {
	s, a, token := v190Fixture(t)
	h, err := a.assistantHub()
	if err != nil {
		t.Fatal(err)
	}
	id := assistantID()
	item := assistantSavedItem{ID: id, Text: "saved copy", Files: []string{"file.txt"}}
	if err := h.save("user/1/saved", []assistantSavedItem{item}); err != nil {
		t.Fatal(err)
	}
	if err := h.save("user/2/saved", []assistantSavedItem{{ID: assistantID(), Text: "other owner"}}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.DataDir(), "assistant-private", "1", id)
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "0"), []byte("bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	other := s.createSessionLocked(2)
	s.mu.Unlock()
	route := "/api/assistant/private/" + id
	for _, tc := range []struct {
		token string
		want  int
	}{{"", 401}, {other, 404}, {token, 204}, {token, 404}} {
		if code, raw := dsReq(t, a, "DELETE", route, tc.token, ""); code != tc.want {
			t.Fatal(code, string(raw))
		}
	}
	if code, _ := dsReq(t, a, "GET", route+"/files/0", token, ""); code != 404 {
		t.Fatal(code)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if code, raw := dsReq(t, a, "GET", "/api/assistant/private", other, ""); code != 200 || !bytes.Contains(raw, []byte("other owner")) {
		t.Fatal(code, string(raw))
	}
}

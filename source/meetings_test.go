package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func meetingFixture(t *testing.T) (*App, string) {
	s, a, token := v190Fixture(t)
	secret, err := a.encryptSecret("test-key")
	if err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.state.AIConnections = []AIConnection{
		{ID: 17, UserID: 1, Mode: "API_KEY", Provider: "OPENAI", Status: "CONNECTED", Model: "analysis", IsDefault: true},
		{ID: 18, UserID: 2, Mode: "API_KEY", Provider: "OPENAI", Status: "CONNECTED", Model: "other"},
		{ID: 19, UserID: 1, Mode: "API_KEY", Provider: "OPENAI", Status: "CONNECTED", Model: "meeting", EncAccess: secret},
	}
	s.mu.Unlock()
	return a, token
}

func TestMeetingOwnerAndSettings(t *testing.T) {
	a, token := meetingFixture(t)
	for _, item := range []struct {
		id    int
		model string
		ok    bool
	}{{18, "other", false}, {19, "other", false}, {19, "meeting", true}} {
		code, _ := dsReq(t, a, "PUT", "/api/meetings/settings", token, fmt.Sprintf(`{"connectionId":%d,"model":%q}`, item.id, item.model))
		if (code == 200) != item.ok {
			t.Fatal(code, item)
		}
	}
	code, raw := dsReq(t, a, "GET", "/api/meetings/settings", token, "")
	if code != 200 || !strings.Contains(string(raw), `"model":"meeting"`) || !a.store.state.AIConnections[0].IsDefault || a.store.state.AIConnections[0].Model != "analysis" {
		t.Fatal(code, string(raw))
	}
}

func TestMeetingTransport(t *testing.T) {
	a, tok := meetingFixture(t)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(raw), `"model":"meeting"`) || strings.Contains(string(raw), "team run") || r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("unexpected provider, model or evidence")
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"output_text":"meeting answer","status":"completed"}`)
	}))
	defer api.Close()
	old := analysisResponsesURL
	analysisResponsesURL = api.URL
	defer func() { analysisResponsesURL = old }()
	data := `{"connectionId":19,"model":"meeting","title":"API review","roles":["api","qa"],"analysisId":11,"consent":true}`
	if code, _ := dsReq(t, a, "POST", "/api/meetings", tok, strings.Replace(data, ":11", ":12", 1)); code < 400 {
		t.Fatal("wrong workspace allowed")
	}
	code, raw := dsReq(t, a, "POST", "/api/meetings", tok, data)
	var m meetingRoom
	if code != 200 || json.Unmarshal(raw, &m) != nil || m.ID == "" {
		t.Fatal(code, string(raw))
	}
	path := "/api/meetings/" + m.ID
	post := func(op string, want int) {
		t.Helper()
		code, raw := dsReq(t, a, "POST", path, tok, op)
		if code != want {
			t.Fatal(code, string(raw))
		}
		if code == 200 && json.Unmarshal(raw, &m) != nil {
			t.Fatal("decode")
		}
	}
	post(`{"action":"ask","revision":1,"text":"Check the API"}`, 200)
	post(`{"action":"next","revision":2}`, 200)
	post(`{"action":"next","revision":2}`, 409)
	if len(m.Messages) != 2 || m.Messages[1].Text != "meeting answer" || len(m.Pending) != 1 {
		t.Fatal(m)
	}
	if err := a.store.selectWorkspace(tok, "team", 10); err != nil {
		t.Fatal(err)
	}
	if status, _ := dsReq(t, a, "GET", path, tok, ""); status != 404 {
		t.Fatal("cross-workspace room access", status)
	}
}

func TestMeetingSurface(t *testing.T) {
	for _, file := range []string{"web/meetings.js", "web/meetings.css", "web/index.html"} {
		b, err := webFS.ReadFile(file)
		if err != nil || !strings.Contains(string(b), "meeting") {
			t.Fatal(file, err)
		}
	}
}

func TestMeetingRecoveryAndIsolation(t *testing.T) {
	a, tok := meetingFixture(t)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "service unavailable", 503)
	}))
	defer api.Close()
	old := analysisResponsesURL
	analysisResponsesURL = api.URL
	defer func() { analysisResponsesURL = old }()
	data := `{"connectionId":19,"model":"meeting","title":"Review","roles":["dev"],"analysisId":11,"consent":true}`
	code, b := dsReq(t, a, "POST", "/api/meetings", tok, data)
	var m meetingRoom
	if code != 200 || json.Unmarshal(b, &m) != nil || m.ID == "" {
		t.Fatal(code, string(b))
	}
	path := "/api/meetings/" + m.ID
	if code, _ = dsReq(t, a, "POST", path, tok, `{"action":"ask","revision":1,"text":"Risk?"}`); code != 200 {
		t.Fatal(code)
	}
	if code, _ = dsReq(t, a, "POST", path, tok, `{"action":"next","revision":2}`); code != 502 {
		t.Fatal(code)
	}
	code, b = dsReq(t, a, "GET", path, tok, "")
	if code != 200 || json.Unmarshal(b, &m) != nil || m.Revision != 2 || len(m.Pending) != 1 || m.Pending[0] != "dev" || len(m.Messages) != 1 {
		t.Fatal("turn lost", string(b))
	}
	a.store.mu.Lock()
	a.store.state.Runs[0].Analysis["documentTitle"] = "revision two"
	other := a.store.createSessionLocked(2)
	a.store.mu.Unlock()
	if code, _ = dsReq(t, a, "GET", path, other, ""); code != 404 {
		t.Fatal("other host read the meeting")
	}
	if code, _ = dsReq(t, a, "POST", path, tok, `{"action":"next","revision":2}`); code != 409 {
		t.Fatal("accepted changed evidence")
	}
	if code, _ = dsReq(t, a, "GET", path, tok, ""); code != 200 {
		t.Fatal("history lost")
	}
	if code, _ = dsReq(t, a, "POST", path, tok, `{"action":"delete","revision":2}`); code != 200 {
		t.Fatal("cannot delete")
	}
	if code, _ = dsReq(t, a, "GET", path, tok, ""); code != 404 {
		t.Fatal("room still present")
	}
}

func TestMeetingEnterpriseTransport(t *testing.T) {
	a, tok := meetingFixture(t)
	c := a.store.state.AIConnections[2]
	c.Mode, c.Provider, c.Model = "ENTERPRISE_CHAT", enterpriseProvider, "assistance-model"
	c.EnterpriseThinking = true
	c.EnterpriseMaxTokens = 3000
	c.EnterpriseDevModel = "developer-model"
	c.EnterpriseDevVerifiedAt = "verified"
	a.store.state.AIConnections[2] = c
	u := &User{ID: 1}
	if _, ok := a.meetingConnection(u, meetingChoice{19, "developer-model"}); !ok {
		t.Fatal("verified secondary model lost after cache expiry")
	}
	if _, ok := a.meetingConnection(u, meetingChoice{19, "unknown"}); ok {
		t.Fatal("unexpected model")
	}
	previous := enterpriseEndpoint
	defer func() { enterpriseEndpoint = previous }()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil || body["model"] != "assistance-model" || asInt(body["max_tokens"]) <= 520 || asInt(body["max_tokens"]) > 3000 || r.Header.Get("x-user-id") != "1" || r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("enterprise settings")
		}
		if _, ok := anyMap(asSlice(body["messages"])[1])["content"].(string); !ok {
			t.Error("expected plain text")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"Ready"}}],"usage":{"total_tokens":25,"prompt_tokens":22,"completion_tokens":3}}`)
	}))
	defer api.Close()
	enterpriseEndpoint = api.URL + "/v1/chat/completions"
	m := meetingRoom{ID: assistantID(), Scope: "daily", Roles: []string{"chair", "qa"}, Budget: -1}
	v, e := a.meetingReply(context.Background(), c, u, &m, "chair", "", "en")
	if e != nil || v != "Ready" || m.Usage.TotalTokens != 25 {
		t.Fatal("enterprise turn", e, m.Usage)
	}
	if code := meetingFailure(fmt.Errorf("HTTP 403 private details")); code != "permission" {
		t.Fatal(code)
	}
	if status, _ := dsReq(t, a, "PUT", "/api/meetings/settings", tok, `{"requireHostEnd":true}`); status != 200 {
		t.Fatal(status)
	}
	status, b := dsReq(t, a, "POST", "/api/meetings", tok, `{"connectionId":19,"model":"assistance-model","consent":true,"title":"sample","roles":["chair"]}`)
	var created meetingRoom
	if status != 200 || json.Unmarshal(b, &created) != nil || !created.RequireHostEnd {
		t.Fatal(status)
	}
}

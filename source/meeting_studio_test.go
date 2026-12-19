package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStudioNames(t *testing.T) {
	m := meetingRoom{Roles: []string{"chair", "arch", "qa"}}
	for _, tc := range []struct{ q, w string }{{"کاوه نظرت چیه؟", "arch"}, {"سارا نظر کاوه رو بپرس", "chair,arch"}, {"سلام بچه‌ها چطورین؟", "chair,arch,qa"}, {"Kaveh, what do you think?", "arch"}} {
		if !m.prepareRound(meetingInput{Action: "ask", Text: tc.q}) || strings.Join(m.Pending, ",") != tc.w {
			t.Fatal(tc, m.Pending)
		}
	}
	m.Profiles = map[string]meetingProfile{"arch": {Name: "نیما"}}
	m.prepareRound(meetingInput{Action: "ask", Text: "نیما نظرت چیه؟"})
	raw, _ := m.meetingPrompt("arch", "")
	if strings.Join(m.Pending, ",") != "arch" || !strings.Contains(raw, "نیما") || !strings.Contains(raw, "سارا") {
		t.Fatal(raw)
	}
	m.prepareRound(meetingInput{Action: "ask", Text: "نیما", Target: "qa"})
	if m.Pending[0] != "qa" {
		t.Fatal("explicit selection")
	}
}
func TestStudioSpend(t *testing.T) {
	a, tok := meetingFixture(t)
	c, b := dsReq(t, a, "POST", "/api/meetings", tok, `{"title":"Test","roles":["qa"],"model":"meeting","connectionId":19,"consent":true}`)
	var m meetingRoom
	if c != 200 || json.Unmarshal(b, &m) != nil || m.Budget != -1 || !m.setBudget(4000) || m.setBudget(0) || !m.setBudget(-1) {
		t.Fatal(c, m.Budget)
	}
}
func TestStudioSurface(t *testing.T) {
	for _, f := range []string{"meeting_faces.css", "meeting_studio.js", "meeting_stage.css"} {
		if b, e := webFS.ReadFile("web/" + f); e != nil || len(b) < 500 {
			t.Fatal(f)
		}
	}
}
func TestStudioReceipt(t *testing.T) {
	a, tok := meetingFixture(t)
	u, _ := a.store.authenticateWorkspaceToken(tok, false)
	m := meetingRoom{ID: assistantID(), Roles: []string{"docs"}, Title: "Test"}
	m.stageDecision("Check boundaries")
	if m.Draft == nil || m.Draft.Advisor != "docs" || len(m.Documents) != 0 {
		t.Fatal("premature publish")
	}
	if a.documentStep(u, tok, &m, meetingInput{Action: "approve", Target: m.Draft.ID}) != nil {
		t.Fatal("approval")
	}
	h, _ := a.assistantHub()
	if h.save("user/1/meeting/personal/0/"+m.ID, m) != nil {
		t.Fatal("save")
	}
	c, b := dsReq(t, a, "GET", "/api/meetings/receipts", tok, "")
	if c != 200 || !strings.Contains(string(b), "docs") || strings.Contains(string(b), "Check boundaries") {
		t.Fatal(c, string(b))
	}
	if a.store.selectWorkspace(tok, "team", 10) != nil {
		t.Fatal("switch")
	}
	_, b = dsReq(t, a, "GET", "/api/meetings/receipts", tok, "")
	if strings.Contains(string(b), m.ID) {
		t.Fatal("leak")
	}
}
func TestStudioVoiceFallback(t *testing.T) {
	a, tok := meetingFixture(t)
	t.Setenv("PAA_PIPER_BIN", "")
	c, _ := dsReq(t, a, "POST", "/api/meetings/voice", tok, `{"text":"test","locale":"fa"}`)
	if c != http.StatusServiceUnavailable {
		t.Fatal(c)
	}
}

func TestStudioReportAndInvitation(t *testing.T) {
	a, tok := meetingFixture(t)
	u, _ := a.store.authenticateWorkspaceToken(tok, false)
	m := meetingRoom{Roles: []string{"chair"}}
	m.acceptTurn("chair", "Need an API expert\n[[invite:api]]", "now")
	if m.Suggestion != "api" || len(m.Roles) != 1 || m.Messages[0].Text != "Need an API expert" {
		t.Fatal(m.Suggestion)
	}
	if a.attachReport(u, &m, "models", 20) || !a.attachReport(u, &m, "models", 10) {
		t.Fatal("scope")
	}
	b, ok := a.meetingEvidence(u, &m, true)
	if !ok || !strings.Contains(b, "models") || a.attachReport(u, &m, "daily", 20) {
		t.Fatal("bad report")
	}
	if !a.attachReport(u, &m, "daily", 10) || m.ReportDay == "" {
		t.Fatal("missing daily")
	}
}

func TestStudioContract(t *testing.T) {
	a, tok := meetingFixture(t)
	u, _ := a.store.authenticateWorkspaceToken(tok, false)
	path := filepath.Join(t.TempDir(), "current.json")
	if err := os.WriteFile(path, []byte(`{"openapi":"3.0.0","paths":{"/items":{"get":{"description":"SECRET","responses":{"200":{"description":"OK"}}}}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	a.store.state.Swagger = []SwaggerVersion{{ID: 9, VersionNo: 3, TeamID: 10, IsCurrent: true, Path: path}}
	m := meetingRoom{TeamID: 10, Scope: "swagger", Roles: []string{"chair", "qa", "api"}}
	m.prepareRound(meetingInput{Action: "ask", Text: "بررسی قرارداد"})
	m.Pending = m.Pending[1:]
	m.acceptTurn("chair", "سوئگر نداریم\n[[ask:host]]", "now")
	if m.QuestionTo != "" || strings.Join(m.Pending, ",") != "api,qa,chair" {
		t.Fatal(m.Pending)
	}
	a.loadContract(u, &m, "api")
	if m.Contract == nil || m.Contract.ID != 9 || !strings.Contains(strings.Join(m.Contract.Operations, " "), "GET /items") {
		t.Fatal(m.Contract)
	}
	m.Pending = m.Pending[1:]
	m.acceptTurn("api", "نسخه فعال آماده است", "now")
	raw, _ := m.meetingPrompt("qa", "")
	if m.Shared[2].Version != 3 || !strings.Contains(raw, "/items") || strings.Contains(raw, "SECRET") {
		t.Fatal("evidence")
	}
	for _, v := range []meetingRoom{{Scope: "swagger", TeamID: 20}, {Scope: "swagger", TeamID: 10, meetingLive: meetingLive{Private: true}}, {Scope: "daily", TeamID: 10}, {Scope: "swagger", TeamID: 11}} {
		v.ReviewContract = true
		a.loadContract(u, &v, "api")
		if v.Contract != nil {
			t.Fatal("scope")
		}
	}
	if cleanMeetingReply("سلام ,  بچه ها ?\n\n\nAPI /a?b=1") != "سلام، بچه‌ها؟\n\nAPI /a?b=1" {
		t.Fatal("format")
	}
}

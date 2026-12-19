package main

import (
	"encoding/json"
	"net/http"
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

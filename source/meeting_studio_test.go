package main

import (
	"context"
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

func TestStudioSelection(t *testing.T) {
	a, tok := meetingFixture(t)
	u, _ := a.store.authenticateWorkspaceToken(tok, false)
	run := a.store.runByIDLocked(11)
	run.Analysis["businessRules"] = []any{"shown rule", "unselected text"}
	a.store.state.Reviews = []ReviewDecision{{RunID: 11, Title: "Unclear contract", Question: "Check boundary"}, {RunID: 12, Question: "foreign content"}}
	c, b := dsReq(t, a, "GET", "/api/meetings/sources?analysisId=11", tok, "")
	var rows []meetingItem
	if c != 200 || json.Unmarshal(b, &rows) != nil || strings.Contains(string(b), "foreign content") {
		t.Fatal(c)
	}
	m := meetingRoom{AnalysisID: 11}
	for _, r := range rows {
		if r.Label == "shown rule" || r.Kind == "review" {
			m.Picks = append(m.Picks, r.Ref)
		}
	}
	raw, ok := a.meetingEvidence(u, &m, true)
	if len(m.Picks) != 2 || !ok || !strings.Contains(raw, "Check boundary") || strings.Contains(raw, "unselected text") {
		t.Fatal(raw)
	}
	m.Picks = append(m.Picks, "forged")
	if _, ok = a.meetingEvidence(u, &m, true); ok {
		t.Fatal("unbound selection")
	}
	m.Picks = m.Picks[:2]
	a.store.state.Reviews[0].Question = "different"
	if _, ok = a.meetingEvidence(u, &m, true); ok {
		t.Fatal("stale review")
	}
	m.Messages = []meetingMessage{{"host", "Focus on deadlines", "now"}, {"decision", "Keep audit", "now"}}
	m.recordArrival("api")
	raw, _ = m.meetingPrompt("api", "")
	if !strings.Contains(raw, "arrivalBrief") || !strings.Contains(raw, "Keep audit") {
		t.Fatal("brief")
	}
}
func TestStudioPCM(t *testing.T) {
	a, tok := meetingFixture(t)
	t.Setenv("PAA_WHISPER_BIN", "")
	c, _ := dsReq(t, a, "POST", "/api/meetings/transcribe", tok, "x")
	if c != 400 {
		t.Fatal(c)
	}
	wav := meetingWAV(make([]byte, 32000))
	if len(wav) != 32044 || string(wav[:4]) != "RIFF" || string(wav[8:12]) != "WAVE" || wav[24] != 128 || wav[25] != 62 {
		t.Fatal("invalid header")
	}
}

func TestStudioStartOnce(t *testing.T) {
	a, tok := meetingFixture(t)
	c, b := dsReq(t, a, "POST", "/api/meetings", tok, `{"title":"Topic","model":"meeting","connectionId":19,"roles":["chair","api"],"consent":true}`)
	var m meetingRoom
	if c != 200 || json.Unmarshal(b, &m) != nil {
		t.Fatal(c)
	}
	path := "/api/meetings/" + m.ID
	c, b = dsReq(t, a, "POST", path, tok, `{"revision":1,"action":"openDiscussion"}`)
	if c != 200 || json.Unmarshal(b, &m) != nil || strings.Join(m.Pending, ",") != "chair,api" || len(m.Messages) != 0 {
		t.Fatal(c)
	}
	c, _ = dsReq(t, a, "POST", path, tok, `{"revision":2,"action":"openDiscussion"}`)
	if c != 409 {
		t.Fatal("duplicate start")
	}
}
func TestStudioVideoGuard(t *testing.T) {
	t.Setenv("PAA_AVATAR_RENDERER", "")
	if renderMeetingClip(context.Background(), "host", t.TempDir(), "input.wav") != "" {
		t.Fatal("host rendering")
	}
	if renderMeetingClip(context.Background(), "chair", t.TempDir(), "input.wav") != "" {
		t.Fatal("absent renderer")
	}
}

func TestStudioOperationSelection(t *testing.T) {
	a, tok := meetingFixture(t)
	u, _ := a.store.authenticateWorkspaceToken(tok, false)
	path := filepath.Join(t.TempDir(), "sample.json")
	if err := os.WriteFile(path, []byte(`{"openapi":"3.0.0","paths":{"/first":{"get":{"responses":{}}},"/other":{"post":{"responses":{}}}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	a.store.state.Swagger = []SwaggerVersion{{ID: 33, TeamID: 10, VersionNo: 7, IsCurrent: true, Path: path}}
	c, b := dsReq(t, a, "GET", "/api/meetings/sources?swaggerTeam=10", tok, "")
	var rows []meetingItem
	if c != 200 || json.Unmarshal(b, &rows) != nil || len(rows) != 2 {
		t.Fatal(c, string(b))
	}
	m := meetingRoom{TeamID: 10, Scope: "swagger", Picks: []string{rows[0].Ref}}
	raw, ok := a.meetingEvidence(u, &m, true)
	if !ok || !strings.Contains(raw, rows[0].Label) || strings.Contains(raw, rows[1].Label) {
		t.Fatal(raw)
	}
	m.ReviewContract = true
	a.loadContract(u, &m, "api")
	if m.Contract == nil || len(m.Contract.Operations) != 1 {
		t.Fatal("unfiltered card")
	}
	a.store.state.Swagger[0].ID++
	if _, ok = a.meetingEvidence(u, &m, true); ok {
		t.Fatal("stale contract")
	}
	if c, _ := dsReq(t, a, "GET", "/api/meetings/sources?swaggerTeam=20", tok, ""); c == 200 {
		t.Fatal("foreign team")
	}
	m = meetingRoom{Picks: []string{"test"}}
	raw, _ = m.meetingPrompt("ba", `{"businessRules":["business"],"services":["technical"]}`)
	if !strings.Contains(raw, "business") || strings.Contains(raw, "technical") {
		t.Fatal(raw)
	}
}

func TestStudioInviteHandoff(t *testing.T) {
	m := meetingRoom{Roles: []string{"chair", "qa"}, Title: "Bulk updates", Messages: []meetingMessage{{"host", strings.Repeat("x", 280) + "never-include-tail", "t"}}}
	m.acceptTurn("qa", "Do failed rows have a result?\n[[invite:api]]", "t")
	if m.Suggestion != "api" || m.ProposalTurn != 2 || len(m.Pending) != 0 {
		t.Fatal("unapproved invitation")
	}
	in := meetingInput{Target: "api", Text: "Check each row", AnswerNow: true}
	m.Private = true
	if m.admit(in, "t") {
		t.Fatal("private")
	}
	m.Private = false
	m.Pending = []string{"chair"}
	if m.admit(in, "t") {
		t.Fatal("busy")
	}
	m.Pending = nil
	if m.admit(meetingInput{Target: "arch", AnswerNow: true}, "t") {
		t.Fatal("wrong role")
	}
	if !m.admit(in, "t") || m.admit(in, "t") || strings.Join(m.Pending, ",") != "api" {
		t.Fatal("duplicate or lost answer")
	}
	if len(m.Invitations) != 1 || m.Invitations[0].Requester != "qa" || m.Invitations[0].Turn != 2 {
		t.Fatal("history")
	}
	raw, _ := m.meetingPrompt("api", "")
	if strings.Contains(raw, "never-include-tail") || !strings.Contains(raw, "failed rows") {
		t.Fatal("brief")
	}
	m.Pending = nil
	m.acceptTurn("api", "Need an example\n[[invite:dev]]", "t")
	if m.Suggestion != "" {
		t.Fatal("invitation cascade")
	}
	raw, _ = m.meetingPrompt("api", "")
	if strings.Contains(raw, "never-include-tail") || strings.Contains(raw, "arrivalBrief") {
		t.Fatal("history exposed after first answer")
	}
	m.acceptTurn("qa", "Check storage\n[[invite:data]]", "t")
	m.dismissProposal("t")
	if m.Suggestion != "" || m.Invitations[1].Outcome != "dismissed" || m.admit(meetingInput{Target: "data", AnswerNow: true}, "t") {
		t.Fatal("dismiss")
	}
	if !m.admit(meetingInput{Target: "data"}, "t") || len(m.Pending) != 0 {
		t.Fatal("plain invitation")
	}
}

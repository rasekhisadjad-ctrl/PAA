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

func TestStudioPeerContext(t *testing.T) {
	m := meetingRoom{Roles: []string{"chair", "api"}}
	for i := 0; i < 10; i++ {
		m.Messages = append(m.Messages, meetingMessage{"decision", strings.Repeat("x", 680), "t"})
	}
	host := strings.Repeat("ح", 3900)
	m.Messages = append(m.Messages, meetingMessage{"host", host, "t"})
	m.acceptTurn("chair", strings.Repeat("درخواست ", 250)+"نیکا، مهلت چقدره؟\n[[ask:api]]", "t")
	var prompt struct {
		Turns             [][]string
		Addressed         []string
		AnswerParticipant string
	}
	raw, _ := m.meetingPrompt("api", "")
	if json.Unmarshal([]byte(raw), &prompt) != nil || len(prompt.Turns) < 2 {
		t.Fatal("lost the active question")
	}
	last := len(prompt.Turns) - 1
	if strings.Join(prompt.Addressed, ",") != "api" || prompt.AnswerParticipant != "chair" || prompt.Turns[last-1][1] != host || !strings.HasSuffix(prompt.Turns[last][1], "مهلت چقدره؟") || len(prompt.Turns[last][1]) > 1024 || strings.Contains(raw, "�") {
		t.Fatal("incorrect or unbounded handoff")
	}
	m.JoinedAt = map[string]int{"api": len(m.Messages)}
	raw, _ = m.meetingPrompt("api", "")
	if strings.Contains(raw, "مهلت") || strings.Contains(raw, host) {
		t.Fatal("pre-admission transcript")
	}
	m.JoinedAt = nil
	m.Blind = 1
	raw, _ = m.meetingPrompt("api", "")
	if strings.Contains(raw, "مهلت") {
		t.Fatal("blind assessment leak")
	}
}

func TestStudioPeerBoundaries(t *testing.T) {
	for _, line := range []string{"میشه نیکا اینو بررسی کنی؟", "Thanks. Nika, can you check?", "خب، نیکا جان، نظرت چیه؟"} {
		m := meetingRoom{Roles: []string{"chair", "api", "qa"}}
		m.prepareRound(meetingInput{Action: "ask", Text: "سارا نظرت چیه؟"})
		m.Pending = nil
		m.acceptTurn("chair", line, "t")
		if m.QuestionTo != "api" || strings.Join(m.Pending, ",") != "api" {
			t.Fatal(line)
		}
		raw, _ := m.meetingPrompt("api", "")
		var p struct{ Addressed []string }
		if json.Unmarshal([]byte(raw), &p) != nil || strings.Join(p.Addressed, ",") != "api" {
			t.Fatal("answer was addressed to the previous participant")
		}
	}
	for _, line := range []string{"نیکا گفت درست شده؟", "Nika said it was fixed?", "نیکا، بررسی کن\n[[ask:security]]", "نیکا، بررسی کن\n[[invite:api]]"} {
		m := meetingRoom{Roles: []string{"chair", "api"}}
		m.acceptTurn("chair", line, "t")
		if len(m.Pending) != 0 || m.Suggestion != "" || strings.Contains(m.Messages[0].Text, "[[") {
			t.Fatal(line)
		}
	}
}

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

func TestStudioConversationalTurns(t *testing.T) {
	d := meetingRoom{Roles: []string{"docs"}, DocumentRequest: true, meetingLive: meetingLive{Documents: []meetingDocument{{ID: "base", Text: "before", Title: "Minutes"}}}}
	d.acceptTurn("docs", "after", "now")
	if d.Draft == nil || d.Draft.Kind != "update" || d.Draft.Text != "before\n\nafter" || d.Documents[0].Text != "before" || len(d.Receipts) != 0 {
		t.Fatal("draft must wait for host")
	}
	m := meetingRoom{Roles: []string{"chair", "arch", "api", "qa"}}
	for _, line := range []string{"یکی برای کاوه توضیح بده", "Sara, explain this to Kaveh"} {
		if !m.prepareRound(meetingInput{Action: "ask", Text: line}) || strings.Join(m.Pending, ",") != "chair" {
			t.Fatal(m.Pending)
		}
	}
	m.prepareRound(meetingInput{Action: "ask", Text: "نظر همه چیه؟"})
	m.Pending = nil
	m.acceptTurn("qa", "نیکا، اینو بگو لطفاً.", "t")
	if strings.Join(m.Pending, ",") != "api" || m.QuestionTo != "api" {
		t.Fatal(m.Pending)
	}
	m.Pending = nil
	m.acceptTurn("api", "کاوه گفت بررسی شده.", "t")
	if len(m.Pending) > 0 {
		t.Fatal("indirect reference routed")
	}
	m.prepareRound(meetingInput{Action: "ask", Roles: []string{"chair", "qa"}})
	m.Pending = nil
	m.acceptTurn("chair", "Nika, please check this?", "t")
	if len(m.Pending) > 0 {
		t.Fatal("subset leak")
	}
	m.prepareRound(meetingInput{Action: "ask", Text: "سارا نظرت چیه؟"})
	m.Pending = nil
	m.acceptTurn("chair", "نیکا اینو می‌گی؟", "t")
	if m.QuestionTo != "api" {
		t.Fatal("missed direct question")
	}
}

func TestStudioWorkspaceBrief(t *testing.T) {
	a, tok := meetingFixture(t)
	u, _ := a.store.authenticateWorkspaceToken(tok, false)
	m := meetingRoom{Scope: "team", WorkspaceWide: true}
	raw, ok := a.meetingEvidence(u, &m, true)
	if !ok || !strings.Contains(raw, "private run") || strings.Contains(raw, "team run") || len(m.VisibleTeams) == 0 {
		t.Fatal("workspace filter")
	}
	a.store.state.Members = nil
	if _, ok := a.meetingEvidence(u, &m, false); ok {
		t.Fatal("revocation")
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
	for _, f := range []string{"meeting_faces.css", "meeting_studio.js", "meeting_stage.css", "meeting_motion.js"} {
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
	t.Setenv("PAA_VITS_PYTHON", "")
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

func TestStudioDelegation(t *testing.T) {
	m := meetingRoom{Roles: []string{"chair", "ba"}, Title: "Batch", Budget: -1}
	if m.delegate("chair", true) || m.delegate("invalid", true) || !m.delegate("api", true) {
		t.Fatal("grant scope")
	}
	m.prepareRound(meetingInput{Action: "ask", Text: "partial failure"})
	m.Pending = m.Pending[1:]
	m.acceptTurn("chair", "Can we check per-row outcomes?\n[[invite:api]]", "t")
	if len(m.Roles) != 2 || len(m.Pending) != 1 {
		t.Fatal("interrupted another speaker")
	}
	m.Pending = nil
	m.acceptTurn("ba", "I will check the business rules.", "t")
	if m.InvitedSpeaker != "api" || len(m.Pending) != 1 || m.Pending[0] != "api" || len(m.Delegated) != 0 || len(m.Invitations) != 1 || m.Invitations[0].Outcome != "delegated" {
		t.Fatal("not scheduled exactly once", m)
	}
	if !strings.Contains(m.Messages[len(m.Messages)-1].Text, "نیکا") {
		t.Fatal("no explanation")
	}
	m.Pending = nil
	m.acceptTurn("api", "One question\n[[invite:qa]]", "t")
	if len(m.Pending) > 0 || m.Suggestion != "" || len(m.Invitations) != 1 {
		t.Fatal("cascade")
	}
	if !m.delegate("qa", true) || !m.delegate("qa", false) {
		t.Fatal("revoke")
	}
	m.prepareRound(meetingInput{Action: "ask", Text: "next"})
	m.Pending = nil
	m.acceptTurn("chair", "Need test cases\n[[invite:qa]]", "t")
	if m.Suggestion != "qa" || len(m.Pending) > 0 {
		t.Fatal("revocation ignored")
	}
	m.dismissProposal("t")
	m.Private = true
	if m.delegate("qa", true) {
		t.Fatal("private")
	}
	m.Private = false
	if !m.delegate("qa", true) {
		t.Fatal("grant")
	}
	m.prepareRound(meetingInput{Action: "ask", Target: "chair"})
	m.Pending = nil
	m.acceptTurn("chair", "Need test cases\n[[invite:qa]]", "t")
	if m.InvitedSpeaker != "" || len(m.Roles) != 3 {
		t.Fatal("named audience broadened")
	}
}

func TestStudioVersionPicks(t *testing.T) {
	a, tok := meetingFixture(t)
	u, _ := a.store.authenticateWorkspaceToken(tok, false)
	path := filepath.Join(t.TempDir(), "history.json")
	if err := os.WriteFile(path, []byte(`{"openapi":"3.0.0","paths":{"/sample":{"post":{"responses":{}}}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := a.store
	s.state.Swagger = []SwaggerVersion{{ID: 7, TeamID: 10, VersionNo: 1}, {ID: 8, TeamID: 10, VersionNo: 2, Path: path, Checksum: "stored"}, {ID: 9, TeamID: 10, VersionNo: 3, IsCurrent: true}, {ID: 99, TeamID: 20, VersionNo: 1}}
	change := SwaggerMonitorFieldChange{Kind: "FIELD_ADDED", Operation: "POST /sample?redacted=true", Field: "amount", Before: "SECRET", After: "SECRET"}
	s.state.SwaggerMonitorEvents = []SwaggerMonitorEvent{{ID: 12, TeamID: 10, ComparisonRevision: swaggerComparisonRevision, FromVersionID: 7, ToVersionID: 8, Changes: []SwaggerMonitorFieldChange{change}}}
	rows := s.meetingChangesLocked(10, 8)
	if len(rows) != 1 || strings.Contains(rows[0].Label, "SECRET") || strings.Contains(rows[0].Label, "redacted") {
		t.Fatal(rows)
	}
	m := meetingRoom{TeamID: 10, Scope: "swagger", SwaggerVersionID: 8, Picks: []string{rows[0].Ref}}
	raw, ok := a.pickedSwagger(u, &m)
	if !ok || !strings.Contains(raw, "amount") || strings.Contains(raw, "SECRET") || strings.Contains(raw, "redacted") || m.Pinned.ID != 8 {
		t.Fatal("history", raw)
	}
	m.SwaggerVersionID = 99
	if _, ok = a.pickedSwagger(u, &m); ok {
		t.Fatal("cross-team")
	}
	m.SwaggerVersionID = 8
	s.state.SwaggerMonitorEvents[0].ComparisonLimited = true
	if _, ok = a.pickedSwagger(u, &m); ok {
		t.Fatal("changed status")
	}
	s.state.SwaggerMonitorEvents[0].ComparisonLimited = false
	s.state.Swagger[0].TeamID = 20
	if _, ok = a.pickedSwagger(u, &m); ok {
		t.Fatal("foreign source version")
	}
}

func TestStudioWordTiming(t *testing.T) {
	if wordTiming([]int{0, 180, 375}, "سلام API ۱۲۳") != "0,180,375" {
		t.Fatal("timing lost")
	}
	for _, bad := range [][]int{{0, 3}, {1, -2, 7}, {0, 16, 9}, {0, 1, 9999999}} {
		if wordTiming(bad, "a b c") != "" {
			t.Fatal("invalid timing")
		}
	}
}

func TestStudioEmbeddedVazirmatn(t *testing.T) {
	font, err := webFS.ReadFile("web/Vazirmatn.ttf")
	if err != nil || len(font) < 200000 || string(font[:4]) != "\x00\x01\x00\x00" {
		t.Fatalf("embedded Vazirmatn is missing or invalid: %v (%d bytes)", err, len(font))
	}
	licenseText, err := webFS.ReadFile("web/Vazirmatn-OFL.txt")
	if err != nil || !strings.Contains(string(licenseText), "SIL OPEN FONT LICENSE Version 1.1") {
		t.Fatalf("embedded Vazirmatn license is missing or invalid: %v", err)
	}
}

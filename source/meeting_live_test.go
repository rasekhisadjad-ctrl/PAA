package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestMeetingDialogue(t *testing.T) {
	m := meetingRoom{Roles: []string{"ba", "qa"}, Pending: []string{"qa"}}
	m.acceptTurn("ba", "What if the request times out?\n[[ask:qa]]", "t")
	if len(m.Pending) != 1 || m.Pending[0] != "qa" || m.QuestionTo != "qa" {
		t.Fatal(m)
	}
	raw, _ := m.meetingPrompt("qa", "")
	if !strings.Contains(raw, "times out") {
		t.Fatal(raw)
	}
	m.Pending = nil
	m.acceptTurn("qa", "Please clarify.\n[[ask:host]]", "t")
	if m.QuestionTo != "host" {
		t.Fatal(m)
	}
	if !m.answer("retry once", "t") || len(m.Pending) != 1 || m.Pending[0] != "qa" {
		t.Fatal(m)
	}
	m.Pending = nil
	m.acceptTurn("qa", "unsafe\n[[ask:security]]", "t")
	if len(m.Pending) != 0 {
		t.Fatal("uninvited speaker")
	}
	m.Voting = true
	m.acceptTurn("qa", "Missing evidence\n[[vote:no]]", "t")
	if len(m.Votes) != 1 || m.Votes[0].Choice != "no" {
		t.Fatal("vote")
	}
}

func TestMeetingTasks(t *testing.T) {
	m := meetingRoom{}
	if !m.task(meetingInput{Action: "task", Text: "Verify", Owner: "A", Due: "2026-12-19"}) || m.task(meetingInput{Action: "task", Text: "Verify", Due: "yesterday"}) {
		t.Fatal("due")
	}
	if !m.task(meetingInput{Action: "complete", Target: m.Tasks[0].ID}) || !m.Tasks[0].Done {
		t.Fatal("completion")
	}
}

func TestMeetingDocuments(t *testing.T) {
	b, e := meetingWord("موضوع", "کار دیروز\n<test> & مثال", false, true)
	if e != nil {
		t.Fatal(e)
	}
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		t.Fatal(e)
	}
	for _, f := range z.File {
		if f.Name == "word/document.xml" {
			r, _ := f.Open()
			defer r.Close()
			v, _ := io.ReadAll(r)
			if !bytes.Contains(v, []byte("w:bidi")) || !bytes.Contains(v, []byte("&lt;test&gt;")) {
				t.Fatal(string(v))
			}
			return
		}
	}
	t.Fatal("missing document")
}

func TestMeetingApproval(t *testing.T) {
	a, tok := meetingFixture(t)
	m := meetingRoom{ID: assistantID(), Title: "notes", AnalysisID: 11}
	u, _ := a.store.authenticateWorkspaceToken(tok, false)
	a.meetingEvidence(u, &m, true)
	if e := a.documentStep(u, tok, &m, meetingInput{Action: "propose", Target: "new", Title: "Minutes", Text: "First"}); e != nil || len(m.Documents) != 0 {
		t.Fatal(e)
	}
	first := m.Draft.ID
	if a.documentStep(u, tok, &m, meetingInput{Action: "approve", Target: "wrong"}) == nil {
		t.Fatal("stale acceptance")
	}
	if e := a.documentStep(u, tok, &m, meetingInput{Action: "approve", Target: first}); e != nil || len(m.Documents) != 1 {
		t.Fatal(e)
	}
	if a.documentStep(u, tok, &m, meetingInput{Action: "approve", Target: first}) == nil {
		t.Fatal("duplicate approval")
	}
	if e := a.documentStep(u, tok, &m, meetingInput{Action: "propose", Target: "update", Title: "Minutes", Text: "Second"}); e != nil {
		t.Fatal(e)
	}
	if e := a.documentStep(u, tok, &m, meetingInput{Action: "reject", Target: m.Draft.ID}); e != nil || m.Documents[0].Text != "First" {
		t.Fatal("rejection")
	}
	if e := a.documentStep(u, tok, &m, meetingInput{Action: "propose", Target: "review", Title: "Check", Text: "Missing rule"}); e != nil {
		t.Fatal(e)
	}
	a.store.state.Runs[0].Analysis["documentTitle"] = "changed"
	if a.documentStep(u, tok, &m, meetingInput{Action: "approve", Target: m.Draft.ID}) == nil || len(a.store.state.Reviews) > 0 {
		t.Fatal("stale review")
	}
	u.Role = "VIEWER"
	if a.documentStep(u, tok, &m, meetingInput{Action: "propose", Target: "new", Title: "A", Text: "B"}) == nil {
		t.Fatal("viewer")
	}
}

func TestMeetingBackground(t *testing.T) {
	a, tok := meetingFixture(t)
	var calls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"status":"completed","output_text":"OK"}`)
	}))
	defer api.Close()
	old := analysisResponsesURL
	analysisResponsesURL = api.URL
	defer func() { analysisResponsesURL = old }()
	var m meetingRoom
	path := "/api/meetings"
	req := func(method, body string) {
		t.Helper()
		c, b := dsReq(t, a, method, path, tok, body)
		if c != 200 {
			t.Fatal(c, string(b))
		}
		m = meetingRoom{}
		if json.Unmarshal(b, &m) != nil {
			t.Fatal("decode")
		}
	}
	req("POST", `{"connectionId":19,"model":"meeting","title":"Test","roles":["qa","api"],"consent":true}`)
	path += "/" + m.ID
	req("POST", `{"revision":1,"action":"ask","text":"Question"}`)
	if calls.Load() != 0 {
		t.Fatal("implicit charge")
	}
	req("POST", `{"revision":2,"action":"background","locale":"en"}`)
	for i := 0; i < 200; i++ {
		time.Sleep(10 * time.Millisecond)
		req("GET", "")
		if !m.Working {
			break
		}
	}
	if calls.Load() != 2 || m.Working || len(m.Messages) != 3 {
		t.Fatal(m)
	}
}

func TestMeetingStage(t *testing.T) {
	for file, pattern := range map[string]string{"web/meeting_stage.css": "prefers-reduced-motion", "web/meeting_media.js": "onboundary", "web/meeting_tools.js": "mt-mark", "web/meetings.js": "mt-stage"} {
		b, e := webFS.ReadFile(file)
		if e != nil || !bytes.Contains(b, []byte(pattern)) {
			t.Fatal(file)
		}
	}
}

func TestMeetingBallotHistory(t *testing.T) {
	m := meetingRoom{Roles: []string{"qa", "ba"}}
	for _, topic := range []string{"First", "Second"} {
		if !m.prepareRound(meetingInput{Action: "vote"}) {
			t.Fatal("vote")
		}
		m.Messages = append(m.Messages, meetingMessage{"host", topic, "t"})
		m.Pending = m.Pending[1:]
		m.acceptTurn("qa", "Insufficient coverage\n[[vote:no]]", "t")
		raw, _ := m.meetingPrompt("ba", "")
		if strings.Contains(raw, "advisoryVotes") {
			t.Fatal("ballots disclosed")
		}
		m.Pending = nil
		m.acceptTurn("ba", "uncertain\n[[vote:maybe]]", "t")
	}
	if len(m.Votes) != 2 || m.Votes[0].Turn != 1 || m.Votes[1].Turn != 4 {
		t.Fatal(m.Votes)
	}
}

func TestMeetingApprovedAnalysisWrites(t *testing.T) {
	for _, kind := range []string{"rule", "review"} {
		t.Run(kind, func(t *testing.T) {
			a, tok := meetingFixture(t)
			u, _ := a.store.authenticateWorkspaceToken(tok, false)
			m := meetingRoom{ID: assistantID(), Title: "Test", AnalysisID: 11}
			if _, ok := a.meetingEvidence(u, &m, true); !ok {
				t.Fatal("source")
			}
			base := m.Fingerprint
			if err := a.documentStep(u, tok, &m, meetingInput{Action: "propose", Target: kind, Title: "Boundary", Text: "Verify the limit"}); err != nil {
				t.Fatal(err)
			}
			if len(a.store.state.Reviews) != 0 || assistantFingerprint(a.store.state.Runs[0].Analysis) != base {
				t.Fatal("preview mutated source")
			}
			approve := meetingInput{Action: "approve", Target: m.Draft.ID}
			if err := a.documentStep(u, tok, &m, approve); err != nil {
				t.Fatal(err)
			}
			if a.documentStep(u, tok, &m, approve) == nil {
				t.Fatal("duplicate")
			}
			if _, ok := a.meetingEvidence(u, &m, true); !ok {
				t.Fatal("stale after write")
			}
			if kind == "review" {
				reviews := a.store.state.Reviews
				if len(reviews) != 1 || reviews[0].Status != "OPEN" || reviews[0].Question != "Verify the limit" {
					t.Fatal("review")
				}
			} else if m.Fingerprint == base || len(asSlice(a.store.state.Runs[0].Analysis["businessRules"])) == 0 {
				t.Fatal("rule")
			}
		})
	}
}

func TestMeetingTurnEvidence(t *testing.T) {
	a, tok := meetingFixture(t)
	hub, err := a.assistantHub()
	if err != nil {
		t.Fatal(err)
	}
	u, _ := a.store.authenticateWorkspaceToken(tok, false)
	m := meetingRoom{ID: assistantID(), AnalysisID: 11, Roles: []string{"qa"}}
	if _, ok := a.meetingEvidence(u, &m, true); !ok {
		t.Fatal("missing source")
	}
	m.Messages = []meetingMessage{{"host", "Question", "t"}}
	m.acceptTurn("qa", "Check [services:0]", "t")
	if err := hub.save("user/1/meeting/personal/0/"+m.ID, m); err != nil {
		t.Fatal(err)
	}
	path := "/api/meetings/" + m.ID + "/evidence?turn="
	for _, turn := range []string{"1", "0", "3", "-1", "bad"} {
		if c, _ := dsReq(t, a, "GET", path+turn, tok, ""); c == 200 {
			t.Fatal(turn)
		}
	}
	if c, b := dsReq(t, a, "GET", path+"2", tok, ""); c != 200 || !strings.Contains(string(b), "services") || strings.Contains(string(b), "Question") {
		t.Fatal(c, string(b))
	}
	a.store.state.Runs[0].Analysis["documentTitle"] = "updated"
	if c, _ := dsReq(t, a, "GET", path+"2", tok, ""); c != 409 {
		t.Fatal("stale", c)
	}
}

func TestMeetingRoundTrip(t *testing.T) {
	a, tok := meetingFixture(t)
	var calls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Model, Instructions string
			Input               json.RawMessage
		}
		if json.NewDecoder(r.Body).Decode(&payload) != nil || payload.Model != "meeting" || !strings.Contains(payload.Instructions, "in English") {
			t.Error("wrong model or locale")
		}
		step := int(calls.Add(1)) - 1
		if step >= 3 {
			t.Error("unexpected call")
			w.WriteHeader(400)
			return
		}
		role := []string{"ba", "qa", "qa"}[step]
		want := []string{"Assess", "Which limit", "Two retries"}[step]
		if !strings.Contains(payload.Instructions, "You are "+role+".") || !strings.Contains(string(payload.Input), want) {
			t.Error("misrouted context", step)
		}
		reply := []string{"Which limit applies?\n[[ask:qa]]", "How many retries?\n[[ask:host]]", "Test the third attempt."}[step]
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "completed", "output_text": reply})
	}))
	defer api.Close()
	old := analysisResponsesURL
	analysisResponsesURL = api.URL
	defer func() { analysisResponsesURL = old }()
	path := "/api/meetings"
	var m meetingRoom
	post := func(op string, want int) {
		t.Helper()
		code, b := dsReq(t, a, "POST", path, tok, op)
		if code != want {
			t.Fatal(code, string(b))
		}
		if code == 200 {
			m = meetingRoom{}
			if e := json.Unmarshal(b, &m); e != nil {
				t.Fatal(e)
			}
		}
	}
	post(`{"connectionId":19,"model":"meeting","title":"Tests","roles":["ba","qa"],"consent":true}`, 200)
	path += "/" + m.ID
	post(`{"revision":1,"action":"ask","text":"Assess","target":"ba"}`, 200)
	post(`{"revision":2,"action":"next","locale":"en"}`, 200)
	post(`{"revision":3,"action":"next","locale":"en"}`, 200)
	post(`{"revision":4,"action":"next","locale":"en"}`, 409)
	if m.QuestionTo != "host" || calls.Load() != 2 {
		t.Fatal("host pause")
	}
	post(`{"revision":4,"action":"answer","text":"Two retries"}`, 200)
	post(`{"revision":5,"action":"next","locale":"en"}`, 200)
	if calls.Load() != 3 || len(m.Pending) != 0 || len(m.Messages) != 5 || m.QuestionTo != "" {
		t.Fatal("incomplete exchange")
	}
}

func TestMeetingReviewEdit(t *testing.T) {
	a, tok := meetingFixture(t)
	u, _ := a.store.authenticateWorkspaceToken(tok, false)
	m := meetingRoom{ID: assistantID(), AnalysisID: 11}
	if _, ok := a.meetingEvidence(u, &m, true); !ok {
		t.Fatal("missing source")
	}
	a.store.state.Reviews = []ReviewDecision{{ID: 7, RunID: 11, Category: "MEETING", DecisionKey: "meeting-test", Title: "Original", Question: "Why?", Status: "OPEN", Options: []string{"APPROVE", "REJECT"}}}
	v := &a.store.state.Reviews[0]
	propose := meetingInput{Action: "propose", Target: "reviewEdit", Title: "Revised", Text: "Which cases?"}
	if a.documentStep(u, tok, &m, propose) == nil {
		t.Fatal("missing selector")
	}
	propose.ReviewRef = assistantFingerprint(*v)
	if err := a.documentStep(u, tok, &m, propose); err != nil || m.Draft.Before != "Original\nWhy?" || v.Title != "Original" {
		t.Fatal("preview", err)
	}
	approve := meetingInput{Action: "approve", Target: m.Draft.ID}
	v.Question = "Concurrent change"
	if a.documentStep(u, tok, &m, approve) == nil || v.Question != "Concurrent change" {
		t.Fatal("lost update")
	}
	if err := a.documentStep(u, tok, &m, meetingInput{Action: "reject", Target: m.Draft.ID}); err != nil {
		t.Fatal(err)
	}
	propose.ReviewRef = assistantFingerprint(*v)
	if err := a.documentStep(u, tok, &m, propose); err != nil {
		t.Fatal(err)
	}
	approve.Target = m.Draft.ID
	if err := a.documentStep(u, tok, &m, approve); err != nil {
		t.Fatal(err)
	}
	if len(a.store.state.Reviews) != 1 || v.Title != "Revised" || v.Question != "Which cases?" || v.Status != "OPEN" || len(v.Options) != 2 {
		t.Fatal("edit")
	}
	if a.documentStep(u, tok, &m, approve) == nil {
		t.Fatal("replay")
	}
	v.Status = "RESOLVED"
	propose.ReviewRef = assistantFingerprint(*v)
	if a.documentStep(u, tok, &m, propose) == nil {
		t.Fatal("closed review")
	}
}

func TestMeetingWorkerInterrupt(t *testing.T) {
	a, tok := meetingFixture(t)
	started, release := make(chan struct{}, 1), make(chan struct{})
	var calls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			started <- struct{}{}
			<-release
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"status":"completed","output_text":"response"}`)
	}))
	defer api.Close()
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	old := analysisResponsesURL
	analysisResponsesURL = api.URL
	defer func() { analysisResponsesURL = old }()
	path := "/api/meetings"
	req := func(method, body string) meetingRoom {
		t.Helper()
		c, b := dsReq(t, a, method, path, tok, body)
		var room meetingRoom
		if c != 200 || json.Unmarshal(b, &room) != nil {
			t.Fatal(c, string(b))
		}
		return room
	}
	m := req("POST", `{"connectionId":19,"model":"meeting","title":"Pause","roles":["qa"],"consent":true}`)
	path += "/" + m.ID
	req("POST", `{"revision":1,"action":"ask","text":"Verify"}`)
	req("POST", `{"revision":2,"action":"background"}`)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("worker did not dispatch")
	}
	req("POST", `{"action":"stop"}`)
	close(release)
	for i := 0; i < 200; i++ {
		time.Sleep(10 * time.Millisecond)
		m = req("GET", "")
		if !m.Working {
			break
		}
	}
	if m.Working || m.WorkerNote != "paused" || len(m.Pending) != 1 || len(m.Messages) != 1 || calls.Load() != 1 {
		t.Fatal("late response accepted or automatically retried")
	}
	m = req("POST", fmt.Sprintf(`{"revision":%d,"action":"next"}`, m.Revision))
	if len(m.Messages) != 2 || len(m.Pending) != 0 || calls.Load() != 2 {
		t.Fatal("manual resume")
	}
}

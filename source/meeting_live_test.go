package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	post(`{"revision":1,"action":"ask","text":"Assess","roles":["ba","qa"]}`, 200)
	post(`{"revision":2,"action":"next","locale":"en"}`, 200)
	if m.QuestionTo != "qa" || m.AskedBy != "ba" || len(m.Pending) != 1 {
		t.Fatal("missing directed question")
	}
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

func TestMeetingScopeCancellation(t *testing.T) {
	for _, mode := range []string{"foreground", "background", "logout"} {
		t.Run(mode, func(t *testing.T) {
			a, tok := meetingFixture(t)
			started, release := make(chan struct{}), make(chan struct{})
			var calls atomic.Int32
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 {
					close(started)
					<-release
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"status":"completed","output_text":"late"}`)
			}))
			defer api.Close()
			old := analysisResponsesURL
			analysisResponsesURL = api.URL
			defer func() { analysisResponsesURL = old }()
			path := "/api/meetings"
			post := func(body string) meetingRoom {
				t.Helper()
				c, b := dsReq(t, a, "POST", path, tok, body)
				var room meetingRoom
				if c != 200 || json.Unmarshal(b, &room) != nil {
					t.Fatal(c, string(b))
				}
				return room
			}
			m := post(`{"connectionId":19,"model":"meeting","title":"Session","roles":["qa","ba"],"consent":true}`)
			path += "/" + m.ID
			post(`{"revision":1,"action":"ask","text":"Bound to personal workspace"}`)
			finished := make(chan int, 1)
			if mode == "foreground" {
				go func() { c, _ := dsReq(t, a, "POST", path, tok, `{"revision":2,"action":"next"}`); finished <- c }()
			} else {
				post(`{"revision":2,"action":"background"}`)
			}
			select {
			case <-started:
			case <-time.After(3 * time.Second):
				close(release)
				t.Fatal("no dispatch")
			}
			if mode == "logout" {
				if c, _ := dsReq(t, a, "POST", "/api/auth/logout", tok, "{}"); c != 200 {
					t.Error(c)
				}
			} else {
				if err := a.store.selectWorkspace(tok, "team", 10); err != nil {
					t.Error(err)
				}
				if err := a.store.selectWorkspace(tok, "personal", 0); err != nil {
					t.Error(err)
				}
			}
			close(release)
			if mode == "foreground" {
				if c := <-finished; c == 200 {
					t.Error("accepted a late reply after workspace round trip")
				}
			}
			for i := 0; i < 300; i++ {
				if _, busy := a.meetingBusy.Load(1); !busy {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if _, busy := a.meetingBusy.Load(1); busy {
				t.Fatal("busy")
			}
			h, _ := a.assistantHub()
			var saved meetingRoom
			if h.load("user/1/meeting/personal/0/"+m.ID, &saved) != nil || len(saved.Messages) != 1 || len(saved.Pending) != 2 || calls.Load() != 1 {
				t.Fatal("stale response or extra dispatch", calls.Load())
			}
			if mode == "logout" {
				if c, _ := dsReq(t, a, "GET", path+"/status", tok, ""); c == 200 {
					t.Fatal("revoked session")
				}
			}
		})
	}
}

func TestMeetingBackupRecovery(t *testing.T) {
	a, tok := meetingFixture(t)
	path := "/api/meetings"
	var m meetingRoom
	for _, body := range []string{`{"connectionId":19,"model":"meeting","title":"Backup","roles":["qa"],"consent":true}`, `{"revision":1,"action":"task","text":"Check recovery"}`, `{"revision":2,"action":"ask","text":"Check the limit"}`} {
		c, b := dsReq(t, a, "POST", path, tok, body)
		if c != 200 || json.Unmarshal(b, &m) != nil {
			t.Fatal(c, string(b))
		}
		path = "/api/meetings/" + m.ID
	}
	name, err := a.store.createBackup()
	if err != nil {
		t.Fatal(err)
	}
	dir := a.store.DataDir()
	archive, cleanup, err := openBackupArchive(dir, filepath.Join(dir, "backups", name))
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	restored := filepath.Join(t.TempDir(), "copy")
	if err := os.Mkdir(restored, 0700); err != nil {
		t.Fatal(err)
	}
	if err := restoreBackupZip(restored, archive); err != nil {
		t.Fatal(err)
	}
	db, err := sqliteOpen(filepath.Join(restored, "assistant.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.close()
	h := &assistantHub{db: db}
	var saved meetingRoom
	if err := h.load("user/1/meeting/personal/0/"+m.ID, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Working || saved.Revision != 3 || len(saved.Pending) != 1 || saved.Pending[0] != "qa" || len(saved.Messages) != 1 || saved.Messages[0].Text != "Check the limit" || len(saved.Tasks) != 1 || saved.Tasks[0].Text != "Check recovery" {
		t.Fatal("incomplete meeting snapshot")
	}
	if h.load("user/2/meeting/personal/0/"+m.ID, &saved) == nil {
		t.Fatal("different owner")
	}
}

func TestMeetingNetworkPause(t *testing.T) {
	for _, failure := range []string{"429", "disconnect"} {
		t.Run(failure, func(t *testing.T) {
			a, tok := meetingFixture(t)
			var calls atomic.Int32
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 {
					if failure == "429" {
						http.Error(w, "private error", 429)
						return
					}
					panic(http.ErrAbortHandler)
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"status":"completed","output_text":"resumed"}`)
			}))
			defer api.Close()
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
			m := req("POST", `{"connectionId":19,"model":"meeting","title":"Private topic","roles":["qa"],"consent":true}`)
			path += "/" + m.ID
			req("POST", `{"revision":1,"action":"ask","text":"Private message"}`)
			req("POST", `{"revision":2,"action":"background"}`)
			for i := 0; i < 300; i++ {
				if _, busy := a.meetingBusy.Load(1); !busy {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			c, b := dsReq(t, a, "GET", path+"/status", tok, "")
			var status map[string]any
			if c != 200 || json.Unmarshal(b, &status) != nil || len(status) != 3 || status["working"] != false || status["revision"] != float64(4) || status["workerNote"] != failure {
				t.Fatal(c, string(b))
			}
			m = req("GET", "")
			if calls.Load() != 1 || len(m.Pending) != 1 || len(m.Messages) != 1 {
				t.Fatal("automatic retry or missing turn")
			}
			if c, _ := dsReq(t, a, "POST", path, tok, `{"revision":2,"action":"next"}`); c != 409 {
				t.Fatal("stale tab", c)
			}
			m = req("POST", `{"revision":4,"action":"next"}`)
			if calls.Load() != 2 || m.WorkerNote != "" || len(m.Messages) != 2 || len(m.Pending) != 0 {
				t.Fatal("manual recovery failed", m.WorkerNote)
			}
		})
	}
}

func TestMeetingMembership(t *testing.T) {
	a, tok := meetingFixture(t)
	path := "/api/meetings"
	var m meetingRoom
	post := func(body string, want int) {
		t.Helper()
		c, b := dsReq(t, a, "POST", path, tok, body)
		if c != want {
			t.Fatal(c, string(b))
		}
		if c == 200 {
			m = meetingRoom{}
			if json.Unmarshal(b, &m) != nil {
				t.Fatal("decode")
			}
		}
	}
	post(`{"connectionId":19,"model":"meeting","title":"Roster","roles":["qa","ba","api"],"consent":true}`, 200)
	path += "/" + m.ID
	post(`{"action":"ask","revision":1,"text":"Limits?","roles":["qa","ba"]}`, 200)
	post(`{"action":"removeMember","target":"ba","revision":2}`, 409)
	m.Pending = m.Pending[1:]
	m.acceptTurn("qa", "Which limit?\n[[ask:api]]", "t")
	if len(m.Pending) != 1 || m.Pending[0] != "ba" || m.QuestionTo != "" {
		t.Fatal("unaddressed advisor")
	}
	post(`{"action":"skip","revision":2}`, 200)
	post(`{"action":"removeMember","target":"qa","revision":3}`, 200)
	if strings.Join(m.Roles, ",") != "ba,api" || len(m.Messages) != 1 {
		t.Fatal("history or roster lost")
	}
	post(`{"action":"removeMember","target":"qa","revision":4}`, 422)
	post(`{"action":"removeMember","target":"api","revision":4}`, 200)
	post(`{"action":"removeMember","target":"ba","revision":5}`, 409)
	post(`{"action":"ask","target":"qa","revision":5,"text":"Check"}`, 422)
	post(`{"action":"invite","target":"qa","revision":5}`, 200)
}

func TestMeetingTranscript(t *testing.T) {
	a, tok := meetingFixture(t)
	for _, scope := range []string{"", "daily"} {
		input := `{"connectionId":19,"model":"meeting","consent":true,"title":"<sample>","roles":["chair","qa"]`
		if scope != "" {
			input += `,"scope":"daily","teamId":10`
		}
		c, b := dsReq(t, a, "POST", "/api/meetings", tok, input+"}")
		var m meetingRoom
		if c != 200 || json.Unmarshal(b, &m) != nil {
			t.Fatal(c, string(b))
		}
		path := "/api/meetings/" + m.ID
		c, _ = dsReq(t, a, "POST", path, tok, fmt.Sprintf(`{"revision":%d,"action":"ask","text":"<script>test</script>"}`, m.Revision))
		if c != 200 {
			t.Fatal(c)
		}
		if c, _ = dsReq(t, a, "GET", path+"/export?format=docx", tok, ""); c != 409 {
			t.Fatal("approval bypass", c)
		}
		c, b = dsReq(t, a, "GET", path+"/export?scope=transcript&format=html&style=dotin", tok, "")
		if c != 200 || !bytes.Contains(b, []byte("data:font/ttf;base64,")) || !bytes.Contains(b, []byte("#006839")) || !bytes.Contains(b, []byte("&lt;script&gt;test")) || bytes.Contains(b, []byte("<script>test")) {
			t.Fatal(c, len(b))
		}
		c, b = dsReq(t, a, "GET", path+"/export?scope=transcript&format=docx&style=system&lang=en", tok, "")
		if c != 200 || !bytes.HasPrefix(b, []byte("PK")) {
			t.Fatal(c)
		}
	}
}

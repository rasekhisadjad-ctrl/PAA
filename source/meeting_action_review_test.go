package main

import (
	"context"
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

func TestMeetingActionReview(t *testing.T) {
	a, tok := meetingFixture(t)
	var calls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		raw, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(raw), "Check the recovery contract") || !strings.Contains(string(raw), "READ-ONLY review") || !strings.Contains(string(raw), "currentStatusCounts") || strings.Contains(string(raw), "Unrelated task") {
			t.Error("review scope or role")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"status":"completed","output_text":"Draft: check the recovery condition.","usage":{"input_tokens":320,"output_tokens":50}}`)
	}))
	defer api.Close()
	old := analysisResponsesURL
	analysisResponsesURL = api.URL
	defer func() { analysisResponsesURL = old }()
	code, b := dsReq(t, a, "POST", "/api/meetings", tok, `{"connectionId":19,"model":"meeting","title":"Daily review","roles":["qa","api"],"scope":"daily","teamId":10,"locale":"en","consent":true}`)
	var m meetingRoom
	if code != 200 || json.Unmarshal(b, &m) != nil {
		t.Fatal(code, string(b))
	}
	path := "/api/meetings/" + m.ID
	post := func(in meetingInput, want int) {
		t.Helper()
		in.Locale = "en"
		in.Revision = m.Revision
		body, _ := json.Marshal(in)
		c, raw := dsReq(t, a, "POST", path, tok, string(body))
		if c != want {
			t.Fatal(c, string(raw))
		}
		if c == 200 && json.Unmarshal(raw, &m) != nil {
			t.Fatal("decode")
		}
	}
	post(meetingInput{Action:"task", Owner:"Mahsa", Text:"Check the recovery contract"}, 200)
	post(meetingInput{Action:"task", Owner:"A human", Text:"Unrelated task"}, 200)
	id := m.Tasks[0].ID
	if m.Tasks[0].OwnerRole != "qa" || m.Tasks[1].OwnerRole != "" {
		t.Fatal("owner")
	}
	post(meetingInput{Action:"finish"}, 200)
	post(meetingInput{Action:"execute", Target:id}, 409)
	post(meetingInput{Action:"execute", Target:m.Tasks[1].ID, Consent:true}, 409)
	if calls.Load() != 0 {
		t.Fatal("unapproved call")
	}
	u, _ := a.store.authenticateWorkspaceToken(tok, false)
	cfg, ok := a.meetingConnection(u, m.meetingChoice)
	if !ok {
		t.Fatal("connection")
	}
	low := m
	low.Budget = 4000
	low.Usage.TotalTokens = 3990
	if _, err := a.meetingModelRequest(context.Background(), cfg, u, &low, "review", "bounded evidence", 800); err != errMeetingBudget || calls.Load() != 0 {
		t.Fatal("budget must refuse before provider", err)
	}
	post(meetingInput{Action:"execute", Target:id, Consent:true}, 200)
	if calls.Load() != 1 || m.Tasks[0].ReviewDraft != "Draft: check the recovery condition." || m.Tasks[0].ReviewedAt == "" || m.Tasks[0].Done || m.Tasks[0].Status != "in_progress" || m.Tasks[0].Attempts != 1 || m.Usage.TotalTokens != 370 || len(m.Messages) != 0 {
		t.Fatal("not a persisted metered draft", m.Tasks, m.Usage)
	}
	post(meetingInput{Action:"execute", Target:id, Consent:true}, 409)
	if calls.Load() != 1 {
		t.Fatal("duplicate call")
	}
	for _, en := range []bool{false,true} {
		out := meetingTranscript(&m, en).Text
		if !strings.Contains(out, m.Tasks[0].ReviewDraft) || strings.Count(out, "Check the recovery contract") != 1 {
			t.Fatal("export", out)
		}
	}
	post(meetingInput{Action:"complete", Target:id}, 422)
	post(meetingInput{Action:"complete", Target:id, Text:"Host confirmed"}, 200)
	if !m.Tasks[0].Done || m.Tasks[0].Evidence != "Host confirmed" || m.Tasks[0].ReviewDraft == "" {
		t.Fatal("manual confirmation")
	}
}

func TestMeetingActionCarry(t *testing.T) {
	a, tok := meetingFixture(t)
	u, _ := a.store.authenticateWorkspaceToken(tok, false)
	h, err := a.assistantHub()
	if err != nil {
		t.Fatal(err)
	}
	prefix := "user/1/meeting/personal/0/"
	base := meetingRoom{ID: assistantID(), Scope:"daily", TeamID:10, Roles:[]string{"qa","api"}}
	base.Tasks = []meetingTask{
		{ID: assistantID(), Owner:"Mahsa", OwnerRole:"qa", Text:"Carry this", Status:"in_progress", ReviewDraft:"A bounded result", ReviewedAt:"2026-12-26T09:00:00Z", Attempts:1},
		{ID: assistantID(), Owner:"Nika", Text:"Closed item", Done:true, Status:"done"},
	}
	if h.save(prefix+base.ID,base) != nil {
		t.Fatal("save")
	}
	private := meetingRoom{ID:assistantID(), Scope:"daily", TeamID:10, meetingLive:meetingLive{Private:true, Tasks:[]meetingTask{{ID:assistantID(), Text:"Private data"}}}}
	if h.save(prefix+private.ID,private) != nil {
		t.Fatal("save private")
	}
	next := meetingRoom{ID:assistantID(), Scope:"daily", TeamID:10, Roles:[]string{"qa","api"}}
	if err := a.carryTasks(h,prefix,u,&next); err != nil || len(next.Tasks) != 1 {
		t.Fatal("carry", err, next.Tasks)
	}
	got := next.Tasks[0]
	if got.Status != "in_progress" || got.ReviewDraft != "A bounded result" || got.SourceRoom != base.ID || got.Attempts != 1 {
		t.Fatal(got)
	}
	out := meetingTranscript(&next,true).Text
	if strings.Count(out,"Carry this") != 1 || !strings.Contains(out,"Carried action") || strings.Contains(out,"Private data") {
		t.Fatal(out)
	}
	if !next.task(meetingInput{Action:"complete", Target:got.ID, Text:"Verified by host"}) || h.save(prefix+next.ID,next) != nil {
		t.Fatal("save latest")
	}
	third := meetingRoom{Scope:"daily", TeamID:10}
	if err := a.carryTasks(h,prefix,u,&third); err != nil || len(third.Tasks) != 0 {
		t.Fatal("completed action resurrected", err, third.Tasks)
	}
	var old meetingRoom
	if h.load(prefix+base.ID,&old) != nil || old.Tasks[0].Done || old.Tasks[0].Attempts != 1 {
		t.Fatal("historic snapshot changed")
	}
}

func TestMeetingActionPrompt(t *testing.T) {
	m := meetingRoom{Scope:"daily", Roles:[]string{"qa","api"}, meetingLive:meetingLive{Tasks:[]meetingTask{
		{ID:"first", Owner:"Mahsa", OwnerRole:"qa", Text:"First action", SourceRoom:"old", ReviewDraft:"Actual draft"},
		{ID:"second", Owner:"Nika", OwnerRole:"api", Text:"Other role", SourceRoom:"old"},
	}}}
	raw,_ := m.meetingPrompt("qa","")
	if !strings.Contains(raw,"Actual draft") || !strings.Contains(raw,"First action") || strings.Contains(raw,"Other role") {
		t.Fatal(raw)
	}
	rules,raw := m.actionReviewPrompt(m.Tasks[0],"qa",`{"sample":"authorized"}`)
	if !strings.Contains(rules,"Never claim") || !strings.Contains(raw,"authorized") || strings.Contains(raw,"Other role") {
		t.Fatal(raw)
	}
}

func TestMeetingDailyChronology(t *testing.T) {
	a, tok := meetingFixture(t)
	u, _ := a.store.authenticateWorkspaceToken(tok, false)
	h, err := a.assistantHub()
	if err != nil {
		t.Fatal(err)
	}
	prefix := "user/1/meeting/personal/0/"
	older := meetingRoom{ID: assistantID(), Scope: "daily", TeamID: 10,
		meetingLive: meetingLive{Started: "2026-12-25T09:00:00Z", Tasks: []meetingTask{
			{ID: "previous", Text: "Already resolved", Owner: "Mahsa", Status: "open"},
		}}}
	newer := meetingRoom{ID: assistantID(), Scope: "daily", TeamID: 10, Archived: true,
		meetingLive: meetingLive{Started: "2026-12-26T09:00:00Z", Tasks: []meetingTask{
			{ID: "previous", Text: "Already resolved", Owner: "Mahsa", Status: "done", Done: true, Evidence: "Confirmed in daily"},
			{ID: "latest", Text: "Remaining action", Owner: "Mahsa", Status: "in_progress", ReviewDraft: "Scoped draft"},
		}}}
	private := meetingRoom{ID: assistantID(), Scope: "daily", TeamID: 10,
		meetingLive: meetingLive{Private: true, Started: "2026-12-26T12:00:00Z", Tasks: []meetingTask{{ID: "private", Text: "Private action"}}}}
	legacy := meetingRoom{ID: assistantID(), Scope: "daily", TeamID: 10, Updated: "2026-12-27T08:00:00Z",
		meetingLive: meetingLive{Tasks: []meetingTask{{ID: "legacy", Text: "Undated action"}}}}
	for _, m := range []meetingRoom{older, newer, private, legacy} {
		if err := h.save(prefix+m.ID, m); err != nil {
			t.Fatal(err)
		}
	}
	// Editing last week's room changes rowid/Updated, not the daily sequence.
	older.Updated = "2026-12-27T08:59:00Z"
	if err := h.save(prefix+older.ID, older); err != nil {
		t.Fatal(err)
	}
	next := meetingRoom{ID: assistantID(), Scope: "daily", TeamID: 10,
		meetingLive: meetingLive{Started: "2026-12-27T09:00:00Z"}}
	if err := a.carryTasks(h, prefix, u, &next); err != nil || len(next.Tasks) != 1 {
		t.Fatal("wrong daily chosen", err, next.Tasks)
	}
	if got := next.Tasks[0]; got.ID != "latest" || got.SourceRoom != newer.ID || got.ReviewDraft != "Scoped draft" || got.Status != "in_progress" {
		t.Fatal(got)
	}
	if len(next.PriorResults) != 1 || next.PriorResults[0].Evidence != "Confirmed in daily" {
		t.Fatal("daily lost the completed result", next.PriorResults)
	}
	var saved meetingRoom
	if h.load(prefix+newer.ID, &saved) != nil || !saved.Archived || len(saved.Tasks) != 2 || !saved.Tasks[0].Done {
		t.Fatal("historical state changed")
	}
}

func TestMeetingActionStop(t *testing.T) {
	a, tok := meetingFixture(t)
	started := make(chan struct{})
	var calls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(started)
		}
		select {
		case <-r.Context().Done():
		case <-time.After(8 * time.Second):
			http.Error(w, "fixture deadline", 503)
		}
	}))
	defer api.Close()
	old := analysisResponsesURL
	analysisResponsesURL = api.URL
	defer func() { analysisResponsesURL = old }()
	code, raw := dsReq(t, a, "POST", "/api/meetings", tok, `{"connectionId":19,"model":"meeting","title":"Review cancellation","roles":["qa"],"scope":"team","teamId":10,"locale":"en","consent":true}`)
	var m meetingRoom
	if code != 200 || json.Unmarshal(raw, &m) != nil {
		t.Fatal(code, string(raw))
	}
	path := "/api/meetings/" + m.ID
	body, _ := json.Marshal(meetingInput{Action: "task", Text: "Review cancellation", Owner: "qa", Revision: m.Revision, Locale: "en"})
	code, raw = dsReq(t, a, "POST", path, tok, string(body))
	if code != 200 || json.Unmarshal(raw, &m) != nil || len(m.Tasks) != 1 {
		t.Fatal(code, string(raw))
	}
	body, _ = json.Marshal(meetingInput{Action: "execute", Target: m.Tasks[0].ID, Revision: m.Revision, Consent: true, Locale: "en"})
	result := make(chan int, 1)
	go func() {
		c, _ := dsReq(t, a, "POST", path, tok, string(body))
		result <- c
	}()
	select {
	case <-started:
	case <-time.After(4 * time.Second):
		t.Fatal("provider not called")
	}
	code, raw = dsReq(t, a, "GET", path+"/status", tok, "")
	if code != 200 || !strings.Contains(string(raw), `"working":true`) {
		t.Error("active review not visible", code, string(raw))
	}
	code, _ = dsReq(t, a, "POST", path, tok, string(body))
	if code != 409 {
		t.Error("overlapping review accepted", code)
	}
	code, _ = dsReq(t, a, "POST", path, tok, `{"action":"stop"}`)
	if code != 200 {
		t.Error("stop", code)
	}
	select {
	case c := <-result:
		if c != 409 {
			t.Error("review not cancelled", c)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancellation timed out")
	}
	code, raw = dsReq(t, a, "GET", path, tok, "")
	var saved meetingRoom
	if code != 200 || json.Unmarshal(raw, &saved) != nil || len(saved.Tasks) != 1 || saved.Working ||
		saved.Tasks[0].ReviewDraft != "" || saved.Tasks[0].Done || calls.Load() != 1 {
		t.Fatal("cancelled review persisted or still active", code, string(raw))
	}
}

func TestMeetingFollowUpResults(t *testing.T) {
	a, tok := meetingFixture(t)
	h, err := a.assistantHub()
	if err != nil {
		t.Fatal(err)
	}
	const prefix = "user/1/meeting/personal/0/"
	original := meetingRoom{ID: assistantID(), Scope: "team", TeamID: 10, Roles: []string{"qa", "api"},
		Title: "Recovery contract", Provider: "OPENAI", Budget: -1,
		meetingChoice: meetingChoice{ConnectionID: 19, Model: "meeting"},
		meetingLive: meetingLive{Started: "2026-12-25T09:00:00Z", Tasks: []meetingTask{
			{ID: "covered", Owner: "Mahsa", OwnerRole: "qa", Text: "Check failed recovery", Done: true, Evidence: "Verified failed response"},
			{ID: "next", Owner: "Nika", OwnerRole: "api", Text: "Clarify timeout", ReviewDraft: "Timeout gap", Status: "in_progress"},
		}}}
	if err := h.save(prefix+original.ID, original); err != nil {
		t.Fatal(err)
	}
	create := func(id string, want int) meetingRoom {
		t.Helper()
		code, raw := dsReq(t, a, "POST", "/api/meetings", tok,
			fmt.Sprintf(`{"followUp":%q,"teamId":20,"scope":"swagger","consent":true,"locale":"en"}`, id))
		if code != want {
			t.Fatal(code, string(raw))
		}
		var room meetingRoom
		if code == 200 && json.Unmarshal(raw, &room) != nil {
			t.Fatal("decode")
		}
		return room
	}
	next := create(original.ID, 200)
	if next.FollowUpRoot != original.ID || next.TeamID != 10 || next.Scope != "team" || next.Model != "meeting" ||
		next.Working || len(next.Pending) != 0 || len(next.Tasks) != 1 || next.Tasks[0].ReviewDraft != "Timeout gap" ||
		len(next.PriorResults) != 1 || next.PriorResults[0].Evidence != "Verified failed response" {
		t.Fatal("follow-up lost source or action state", next)
	}
	qa, _ := next.meetingPrompt("qa", "")
	api, _ := next.meetingPrompt("api", "")
	if !strings.Contains(qa, "Verified failed response") || strings.Contains(qa, "Timeout gap") ||
		strings.Contains(api, "Verified failed response") || !strings.Contains(api, "Timeout gap") {
		t.Fatal("role-scoped action evidence", qa, api)
	}
	if !strings.Contains(meetingTranscript(&next, true).Text, "Verified failed response") {
		t.Fatal("missing export evidence")
	}
	if !next.task(meetingInput{Action: "complete", Target: "next", Text: "Checked timeout field"}) || h.save(prefix+next.ID, next) != nil {
		t.Fatal("save subsequent result")
	}
	latest := create(original.ID, 200)
	if len(latest.Tasks) != 0 || len(latest.PriorResults) != 2 || latest.PriorResults[0].Evidence != "Checked timeout field" {
		t.Fatal("old room resurrected completed action", latest.Tasks, latest.PriorResults)
	}
	private := original
	private.ID, private.Private = assistantID(), true
	if h.save(prefix+private.ID, private) != nil {
		t.Fatal("save private")
	}
	create(private.ID, 404)
	other := original
	other.ID, other.TeamID = assistantID(), 20
	if h.save(prefix+other.ID, other) != nil {
		t.Fatal("save unauthorized team")
	}
	create(other.ID, 404)
	create(assistantID(), 404)
}

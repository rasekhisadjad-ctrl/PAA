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

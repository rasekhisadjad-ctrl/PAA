package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestMeetingInvite(t *testing.T) {
	a, tok := meetingFixture(t)
	code, b := dsReq(t, a, "POST", "/api/meetings", tok, `{"title":"Team","connectionId":19,"model":"meeting","consent":true,"roles":["qa"],"scope":"team","teamId":10}`)
	var m meetingRoom
	if code != 200 || json.Unmarshal(b, &m) != nil {
		t.Fatal(code, string(b))
	}
	path := "/api/meetings/" + m.ID
	post := func(op string, want int) {
		t.Helper()
		c, b := dsReq(t, a, "POST", path, tok, op)
		if c != want {
			t.Fatal(c, string(b))
		}
		if c == 200 {
			json.Unmarshal(b, &m)
		}
	}
	post(`{"revision":1,"action":"invite","target":"minutes"}`, 422)
	post(`{"revision":1,"action":"invite","target":"api"}`, 200)
	post(`{"revision":2,"action":"invite","target":"api"}`, 422)
	post(`{"revision":2,"action":"ask","text":"Risks?"}`, 200)
	if strings.Join(m.Pending, ",") != "qa,api" {
		t.Fatal(m.Pending)
	}
	post(`{"revision":3,"action":"invite","target":"ba"}`, 409)
	a.store.mu.Lock()
	a.store.state.Members = nil
	a.store.mu.Unlock()
	if c, _ := dsReq(t, a, "GET", path, tok, ""); c != 409 {
		t.Fatal("revocation", c)
	}
}

func TestMeetingBrief(t *testing.T) {
	a, _ := meetingFixture(t)
	u := &User{ID: 1, WorkspaceMode: "personal"}
	st := &a.store.state
	r := &st.Runs[0]
	r.AIModel = "alpha"
	r.AIUsage = AIUsage{TotalTokens: 42, MeasuredRequests: 1}
	r.CompletedAt = "2026-12-16T20:30:00Z"
	r.Error = "SECRET"
	st.Reviews = []ReviewDecision{{RunID: 11, Title: "contract mismatch", Status: "RESOLVED", SelectedOption: "Swagger", ResolvedAt: "2026-12-17T20:29:59Z"}, {RunID: 12, Title: "SECRET", Status: "OPEN"}}
	st.SwaggerMonitorEvents = []SwaggerMonitorEvent{{TeamID: 10, CreatedAt: "2026-12-17T20:30:00Z", Changes: []SwaggerMonitorFieldChange{{Operation: "POST /next", Kind: "FIELD_ADDED"}}}, {TeamID: 10, CreatedAt: r.CompletedAt, Changes: []SwaggerMonitorFieldChange{{Operation: "GET /ok", Kind: "FIELD_REMOVED", Field: "name", Breaking: true, Before: "SECRET"}}}}
	for _, tc := range []struct{ scope, want, absent string }{{"team", "private run", "alpha"}, {"models", "42", "private run"}, {"swagger", "GET /ok", "private run"}, {"daily", "contract mismatch", "POST /next"}} {
		m := meetingRoom{TeamID: 10, Scope: tc.scope, Day: "2026-12-17"}
		b, ok := a.meetingEvidence(u, &m, true)
		if !ok || !strings.Contains(b, tc.want) || strings.Contains(b, tc.absent) || strings.Contains(b, "SECRET") || strings.Contains(b, "team run") {
			t.Fatal(tc, b)
		}
		if tc.scope == "daily" && (!strings.Contains(b, "GET /ok") || !strings.Contains(b, "private run")) {
			t.Fatal(b)
		}
		m.TeamID = 20
		m.Fingerprint = ""
		if _, ok := a.meetingEvidence(u, &m, true); ok {
			t.Fatal("other team")
		}
	}
	m := meetingRoom{Scope: "team", TeamID: 10}
	a.meetingEvidence(u, &m, true)
	r.Status = "FAILED"
	if _, ok := a.meetingEvidence(u, &m, true); ok {
		t.Fatal("stale snapshot")
	}
	if meetingYesterday(time.Date(2026, 12, 17, 20, 30, 0, 0, time.UTC)) != "2026-12-17" {
		t.Fatal("Tehran day")
	}
}

func TestMeetingBudget(t *testing.T) {
	a, tok := meetingFixture(t)
	var calls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"status":"completed","output_text":"OK","usage":{"input_tokens":3200,"output_tokens":500}}`)
	}))
	defer api.Close()
	old := analysisResponsesURL
	analysisResponsesURL = api.URL
	defer func() { analysisResponsesURL = old }()
	data := `{"connectionId":19,"model":"meeting","title":"API","roles":["api","qa"],"consent":true,"budget":4000}`
	code, b := dsReq(t, a, "POST", "/api/meetings", tok, data)
	var m meetingRoom
	if code != 200 || json.Unmarshal(b, &m) != nil {
		t.Fatal(code, string(b))
	}
	for i, op := range []string{"ask", "next", "next", "budget", "next"} {
		c, b := dsReq(t, a, "POST", "/api/meetings/"+m.ID, tok, fmt.Sprintf(`{"action":%q,"text":"review","revision":%d,"budget":12000}`, op, m.Revision))
		if i == 2 {
			if c != 409 || calls.Load() != 1 || m.Usage.TotalTokens != 3700 || len(m.Pending) != 1 {
				t.Fatal(c, string(b))
			}
			continue
		}
		if c != 200 || json.Unmarshal(b, &m) != nil {
			t.Fatal(i, c, string(b))
		}
	}
	if calls.Load() != 2 || m.Usage.TotalTokens != 7400 || m.EstimatedTokens != 0 {
		t.Fatal(m)
	}
}

func TestMeetingCompact(t *testing.T) {
	m := meetingRoom{Scope: "daily"}
	question := strings.Repeat("ب", 4000)
	for i := 0; i < 75; i++ {
		m.Messages = append(m.Messages, meetingMessage{Role: "qa", Text: strings.Repeat("X", 1300)})
	}
	m.Messages = append(m.Messages, meetingMessage{Role: "decision", Text: "keep"}, meetingMessage{Role: "host", Text: question})
	evidence := `{"sampleRuns":["BAonly"],"swaggerSample":["APIonly"],"openReviewCount":2}`
	raw, n := m.meetingPrompt("api", evidence)
	if n != 520 || !strings.Contains(raw, question) || !strings.Contains(raw, "keep") || len(raw) > 10500 || strings.Contains(raw, "BAonly") || !strings.Contains(raw, "APIonly") {
		t.Fatal("host input or relevance")
	}
	raw, _ = m.meetingPrompt("ba", evidence)
	if strings.Contains(raw, "APIonly") || !strings.Contains(raw, "BAonly") {
		t.Fatal("BA evidence")
	}
	m.metered(AIUsage{}, false, 210)
	if m.spent() != 210 || m.Usage.TotalTokens != 0 || m.Usage.UnreportedRequests != 1 {
		t.Fatal(m.Usage)
	}
}

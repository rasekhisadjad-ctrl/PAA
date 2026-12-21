package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestStudioScheduleHTTP(t *testing.T) {
	a, tok := meetingFixture(t)
	path := "/api/meetings/schedule"
	for _, tc := range []struct {
		body   string
		status int
	}{
		{`{"daily":true,"at":"25:00","teamId":10,"locale":"en","budget":-1,"connectionId":19,"model":"meeting"}`, 422},
		{`{"daily":true,"at":"09:00","teamId":20,"locale":"en","budget":-1,"connectionId":19,"model":"meeting"}`, 403},
		{`{"daily":true,"incidents":true,"at":"09:00","teamId":10,"locale":"en","budget":-1,"connectionId":19,"model":"meeting","since":"1999-01-01T00:00:00Z"}`, 200},
	} {
		if c, _ := dsReq(t, a, "PUT", path, tok, tc.body); c != tc.status {
			t.Fatalf("status %d, want %d", c, tc.status)
		}
	}
	c, b := dsReq(t, a, "GET", path, tok, "")
	var p meetingSchedule
	if c != 200 || json.Unmarshal(b, &p) != nil || !p.Daily || !p.Incidents || p.Since == "" || p.Since == "1999-01-01T00:00:00Z" {
		t.Fatal("policy")
	}
	if c, _ := dsReq(t, a, "PUT", path, tok, "{}"); c != 200 {
		t.Fatal("disable")
	}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"completed","output_text":"check the record"}`))
	}))
	defer api.Close()
	old := analysisResponsesURL
	analysisResponsesURL = api.URL
	defer func() { analysisResponsesURL = old }()
	c, b = dsReq(t, a, "POST", "/api/meetings", tok, `{"connectionId":19,"model":"meeting","title":"Review","roles":["chair","qa"],"consent":true,"autonomous":true}`)
	var m meetingRoom
	if c != 200 || json.Unmarshal(b, &m) != nil || !m.Working {
		t.Fatal("worker launch")
	}
	path = "/api/meetings/" + m.ID
	for i := 0; i < 300 && m.Working; i++ {
		time.Sleep(10 * time.Millisecond)
		c, b = dsReq(t, a, "GET", path, tok, "")
		m = meetingRoom{}
		if c != 200 || json.Unmarshal(b, &m) != nil {
			t.Fatal("read")
		}
	}
	if m.Working || !m.Ended || len(m.Messages) != 3 || m.Messages[2].Role != "minutes" {
		t.Fatal("draft not delivered")
	}
}

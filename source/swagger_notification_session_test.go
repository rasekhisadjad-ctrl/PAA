package main

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestSwaggerNotificationScopeAcrossLogin(t *testing.T) {
	s, app, previous := v190Fixture(t)
	s.mu.Lock()
	s.state.NextID = 100
	s.state.SwaggerMonitorEvents = []SwaggerMonitorEvent{
		{ID: 90, TeamID: 10, SourceID: 1, Kind: swaggerRecoveredEvent},
		{ID: 91, TeamID: 10, SourceID: 1},
	}
	resumed := s.createSessionLocked(1)
	for _, event := range []SwaggerMonitorEvent{
		{ID: 100, TeamID: 10, SourceID: 1, Kind: swaggerRecoveredEvent},
		{ID: 101, TeamID: 10, SourceID: 1, Kind: swaggerUnavailableEvent},
		{ID: 102, TeamID: 10, SourceID: 1},
		{ID: 103, TeamID: 10, SourceID: 1, Kind: swaggerRecoveredEvent},
	} {
		s.state.SwaggerMonitorEvents = append(s.state.SwaggerMonitorEvents, event)
	}
	now := time.Now()
	s.state.SwaggerMonitorSources = []SwaggerMonitorSource{{ID: 1, TeamID: 10, Enabled: true, LastChecked: now.Format(time.RFC3339Nano)}}
	s.state.NextID = 104
	s.mu.Unlock()
	list := func(token, url string) []int {
		t.Helper()
		code, body := dsReq(t, app, "GET", url, token, "")
		if code != 200 {
			t.Fatalf("%d: %s", code, body)
		}
		var rows []struct{ ID int }
		if err := json.Unmarshal(body, &rows); err != nil {
			t.Fatal(err)
		}
		ids := []int{}
		for _, row := range rows {
			ids = append(ids, row.ID)
		}
		return ids
	}
	url := "/api/swagger-monitor/events?grouped=1&full=1"
	if got := list(resumed, url+"&live=1"); !reflect.DeepEqual(got, []int{103, 102}) {
		t.Fatalf("new session: %v", got)
	}
	if got := list(resumed, url+"&bell=1"); len(got) != 6 {
		t.Fatalf("history changed: %v", got)
	}
	s.mu.Lock()
	app.swaggerLoginProbes = map[int]time.Time{1: now.Add(time.Nanosecond)}
	s.mu.Unlock()
	if got := list(resumed, url+"&live=1"); !reflect.DeepEqual(got, []int{102}) {
		t.Fatalf("unconfirmed availability leaked: %v", got)
	}
	s.mu.Lock()
	relogin := s.createSessionLocked(1)
	s.mu.Unlock()
	if got := list(relogin, url+"&live=1"); len(got) > 0 {
		t.Fatalf("old events leaked on repeat login: %v", got)
	}
	if got := list(relogin, url+"&bell=1"); len(got) != 6 {
		t.Fatalf("relogin lost bell history: %v", got)
	}
	code, body := dsReq(t, app, "GET", "/api/swagger-monitor/events?bell=1&unread=1", relogin, "")
	var count struct{ Unread int }
	if err := json.Unmarshal(body, &count); code != 200 || err != nil || count.Unread != 6 {
		t.Fatalf("bell unread: %d %s", code, body)
	}
	if got := list(previous, url); len(got) != 6 {
		t.Fatalf("other session lost history: %v", got)
	}
}

func TestLegacySwaggerNotificationTimestampScope(t *testing.T) {
	created := time.Now().UTC().Truncate(time.Second)
	scope := swaggerNotificationSession{created: created}
	if scope.contains(SwaggerMonitorEvent{CreatedAt: created.Format(time.RFC3339)}) || !scope.contains(SwaggerMonitorEvent{CreatedAt: created.Add(time.Second).Format(time.RFC3339)}) {
		t.Fatal("legacy scope repeats old events or loses new ones")
	}
}

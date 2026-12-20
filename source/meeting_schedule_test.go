package main

import (
	"strings"
	"testing"
	"time"
)

func TestStudioSchedule(t *testing.T) {
	p := meetingSchedule{Daily: true, At: "09:00", Incidents: true, Since: "2026-12-19T05:00:00Z"}
	now := time.Date(2026, 12, 19, 5, 30, 0, 0, time.UTC)
	if p.due(now.Add(-time.Second)) || !p.due(now) || meetingYesterday(now) != "2026-12-18" {
		t.Fatal("Tehran boundary")
	}
	p.LastDay = "2026-12-19"
	if p.due(now) || !p.due(now.Add(24*time.Hour)) {
		t.Fatal("daily replay")
	}
	r := AnalysisRun{Status: "FAILED", CompletedAt: "2026-12-19T05:01:00Z", Error: "private detail"}
	if !p.qualifies(r) || strings.Contains(incidentEvidence(r), "private detail") {
		t.Fatal("incident")
	}
	for _, s := range []string{"NEEDS_REVIEW", "RUNNING", "COMPLETED"} {
		r.Status = s
		if p.qualifies(r) {
			t.Fatal(s)
		}
	}
	r.Status = "AI_INTERRUPTED"
	if !p.qualifies(r) {
		t.Fatal("partial")
	}
	r.CompletedAt = p.Since
	if p.qualifies(r) {
		t.Fatal("historical")
	}
}
func TestStudioAutonomous(t *testing.T) {
	m := meetingRoom{Autonomous: true, Roles: []string{"chair", "qa"}}
	m.prepareRound(meetingInput{Action: "ask"})
	for _, role := range m.Roles {
		m.Pending = m.Pending[1:]
		m.acceptTurn(role, "بررسی کنیم؟\n[[ask:host]]", "now")
		if m.QuestionTo != "" || m.Ended {
			t.Fatal("host dependency")
		}
	}
	if strings.Join(m.Pending, ",") != "minutes" {
		t.Fatal(m.Pending)
	}
	m.Pending = nil
	m.acceptTurn("minutes", "پیشنهاد", "now")
	if !m.Ended || len(m.Decisions) != 0 || len(m.Pending) != 0 {
		t.Fatal("unsafe finish")
	}
}

func TestDailyNamedFloor(t *testing.T) {
	m := meetingRoom{Scope: "daily", RequireHostEnd: true, Autonomous: true, Roles: []string{"chair", "ba", "qa"}}
	m.Profiles = map[string]meetingProfile{"qa": {Name: "آوا"}}
	m.prepareRound(meetingInput{Action: "ask"})
	for i, role := range []string{"chair", "qa", "ba", "minutes"} {
		if len(m.Pending) == 0 || m.Pending[0] != role {
			t.Fatal(i, m.Pending)
		}
		m.Pending = m.Pending[1:]
		m.acceptTurn(role, []string{"یه سؤال دارم.\n[[ask:qa]]", "جوابش رو پیدا کردم.", "به حرف سارا برگردیم.", "جمع‌بندی"}[i], "now")
	}
	if !strings.HasPrefix(m.Messages[0].Text, "سلام") || !strings.Contains(m.Messages[0].Text, "آوا") || !strings.Contains(m.Messages[1].Text, "آرش") || m.Ended || len(m.Pending) != 0 {
		t.Fatal(m.Messages, m.Ended)
	}
	m.Locale = "en"
	m.Messages = nil
	m.Pending = []string{"ba"}
	m.acceptTurn("chair", "Hi everyone! Ready.", "now")
	if !strings.HasPrefix(m.Messages[0].Text, "Hi everyone!") || !strings.Contains(m.Messages[0].Text, "Arash") {
		t.Fatal(m.Messages)
	}
}

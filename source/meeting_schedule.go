package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

type meetingSchedule struct {
	WorkspaceWide bool `json:"workspaceWide,omitempty"`
	meetingChoice
	TeamID    int    `json:"teamId"`
	Daily     bool   `json:"daily"`
	At        string `json:"at"`
	Incidents bool   `json:"incidents"`
	Locale    string `json:"locale"`
	Budget    int    `json:"budget"`
	Since     string `json:"since,omitempty"`
	LastDay   string `json:"lastDay,omitempty"`
	Provider  string `json:"provider,omitempty"`
}

func scheduleKey(u *User) string {
	return fmt.Sprintf("user/%d/meeting-schedule/%s/%d", u.ID, u.WorkspaceMode, u.WorkspaceTeamID)
}
func (p meetingSchedule) due(now time.Time) bool {
	local := now.In(meetingClock)
	return p.Daily && local.Format(time.DateOnly) > p.LastDay && local.Format("15:04") >= p.At
}
func (p meetingSchedule) qualifies(r AnalysisRun) bool {
	since, e := time.Parse(time.RFC3339, p.Since)
	at, err := time.Parse(time.RFC3339, r.CompletedAt)
	return p.Incidents && e == nil && err == nil && at.After(since) && !r.Archived && r.SupersededByRunID == 0 && (r.Status == "FAILED" || r.Status == "AI_INTERRUPTED")
}
func (a *App) scheduleHTTP(w http.ResponseWriter, r *http.Request, u *User) {
	w.Header().Set("Cache-Control", "private, no-store")
	if (u.WorkspaceMode != "team" && u.WorkspaceMode != "personal") || !a.assistantScopeCurrent(bearerToken(r), *u) {
		jsonError(w, 403, "workspace")
		return
	}
	h, err := a.assistantHub()
	if err != nil {
		jsonError(w, 500, "storage")
		return
	}
	key := scheduleKey(u)
	if r.Method == "PUT" {
		if _, busy := a.meetingBusy.LoadOrStore(u.ID, true); busy {
			jsonError(w, 409, "busy")
			return
		}
		defer a.meetingBusy.Delete(u.ID)
	}
	var old meetingSchedule
	if err = h.load(key, &old); err != nil && !os.IsNotExist(err) {
		jsonError(w, 500, "storage")
		return
	}
	if r.Method == "GET" {
		jsonWrite(w, 200, old)
		return
	}
	var p meetingSchedule
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if decodeJSON(r, &p) != nil {
		jsonError(w, 400, "schedule")
		return
	}
	p.LastDay, p.Since, p.Provider = old.LastDay, old.Since, ""
	if p.Daily || p.Incidents {
		clock, e := time.Parse("15:04", p.At)
		var test meetingRoom
		if e != nil || clock.Format("15:04") != p.At || (p.TeamID <= 0 && !p.WorkspaceWide) || !test.setBudget(p.Budget) || (p.Locale != "fa" && p.Locale != "en") {
			jsonError(w, 422, "schedule")
			return
		}
		if _, ok := a.meetingBrief(u, &meetingRoom{TeamID: p.TeamID, Scope: "daily", WorkspaceWide: p.WorkspaceWide}, false); !ok {
			jsonError(w, 403, "team")
			return
		}
		cfg, ok := a.meetingConnection(u, p.meetingChoice)
		if !ok {
			jsonError(w, 422, "model")
			return
		}
		p.Provider = cfg.Provider
		if !old.Incidents || old.TeamID != p.TeamID {
			p.Since = nowISO()
		}
	} else {
		p = meetingSchedule{LastDay: old.LastDay}
	}
	if !a.assistantScopeCurrent(bearerToken(r), *u) || h.save(key, p) != nil {
		jsonError(w, 409, "schedule")
		return
	}
	jsonWrite(w, 200, p)
}

// Classify locally. Never include a raw provider message, URL or stack in the prompt.
func incidentClass(r AnalysisRun) string {
	s := strings.ToLower(r.Error + " " + r.Stage)
	for _, v := range []struct {
		name  string
		terms []string
	}{
		{"rate_limit", []string{"429", "rate limit", "quota"}},
		{"timeout", []string{"timeout", "deadline exceeded", "مهلت"}},
		{"authorization", []string{"401", "403", "unauthorized", "مجوز"}},
		{"contract", []string{"swagger", "openapi", "سوئگر"}},
		{"format", []string{"json", "parse", "schema"}},
	} {
		for _, term := range v.terms {
			if strings.Contains(s, term) {
				return v.name
			}
		}
	}
	if r.Status == "AI_INTERRUPTED" {
		return "incomplete_ai_response"
	}
	return "unknown"
}
func incidentEvidence(r AnalysisRun) string {
	b, _ := json.Marshal(map[string]any{"status": r.Status, "progressPercent": r.Progress, "endedAt": r.CompletedAt, "stageCount": len(r.StageHistory), "possibleCause": incidentClass(r)})
	return string(b)
}
func incidentStamp(r AnalysisRun) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%d/%s/%s", r.ID, r.CompletedAt, r.Status))))
}
func (a *App) incidentBrief(u *User, m *meetingRoom, include bool) (string, bool) {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	r := a.store.runByIDLocked(m.IncidentID)
	if r == nil || r.TeamID != m.TeamID || (u.WorkspaceMode == "team" && u.WorkspaceTeamID != m.TeamID) || r.Archived || r.SupersededByRunID != 0 || !a.store.workspaceTeamAllowedLocked(u, m.TeamID) || !a.workspaceRunAllowed(u, *r) {
		return "", false
	}
	if !include {
		return "", true
	}
	if incidentStamp(*r) != m.IncidentStamp {
		return "", false
	}
	m.Fingerprint = m.IncidentStamp
	return incidentEvidence(*r), true
}

func (a *App) meetingScheduleLoop() {
	timer := time.NewTicker(15 * time.Second)
	defer timer.Stop()
	for now := range timer.C {
		a.store.mu.RLock()
		tokens := []string{}
		for _, s := range a.store.state.Sessions {
			if s.WorkspaceMode == "personal" || s.WorkspaceMode == "team" {
				tokens = append(tokens, s.Token)
			}
		}
		a.store.mu.RUnlock()
		seen := map[string]bool{}
		for _, token := range tokens {
			u, _ := a.store.authenticateWorkspaceToken(token, false)
			if u == nil || !u.Active || !a.assistantScopeCurrent(token, *u) {
				continue
			}
			if seen[scheduleKey(u)] {
				continue
			}
			seen[scheduleKey(u)] = true
			h, err := a.assistantHub()
			if err != nil {
				continue
			}
			a.runScheduled(h, u, token, now)
		}
	}
}

func (a *App) runScheduled(h *assistantHub, u *User, token string, now time.Time) {
	key := scheduleKey(u)
	var p meetingSchedule
	if h.load(key, &p) != nil || (!p.Daily && !p.Incidents) {
		return
	}
	if !p.due(now) && !p.Incidents {
		return
	}
	if _, ok := a.meetingBrief(u, &meetingRoom{TeamID: p.TeamID, Scope: "daily", WorkspaceWide: p.WorkspaceWide}, false); !ok {
		return
	}
	prefix := fmt.Sprintf("user/%d/meeting/%s/%d/", u.ID, u.WorkspaceMode, u.WorkspaceTeamID)
	m := meetingRoom{Autonomous: true, TeamID: p.TeamID, meetingChoice: p.meetingChoice, Provider: p.Provider, Revision: 1, meetingLive: meetingLive{Locale: p.Locale, Started: time.Now().UTC().Format(time.RFC3339Nano)}}
	if !m.setBudget(p.Budget) {
		return
	}
	m.Updated = m.Started
	claim := ""
	if p.due(now) {
		m.Scope = "daily"
		m.WorkspaceWide = p.WorkspaceWide
		m.Day = meetingYesterday(now)
		m.Title = meetingDailyTitle(now, p.Locale == "en")
		m.Roles = []string{"chair", "ba", "api", "arch", "scenario", "data", "qa", "security", "ux", "dev", "review", "docs"}
		claim = "daily/" + now.In(meetingClock).Format(time.DateOnly)
	} else if p.Incidents {
		var candidates []AnalysisRun
		a.store.mu.RLock()
		for _, r := range a.store.state.Runs {
			if (r.TeamID == p.TeamID || p.WorkspaceWide) && p.qualifies(r) && a.store.workspaceTeamAllowedLocked(u, r.TeamID) && a.store.hasTeamAccessLocked(u.ID, u.Role, r.TeamID) && a.workspaceRunAllowed(u, r) {
				candidates = append(candidates, r)
			}
		}
		a.store.mu.RUnlock()
		for _, r := range candidates {
			stamp := incidentStamp(r)
			var done bool
			if !os.IsNotExist(h.load(key+"/incident/"+stamp, &done)) {
				continue
			}
			claim = "incident/" + stamp
			m.TeamID = r.TeamID
			m.IncidentID, m.IncidentStamp = r.ID, stamp
			title := assistantLimitText(assistantAnalysisTitle(r, nil), 120)
			m.Title = "بررسی فوری تحلیل ناتمام · " + title
			if p.Locale == "en" {
				m.Title = "Incomplete analysis · " + title
			}
			specialist := "arch"
			switch incidentClass(r) {
			case "authorization":
				specialist = "security"
			case "contract", "format":
				specialist = "api"
			case "incomplete_ai_response":
				specialist = "ba"
			}
			m.Roles = []string{"chair", specialist, "qa"}
			break
		}
	}
	if claim == "" {
		return
	}
	if _, busy := a.meetingBusy.LoadOrStore(u.ID, true); busy {
		return
	}
	release := true
	defer func() {
		if release {
			a.meetingBusy.Delete(u.ID)
		}
	}()
	var current meetingSchedule
	if h.load(key, &current) != nil || current != p || !a.assistantScopeCurrent(token, *u) {
		return
	}
	cfg, ok := a.meetingConnection(u, p.meetingChoice)
	if !ok || cfg.Provider != p.Provider {
		return
	}
	m.Label = cfg.Label
	if _, ok := a.meetingEvidence(u, &m, true); !ok {
		return
	}
	if m.Scope == "daily" && a.carryTasks(h, prefix, u, &m) != nil {
		return
	}
	var settings meetingSettings
	if err := h.load(fmt.Sprintf("user/%d/meeting-settings", u.ID), &settings); err == nil {
		m.Profiles = settings.Profiles
		m.RequireHostEnd = settings.RequireHostEnd
	} else if !os.IsNotExist(err) {
		return
	}
	m.ID = fmt.Sprintf("%x", sha256.Sum256([]byte(key+"/"+claim)))[:32]
	m.prepareRound(meetingInput{Action: "ask"})
	var existing meetingRoom
	err := h.load(prefix+m.ID, &existing)
	if err != nil && !os.IsNotExist(err) {
		return
	}
	if err != nil && h.save(prefix+m.ID, m) != nil {
		return
	}
	// Commit the occurrence before any billable request. A crash leaves a resumable room.
	if m.Scope == "daily" {
		p.LastDay = now.In(meetingClock).Format(time.DateOnly)
		if h.save(key, p) != nil {
			return
		}
	} else if h.save(key+"/"+claim, true) != nil {
		return
	}
	if err == nil {
		return
	}
	release = false
	a.startMeetingWorker(h, *u, token, prefix+m.ID, m)
}

func meetingDailyDate(stamp time.Time, en bool) string {
	stamp = stamp.In(meetingClock)
	if en {
		return stamp.Format("Monday 2006-01-02")
	}
	days := [...]string{"یکشنبه", "دوشنبه", "سه‌شنبه", "چهارشنبه", "پنجشنبه", "جمعه", "شنبه"}
	return days[stamp.Weekday()] + " " + stamp.Format(time.DateOnly)
}

func meetingDailyTitle(stamp time.Time, en bool) string {
	title := "جلسهٔ روزانه"
	if en {
		title = "Daily stand-up"
	}
	return title + " · " + meetingDailyDate(stamp, en)
}

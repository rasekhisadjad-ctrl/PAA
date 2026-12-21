package main

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
)

var meetingClock = time.FixedZone("Tehran", 3*3600+1800)

func meetingYesterday(t time.Time) string {
	return t.In(meetingClock).AddDate(0, 0, -1).Format(time.DateOnly)
}

func (m meetingRoom) onDay(ts string) bool {
	at, e := time.Parse(time.RFC3339, ts)
	return e == nil && at.In(meetingClock).Format(time.DateOnly) == m.Day
}

type meetingModelStat struct {
	Runs               int
	Completed          int
	Failed             int
	MeasuredTokens     int
	MeasuredRequests   int
	UnreportedRequests int
	TimedCompletions   int
	ProcessingSeconds  int64
}

// The scope and team are independent from the free-form meeting title.
// Use the same team, workspace and run checks as the analysis view.
func (a *App) meetingBrief(u *User, m *meetingRoom, include bool) (string, bool) {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	s := a.store
	if m.AnalysisID != 0 || !slices.Contains([]string{"team", "daily", "models", "swagger"}, m.Scope) {
		return "", false
	}
	allowed := func(id int) bool {
		return id > 0 && (u.WorkspaceMode != "team" || u.WorkspaceTeamID == id) && s.workspaceTeamAllowedLocked(u, id) && s.hasTeamAccessLocked(u.ID, u.Role, id)
	}
	if m.WorkspaceWide {
		if m.TeamID != 0 || m.Scope == "swagger" || (u.WorkspaceMode != "personal" && u.WorkspaceMode != "team") {
			return "", false
		}
		if len(m.VisibleTeams) == 0 {
			for _, team := range s.state.Teams {
				if allowed(team.ID) {
					m.VisibleTeams = append(m.VisibleTeams, team.ID)
				}
			}
		}
		if len(m.VisibleTeams) == 0 {
			return "", false
		}
		for _, id := range m.VisibleTeams {
			if !allowed(id) {
				return "", false
			}
		}
	} else if !allowed(m.TeamID) {
		return "", false
	}
	if !include {
		return "", true
	}
	visible := func(id int) bool {
		if m.WorkspaceWide {
			return slices.Contains(m.VisibleTeams, id)
		}
		return id == m.TeamID
	}
	if m.WorkspaceWide {
		m.Source = "همهٔ تیم‌های مجاز"
		if m.Locale == "en" {
			m.Source = "All accessible teams"
		}
	} else {
		m.Source = assistantTeamTitle(*s.teamByIDLocked(m.TeamID))
	}
	daily := m.Scope == "daily"
	view := map[string]any{"team": m.Source, "scope": m.Scope, "workspace": u.WorkspaceMode}
	if daily {
		view["yesterdayTehran"] = m.Day
	}
	if m.Scope != "swagger" {
		statuses := map[string]int{}
		models := map[string]*meetingModelStat{}
		titles := map[int]string{}
		samples := []any{}
		activity := 0
		for i := len(s.state.Runs) - 1; i >= 0; i-- {
			r := s.state.Runs[i]
			if !visible(r.TeamID) || r.Archived || r.SupersededByRunID != 0 || !a.workspaceRunAllowed(u, r) {
				continue
			}
			statuses[r.Status]++
			if m.Scope == "models" {
				model := strings.TrimSpace(r.AIProvider + " " + r.AIModel)
				if r.AIModel == "" {
					model = "unknown"
				}
				for _, v := range r.AIModelHistory {
					if v.Model != "" && v.Model != r.AIModel {
						model = "mixed"
						break
					}
				}
				model = assistantLimitText(model, 100)
				if models[model] == nil {
					if len(models) >= 12 {
						model = "other"
					}
					if models[model] == nil {
						models[model] = &meetingModelStat{}
					}
				}
				x := models[model]
				x.Runs++
				if r.Status == "COMPLETED" {
					x.Completed++
					if sec := r.processingSeconds(); sec > 0 {
						x.TimedCompletions++
						x.ProcessingSeconds += sec
					}
				}
				if r.Status == "FAILED" {
					x.Failed++
				}
				x.MeasuredTokens += r.AIUsage.TotalTokens
				x.MeasuredRequests += r.AIUsage.MeasuredRequests
				x.UnreportedRequests += r.AIUsage.UnreportedRequests
				continue
			}
			title := assistantLimitText(assistantAnalysisTitle(r, nil), 150)
			if m.WorkspaceWide {
				title = assistantLimitText(assistantTeamTitle(*s.teamByIDLocked(r.TeamID)), 70) + " · " + title
			}
			titles[r.ID] = title
			row := map[string]any{"analysis": title, "currentStatus": r.Status}
			if daily {
				stages := []string{}
				for _, st := range r.StageHistory {
					if m.onDay(st.At) && len(stages) < 3 {
						stages = append(stages, assistantLimitText(st.Stage, 96))
					}
				}
				if m.onDay(r.CompletedAt) {
					row["endedYesterday"] = true
				}
				if m.onDay(r.StartedAt) {
					row["startedYesterday"] = true
				}
				if m.onDay(r.CreatedAt) {
					row["createdYesterday"] = true
				}
				if m.onDay(r.AnalysisRevisionAt) {
					row["revisedYesterday"] = true
				}
				if len(stages) > 0 {
					row["stagesYesterday"] = stages
				}
				if len(row) == 2 {
					continue
				}
			}
			activity++
			if len(samples) < 10 {
				samples = append(samples, row)
			}
		}
		view["currentStatusCounts"] = statuses
		if m.Scope == "models" {
			view["analysisRunsByModel"] = models
		} else {
			view["matchingRuns"] = activity
			view["sampleRuns"] = samples
			open, resolved := 0, 0
			issues, fixes := []any{}, []any{}
			for i := len(s.state.Reviews) - 1; i >= 0; i-- {
				d := s.state.Reviews[i]
				title, ok := titles[d.RunID]
				if !ok {
					continue
				}
				if d.Status == "OPEN" {
					open++
					if len(issues) < 6 {
						issues = append(issues, []string{title, assistantLimitText(d.Title, 120)})
					}
				} else if daily && m.onDay(d.ResolvedAt) {
					resolved++
					if len(fixes) < 6 {
						fixes = append(fixes, []string{title, assistantLimitText(d.Title, 120), assistantLimitText(d.SelectedOption, 100)})
					}
				}
			}
			view["openReviewCount"] = open
			view["openReviewSample"] = issues
			if daily {
				view["resolvedYesterday"] = resolved
				view["resolutionSample"] = fixes
			}
		}
	}
	if daily || m.Scope == "swagger" {
		events := []any{}
		count := 0
		for i := len(s.state.SwaggerMonitorEvents) - 1; i >= 0; i-- {
			e := s.state.SwaggerMonitorEvents[i]
			if !visible(e.TeamID) || e.availabilityEvent() || daily && !m.onDay(e.CreatedAt) {
				continue
			}
			count++
			if len(events) >= 4 {
				continue
			}
			changes := []any{}
			for _, ch := range e.Changes {
				if len(changes) >= 4 {
					break
				}
				changes = append(changes, map[string]any{"operation": assistantLimitText(strings.SplitN(ch.Operation, "?", 2)[0], 130), "kind": ch.Kind, "field": assistantLimitText(ch.Field, 110), "breaking": ch.Breaking})
			}
			event := map[string]any{"at": e.CreatedAt, "comparison": e.comparisonStatus(), "count": e.changeCount(), "examples": changes}
			if m.WorkspaceWide {
				event["team"] = assistantTeamTitle(*s.teamByIDLocked(e.TeamID))
			}
			events = append(events, event)
		}
		view["swaggerEvents"] = count
		view["swaggerSample"] = events
	}
	raw, err := json.Marshal(view)
	if err != nil {
		return "", false
	}
	fp := assistantFingerprint(view)
	if m.Fingerprint != "" && m.Fingerprint != fp {
		return "", false
	}
	m.Fingerprint = fp
	return string(raw), true
}

func meetingGuidance(scope string) string {
	switch scope {
	case "daily":
		return " Give your area's stand-up only. Cover yesterday's documented work, blockers, recorded solutions, and next steps. Separate current open items from yesterday, proposals from commitments and host notes from records. Never claim that you or a named person did a task. State missing evidence explicitly."
	case "models":
		return " Compare analysis runs only. Explain sample size, measured tokens, failures and processing time per timed completion. Missing usage is unknown. Run time is not model latency. Do not rank accuracy or infer causality."
	case "swagger":
		return " Identify breaking changes, impact and verification. Flag limited or unverified comparisons. Examples are not exhaustive."
	case "team":
		return " Report current analysis status, blockers and next actions. Counts cover visible active records, sample rows are partial."
	}
	return ""
}

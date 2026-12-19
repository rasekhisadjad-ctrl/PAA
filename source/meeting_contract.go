package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
)

type meetingContract struct {
	Team       int      `json:"team"`
	ID         int      `json:"id"`
	Version    int      `json:"version"`
	Operations []string `json:"operations"`
}

var contractGap = regexp.MustCompile(`(?i)ندار|نیست|نیاز|دسترسی|پیدا|بفرست|بذار|بگذار|لازم|کمبود|موجود|missing|unavailable|need|share|not found|don't have|do not have|no swagger|cannot find|can't find|[؟?]`)
var contractWord = regexp.MustCompile(`(?i)swagger|openapi|سو[ئاآ]?گر|سواگر`)
var persianMark = regexp.MustCompile(`([آ-ی]) *([,?;])([ \t]+|$)`)
var persianPlural = regexp.MustCompile(`([آ-ی]) ها([ ،.؟!؛]|$)`)
var blankParagraphs = regexp.MustCompile("\n{3,}")

func cleanMeetingReply(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	fenced := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
			continue
		}
		if fenced || strings.ContainsAny(line, "`{}<>") {
			continue
		}
		line = persianMark.ReplaceAllStringFunc(line, func(s string) string {
			return strings.NewReplacer(" ", "", "\t", "", ",", "،", "?", "؟", ";", "؛").Replace(s) + " "
		})
		line = persianPlural.ReplaceAllString(line, "$1‌ها$2")
		lines[i] = strings.TrimRight(line, " \t")
	}
	return blankParagraphs.ReplaceAllString(strings.Join(lines, "\n"), "\n\n")
}

func (m *meetingRoom) contractTeam() int {
	if m.ReportScope == "swagger" {
		return m.ReportTeam
	}
	if m.ReportScope == "" && m.Scope == "swagger" {
		return m.TeamID
	}
	return 0
}
func (m *meetingRoom) requestContract() {
	if !m.GroupRound || m.Private || m.contractTeam() == 0 || m.ReviewContract || m.Voting || len(m.Messages)+len(m.Roles) > 116 {
		return
	}
	if !slices.Contains(m.Roles, "api") {
		if m.Suggestion == "" {
			m.Suggestion = "api"
			m.SuggestedBy = "chair"
		}
		return
	}
	m.ReviewContract = true
	m.QuestionTo, m.AskedBy = "", ""
	m.Pending = []string{"api"}
	for _, k := range m.Roles {
		if k != "api" && k != "chair" {
			m.Pending = append(m.Pending, k)
		}
	}
	if slices.Contains(m.Roles, "chair") {
		m.Pending = append(m.Pending, "chair")
	}
}

// Only the API turn reads a local contract. No remote fetch or provider tool call.
func (a *App) loadContract(u *User, m *meetingRoom, role string) {
	if role != "api" || !m.ReviewContract || m.Private || m.contractTeam() == 0 || m.Contract != nil {
		return
	}
	team := m.contractTeam()
	s := a.store
	s.mu.RLock()
	v := s.currentSwaggerLocked(team)
	if v == nil || !s.workspaceTeamAllowedLocked(u, team) || !s.hasTeamAccessLocked(u.ID, u.Role, team) || (u.WorkspaceMode == "team" && team != u.WorkspaceTeamID) {
		s.mu.RUnlock()
		return
	}
	src := *v
	s.mu.RUnlock()
	stat, e := os.Stat(src.Path)
	if e != nil || !stat.Mode().IsRegular() || stat.Size() > 16<<20 {
		return
	}
	b, e := os.ReadFile(src.Path)
	if e != nil {
		return
	}
	snap, e := parseSwaggerTextMode(string(b), true)
	if e != nil || len(snap.Endpoints) == 0 {
		return
	}
	card := &meetingContract{Team: team, ID: src.ID, Version: src.VersionNo}
	for _, op := range snap.Endpoints {
		path, _, _ := strings.Cut(op.Path, "?")
		if !strings.HasPrefix(path, "/") {
			continue
		}
		card.Operations = append(card.Operations, strings.ToUpper(op.Method)+" "+assistantLimitText(path, 160))
		if len(card.Operations) == 8 {
			break
		}
	}
	if len(card.Operations) > 0 {
		m.Contract = card
	}
}

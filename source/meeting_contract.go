package main

import (
	"encoding/json"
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
			m.ProposalTurn = len(m.Messages)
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
	if m.Pinned != nil {
		if m.contractTeam() == m.Pinned.Team {
			m.Contract = m.Pinned
		}
		return
	}
	m.Contract = a.activeContract(u, m.contractTeam(), 8)
}
func (a *App) activeContract(u *User, team, limit int) *meetingContract {
	s := a.store
	s.mu.RLock()
	v := s.currentSwaggerLocked(team)
	if v == nil || !s.workspaceTeamAllowedLocked(u, team) || !s.hasTeamAccessLocked(u.ID, u.Role, team) || (u.WorkspaceMode == "team" && team != u.WorkspaceTeamID) {
		s.mu.RUnlock()
		return nil
	}
	src := *v
	s.mu.RUnlock()
	stat, e := os.Stat(src.Path)
	if e != nil || !stat.Mode().IsRegular() || stat.Size() > 16<<20 {
		return nil
	}
	b, e := os.ReadFile(src.Path)
	if e != nil {
		return nil
	}
	snap, e := parseSwaggerTextMode(string(b), true)
	if e != nil || len(snap.Endpoints) == 0 {
		return nil
	}
	card := &meetingContract{Team: team, ID: src.ID, Version: src.VersionNo}
	for _, op := range snap.Endpoints {
		path, _, _ := strings.Cut(op.Path, "?")
		if !strings.HasPrefix(path, "/") {
			continue
		}
		card.Operations = append(card.Operations, strings.ToUpper(op.Method)+" "+assistantLimitText(path, 160))
		if len(card.Operations) == limit {
			break
		}
	}
	if len(card.Operations) > 0 {
		return card
	}
	return nil
}

func (c *meetingContract) items() []meetingItem {
	out := []meetingItem{}
	if c == nil {
		return out
	}
	for i, v := range c.Operations {
		out = append(out, meetingItem{"swagger", i + 1, v, assistantFingerprint([]any{c.Team, c.ID, c.Version, v}), v})
	}
	return out
}

func (a *App) pickedSwagger(u *User, m *meetingRoom) (string, bool) {
	if m.AnalysisID != 0 || m.TeamID <= 0 {
		return "", false
	}
	if m.Pinned == nil {
		all := a.activeContract(u, m.TeamID, 5000)
		if all == nil {
			return "", false
		}
		pool := map[string]string{}
		for _, v := range all.items() {
			pool[v.Ref] = v.Label
		}
		pinned := &meetingContract{Team: all.Team, ID: all.ID, Version: all.Version}
		for _, ref := range m.Picks {
			label, ok := pool[ref]
			if !ok {
				return "", false
			}
			pinned.Operations = append(pinned.Operations, label)
			delete(pool, ref)
		}
		m.Pinned = pinned
	}
	s := a.store
	s.mu.RLock()
	defer s.mu.RUnlock()
	v := s.currentSwaggerLocked(m.TeamID)
	if v == nil || v.ID != m.Pinned.ID || v.VersionNo != m.Pinned.Version || m.Pinned.Team != m.TeamID || !s.workspaceTeamAllowedLocked(u, m.TeamID) || !s.hasTeamAccessLocked(u.ID, u.Role, m.TeamID) || (u.WorkspaceMode == "team" && m.TeamID != u.WorkspaceTeamID) {
		return "", false
	}
	m.Source = assistantTeamTitle(*s.teamByIDLocked(m.TeamID))
	m.Fingerprint = assistantFingerprint(m.Pinned)
	b, e := json.Marshal(map[string]any{"version": m.Pinned.Version, "operations": m.Pinned.Operations})
	return string(b), e == nil
}

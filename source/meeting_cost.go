package main

import (
	"encoding/json"
	"errors"
	"slices"
	"unicode/utf8"
)

var errMeetingBudget = errors.New("meeting budget")

const defaultMeetingBudget = 24000

func (m *meetingRoom) spent() int { return m.Usage.TotalTokens + m.EstimatedTokens }
func (m *meetingRoom) setBudget(n int) bool {
	if n == -1 {
		m.Budget = n
		return true
	}
	if n < 4000 || n > 100000 || n < m.spent() {
		return false
	}
	m.Budget = n
	return true
}

// Approximation for providers that omit usage. Never present it as a billed count.
func meetingEstimate(text string) int {
	n := utf8.RuneCountInString(text)
	return (n+3)/4 + (len(text)-n+1)/2
}

func (m *meetingRoom) metered(usage AIUsage, reported bool, estimate int) {
	if reported && usage.TotalTokens > 0 {
		m.Usage.MeasuredRequests++
		m.Usage.InputTokens += usage.InputTokens
		m.Usage.OutputTokens += usage.OutputTokens
		m.Usage.TotalTokens += usage.TotalTokens
	} else {
		m.Usage.UnreportedRequests++
		m.EstimatedTokens += estimate
	}
}

// Preserve the opening and the actual question, often at the end of a long turn.
func peerExcerpt(text string) string {
	if len(text) <= 1024 {
		return text
	}
	head, tail := 192, len(text)-820
	for head > 0 && !utf8.RuneStart(text[head]) {
		head--
	}
	for tail < len(text) && !utf8.RuneStart(text[tail]) {
		tail++
	}
	return text[:head] + " … " + text[tail:]
}

func (m *meetingRoom) meetingPrompt(role, evidence string) (string, int) {
	// Reserve the host request and active handoff before older decisions.
	size, limit := 5200, 740
	if m.Scope == "daily" {
		limit = 520
	}
	if role == "minutes" {
		size, limit = 14000, 1500
	}
	selected := map[int]string{}
	first := m.JoinedAt[role]
	lastHost := -1
	for i := len(m.Messages) - 1; i >= first; i-- {
		if m.Messages[i].Role == "host" {
			lastHost = i
			break
		}
	}
	add := func(i, n int) {
		if i < 0 || size <= 60 {
			return
		}
		if _, ok := selected[i]; ok {
			return
		}
		t := assistantLimitText(m.Messages[i].Text, min(n, size-50))
		selected[i] = t
		size -= len(t)
	}
	if lastHost >= 0 {
		// Host inputs are capped in characters, while history limits are bytes.
		// Reserve the complete question even for multibyte text.
		selected[lastHost] = m.Messages[lastHost].Text
		size = max(1200, size-len(selected[lastHost]))
	}
	peer := -1
	if role == m.QuestionTo && m.AskedBy != "" && m.Blind == 0 && !m.Voting && !m.Private && slices.Contains(m.Roles, m.AskedBy) && slices.Contains(m.Roles, role) && (m.PeerFloor || slices.Contains(m.roundRecipients(), role)) {
		for i := len(m.Messages) - 1; i >= first && i > lastHost; i-- {
			if m.Messages[i].Role == m.AskedBy {
				peer = i
				selected[i] = peerExcerpt(m.Messages[i].Text)
				size -= len(selected[i])
				break
			}
		}
	}
	for i := len(m.Messages) - 1; i >= first; i-- {
		if m.Messages[i].Role == "decision" {
			add(i, 680)
		}
	}
	for i := len(m.Messages) - 1; i >= first; i-- {
		if (m.Blind > 0 || m.Voting) && i > lastHost {
			continue
		}
		if m.dailyFloor(role) {
			// Keep space for earlier colleagues when the roster is large.
			add(i, 180)
		} else {
			add(i, 640)
		}
	}
	turns := []any{}
	for i, msg := range m.Messages {
		if t, ok := selected[i]; ok {
			turns = append(turns, []string{msg.Role, t})
		}
	}
	context := map[string]any{"topic": m.Title, "turns": turns, "omittedTurns": len(m.Messages) - len(turns)}
	context["speakerKey"] = role
	if brief, ok := m.Arrivals[role]; ok {
		context["arrivalBrief"] = brief
	}
	if c := m.Contract; c != nil {
		context["sharedContract"] = map[string]any{"version": c.Version, "operationSample": c.Operations, "explicitVersion": c.Historical, "changes": c.ChangeLabels}
	}
	context["roster"] = m.rosterData()
	context["addressed"] = m.roundRecipients()
	if profile, ok := m.Profiles[role]; ok {
		context["participantStyleData"] = profile
	}
	if peer >= 0 {
		context["addressed"] = []string{role}
		context["answerParticipant"] = m.AskedBy
	}
	if first == 0 && !m.Private && !m.Voting && m.Blind == 0 && (m.Scope == "daily" || m.FollowUpRoot != "") {
		var assigned []map[string]string
		remaining := 0
		for _, t := range append(slices.Clone(m.PriorResults), m.Tasks...) {
			if t.SourceRoom == "" || m.taskRole(t) != role {
				continue
			}
			if len(assigned) == 4 {
				remaining++
				continue
			}
			assigned = append(assigned, map[string]string{
				"action": assistantLimitText(t.Text, 220), "owner": t.Owner, "due": t.Due, "status": t.Status,
				"hostEvidence": assistantLimitText(t.Evidence, 300),
				"aiReviewDraft": assistantLimitText(t.ReviewDraft, 400), "reviewedAt": t.ReviewedAt,
			})
		}
		if len(assigned) > 0 {
			context["lastStandupOpenTasks"] = assigned
			context["moreAssignedActions"] = remaining
		}
	}
	if role == "minutes" {
		actions := make([]meetingTask, 0, len(m.Tasks))
		for _, t := range m.Tasks {
			t.Text = assistantLimitText(t.Text, 180)
			t.Evidence = assistantLimitText(t.Evidence, 180)
			t.ReviewDraft = assistantLimitText(t.ReviewDraft, 240)
			t.SourceRoom, t.SourceTask = "", ""
			actions = append(actions, t)
		}
		context["actions"] = actions
		context["advisoryVotes"] = m.Votes
		if len(m.PriorResults) > 0 {
			results := slices.Clone(m.PriorResults[:min(6, len(m.PriorResults))])
			for i := range results {
				results[i].Text = assistantLimitText(results[i].Text, 180)
				results[i].Evidence = assistantLimitText(results[i].Evidence, 240)
				results[i].ReviewDraft, results[i].SourceRoom, results[i].SourceTask = "", "", ""
			}
			context["priorConfirmedResults"] = results
		}
	}
	if evidence != "" {
		if len(m.Picks) > 0 && m.ReportScope == "" && m.Scope == "" {
			var parts map[string]json.RawMessage
			if json.Unmarshal([]byte(evidence), &parts) == nil {
				switch role {
				case "ba", "scenario", "ux":
					if len(parts["businessRules"])+len(parts["scenarios"])+len(parts["review"])+len(parts["conflicts"]) > 0 {
						delete(parts, "services")
					}
				case "api", "data", "security", "dev":
					if len(parts["services"]) > 0 {
						delete(parts, "scenarios")
					}
				}
				context["evidence"] = parts
			}
		} else if m.ReportScope == "" && m.Scope == "daily" && role != "minutes" {
			// Counts stay visible to everyone. Limit detailed examples to the relevant disciplines.
			var parts map[string]json.RawMessage
			if json.Unmarshal([]byte(evidence), &parts) == nil {
				switch role {
				case "api", "arch", "dev", "security":
					delete(parts, "sampleRuns")
				case "ba", "scenario", "ux", "docs":
					delete(parts, "swaggerSample")
				case "chair":
					delete(parts, "swaggerSample")
					delete(parts, "openReviewSample")
				}
				context["evidence"] = parts
			}
		} else if json.Valid([]byte(evidence)) {
			context["evidence"] = json.RawMessage(evidence)
		} else {
			context["excerpt"] = evidence
		}
	}
	raw, _ := json.Marshal(context)
	return string(raw), limit
}

func (m *meetingRoom) invite(role string) bool {
	if role == "minutes" || meetingRoles[role] == "" || slices.Contains(m.Roles, role) || len(m.Roles) >= 12 {
		return false
	}
	m.Roles = append(m.Roles, role)
	return true
}

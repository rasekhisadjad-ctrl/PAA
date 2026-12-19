package main

import (
	"regexp"
	"slices"
)

type meetingInvitation struct {
	Requester string `json:"requester"`
	Turn      int    `json:"turn"`
	Target    string `json:"target"`
	Reason    string `json:"reason"`
	Outcome   string `json:"outcome"`
	At        string `json:"at"`
}

func (m *meetingRoom) logInvitation(target, reason, outcome, at string) {
	requester, turn := "host", len(m.Messages)
	if target == m.Suggestion {
		requester, turn = m.SuggestedBy, m.ProposalTurn
		if turn > 0 && turn <= len(m.Messages) {
			reason = m.Messages[turn-1].Text
		}
		m.Suggestion, m.SuggestedBy, m.ProposalTurn = "", "", 0
	}
	event := meetingInvitation{requester, turn, target, assistantLimitText(reason, 700), outcome, at}
	if len(m.Invitations) >= 120 {
		m.Invitations = m.Invitations[1:]
	}
	m.Invitations = append(m.Invitations, event)
}
func (m *meetingRoom) dismissProposal(at string) {
	if m.Suggestion != "" {
		m.logInvitation(m.Suggestion, "", "dismissed", at)
	}
}

func (m *meetingRoom) admit(in meetingInput, at string) bool {
	if m.Private || m.Ended || m.Archived || m.Working || len(m.Pending) > 0 || m.QuestionTo != "" {
		return false
	}
	if in.AnswerNow && (in.Target != m.Suggestion || len(m.Messages) >= 118) {
		return false
	}
	if !m.invite(in.Target) {
		return false
	}
	delete(m.Delegated, in.Target)
	m.recordArrival(in.Target)
	if m.JoinedAt == nil {
		m.JoinedAt = map[string]int{}
	}
	m.JoinedAt[in.Target] = len(m.Messages)
	outcome := "joined"
	if in.AnswerNow {
		outcome = "requested"
	}
	m.logInvitation(in.Target, in.Text, outcome, at)
	if in.Text != "" && len(m.Messages) < 118 {
		m.Messages = append(m.Messages, meetingMessage{"chair", assistantLimitText(in.Text, 700), at})
	}
	if in.AnswerNow {
		b := m.Arrivals[in.Target]
		b.Request = m.Invitations[len(m.Invitations)-1].Reason
		m.Arrivals[in.Target] = b
		m.prepareRound(meetingInput{Action: "ask", Target: in.Target})
		m.InvitedSpeaker = in.Target
		m.ReviewContract = in.Target == "api" && m.contractTeam() > 0
	}
	return true
}

// A delegation is room-local, granted by a host action only, and consumed
// when that specialist joins. Model control tags can only suggest a role.
func (m *meetingRoom) delegate(target string, grant bool) bool {
	if m.Private || m.Ended || m.Archived || m.Working || meetingNames[target][0] == "" || target == "chair" {
		return false
	}
	if !grant {
		delete(m.Delegated, target)
		return true
	}
	if len(m.Pending) > 0 || m.QuestionTo != "" || slices.Contains(m.Roles, target) || m.Suggestion == target || !slices.Contains(m.Roles, "chair") {
		return false
	}
	if m.Delegated == nil {
		m.Delegated = map[string]bool{}
	}
	m.Delegated[target] = true
	return true
}

func (m *meetingRoom) applyDelegation(at string) {
	k := m.Suggestion
	if m.ProposalTurn <= m.RoundStart && m.ProposalTurn != 0 {
		return
	}
	if k == "" || !m.Delegated[k] || !m.GroupRound || m.Voting || m.Blind > 0 || m.QuestionTo != "" || len(m.Pending) > 0 || m.InvitedSpeaker != "" || !slices.Contains(m.Roles, "chair") {
		return
	}
	if m.Budget > 0 && m.spent() >= m.Budget {
		return
	}
	who := m.displayName(k, m.Locale)
	reason := m.Title
	if n := m.ProposalTurn; n > 0 && n <= len(m.Messages) {
		reason = m.Messages[n-1].Text
	}
	reason = assistantLimitText(reason, 240)
	if k == "api" && bulkQuestion.MatchString(reason) {
		reason = "آیا قرارداد سرویس برای هر ردیف نتیجهٔ جداگانه دارد؟"
		if m.Locale == "en" {
			reason = "Does the contract report a separate result for each row?"
		}
	}
	line := who + " رو دعوت کردم تا این موضوع رو بررسی کنه. " + reason
	if m.Locale == "en" {
		line = "I invited " + who + " to review this point. " + reason
	}
	if m.admit(meetingInput{Target: k, Text: line, AnswerNow: true}, at) {
		m.Invitations[len(m.Invitations)-1].Outcome = "delegated"
		brief := m.Arrivals[k]
		brief.Request = reason
		m.Arrivals[k] = brief
	}
}

var bulkQuestion = regexp.MustCompile(`(?i)گروهی|دسته[ ‌]?ای|batch|bulk`)

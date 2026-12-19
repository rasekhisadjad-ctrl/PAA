package main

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

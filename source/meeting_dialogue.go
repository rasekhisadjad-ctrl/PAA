package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

type meetingProfile struct {
	Name  string `json:"name"`
	Skill string `json:"skill"`
	Tone  string `json:"tone"`
	Face  int    `json:"face"`
}
type meetingVote struct {
	Turn   int    `json:"turn"`
	Role   string `json:"role"`
	Choice string `json:"choice"`
	Reason string `json:"reason"`
	At     string `json:"at"`
}
type meetingTask struct {
	ID string `json:"id"`
	Text string `json:"text"`
	Owner string `json:"owner"`
	OwnerRole string `json:"ownerRole,omitempty"`
	ReviewDraft string `json:"reviewDraft,omitempty"`
	ReviewedAt string `json:"reviewedAt,omitempty"`
	Due string `json:"due"`
	Done bool `json:"done"`
	Status string `json:"status,omitempty"`
	Evidence string `json:"evidence,omitempty"`
	Reported string `json:"reported,omitempty"`
	Attempts int `json:"attempts,omitempty"`
	SourceRoom string `json:"sourceRoom,omitempty"`
	SourceTask string `json:"sourceTask,omitempty"`
}
type meetingLive struct {
	Recipients    []string                  `json:"recipients,omitempty"`
	TurnSources   map[int]string            `json:"turnSources,omitempty"`
	Locale        string                    `json:"locale,omitempty"`
	Started       string                    `json:"started,omitempty"`
	Level         int                       `json:"level,omitempty"`
	Profiles      map[string]meetingProfile `json:"profiles,omitempty"`
	QuestionTo    string                    `json:"questionTo,omitempty"`
	AskedBy       string                    `json:"askedBy,omitempty"`
	Followups     int                       `json:"followups,omitempty"`
	BallotTurn    int                       `json:"ballotTurn,omitempty"`
	Voting        bool                      `json:"voting,omitempty"`
	Votes         []meetingVote             `json:"votes,omitempty"`
	Tasks         []meetingTask             `json:"tasks,omitempty"`
	PreviousTasks []string                  `json:"previousTasks,omitempty"`
	// Structured carry-over rows keep owner, due date and completion state visible in the next daily.
	PreviousActionRows []meetingTask          `json:"previousActionRows,omitempty"`
	PriorResults       []meetingTask          `json:"priorResults,omitempty"`
	Draft         *meetingDocument          `json:"draft,omitempty"`
	Documents     []meetingDocument         `json:"documents,omitempty"`
	Decisions     []meetingDocument         `json:"documentHistory,omitempty"`
	Working       bool                      `json:"working,omitempty"`
	WorkerNote    string                    `json:"workerNote,omitempty"`
	Private       bool                      `json:"private,omitempty"`
	Blind         int                       `json:"blind,omitempty"`
}

func meetingValidProfiles(ps map[string]meetingProfile) bool {
	if len(ps) > 12 {
		return false
	}
	for k, p := range ps {
		if k == "minutes" || meetingRoles[k] == "" || strings.TrimSpace(p.Name) == "" || len([]rune(p.Name)) > 45 || len([]rune(p.Skill)) > 140 || len([]rune(p.Tone)) > 160 || p.Face < 0 || p.Face > 11 {
			return false
		}
	}
	return true
}
func (m *meetingRoom) task(in meetingInput) bool {
	if in.Action == "task" {
		if len(m.Tasks) >= 50 || in.Text == "" || len([]rune(in.Text)) > 500 || len([]rune(in.Owner)) > 80 {
			return false
		}
		if in.Due != "" {
			if _, e := time.Parse(time.DateOnly, in.Due); e != nil {
				return false
			}
		}
		m.Tasks = append(m.Tasks, meetingTask{ID: assistantID(), Text: in.Text, Owner: in.Owner, OwnerRole: m.actionOwner(in.Owner), Due: in.Due, Status: "open"})
		return true
	}
	for i := range m.Tasks {
		t := &m.Tasks[i]
		if t.ID != in.Target {
			continue
		}
		switch in.Action {
		case "removeTask":
			m.Tasks = slices.Delete(m.Tasks, i, i+1)
		case "complete":
			if (t.OwnerRole != "" || m.taskRole(*t) != "") && strings.TrimSpace(in.Text) == "" {
				return false
			}
			t.Done, t.Status, t.Evidence = true, "done", assistantLimitText(in.Text, 800)
			t.Reported = nowISO()
		case "reopen":
			t.Done, t.Status, t.Evidence = false, "open", ""
			t.Reported = nowISO()
		case "reportTask":
			if t.Done || strings.TrimSpace(in.Text) == "" {
				return false
			}
			t.Status, t.Evidence = "in_progress", assistantLimitText(in.Text, 800)
			t.Reported = nowISO()
		default:
			return false
		}
		return true
	}
	return false
}
func (m *meetingRoom) answer(s, at string) bool {
	if m.QuestionTo != "host" || s == "" || !slices.Contains(m.Roles, m.AskedBy) || len(m.Messages)+len(m.Pending)+2 > 119 {
		return false
	}
	m.Messages = append(m.Messages, meetingMessage{"host", s, at})
	m.Pending = append([]string{m.AskedBy}, m.Pending...)
	m.QuestionTo = ""
	m.AskedBy = ""
	return true
}
func (m *meetingRoom) roundRecipients() []string {
	if len(m.Recipients) == 0 {
		return m.Roles
	}
	return m.Recipients
}
func (m *meetingRoom) dialogueRules(role string) string {
	if role == "minutes" {
		return " Write a concise outcome in the selected language. Organize it as: result for the user, decisions actually approved, recommended actions with a named owner and observable acceptance check, and remaining blockers. Use a short bullet for each. Refer to concrete evidence. Keep proposals separate from registered actions, and never invent a deadline, result or approval. Do not output control tags."
	}
	levels := []string{"Focus on the key decision.", "Use specialist evidence and precise source references.", "Test assumptions and edge cases.", "Give a falsifiable counterexample and explicit acceptance gate.", "Challenge the proposal as a red-team reviewer, test failure and recovery without inventing dissent."}
	extra := " You are " + role + ". " + levels[m.Level] + " Address the previous question directly. Use only the selected language for all prose, including questions."
	extra += " Use short, coherent paragraphs. In Persian use correct punctuation and half-spaces. Keep English identifiers intact. Give one point per line and number only multi-step actions. Ask a teammate first. Do not interrogate the host."
	if m.QuestionTo == role && m.AskedBy != "" && !m.Voting && m.Blind == 0 {
		extra += " Answer the question from answerParticipant first, speaking directly to that colleague. Do not send the same question back to the host."
	}
	if m.ReviewContract {
		if m.Contract == nil {
			extra += " No readable active contract is verified yet. Do not claim a file was shared or invent API details. Identify the gap briefly."
		} else {
			extra += " The attached sharedContract is an authorized sample from the selected team version, not a complete specification. The API advisor introduces it. When explicitVersion is true name the version and do not call it current. A changes-only selection is not evidence of full schema coverage. Each peer checks a different concrete risk against the sample. The chair closes with next steps. Never assume an operation is absent from the complete document based on a sample."
		}
	}
	if m.Voting {
		return extra + " Give your own reasoned advisory vote without assuming agreement. End with exactly one separate line [[vote:yes]], [[vote:no]] or [[vote:abstain]]."
	}
	if m.Blind > 0 {
		return extra + " Give an independent assessment before discussion."
	}
	if m.InvitedSpeaker == role {
		return extra + " Answer arrivalBrief.request as a single specialist. State one finding or one evidence gap. No invitations or control tags."
	}
	if !m.Private && m.Suggestion == "" && len(m.Roles) < 12 {
		var missing []string
		for _, k := range []string{"chair", "ba", "api", "arch", "scenario", "data", "qa", "security", "ux", "dev", "review", "docs"} {
			if !slices.Contains(m.Roles, k) {
				missing = append(missing, k)
			}
		}
		extra += " Only for an essential missing specialty, explain why the person would help and end with [[invite:ROLE]] on a separate line instead of asking. The host decides. Absent roles: " + strings.Join(missing, ", ") + "."
	}
	if m.Followups < 2 {
		allowed := m.roundRecipients()
		if m.PeerFloor {
			allowed = m.Roles
		}
		extra += " When clarification is material, ask one concrete question in your own words. End it with a separate line [[ask:ROLE]] for another present participant. Allowed roles: " + strings.Join(allowed, ", ") + ". Otherwise omit tags. Do not invent a reply."
	}
	return extra
}
func (m *meetingRoom) acceptTurn(role, raw, at string) {
	standup := m.dailyFloor(role)
	single := role == m.InvitedSpeaker
	if single {
		m.InvitedSpeaker = ""
	}
	delete(m.Arrivals, role)
	text := strings.TrimSpace(raw)
	if m.QuestionTo == role {
		m.QuestionTo = ""
		m.AskedBy = ""
	}
	blind := m.Blind > 0
	if blind {
		m.Blind--
	}
	hasDirective := false
	if role != "minutes" {
		if i := strings.LastIndex(text, "\n[["); i > 0 && strings.HasSuffix(text, "]]") {
			tag := text[i+3 : len(text)-2]
			kind, target, ok := strings.Cut(tag, ":")
			if ok && !strings.Contains(target, "\n") && strings.TrimSpace(text[:i]) != "" {
				body := strings.TrimSpace(text[:i])
				// A refused directive must not turn into a different implicit request.
				if kind == "ask" || kind == "invite" || kind == "vote" || kind == "task" {
					hasDirective = true
					text = body
				}
				blockHost := target == "host" && (m.Autonomous || m.GroupRound)
				if kind == "vote" && m.Voting && slices.Contains([]string{"yes", "no", "abstain"}, target) {
					m.Votes = append(m.Votes, meetingVote{m.BallotTurn, role, target, assistantLimitText(body, 850), at})
				} else if kind == "invite" && !single && !m.Private && !blind && !m.Voting && m.Suggestion == "" && len(m.Roles) < 12 && meetingNames[target][0] != "" && !slices.Contains(m.Roles, target) {
					m.Suggestion, m.SuggestedBy = target, role
					m.ProposalTurn = len(m.Messages) + 1
				} else if kind == "ask" && !single && !blockHost && !m.Voting && !blind && m.Followups < 2 && target != role && (target == "host" || (slices.Contains(m.Roles, target) && (m.PeerFloor || slices.Contains(m.roundRecipients(), target)))) && len(m.Messages)+len(m.Pending) < 116 {
					m.AskedBy = role
					m.QuestionTo = target
					m.Followups++
					if target == "host" && (len(m.Pending) > 0 || m.ReviewContract) {
						m.QuestionTo = ""
						m.AskedBy = ""
					} else if target != "host" {
						m.Pending = append([]string{target}, slices.DeleteFunc(m.Pending, func(v string) bool { return v == target })...)
					}
				}
			}
		}
	}
	if role != "minutes" {
		if !m.dailyFloor(role) && !hasDirective && !single && !blind && !m.Voting && !m.Private && m.QuestionTo == "" && m.Followups < 2 && len(m.Messages)+len(m.Pending) < 116 {
			if to := m.peerRequest(role, text); to != "" {
				m.QuestionTo, m.AskedBy = to, role
				m.Followups++
				m.Pending = append([]string{to}, slices.DeleteFunc(m.Pending, func(v string) bool { return v == to })...)
			}
		}
		text = cleanMeetingReply(text)
	}
	turnIndex := len(m.Messages)
	m.Messages = append(m.Messages, meetingMessage{role, assistantLimitText(text, 14000), at})
	if m.DocumentRequest && role != "minutes" && text != "" {
		m.DocumentRequest = false
		m.stageDecision(text)
		if d := m.Draft; d != nil {
			d.Advisor = role
			d.Title = assistantLimitText("پیوست صورت‌جلسه · "+m.Title, 175)
			if m.Locale == "en" {
				d.Title = assistantLimitText("Minutes attachment · "+m.Title, 175)
			}
			if len(m.Documents) > 0 {
				last := m.Documents[len(m.Documents)-1]
				combined := last.Text + "\n\n" + text
				if len([]rune(combined)) <= 18000 {
					d.Kind, d.Base, d.Before, d.Title, d.Text = "update", last.ID, last.Title+"\n"+last.Text, last.Title, combined
				}
			}
		}
	}
	if !single && role == "chair" && contractWord.MatchString(text) && contractGap.MatchString(text) {
		m.requestContract()
	}
	if role == "api" && m.ReviewContract && m.Contract != nil && !m.ContractPosted {
		m.ContractPosted = true
		if m.Shared == nil {
			m.Shared = map[int]meetingContract{}
		}
		m.Shared[len(m.Messages)] = *m.Contract
	}
	fingerprint := m.Fingerprint
	if m.ReportTeam > 0 {
		fingerprint = m.ReportFingerprint
	}
	if fingerprint != "" {
		if m.TurnSources == nil {
			m.TurnSources = make(map[int]string)
		}
		m.TurnSources[len(m.Messages)] = fingerprint
	}
	if len(m.Pending) == 0 {
		if !single && role != "minutes" {
			m.applyDelegation(at)
		}
		m.Voting = false
		if m.Autonomous && len(m.Pending) == 0 {
			if role == "minutes" {
				m.Ended = !m.RequireHostEnd
			} else {
				m.Pending = []string{"minutes"}
			}
		}
	}
	if standup {
		msg := &m.Messages[turnIndex]
		en := m.Locale == "en"
		words := strings.TrimSpace(meetingWords(msg.Text))
		first := !slices.ContainsFunc(m.Messages[:turnIndex], func(t meetingMessage) bool { return t.Role == role })
		if first && !strings.HasPrefix(words, "سلام") && !strings.HasPrefix(words, "درود") && !strings.HasPrefix(words, "hi ") && !strings.HasPrefix(words, "hello") && !strings.HasPrefix(words, "hey ") && !strings.HasPrefix(words, "good morning") {
			greetings := []string{"سلام بچه‌ها، صبح‌تون بخیر!", "سلام به همه!", "سلام، روزتون بخیر!", "سلام، منم رسیدم."}
			if en {
				greetings = []string{"Morning everyone!", "Hi team!", "Good morning!", "Hey everyone!"}
			}
			msg.Text = greetings[turnIndex%len(greetings)] + " " + msg.Text
		}
		if len(m.Pending) > 0 && m.Pending[0] != "minutes" {
			next := m.displayName(m.Pending[0], m.Locale)
			passes := []string{"، تو بگو.", "، نوبت توئه.", "، تو چی فکر می‌کنی؟"}
			if en {
				passes = []string{", over to you.", ", you're next.", ", what do you think?"}
			}
			msg.Text += "\n\n" + next + passes[turnIndex%len(passes)]
		}
	}
}

// Subsequent host questions, blind rounds and votes do not restart introductions.
func (m *meetingRoom) dailyFloor(role string) bool {
	return m.Scope == "daily" && role != "minutes" && !m.Private && !m.Voting && m.Blind == 0 && !m.DocumentRequest && !slices.ContainsFunc(m.Messages, func(t meetingMessage) bool { return t.Role == "host" || t.Role == "minutes" })
}
func (m *meetingRoom) prepareRound(in meetingInput) bool {
	m.PeerFloor = in.Action == "ask" && in.Target == "" && len(in.Roles) == 0 && !m.Private
	targets := slices.Clone(m.Roles)
	if in.Target != "" {
		targets = []string{in.Target}
	} else if len(in.Roles) > 0 {
		targets = slices.Clone(in.Roles)
	} else if in.Action == "ask" {
		if named := m.mentioned(in.Text, m.Roles); len(named) > 0 {
			targets = m.explainers(in.Text, named)
		}
	}
	for i, k := range targets {
		if !slices.Contains(m.Roles, k) || slices.Contains(targets[:i], k) {
			return false
		}
	}
	m.RoundStart = len(m.Messages)
	m.Recipients = slices.Clone(targets)
	m.Pending = targets
	m.Followups = 0
	m.Blind = 0
	m.WorkerNote = ""
	m.Voting = in.Action == "vote"
	m.GroupRound = in.Action == "ask" && in.Target == "" && len(in.Roles) == 0 && len(targets) == len(m.Roles)
	m.ReviewContract = false
	m.ContractPosted = false
	m.Contract = nil
	if m.GroupRound && (contractWord.MatchString(in.Text) || bulkQuestion.MatchString(in.Text) && m.contractTeam() > 0) {
		previous := m.Suggestion
		m.requestContract()
		if previous == "" && m.Suggestion == "api" {
			m.ProposalTurn = len(m.Messages) + 1
			m.SuggestedBy = "host"
		}
	}
	if m.Voting {
		m.BallotTurn = len(m.Messages) + 1
	}
	if in.Action == "challenge" && len(targets) > 1 {
		m.Blind = len(targets)
		m.Pending = append(targets, slices.Clone(targets)...)
	}
	return true
}
// Choose history by its original start, not by SQLite replacement rowid or a
// mutable update time. An archive changes visibility, not action continuity.
func (h *assistantHub) latestMeetingForCarry(prefix string, m *meetingRoom, lineage string) (*meetingRoom, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	st, err := h.db.prepare("SELECT payload FROM assistant_data WHERE k LIKE " + sqlQuote(prefix+"%") + " ORDER BY rowid DESC")
	if err != nil {
		return nil, err
	}
	defer st.close()
	var best []byte
	var bestTime time.Time
	bestID := ""
	bestDated := false
	cutoff, _ := time.Parse(time.RFC3339, m.Started)
	for {
		ok, err := st.step()
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		raw, _ := st.columnValue(0).([]byte)
		var r struct {
			ID, Scope, ReportScope, Started, Updated, FollowUpRoot string
			TeamID, ReportTeam, AnalysisID, IncidentID int
			WorkspaceWide, Private bool
			VisibleTeams []int
		}
		if json.Unmarshal(raw, &r) != nil || r.ID == "" || r.ID == m.ID || r.Private {
			continue
		}
		if lineage != "" {
			if r.ID != lineage && r.FollowUpRoot != lineage {
				continue
			}
		} else {
			if r.Scope != "daily" || r.TeamID != m.TeamID || r.WorkspaceWide != m.WorkspaceWide ||
				r.ReportTeam != m.ReportTeam || r.ReportScope != m.ReportScope || r.AnalysisID != m.AnalysisID ||
				r.IncidentID != m.IncidentID {
				continue
			}
			if m.WorkspaceWide && (len(r.VisibleTeams) == 0 || len(r.VisibleTeams) != len(m.VisibleTeams) ||
				slices.ContainsFunc(r.VisibleTeams, func(id int) bool { return !slices.Contains(m.VisibleTeams, id) })) {
				continue
			}
		}
		started, parseErr := time.Parse(time.RFC3339, r.Started)
		dated := parseErr == nil
		if dated && !cutoff.IsZero() && started.After(cutoff) {
			continue
		}
		// Old snapshots without a start can only be ordered by last update;
		// they never displace a dated daily.
		if !dated {
			started, _ = time.Parse(time.RFC3339, r.Updated)
		}
		if best == nil || dated && !bestDated || dated == bestDated && (started.After(bestTime) || dated && started.Equal(bestTime) && r.ID > bestID) {
			best = append([]byte(nil), raw...)
			bestTime, bestDated, bestID = started, dated, r.ID
		}
	}
	if best == nil {
		return nil, nil
	}
	var room meetingRoom
	if err := json.Unmarshal(best, &room); err != nil {
		return nil, err
	}
	return &room, nil
}

// A daily is a historical snapshot, not an instruction to rewrite old rooms.
func (a *App) carryTasks(h *assistantHub, prefix string, u *User, m *meetingRoom) error {
	if m.Private {
		return nil
	}
	if _, ok := a.meetingEvidence(u, m, false); !ok {
		return nil
	}
	r, err := h.latestMeetingForCarry(prefix, m, "")
	if err != nil || r == nil {
		return err
	}
	// Recheck authorization outside the assistant storage lock. Do not fall
	// back to an older snapshot if the latest source is no longer authorized.
	if _, ok := a.meetingEvidence(u, r, false); !ok {
		return nil
	}
	m.inheritActions(r)
	return nil
}

// Previous results are snapshots for reporting. Only unfinished rows can be edited in this room.
func (m *meetingRoom) inheritActions(r *meetingRoom) {
	seen := map[string]bool{}
	for _, v := range r.Tasks {
		seen[v.ID] = true
		if v.Done {
			m.addPriorResult(r.ID, v)
			continue
		}
		if len(m.Tasks) >= 50 || slices.ContainsFunc(m.Tasks, func(row meetingTask) bool { return row.ID == v.ID }) {
			continue
		}
		carried := v
		if carried.SourceRoom == "" {
			carried.SourceRoom, carried.SourceTask = r.ID, v.ID
		}
		if carried.Status == "" || carried.Status == "done" {
			carried.Status = "open"
		}
		m.PreviousActionRows = append(m.PreviousActionRows, carried)
		m.Tasks = append(m.Tasks, carried)
		if len(m.PreviousTasks) < 6 {
			m.PreviousTasks = append(m.PreviousTasks, fmt.Sprintf("%s · %s · %s", assistantLimitText(v.Text, 160), v.Owner, v.Due))
		}
	}
	for _, v := range r.PriorResults {
		if !seen[v.ID] {
			m.addPriorResult(r.ID, v)
		}
	}
}

func (m *meetingRoom) addPriorResult(room string, task meetingTask) {
	if !task.Done || strings.TrimSpace(task.Evidence) == "" || len(m.PriorResults) >= 12 {
		return
	}
	if task.SourceRoom == "" {
		task.SourceRoom, task.SourceTask = room, task.ID
	}
	task.Status = "done"
	m.PriorResults = append(m.PriorResults, task)
}

// Use the latest stored continuation of this specific topic. Never infer relatedness from a title.
func (a *App) meetingFollowUp(h *assistantHub, prefix, id string, u *User) (*meetingRoom, string, error) {
	var picked meetingRoom
	if !assistantResourceID.MatchString(id) || h.load(prefix+id, &picked) != nil || picked.ID != id || picked.Private {
		return nil, "", nil
	}
	if _, ok := a.meetingEvidence(u, &picked, false); !ok {
		return nil, "", nil
	}
	root := picked.FollowUpRoot
	if root == "" {
		root = picked.ID
	}
	latest, err := h.latestMeetingForCarry(prefix, &meetingRoom{}, root)
	if err != nil || latest == nil {
		return nil, "", err
	}
	if _, ok := a.meetingEvidence(u, latest, false); !ok {
		return nil, "", nil
	}
	return latest, root, nil
}

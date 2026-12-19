package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

type meetingItem struct {
	Kind     string `json:"kind"`
	Position int    `json:"position"`
	Label    string `json:"label"`
	Ref      string `json:"ref"`
	value    any
}

func (a *App) meetingSources(w http.ResponseWriter, r *http.Request, u *User) {
	w.Header().Set("Cache-Control", "private, no-store")
	if raw := r.URL.Query().Get("swaggerTeam"); raw != "" {
		team, err := strconv.Atoi(raw)
		if err != nil || team <= 0 || !a.assistantScopeCurrent(bearerToken(r), *u) {
			jsonError(w, 400, "تیم نامعتبر است")
			return
		}
		if r.URL.Query().Get("versions") == "1" {
			s := a.store
			s.mu.RLock()
			if !s.workspaceTeamAllowedLocked(u, team) || !s.hasTeamAccessLocked(u.ID, u.Role, team) || (u.WorkspaceMode == "team" && team != u.WorkspaceTeamID) {
				s.mu.RUnlock()
				jsonError(w, 404, "تیم در دسترس نیست")
				return
			}
			versions := s.meetingVersionsLocked(team)
			s.mu.RUnlock()
			jsonWrite(w, 200, versions)
			return
		}
		version := 0
		if key := r.URL.Query().Get("version"); key != "" {
			version, err = strconv.Atoi(key)
			if err != nil || version < 0 {
				jsonError(w, 400, "نسخه نامعتبر است")
				return
			}
		}
		card := a.versionContract(u, team, version, 5000)
		if card == nil || !a.assistantScopeCurrent(bearerToken(r), *u) {
			jsonError(w, 404, "قرارداد فعال در دسترس نیست")
			return
		}
		a.store.mu.RLock()
		changes := a.store.meetingChangesLocked(team, card.ID)
		a.store.mu.RUnlock()
		jsonWrite(w, 200, append(card.items(), changes...))
		return
	}
	id, err := strconv.Atoi(r.URL.Query().Get("analysisId"))
	if err != nil || id <= 0 || !a.assistantScopeCurrent(bearerToken(r), *u) {
		jsonError(w, 400, "تحلیل معتبر نیست")
		return
	}
	m := meetingRoom{AnalysisID: id}
	if _, ok := a.meetingEvidence(u, &m, false); !ok {
		jsonError(w, 404, "تحلیل در دسترس نیست")
		return
	}
	a.store.mu.RLock()
	run := a.store.runByIDLocked(id)
	if run == nil || run.Archived || run.SupersededByRunID != 0 || run.Analysis == nil || !a.workspaceRunAllowed(u, *run) || !a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID) {
		a.store.mu.RUnlock()
		jsonError(w, 404, "تحلیل در دسترس نیست")
		return
	}
	items := a.store.meetingItemsLocked(run)
	a.store.mu.RUnlock()
	jsonWrite(w, 200, items)
}

func (s *Store) meetingItemsLocked(run *AnalysisRun) []meetingItem {
	out := []meetingItem{}
	add := func(kind string, n int, label string, value any) {
		label = assistantLimitText(strings.TrimSpace(label), 180)
		if label == "" {
			return
		}
		ref := assistantFingerprint([]any{run.ID, kind, n, value})
		out = append(out, meetingItem{kind, n, label, ref, value})
	}
	for _, k := range []string{"businessRules", "scenarios", "conflicts"} {
		for i, v := range asSlice(run.Analysis[k]) {
			text, ok := v.(string)
			if !ok {
				text = pstr(anyMap(v), "statement", "title", "rule", "description", "name", "question", "summary")
			}
			add(k, i+1, text, assistantLimitText(text, 500))
		}
	}
	for i, raw := range asSlice(run.Analysis["services"]) {
		sv := anyMap(raw)
		card := meetingService(sv)
		label := strings.TrimSpace(pstr(card, "service") + " " + pstr(card, "method") + " " + pstr(card, "endpoint"))
		add("services", i+1, label, card)
	}
	n := 0
	for _, v := range s.state.Reviews {
		if v.RunID != run.ID {
			continue
		}
		n++
		add("review", n, v.Title+" "+v.Question, map[string]string{"title": assistantLimitText(v.Title, 180), "question": assistantLimitText(v.Question, 400), "status": v.Status, "choice": assistantLimitText(v.SelectedOption, 180)})
	}
	return out
}

func (s *Store) meetingSelectionLocked(run *AnalysisRun, m *meetingRoom) (string, bool) {
	if len(m.Picks) > 20 {
		return "", false
	}
	items := map[string]meetingItem{}
	for _, v := range s.meetingItemsLocked(run) {
		items[v.Ref] = v
	}
	groups := map[string][]any{}
	for _, key := range m.Picks {
		v, ok := items[key]
		if !ok {
			return "", false
		}
		delete(items, key)
		groups[v.Kind] = append(groups[v.Kind], map[string]any{"position": v.Position, "content": v.value})
	}
	b, e := json.Marshal(groups)
	if e != nil || len(b) > 32000 {
		return "", false
	}
	return string(b), true
}

type arrivalBrief struct {
	Request   string   `json:"request,omitempty"`
	Topic     string   `json:"topic"`
	Recent    []string `json:"recent"`
	Decisions []string `json:"decisions"`
	Open      []string `json:"open"`
}

func (m *meetingRoom) recordArrival(role string) {
	b := arrivalBrief{Topic: m.Title}
	start := 0
	if prev, ok := m.JoinedAt[role]; ok {
		start = prev
	}
	for i := len(m.Messages) - 1; i >= start; i-- {
		msg := m.Messages[i]
		if msg.Role == "decision" {
			if len(b.Decisions) < 3 {
				b.Decisions = append(b.Decisions, assistantLimitText(msg.Text, 240))
			}
		} else if len(b.Recent) < 4 {
			k := m.displayName(msg.Role, m.Locale)
			if k == "" {
				k = msg.Role
			}
			b.Recent = append(b.Recent, k+" · "+assistantLimitText(msg.Text, 210))
		}
	}
	slices.Reverse(b.Decisions)
	slices.Reverse(b.Recent)
	for _, t := range m.Tasks {
		if !t.Done && len(b.Open) < 4 {
			b.Open = append(b.Open, assistantLimitText(t.Text, 180))
		}
	}
	if m.Arrivals == nil {
		m.Arrivals = map[string]arrivalBrief{}
	}
	m.Arrivals[role] = b
}

func meetingService(s map[string]any) map[string]any {
	contract := anyMap(s["effectiveContract"])
	item := map[string]any{"service": pstr(s, "businessName"), "method": pstr(contract, "method"), "endpoint": strings.SplitN(pstr(contract, "endpoint"), "?", 2)[0]}
	for _, side := range []string{"requestFields", "responseFields"} {
		fields := []any{}
		for _, v := range asSlice(s[side]) {
			f := anyMap(v)
			fields = append(fields, map[string]any{"field": pstr(f, "technicalName"), "type": pstr(f, "dataType"), "required": f["required"]})
			if len(fields) >= 40 {
				break
			}
		}
		item[side] = fields
	}
	return item
}

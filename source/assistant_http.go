package main

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

func (a *App) assistantRoutes(m *http.ServeMux) {
	m.HandleFunc("POST /api/assistant/mcp", a.auth(a.handleAssistantMCP))
	m.HandleFunc("GET /api/assistant/mcp", a.auth(assistantMCPNoEvents))
	for _, route := range []string{"GET /api/assistant/private", "POST /api/assistant/private", "DELETE /api/assistant/private/{item}", "GET /api/assistant/private/{item}/files/{file}", "GET /api/assistant/providers", "GET /api/assistant/resources", "GET /api/assistant/conversations", "POST /api/assistant/conversations", "GET /api/assistant/conversations/{chat}", "PATCH /api/assistant/conversations/{chat}", "POST /api/assistant/conversations/{chat}/send", "GET /api/assistant/conversations/{chat}/events", "POST /api/assistant/conversations/{chat}/stop", "POST /api/assistant/conversations/{chat}/apply"} {
		m.HandleFunc(route, a.auth(a.handleProviderAssistant))
	}
}
func assistantResult(w http.ResponseWriter, out any, e error) {
	if e != nil {
		jsonError(w, 422, e.Error())
		return
	}
	jsonWrite(w, 200, out)
}
func (a *App) handleProviderAssistant(w http.ResponseWriter, r *http.Request, u *User) {
	path := strings.TrimPrefix(r.URL.Path, "/api/assistant/")
	if path == "providers" {
		jsonWrite(w, 200, a.assistantProviderList(u.ID))
		return
	}
	if path == "resources" {
		team, _ := strconv.Atoi(r.URL.Query().Get("team"))
		jsonWrite(w, 200, a.assistantWorkspaceResources(u, r.URL.Query().Get("kind"), r.URL.Query().Get("q"), 200, team))
		return
	}
	h, err := a.assistantHub()
	if err != nil {
		jsonError(w, 500, "ذخیره‌سازی گفتگو در دسترس نیست")
		return
	}
	if path == "private" || strings.HasPrefix(path, "private/") {
		a.assistantPrivate(w, r, u, h)
		return
	}
	if path == "conversations" {
		if r.Method == "GET" {
			out, e := h.list(u, r.URL.Query().Get("view"))
			assistantResult(w, out, e)
			return
		}
		var in struct {
			Title string `json:"title"`
		}
		_ = decodeJSON(r, &in)
		if len(in.Title) > 200 {
			jsonError(w, 400, "عنوان طولانی است")
			return
		}
		if in.Title == "" {
			in.Title = "گفتگوی جدید"
		}
		c := assistantConversation{ID: assistantID(), Owner: u.ID, Mode: u.WorkspaceMode, Team: u.WorkspaceTeamID, Title: in.Title, Messages: []assistantMessage{}, Proposals: []assistantProposal{}}
		assistantResult(w, c, h.saveConversation(&c))
		return
	}
	if id := r.PathValue("chat"); id != "" {
		if r.Method == "PATCH" || strings.HasSuffix(path, "/apply") {
			a.assistantApplyMu.Lock()
			defer a.assistantApplyMu.Unlock()
		}
		c, e := a.assistantConversation(u, id)
		if e != nil {
			jsonError(w, 404, "گفتگو در دسترس نیست")
			return
		}
		h.mu.Lock()
		j := h.active[u.ID]
		h.mu.Unlock()
		if j != nil {
			j.mu.Lock()
			matches := j.convo.ID == id
			j.mu.Unlock()
			if !matches {
				j = nil
			}
		}
		action := strings.TrimPrefix(path, "conversations/"+id)
		switch action {
		case "":
			if r.Method == "PATCH" {
				if j != nil {
					jsonError(w, 409, "ابتدا اجرای فعال را متوقف کنید")
					return
				}
				var in struct {
					Title    string `json:"title"`
					Archived *bool  `json:"archived"`
					Trashed  *bool  `json:"trashed"`
				}
				if decodeJSON(r, &in) != nil || len(in.Title) > 200 {
					jsonError(w, 400, "درخواست نامعتبر است")
					return
				}
				if in.Title != "" {
					c.Title = in.Title
				}
				if in.Archived != nil {
					c.Archived = *in.Archived
				}
				if in.Trashed != nil {
					c.Trashed = *in.Trashed
				}
				assistantResult(w, c, h.saveConversation(c))
				return
			}
			jsonWrite(w, 200, map[string]any{"conversation": c, "active": j != nil})
			return
		case "/events":
			after, _ := strconv.Atoi(r.URL.Query().Get("after"))
			if j == nil {
				jsonWrite(w, 200, map[string]any{"events": []any{}, "active": false})
				return
			}
			j.mu.Lock()
			events := []assistantEvent{}
			for _, v := range j.events {
				if v.Seq > after {
					events = append(events, v)
				}
			}
			text := j.text.String()
			seq := j.seq
			turn := j.turn
			j.mu.Unlock()
			jsonWrite(w, 200, map[string]any{"events": events, "active": true, "text": text, "seq": seq, "turn": turn})
			return
		case "/apply":
			a.handleAssistantProposalDecision(w, r, u, h, c)
			return
		case "/send":
			if c.Trashed || c.Archived {
				jsonError(w, 409, "ابتدا گفتگو را بازگردانید")
				return
			}
			a.assistantSendProvider(w, r, u, c)
			return
		case "/stop":
			if j != nil {
				j.stopText()
			}
			jsonWrite(w, 200, map[string]bool{"stopped": true})
			return
		}
	}
	jsonError(w, 404, "درخواست گفتگو پیدا نشد")
}

func (a *App) handleAssistantProposalDecision(w http.ResponseWriter, r *http.Request, u *User, h *assistantHub, c *assistantConversation) {
	fail := func(status int, code, detail string) {
		jsonWrite(w, status, proposalIssue(status, code, detail))
	}
	if c.Trashed || c.Archived {
		fail(409, "PROPOSAL_CHAT_ARCHIVED", "این گفتگو بایگانی یا حذف شده است. برای تصمیم‌گیری ابتدا گفتگو را بازگردانید.")
		return
	}
	h.mu.Lock()
	busy := h.active[u.ID] != nil
	h.mu.Unlock()
	if busy {
		fail(409, "PROPOSAL_CHAT_BUSY", "دستیار مشغول پاسخ‌دادن است. بعد از پایان پاسخ می‌توانید دربارهٔ پیشنهاد تصمیم بگیرید.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var in struct {
		ID     string `json:"id"`
		Action string `json:"action"`
	}
	if decodeJSON(r, &in) != nil || in.ID == "" || (in.Action != "" && in.Action != "apply" && in.Action != "cancel") {
		fail(400, "PROPOSAL_INVALID", "شناسه یا اقدام انتخاب‌شده برای پیشنهاد معتبر نیست.")
		return
	}
	var p *assistantProposal
	for i := range c.Proposals {
		candidate := &c.Proposals[i]
		if candidate.ID == in.ID && (candidate.RunID > 0 || candidate.Path != "") {
			p = candidate
			break
		}
	}
	if p == nil {
		fail(404, "PROPOSAL_MISSING", "این پیشنهاد اصلاح در گفتگو پیدا نشد. درخواست اصلاح را دوباره بفرستید.")
		return
	}
	if p.Applied {
		jsonWrite(w, 200, map[string]any{"outcome": "applied", "alreadyApplied": true, "updatedAt": p.ResolvedAt, "resultPath": p.ResultPath})
		return
	}
	if in.Action == "cancel" {
		if p.Outcome != "cancelled" {
			p.Outcome, p.Issue, p.ResolvedAt = "cancelled", nil, nowISO()
			if err := h.saveConversation(c); err != nil {
				fail(500, "PROPOSAL_DECISION_SAVE_FAILED", "انصراف در گفتگو ذخیره نشد. دوباره تلاش کنید.")
				return
			}
		}
		jsonWrite(w, 200, map[string]any{"outcome": "cancelled"})
		return
	}
	if p.Outcome == "cancelled" {
		fail(409, "PROPOSAL_CANCELLED", "این پیشنهاد قبلاً لغو شده است. برای اصلاح مستند درخواست جدید بفرستید.")
		return
	}
	if u.Role == "VIEWER" && p.RunID > 0 {
		fail(403, "PROPOSAL_ACCESS", "این حساب فقط مجوز مشاهده دارد و نمی‌تواند مستند را اصلاح کند.")
		return
	}
	if p.Outcome == "stale" && p.Issue != nil {
		jsonWrite(w, 409, p.Issue)
		return
	}
	if p.Path != "" {
		a.handleAssistantMenuDecision(w, r, u, h, c, p)
		return
	}
	var full assistantProposal
	if h.load(fmt.Sprintf("user/%d/proposal/%s", u.ID, in.ID), &full) != nil ||
		full.ID != p.ID || full.RunID != p.RunID || full.Base != p.Base || full.Candidate == nil {
		fail(404, "PROPOSAL_MISSING", "فایل پیش‌نویس این پیشنهاد در دسترس نیست. درخواست اصلاح را دوباره بفرستید.")
		return
	}
	p.Candidate = full.Candidate
	out, err := a.assistantApply(u, c, in.ID, bearerToken(r))
	p.Candidate = nil
	if err != nil {
		var issue *assistantProposalIssue
		if errors.As(err, &issue) {
			if issue.Code == "PROPOSAL_STALE" {
				p.Outcome, p.Issue, p.ResolvedAt = "stale", issue, nowISO()
				_ = h.saveConversation(c)
			}
			jsonWrite(w, issue.Status, issue)
			return
		}
		assistantResult(w, nil, err)
		return
	}
	if err := h.saveConversation(c); err != nil {
		result := anyMap(out)
		result["warning"] = "اصلاح مستند اعمال شد، اما ثبت وضعیت تأیید در تاریخچهٔ گفتگو ممکن نشد."
		out = result
	}
	jsonWrite(w, 200, out)
}

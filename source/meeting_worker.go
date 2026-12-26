package main

import (
	"context"
	"strings"
	"time"
)

type meetingWorker struct {
	room   string
	cancel context.CancelFunc
}

// All session changes and registrations use the store lock. This also catches
// a switch away and back between two periodic permission checks.
func (s *Session) cancelMeeting() {
	if s.meeting != nil {
		s.meeting.cancel()
		s.meeting = nil
	}
}

func (a *App) bindMeeting(token string, u User, w *meetingWorker) func() {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	for i := range a.store.state.Sessions {
		s := &a.store.state.Sessions[i]
		if s.Token != token || s.UserID != u.ID || s.WorkspaceMode != u.WorkspaceMode || s.WorkspaceTeamID != u.WorkspaceTeamID {
			continue
		}
		s.meeting = w
		return func() {
			a.store.mu.Lock()
			defer a.store.mu.Unlock()
			for j := range a.store.state.Sessions {
				if a.store.state.Sessions[j].meeting == w {
					a.store.state.Sessions[j].meeting = nil
					break
				}
			}
		}
	}
	w.cancel()
	return func() {}
}

func (a *App) workerActive(key string) bool { _, ok := a.meetingWorkers.Load(key); return ok }

func (a *App) startMeetingWorker(h *assistantHub, u User, token, key string, m meetingRoom) {
	// Peer routing can reorder the queue while the creation response is encoded.
	m.Pending = append([]string(nil), m.Pending...)
	// Keep a deadline per model call, with the existing hard turn limit.
	timeout := 5 * time.Minute
	if m.Autonomous || m.Provider == enterpriseProvider {
		timeout = 16 * 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	worker := &meetingWorker{m.ID, cancel}
	unbind := a.bindMeeting(token, u, worker)
	a.meetingWorkers.Store(key, worker)
	go func() {
		defer a.meetingBusy.Delete(u.ID)
		defer a.meetingWorkers.Delete(key)
		defer cancel()
		defer unbind()
		done := make(chan struct{})
		defer close(done)
		go func() {
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-done:
					return
				case <-ctx.Done():
					return
				case <-ticker.C:
					if !a.assistantScopeCurrent(token, u) {
						cancel()
						return
					}
				}
			}
		}()
		m.Working = false
		limit := 12
		if m.Autonomous {
			limit = 16
		}
		for i := 0; i < limit && len(m.Pending) > 0 && m.QuestionTo != "host"; i++ {
			if ctx.Err() != nil || !a.assistantScopeCurrent(token, u) {
				break
			}
			evidence, ok := a.meetingEvidence(&u, &m, true)
			if !ok {
				break
			}
			cfg, ok := a.meetingConnection(&u, m.meetingChoice)
			if !ok || cfg.Provider != m.Provider {
				break
			}
			role := m.Pending[0]
			a.loadContract(&u, &m, role)
			answer, e := a.meetingReply(ctx, cfg, &u, &m, role, evidence, m.Locale)
			if e == errMeetingBudget {
				m.WorkerNote = "budget"
				break
			}
			if e != nil && ctx.Err() == nil {
				m.WorkerNote = meetingFailure(e)
				break
			}
			if ctx.Err() != nil || strings.TrimSpace(answer) == "" || !a.assistantScopeCurrent(token, u) {
				break
			}
			if _, ok := a.meetingEvidence(&u, &m, true); !ok {
				break
			}
			if check, ok := a.meetingConnection(&u, m.meetingChoice); !ok || check.Provider != m.Provider {
				break
			}
			if ctx.Err() != nil {
				break
			}
			m.Pending = m.Pending[1:]
			m.acceptTurn(role, answer, nowISO())
			_ = syncCarriedTasks(h, strings.TrimSuffix(key, m.ID), &m)
			m.Revision++
			m.Updated = nowISO()
			if h.save(key, m) != nil {
				return
			}
		}
		if m.WorkerNote == "" {
			m.WorkerNote = "paused"
			if m.QuestionTo == "host" {
				m.WorkerNote = "question"
			} else if len(m.Pending) == 0 {
				m.WorkerNote = "done"
			}
		}
		m.Revision++
		m.Updated = nowISO()
		_ = h.save(key, m)
	}()
}

func meetingFailure(err error) string {
	switch aiFailureClass(err) {
	case "RATE_LIMIT":
		return "429"
	case "AUTH_OR_PERMISSION":
		return "permission"
	case "INCOMPLETE_OUTPUT":
		return "length"
	case "INVALID_REQUEST":
		return "request"
	case "TRANSPORT_OR_TIMEOUT", "HTTP_TIMEOUT":
		return "disconnect"
	case "EMPTY_MODEL_OUTPUT":
		return "empty"
	}
	return "provider"
}
func meetingFailureText(code, locale string) string {
	messages := map[string][2]string{
		"permission": {"اعتبار اتصال و مجوز مدل را در تنظیمات بررسی کنید.", "Check connection credentials and model permissions."},
		"length":     {"پاسخ ناقص بود. سقف خروجی مدل را بررسی کنید.", "Incomplete reply. Check the model output limit."},
		"request":    {"سرویس مدل درخواست را نپذیرفت. تنظیمات مدل را بررسی کنید.", "The provider rejected the request. Check model settings."},
		"429":        {"محدودیت درخواست مدل. کمی بعد دوباره تلاش کنید.", "Model rate limit. Retry later."},
		"empty":      {"مدل متن پاسخ را برنگرداند.", "No text returned by the model."},
		"disconnect": {"اتصال قطع شد یا مهلت پاسخ به پایان رسید.", "Connection lost or response timed out."},
		"provider":   {"پاسخ مدل دریافت نشد.", "Model reply unavailable."},
	}
	if locale == "en" {
		return messages[code][1] + " The turn is saved."
	}
	return messages[code][0] + " نوبت حفظ شد."
}

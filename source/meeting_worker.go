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
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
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
				switch aiFailureClass(e) {
				case "RATE_LIMIT":
					m.WorkerNote = "429"
				case "TRANSPORT_OR_TIMEOUT", "HTTP_TIMEOUT":
					m.WorkerNote = "disconnect"
				default:
					m.WorkerNote = "provider"
				}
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

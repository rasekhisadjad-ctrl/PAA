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

func (a *App) workerActive(key string) bool { _, ok := a.meetingWorkers.Load(key); return ok }

func (a *App) startMeetingWorker(h *assistantHub, u User, token, key string, m meetingRoom) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	worker := &meetingWorker{m.ID, cancel}
	a.meetingWorkers.Store(key, worker)
	go func() {
		defer a.meetingBusy.Delete(u.ID)
		defer a.meetingWorkers.Delete(key)
		defer cancel()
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
		for i := 0; i < 12 && len(m.Pending) > 0 && m.QuestionTo != "host"; i++ {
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
			answer, e := a.meetingReply(ctx, cfg, &u, &m, role, evidence, m.Locale)
			if e == errMeetingBudget {
				m.WorkerNote = "budget"
				break
			}
			if e != nil || ctx.Err() != nil || strings.TrimSpace(answer) == "" || !a.assistantScopeCurrent(token, u) {
				break
			}
			if _, ok := a.meetingEvidence(&u, &m, true); !ok {
				break
			}
			if check, ok := a.meetingConnection(&u, m.meetingChoice); !ok || check.Provider != m.Provider {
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
		if m.WorkerNote != "budget" {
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

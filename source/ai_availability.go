package main

import (
	"net/http"
	"strconv"
)

func (a *App) handleAIAvailability(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	if decodeJSON(r, &in) != nil || in.Enabled == nil {
		jsonError(w, 400, "Invalid availability")
		return
	}
	s := a.store
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.aiByIDLocked(id)
	if c == nil || c.UserID != u.ID {
		jsonError(w, 404, "Connection unavailable")
		return
	}
	original := append([]AIConnection(nil), s.state.AIConnections...)
	c.Disabled = !*in.Enabled
	if c.Disabled {
		c.IsDefault = false
	}
	if s.defaultAILocked(u.ID) == nil {
		for i := range s.state.AIConnections {
			p := &s.state.AIConnections[i]
			if p.UserID == u.ID && !p.Disabled && p.Status == "CONNECTED" {
				p.IsDefault = true
				p.ExplicitDefault = true
				break
			}
		}
	}
	if err := s.saveLocked(); err != nil {
		s.state.AIConnections = original
		jsonError(w, 500, "Could not save availability")
		return
	}
	jsonWrite(w, 200, publicAI(*c))
}

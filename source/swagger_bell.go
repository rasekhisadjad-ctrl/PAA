package main

import "net/http"

type SwaggerBellDismissal struct {
	UserID       int  `json:"userId"`
	WorkspaceID  int  `json:"workspaceId"`
	TeamID       int  `json:"teamId"`
	Availability bool `json:"availability"`
	ThroughID    int  `json:"throughId"`
}

type swaggerBellCategory struct {
	teamID       int
	availability bool
}

func swaggerBellWorkspace(u *User) int {
	if u.WorkspaceMode == "team" {
		return u.WorkspaceTeamID
	}
	return 0
}

func (s *Store) swaggerBellWatermarksLocked(u *User) map[swaggerBellCategory]int {
	marks := make(map[swaggerBellCategory]int)
	workspace := swaggerBellWorkspace(u)
	for _, entry := range s.state.SwaggerBellDismissals {
		if entry.UserID == u.ID && entry.WorkspaceID == workspace {
			key := swaggerBellCategory{entry.TeamID, entry.Availability}
			marks[key] = max(marks[key], entry.ThroughID)
		}
	}
	return marks
}

func (a *App) swaggerClearBell(w http.ResponseWriter, r *http.Request, u *User) {
	var input struct {
		Kind      string `json:"kind"`
		ThroughID int    `json:"throughId"`
	}
	if decodeJSON(r, &input) != nil || (input.Kind != "availability" && input.Kind != "changes") || input.ThroughID <= 0 {
		jsonError(w, 400, "درخواست پاک‌کردن اعلان‌ها معتبر نیست.")
		return
	}

	s := a.store
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, availability := swaggerBellWorkspace(u), input.Kind == "availability"
	teamMarks := make(map[int]int)
	for _, event := range s.state.SwaggerMonitorEvents {
		if event.ID <= input.ThroughID && event.availabilityEvent() == availability &&
			(workspace == 0 || workspace == event.TeamID) && s.hasTeamAccessLocked(u.ID, u.Role, event.TeamID) {
			teamMarks[event.TeamID] = max(teamMarks[event.TeamID], event.ID)
		}
	}
	old := s.state.SwaggerBellDismissals
	marks := append([]SwaggerBellDismissal(nil), old...)
	changed := false
	for i, entry := range marks {
		through := teamMarks[entry.TeamID]
		if through == 0 || entry.UserID != u.ID || entry.WorkspaceID != workspace || entry.Availability != availability {
			continue
		}
		if through > entry.ThroughID {
			marks[i].ThroughID = through
			changed = true
		}
		delete(teamMarks, entry.TeamID)
	}
	for team, through := range teamMarks {
		marks = append(marks, SwaggerBellDismissal{
			UserID: u.ID, WorkspaceID: workspace, TeamID: team, Availability: availability, ThroughID: through,
		})
		changed = true
	}
	if changed {
		s.state.SwaggerBellDismissals = marks
		if err := s.saveLocked(); err != nil {
			s.state.SwaggerBellDismissals = old
			jsonError(w, 500, "پاک‌کردن اعلان‌ها ناموفق بود.")
			return
		}
	}

	cutoffs := s.swaggerBellWatermarksLocked(u)
	read := make(map[int]bool)
	for _, entry := range s.state.SwaggerMonitorReads {
		if entry.UserID == u.ID {
			read[entry.EventID] = true
		}
	}
	unread := 0
	for _, event := range s.state.SwaggerMonitorEvents {
		if !read[event.ID] && event.ID > cutoffs[swaggerBellCategory{event.TeamID, event.availabilityEvent()}] &&
			(workspace == 0 || workspace == event.TeamID) && s.hasTeamAccessLocked(u.ID, u.Role, event.TeamID) {
			unread++
		}
	}
	jsonWrite(w, 200, map[string]any{"throughId": input.ThroughID, "unread": unread})
}

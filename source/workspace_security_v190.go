package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
)

// Automatic idle expiration is disabled in this release. Session remains
// valid until explicit logout, account deactivation, or token revocation.

// The workspace is stored with the server-side session, never trusted from a
// client-provided team ID on business requests.
func (s *Store) selectWorkspace(token, mode string, teamID int) error {
	if mode != "personal" && mode != "team" {
		return errors.New("فضای کاری نامعتبر است")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Sessions {
		sess := &s.state.Sessions[i]
		if sess.Token != token {
			continue
		}
		u := s.userByIDLocked(sess.UserID)
		if u == nil || !u.Active {
			return errors.New("نشست معتبر نیست")
		}
		if mode == "team" && (!s.workspaceTeamAllowedLocked(u, teamID)) {
			return errors.New("دسترسی به تیم مجاز نیست")
		}
		if sess.WorkspaceMode != mode || (mode == "team" && sess.WorkspaceTeamID != teamID) {
			sess.cancelMeeting()
		}
		sess.WorkspaceMode = mode
		sess.WorkspaceTeamID = 0
		if mode == "team" {
			sess.WorkspaceTeamID = teamID
		}
		// Sessions are process-local, avoiding a full SQLite snapshot on every workspace click.
		return nil
	}
	return errors.New("نشست معتبر نیست")
}
func (s *Store) workspaceTeamAllowedLocked(u *User, teamID int) bool {
	if teamID <= 0 {
		return false
	}
	for _, team := range s.state.Teams {
		if team.ID == teamID {
			return !team.Archived && s.hasTeamAccessLocked(u.ID, u.Role, teamID)
		}
	}
	return false
}
func (a *App) workspaceTeamAllowed(u *User, teamID int) bool {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	return a.store.workspaceTeamAllowedLocked(u, teamID)
}
func (a *App) handleWorkspaceSelect(w http.ResponseWriter, r *http.Request, u *User) {
	var in struct {
		Mode   string `json:"mode"`
		TeamID int    `json:"teamId"`
	}
	if decodeJSON(r, &in) != nil {
		jsonError(w, 400, "درخواست نامعتبر است")
		return
	}
	if err := a.store.selectWorkspace(bearerToken(r), in.Mode, in.TeamID); err != nil {
		jsonError(w, 403, err.Error())
		return
	}
	jsonWrite(w, 200, map[string]any{"mode": in.Mode, "teamId": in.TeamID, "ok": true})
}
func (a *App) handleSessionHeartbeat(w http.ResponseWriter, r *http.Request, u *User) {
	a.store.mu.RLock()
	active := a.store.activeUserAnalysisLocked(u.ID)
	a.store.mu.RUnlock()
	jsonWrite(w, 200, map[string]any{"alive": true, "activeAnalysis": active, "idleMinutes": 0, "workspace": u.WorkspaceMode, "teamId": u.WorkspaceTeamID})
}
func (s *Store) activeUserAnalysisLocked(uid int) bool {
	for _, run := range s.state.Runs {
		if run.UserID == uid && (run.Status == "RUNNING" || run.Status == "QUEUED") {
			return true
		}
	}
	return false
}

// Session validity is deliberately independent of browser inactivity.
// The read-only lock avoids write contention and aggressive SQLite snapshots
// on every polling or Swagger export request.
func (s *Store) authenticateWorkspaceToken(token string, interactive bool) (*User, bool) {
	if token == "" {
		return nil, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, sess := range s.state.Sessions {
		if sess.Token != token {
			continue
		}
		u := s.userByIDLocked(sess.UserID)
		if u == nil || !u.Active {
			return nil, false
		}
		cp := *u
		cp.WorkspaceMode = sess.WorkspaceMode
		cp.WorkspaceTeamID = sess.WorkspaceTeamID
		return &cp, true
	}
	return nil, false
}
func (a *App) enforceWorkspaceRequest(w http.ResponseWriter, r *http.Request, u *User) bool {
	mode := u.WorkspaceMode
	if mode == "" {
		return true
	} // legacy test and existing sessions: compatibility
	path := r.URL.Path
	if mode == "team" && !strings.HasPrefix(path, "/api/workspaces/") && !strings.HasPrefix(path, "/api/auth/") && !a.workspaceTeamAllowed(u, u.WorkspaceTeamID) {
		jsonError(w, 403, "دسترسی این فضای تیمی لغو شده است؛ فضای کاری دیگری انتخاب کنید")
		return false
	}
	if strings.HasPrefix(path, "/api/workspaces") || strings.HasPrefix(path, "/api/database/") || strings.HasPrefix(path, "/api/auth/") || strings.HasPrefix(path, "/api/ai/") {
		return true
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 3 || parts[0] != "api" {
		return true
	}
	var teamID, runID int
	a.store.mu.RLock()
	switch parts[1] {
	case "teams":
		teamID, _ = strconv.Atoi(parts[2])
	case "businesses", "business":
		id, _ := strconv.Atoi(parts[2])
		if b := a.store.businessByIDLocked(id); b != nil {
			teamID = b.TeamID
		}
	case "analysis":
		if parts[2] == "business" && len(parts) > 3 {
			bid, _ := strconv.Atoi(parts[3])
			if b := a.store.businessByIDLocked(bid); b != nil {
				teamID = b.TeamID
			}
		} else {
			runID, _ = strconv.Atoi(parts[2])
		}
	}
	if runID != 0 {
		run := a.store.runByIDLocked(runID)
		if run == nil || !a.workspaceRunAllowed(u, *run) || !a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID) {
			a.store.mu.RUnlock()
			jsonError(w, 404, "تحلیل در فضای کاری فعلی موجود نیست")
			return false
		}
	}
	if teamID > 0 && (mode == "team" && teamID != u.WorkspaceTeamID || !a.store.hasTeamAccessLocked(u.ID, u.Role, teamID)) {
		a.store.mu.RUnlock()
		jsonError(w, 403, "دسترسی به منابع این فضای کاری مجاز نیست")
		return false
	}
	a.store.mu.RUnlock()
	return true
}
func (a *App) workspaceRunAllowed(u *User, run AnalysisRun) bool {
	if u.WorkspaceMode == "team" {
		return run.WorkspaceMode == "team" && run.TeamID == u.WorkspaceTeamID
	}
	if u.WorkspaceMode == "personal" {
		return run.UserID == u.ID && run.WorkspaceMode != "team"
	}
	return true
}

func (a *App) handleLogoutV190(w http.ResponseWriter, r *http.Request, u *User) {
	t := bearerToken(r)
	a.store.mu.Lock()
	kept := a.store.state.Sessions[:0]
	for _, sess := range a.store.state.Sessions {
		if sess.Token != t {
			kept = append(kept, sess)
		} else {
			sess.cancelMeeting()
		}
	}
	a.store.state.Sessions = kept
	// No multi-megabyte snapshot rewrite for an in-memory logout.
	a.store.mu.Unlock()
	jsonWrite(w, 200, map[string]bool{"ok": true})
}

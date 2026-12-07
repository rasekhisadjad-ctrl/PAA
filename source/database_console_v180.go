package main

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

var querySelect = regexp.MustCompile(`(?i)^\s*SELECT\s+`)
var queryForbidden = regexp.MustCompile(`(?i)\b(ATTACH|DETACH|PRAGMA|LOAD_EXTENSION|READFILE|WRITEFILE|VACUUM|INSERT|UPDATE|DELETE|REPLACE|DROP|ALTER|CREATE|TRIGGER|REINDEX|ANALYZE)\b`)

// Each user queries an isolated, in-memory reporting database containing only
// authorized rows. The main data store and credential tables are NEVER exposed.
func (a *App) queryUserReport(u *User, query, mode string, teamID int) (map[string]any, error) {
	query = strings.TrimSpace(query)
	if len(query) < 7 || len(query) > 2400 || strings.Contains(query, ";") || strings.Contains(query, "--") || strings.Contains(query, "/*") || !querySelect.MatchString(query) || queryForbidden.MatchString(query) {
		return nil, errors.New("تنها یک دستور SELECT مجاز است؛ دستورات تغییر داده و دستورات سیستمی غیرفعال هستند")
	}
	if mode != "personal" && mode != "team" {
		return nil, errors.New("فضای کاری نامعتبر است")
	}
	db, err := sqliteOpen(":memory:")
	if err != nil {
		return nil, err
	}
	defer db.close()
	schema := []string{
		`CREATE TABLE analysis_runs(id INTEGER, team_id INTEGER, business_id INTEGER, user_id INTEGER, status TEXT, progress INTEGER, created_at TEXT, completed_at TEXT)`,
		`CREATE TABLE teams(id INTEGER, name TEXT, title_fa TEXT)`,
		`CREATE TABLE businesses(id INTEGER, team_id INTEGER, name TEXT, node_type TEXT, status TEXT)`,
		`CREATE TABLE swagger_versions(id INTEGER, team_id INTEGER, version_no INTEGER, endpoint_count INTEGER, is_current INTEGER)`,
		`CREATE TABLE review_decisions(id INTEGER, run_id INTEGER, category TEXT, status TEXT)`,
	}
	for _, q := range schema {
		if err := db.exec(q); err != nil {
			return nil, err
		}
	}
	a.store.mu.RLock()
	allowed := map[int]bool{}
	if mode == "team" {
		if teamID <= 0 || !a.store.hasTeamAccessLocked(u.ID, u.Role, teamID) {
			a.store.mu.RUnlock()
			return nil, errors.New("دسترسی به فضای تیم مجاز نیست")
		}
		allowed[teamID] = true
	} else {
		// Personal SQL context only includes metadata associated with this user's runs.
		for _, run := range a.store.state.Runs {
			if run.UserID == u.ID {
				allowed[run.TeamID] = true
			}
		}
	}
	// Copy reporting metadata under the state lock, then populate SQLite
	// outside it so large reporting requests do not block unrelated updates.
	runs := append([]AnalysisRun(nil), a.store.state.Runs...)
	teams := append([]Team(nil), a.store.state.Teams...)
	businesses := append([]BusinessNode(nil), a.store.state.Businesses...)
	versions := append([]SwaggerVersion(nil), a.store.state.Swagger...)
	reviews := append([]ReviewDecision(nil), a.store.state.Reviews...)
	a.store.mu.RUnlock()
	owned := map[int]bool{}
	for _, r := range runs {
		if !allowed[r.TeamID] || (mode == "personal" && (r.UserID != u.ID || r.WorkspaceMode == "team")) || (mode == "team" && r.WorkspaceMode != "team" && u.WorkspaceMode == "team") {
			continue
		}
		owned[r.ID] = true
		err = db.exec(fmt.Sprintf(`INSERT INTO analysis_runs VALUES(%d,%d,%d,%d,%s,%d,%s,%s)`, r.ID, r.TeamID, r.BusinessID, r.UserID, sqlQuote(r.Status), r.Progress, sqlQuote(r.CreatedAt), sqlQuote(r.CompletedAt)))
		if err != nil {
			return nil, err
		}
	}
	for _, t := range teams {
		if allowed[t.ID] {
			_ = db.exec(fmt.Sprintf(`INSERT INTO teams VALUES(%d,%s,%s)`, t.ID, sqlQuote(t.Name), sqlQuote(t.TitleFa)))
		}
	}
	for _, b := range businesses {
		if allowed[b.TeamID] {
			_ = db.exec(fmt.Sprintf(`INSERT INTO businesses VALUES(%d,%d,%s,%s,%s)`, b.ID, b.TeamID, sqlQuote(b.Name), sqlQuote(b.NodeType), sqlQuote(b.Status)))
		}
	}
	for _, v := range versions {
		if allowed[v.TeamID] {
			_ = db.exec(fmt.Sprintf(`INSERT INTO swagger_versions VALUES(%d,%d,%d,%d,%d)`, v.ID, v.TeamID, v.VersionNo, v.EndpointCount, boolInt(v.IsCurrent)))
		}
	}
	for _, v := range reviews {
		if owned[v.RunID] {
			_ = db.exec(fmt.Sprintf(`INSERT INTO review_decisions VALUES(%d,%d,%s,%s)`, v.ID, v.RunID, sqlQuote(v.Category), sqlQuote(v.Status)))
		}
	}
	db.reportingLimits()
	// Verify the prepared operation is read-only, not just its apparent prefix.
	st, err := db.prepare("SELECT * FROM (" + query + ") LIMIT 150")
	if err != nil {
		return nil, fmt.Errorf("SQL: %w", err)
	}
	defer st.close()
	if !st.readonly() {
		return nil, errors.New("فقط Query خواندنی مجاز است")
	}
	cols := make([]string, st.columns())
	for i := range cols {
		cols[i] = st.columnName(i)
	}
	rows := make([][]any, 0, 25)
	for len(rows) < 150 {
		ok, err := st.step()
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		v := make([]any, len(cols))
		for i := range v {
			v[i] = st.columnValue(i)
		}
		rows = append(rows, v)
	}
	return map[string]any{"columns": cols, "rows": rows, "count": len(rows), "limit": 150, "scope": mode, "teamId": teamID}, nil
}
func (a *App) handleDBQuery(w http.ResponseWriter, r *http.Request, u *User) {
	var in struct {
		SQL    string `json:"sql"`
		Mode   string `json:"mode"`
		TeamID int    `json:"teamId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		jsonError(w, 400, "پارامترهای Query نامعتبر هستند")
		return
	}
	if u.WorkspaceMode != "" {
		in.Mode = u.WorkspaceMode
		in.TeamID = u.WorkspaceTeamID
	}
	out, err := a.queryUserReport(u, in.SQL, in.Mode, in.TeamID)
	if err != nil {
		jsonError(w, 422, err.Error())
		return
	}
	jsonWrite(w, 200, out)
}
func (a *App) handleDBStatus(w http.ResponseWriter, r *http.Request, u *User) {
	a.store.mu.RLock()
	out := a.store.sqliteStatus()
	a.store.mu.RUnlock()
	// Avoid leaking the server's filesystem path to non-administrators.
	if u.Role != "ADMIN" {
		delete(out, "path")
	}
	jsonWrite(w, 200, out)
}
func (a *App) handleDBWorkspaces(w http.ResponseWriter, r *http.Request, u *User) {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	teams := make([]map[string]any, 0)
	for _, t := range a.store.state.Teams {
		if t.Archived || !a.store.hasTeamAccessLocked(u.ID, u.Role, t.ID) {
			continue
		}
		teams = append(teams, map[string]any{"id": t.ID, "name": t.Name, "title": t.TitleFa})
	}
	jsonWrite(w, 200, map[string]any{"personal": true, "teams": teams})
}

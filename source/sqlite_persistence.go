package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SQLite is the durable record for production builds. Existing domain operations
// remain unchanged in this first migration phase; normalized read models are
// rebuilt transactionally with the state snapshot to avoid breaking the agents.
func (s *Store) resetSwaggerHistoryCacheLocked() {
	s.swaggerHistoryEncoded = 0
	s.swaggerHistoryJSON = nil
}

// Completed Swagger events are append-only. Reuse their JSON when persisting
// unrelated edits and retain the snapshot format understood by older releases.
func (s *Store) marshalSQLiteSnapshotLocked() ([]byte, error) {
	state := s.state
	events := state.SwaggerMonitorEvents
	state.SwaggerMonitorEvents = nil
	b, err := json.Marshal(state)
	if err != nil {
		return nil, err
	}
	if len(events) < s.swaggerHistoryEncoded {
		s.resetSwaggerHistoryCacheLocked()
	}
	for _, event := range events[s.swaggerHistoryEncoded:] {
		encoded, err := json.Marshal(event)
		if err != nil {
			return nil, err
		}
		if s.swaggerHistoryEncoded != 0 {
			s.swaggerHistoryJSON = append(s.swaggerHistoryJSON, ',')
		}
		s.swaggerHistoryJSON = append(s.swaggerHistoryJSON, encoded...)
		s.swaggerHistoryEncoded++
	}
	if len(events) > 0 {
		const key = `,"swaggerMonitorEvents":[`
		snapshot := make([]byte, 0, len(b)+len(key)+len(s.swaggerHistoryJSON)+1)
		snapshot = append(snapshot, b[:len(b)-1]...)
		snapshot = append(snapshot, key...)
		snapshot = append(snapshot, s.swaggerHistoryJSON...)
		return append(snapshot, ']', '}'), nil
	}
	return b, nil
}

func sqlQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
func (s *Store) initSQLite() error {
	path := filepath.Join(s.dataDir, "paa.db")
	db, err := sqliteOpen(path)
	if err != nil {
		return err
	}
	for _, q := range []string{
		"PRAGMA busy_timeout=5000", "PRAGMA journal_mode=WAL", "PRAGMA foreign_keys=ON", "PRAGMA synchronous=FULL",
		`CREATE TABLE IF NOT EXISTS paa_schema_migrations(version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS paa_state(id INTEGER PRIMARY KEY CHECK (id=1), snapshot BLOB NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS paa_users(id INTEGER PRIMARY KEY,email TEXT NOT NULL,full_name TEXT NOT NULL,role TEXT NOT NULL,active INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS paa_teams(id INTEGER PRIMARY KEY,name TEXT NOT NULL,title_fa TEXT,archived INTEGER NOT NULL,created_by INTEGER)`,
		`CREATE TABLE IF NOT EXISTS paa_team_members(id INTEGER PRIMARY KEY,team_id INTEGER NOT NULL,user_id INTEGER NOT NULL,role TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS paa_businesses(id INTEGER PRIMARY KEY,team_id INTEGER NOT NULL,created_by INTEGER,name TEXT NOT NULL,node_type TEXT NOT NULL,status TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS paa_analysis_runs(id INTEGER PRIMARY KEY,team_id INTEGER NOT NULL,business_id INTEGER NOT NULL,user_id INTEGER NOT NULL,status TEXT NOT NULL,progress INTEGER NOT NULL,created_at TEXT,completed_at TEXT,archived INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS paa_swagger_versions(id INTEGER PRIMARY KEY,team_id INTEGER NOT NULL,version_no INTEGER NOT NULL,filename TEXT NOT NULL,checksum TEXT NOT NULL,endpoint_count INTEGER NOT NULL,is_current INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS paa_review_decisions(id INTEGER PRIMARY KEY,run_id INTEGER NOT NULL,category TEXT,status TEXT NOT NULL,resolved_by INTEGER)`,
		`CREATE TABLE IF NOT EXISTS paa_import_history(id INTEGER PRIMARY KEY,source TEXT NOT NULL,checksum TEXT NOT NULL,imported_at TEXT NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS paa_idx_runs_user ON paa_analysis_runs(user_id,status)`,
		`CREATE INDEX IF NOT EXISTS paa_idx_runs_team ON paa_analysis_runs(team_id,status)`,
		`CREATE INDEX IF NOT EXISTS paa_idx_swagger_team ON paa_swagger_versions(team_id,version_no)`,
		`INSERT OR IGNORE INTO paa_schema_migrations(version,applied_at) VALUES(1,datetime('now'))`,
	} {
		if err = db.exec(q); err != nil {
			db.close()
			return fmt.Errorf("database setup: %w", err)
		}
	}

	// Add workspace classification to reporting projections without destroying 1.8 data.
	current, err := db.prepare("SELECT version FROM paa_schema_migrations WHERE version=2")
	if err != nil {
		db.close()
		return err
	}
	present, err := current.step()
	current.close()
	if err != nil {
		db.close()
		return err
	}
	if !present {
		if err = db.exec("BEGIN IMMEDIATE"); err != nil {
			db.close()
			return err
		}
		if err = db.exec("ALTER TABLE paa_analysis_runs ADD COLUMN workspace_mode TEXT NOT NULL DEFAULT 'personal'"); err != nil {
			_ = db.exec("ROLLBACK")
			db.close()
			return err
		}
		if err = db.exec("INSERT INTO paa_schema_migrations(version,applied_at) VALUES(2,datetime('now'))"); err != nil {
			_ = db.exec("ROLLBACK")
			db.close()
			return err
		}
		if err = db.exec("COMMIT"); err != nil {
			db.close()
			return err
		}
	}
	s.sqlite = db
	return nil
}
func (s *Store) sqliteReadState() ([]byte, bool, error) {
	if s.sqlite == nil {
		return nil, false, nil
	}
	st, err := s.sqlite.prepare("SELECT snapshot FROM paa_state WHERE id=1")
	if err != nil {
		return nil, false, err
	}
	defer st.close()
	has, err := st.step()
	if err != nil || !has {
		return nil, has, err
	}
	v := st.columnValue(0)
	b, ok := v.([]byte)
	if !ok {
		return nil, false, errors.New("invalid SQLite state")
	}
	if len(b) >= 2 && b[0] == 0x1f && b[1] == 0x8b {
		reader, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			return nil, false, fmt.Errorf("open compressed SQLite state: %w", err)
		}
		defer reader.Close()
		// SQLite BLOBs are smaller than this bound. Limit expansion when
		// opening a user-supplied backup as well.
		const maxStateBytes = (1 << 30) - 1
		b, err = io.ReadAll(io.LimitReader(reader, maxStateBytes+1))
		if err != nil {
			return nil, false, fmt.Errorf("read compressed SQLite state: %w", err)
		}
		if len(b) > maxStateBytes {
			return nil, false, errors.New("expanded SQLite state exceeds the supported snapshot size")
		}
	}
	return b, true, nil
}

func sqliteSnapshotPayload(snapshot []byte) ([]byte, error) {
	// Short writes stay as plain JSON. Compression is done before acquiring
	// the SQLite write transaction and only kept if it saves substantial I/O.
	if len(snapshot) < 256<<10 || len(snapshot) >= 1<<30 {
		return snapshot, nil
	}
	var buf bytes.Buffer
	writer, err := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	if err != nil {
		return nil, err
	}
	_, writeErr := writer.Write(snapshot)
	if err := errors.Join(writeErr, writer.Close()); err != nil {
		return nil, err
	}
	if buf.Len() <= len(snapshot)/2 {
		return buf.Bytes(), nil
	}
	return snapshot, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
func (s *Store) sqliteSaveState(b []byte) error {
	if s.sqlite == nil {
		return nil
	}
	// Reporting tables are projections of domain metadata. Large Swagger diff
	// updates change the snapshot, not these tables; avoid seven DELETE/INSERT
	// passes on each monitor heartbeat. The fingerprint is process-local and is
	// recomputed during initial database load, including migration/restart.
	payload, err := sqliteSnapshotPayload(b)
	if err != nil {
		return err
	}
	nextFingerprint := s.sqliteReportingFingerprint()
	refreshProjection := !s.projectionReady || nextFingerprint != s.projectionFingerprint
	db := s.sqlite
	if err := db.exec("BEGIN IMMEDIATE"); err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = db.exec("ROLLBACK")
		}
	}()
	st, err := db.prepare(`INSERT INTO paa_state(id,snapshot,updated_at) VALUES(1,?,datetime('now')) ON CONFLICT(id) DO UPDATE SET snapshot=excluded.snapshot,updated_at=excluded.updated_at`)
	if err != nil {
		return err
	}
	if err = st.bindBlob(1, payload); err != nil {
		st.close()
		return err
	}
	_, err = st.step()
	st.close()
	if err != nil {
		return err
	}
	// Read-only reporting projections are public metadata, never token/password data.
	if refreshProjection {
		for _, table := range []string{"paa_users", "paa_teams", "paa_team_members", "paa_businesses", "paa_analysis_runs", "paa_swagger_versions", "paa_review_decisions"} {
			if err = db.exec("DELETE FROM " + table); err != nil {
				return err
			}
		}
		for _, x := range s.state.Users {
			err = db.exec(fmt.Sprintf("INSERT INTO paa_users VALUES(%d,%s,%s,%s,%d)", x.ID, sqlQuote(x.Email), sqlQuote(x.FullName), sqlQuote(x.Role), boolInt(x.Active)))
			if err != nil {
				return err
			}
		}
		for _, x := range s.state.Teams {
			err = db.exec(fmt.Sprintf("INSERT INTO paa_teams VALUES(%d,%s,%s,%d,%d)", x.ID, sqlQuote(x.Name), sqlQuote(x.TitleFa), boolInt(x.Archived), x.CreatedBy))
			if err != nil {
				return err
			}
		}
		for _, x := range s.state.Members {
			err = db.exec(fmt.Sprintf("INSERT INTO paa_team_members VALUES(%d,%d,%d,%s)", x.ID, x.TeamID, x.UserID, sqlQuote(x.Role)))
			if err != nil {
				return err
			}
		}
		for _, x := range s.state.Businesses {
			err = db.exec(fmt.Sprintf("INSERT INTO paa_businesses VALUES(%d,%d,%d,%s,%s,%s)", x.ID, x.TeamID, x.CreatedBy, sqlQuote(x.Name), sqlQuote(x.NodeType), sqlQuote(x.Status)))
			if err != nil {
				return err
			}
		}
		for _, x := range s.state.Runs {
			err = db.exec(fmt.Sprintf("INSERT INTO paa_analysis_runs(id,team_id,business_id,user_id,status,progress,created_at,completed_at,archived,workspace_mode) VALUES(%d,%d,%d,%d,%s,%d,%s,%s,%d,%s)", x.ID, x.TeamID, x.BusinessID, x.UserID, sqlQuote(x.Status), x.Progress, sqlQuote(x.CreatedAt), sqlQuote(x.CompletedAt), boolInt(x.Archived), sqlQuote(x.WorkspaceMode)))
			if err != nil {
				return err
			}
		}
		for _, x := range s.state.Swagger {
			err = db.exec(fmt.Sprintf("INSERT INTO paa_swagger_versions VALUES(%d,%d,%d,%s,%s,%d,%d)", x.ID, x.TeamID, x.VersionNo, sqlQuote(x.Filename), sqlQuote(x.Checksum), x.EndpointCount, boolInt(x.IsCurrent)))
			if err != nil {
				return err
			}
		}
		for _, x := range s.state.Reviews {
			err = db.exec(fmt.Sprintf("INSERT INTO paa_review_decisions VALUES(%d,%d,%s,%s,%d)", x.ID, x.RunID, sqlQuote(x.Category), sqlQuote(x.Status), x.ResolvedBy))
			if err != nil {
				return err
			}
		}
	} // end of projection refresh
	if err = db.exec("COMMIT"); err != nil {
		return err
	}
	committed = true
	s.projectionFingerprint = nextFingerprint
	s.projectionReady = true
	return nil
}
func (s *Store) sqliteStatus() map[string]any {
	path := filepath.Join(s.dataDir, "paa.db")
	info, _ := os.Stat(path)
	res := map[string]any{"engine": "SQLite", "schemaVersion": 2, "path": path, "sizeBytes": int64(0), "users": len(s.state.Users), "teams": len(s.state.Teams), "runs": len(s.state.Runs), "now": time.Now().UTC().Format(time.RFC3339), "persistence": "SQLite snapshot + relational reporting projections"}
	if info != nil {
		res["sizeBytes"] = info.Size()
	}
	return res
}

// Durable data lives under the user profile in release mode, and under a
// temporary test root for tests/legacy direct callers.
func defaultPersistentDataHome() string {
	if path := strings.TrimSpace(os.Getenv("PAA_DATA_HOME")); path != "" {
		return path
	}
	if os.Getenv("LOCALAPPDATA") != "" {
		return filepath.Join(os.Getenv("LOCALAPPDATA"), "ProductAnalysisAgent")
	}
	home, _ := os.UserConfigDir()
	if home != "" {
		return filepath.Join(home, "ProductAnalysisAgent")
	}
	return ""
}

// Rebase only application-owned file paths after importing a portable data folder.
// Never modify paths outside the prior installation's data directory.
func (s *Store) relocateStoredPathsLocked() {
	oldBase := filepath.Join(s.root, "data")
	rebase := func(path string) string {
		if path == "" {
			return path
		}
		p := path
		if !filepath.IsAbs(p) {
			p = filepath.Join(s.root, p)
		}
		rel, err := filepath.Rel(oldBase, p)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			np := filepath.Join(s.dataDir, rel)
			if _, err := os.Stat(np); err == nil {
				return np
			}
		}
		// Archive exports can contain absolute paths from a DIFFERENT machine.
		// Recover only paths whose data/storage subtree actually exists here.
		norm := strings.ReplaceAll(path, "\\", "/")
		for _, marker := range []string{"/data/storage/", "/data/devstudio/", "/data/ai-reviews/", "data/storage/", "data/devstudio/", "data/ai-reviews/"} {
			if i := strings.Index(strings.ToLower(norm), marker); i >= 0 {
				part := norm[i+len(marker):]
				sub := strings.Trim(marker, "/")
				sub = strings.TrimPrefix(sub, "data/")
				np := filepath.Join(s.dataDir, filepath.FromSlash(sub), filepath.FromSlash(part))
				if _, err := os.Stat(np); err == nil {
					return np
				}
			}
		}
		return path
	}
	for i := range s.state.Swagger {
		s.state.Swagger[i].Path = rebase(s.state.Swagger[i].Path)
	}
	for i := range s.state.Sources {
		s.state.Sources[i].Path = rebase(s.state.Sources[i].Path)
	}
	for i := range s.state.Runs {
		s.state.Runs[i].DocumentationDir = rebase(s.state.Runs[i].DocumentationDir)
	}
}

// Hash only the columns that appear in SQLite reporting projections; this
// avoids a full Schema migration and preserves the existing data layout.
func (s *Store) sqliteReportingFingerprint() [32]byte {
	h := sha256.New()
	add := func(parts ...any) {
		for _, p := range parts {
			writeProjectionPart(h, p)
		}
	}
	for _, x := range s.state.Users {
		add("U", x.ID, x.Email, x.FullName, x.Role, x.Active)
	}
	for _, x := range s.state.Teams {
		add("T", x.ID, x.Name, x.TitleFa, x.Archived, x.CreatedBy)
	}
	for _, x := range s.state.Members {
		add("M", x.ID, x.TeamID, x.UserID, x.Role)
	}
	for _, x := range s.state.Businesses {
		add("B", x.ID, x.TeamID, x.CreatedBy, x.Name, x.NodeType, x.Status)
	}
	for _, x := range s.state.Runs {
		add("R", x.ID, x.TeamID, x.BusinessID, x.UserID, x.Status, x.Progress, x.CreatedAt, x.CompletedAt, x.Archived, x.WorkspaceMode)
	}
	for _, x := range s.state.Swagger {
		add("S", x.ID, x.TeamID, x.VersionNo, x.Filename, x.Checksum, x.EndpointCount, x.IsCurrent)
	}
	for _, x := range s.state.Reviews {
		add("D", x.ID, x.RunID, x.Category, x.Status, x.ResolvedBy)
	}
	var digest [32]byte
	copy(digest[:], h.Sum(nil))
	return digest
}
func writeProjectionPart(h hash.Hash, v any) {
	// %q escapes delimiters inside strings, avoiding accidental ambiguity.
	_, _ = fmt.Fprintf(h, "%T:%q;", v, fmt.Sprint(v))
}

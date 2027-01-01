package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type Store struct {
	backupMu              sync.Mutex
	mu                    sync.RWMutex
	root                  string
	dataDir               string
	state                 State
	sqlite                *nativeSQLite
	projectionFingerprint [32]byte
	projectionReady       bool
	swaggerHistoryJSON    []byte
	swaggerHistoryEncoded int
}

func NewStore(root string) (*Store, error) {
	dataDir := filepath.Join(root, "data")
	if p := strings.TrimSpace(os.Getenv("PAA_DATA_HOME")); p != "" {
		dataDir = p
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "storage"), 0755); err != nil {
		return nil, err
	}
	s := &Store{root: root, dataDir: dataDir}
	if os.Getenv("PAA_SQLITE") == "1" {
		if err := s.initSQLite(); err != nil {
			return nil, err
		}
	}
	if err := s.load(); err != nil {
		if s.sqlite != nil {
			s.sqlite.close()
		}
		return nil, err
	}
	if s.sqlite != nil {
		_ = os.Remove(filepath.Join(s.dataDir, "state.json"))
	}
	return s, nil
}

func (s *Store) DataDir() string { return s.dataDir }

func (s *Store) nextIDLocked() int {
	if s.state.NextID <= 0 {
		s.state.NextID = 1
	}
	id := s.state.NextID
	s.state.NextID++
	return id
}

func (s *Store) load() error {
	p := filepath.Join(s.dataDir, "state.json")
	if b, exists, err := s.sqliteReadState(); err != nil {
		return err
	} else if exists {
		var st State
		if err := json.Unmarshal(b, &st); err != nil {
			return fmt.Errorf("database snapshot invalid: %w", err)
		}
		s.state = st
		s.fixStateLocked()
		s.reconcileAbandonedRunsLocked()
		return s.saveLocked()
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		s.state = State{FormatVersion: 5, NextID: 1, HostID: newHostID()}
		return s.saveLocked()
	}
	if err != nil {
		return err
	}

	var st State
	if err := json.Unmarshal(b, &st); err == nil && st.FormatVersion >= 4 {
		s.state = st
		s.relocateStoredPathsLocked()
		if s.state.HostID == "" {
			s.state.HostID = newHostID()
		}
		s.fixStateLocked()
		s.reconcileAbandonedRunsLocked()
		return s.saveLocked()
	}

	// Legacy migration from self-contained v1.2/v1.3 JSON store.
	backup := filepath.Join(s.dataDir, "state.legacy.backup.json")
	if _, e := os.Stat(backup); errors.Is(e, os.ErrNotExist) {
		_ = os.WriteFile(backup, b, 0644)
	}
	migrated, err := s.migrateLegacy(b)
	if err != nil {
		return fmt.Errorf("legacy state migration failed: %w", err)
	}
	s.state = migrated
	s.relocateStoredPathsLocked()
	s.fixStateLocked()
	s.reconcileAbandonedRunsLocked()
	return s.saveLocked()
}

func (s *Store) fixStateLocked() {
	if s.state.FormatVersion < 5 {
		s.state.FormatVersion = 5
	}
	if s.state.NextID <= 0 {
		s.state.NextID = 1
	}
	maxID := 0
	bump := func(id int) {
		if id > maxID {
			maxID = id
		}
	}
	for _, x := range s.state.Users {
		bump(x.ID)
	}
	for _, x := range s.state.Teams {
		bump(x.ID)
	}
	for _, x := range s.state.Members {
		bump(x.ID)
	}
	for _, x := range s.state.Businesses {
		bump(x.ID)
	}
	for _, x := range s.state.Swagger {
		bump(x.ID)
	}
	for _, x := range s.state.SwaggerMonitorSources {
		bump(x.ID)
	}
	for i := range s.state.SwaggerMonitorEvents {
		event := &s.state.SwaggerMonitorEvents[i]
		event.indexChangeViews()
		bump(event.ID)
	}
	for _, x := range s.state.Sources {
		bump(x.ID)
	}
	for _, x := range s.state.AIConnections {
		bump(x.ID)
	}
	for _, x := range s.state.Runs {
		bump(x.ID)
	}
	for _, x := range s.state.Reviews {
		bump(x.ID)
	}
	for _, x := range s.state.OAuth {
		bump(x.ID)
	}
	if s.state.NextID <= maxID {
		s.state.NextID = maxID + 1
	}
	if s.state.HostID == "" {
		s.state.HostID = newHostID()
	}
	for i := range s.state.Users {
		if s.state.Users[i].Role == "" {
			s.state.Users[i].Role = "ANALYST"
		}
		if s.state.Users[i].CreatedAt == "" {
			s.state.Users[i].CreatedAt = nowISO()
		}
		if s.state.Users[i].PasswordScheme == "" || s.state.Users[i].PasswordScheme == "LEGACY" {
			switch {
			case strings.HasPrefix(s.state.Users[i].PasswordHash, "pbkdf2$"):
				s.state.Users[i].PasswordScheme = "PBKDF2"
				s.state.Users[i].NeedsPasswordReset = false
			case strings.HasPrefix(s.state.Users[i].PasswordHash, "scrypt$"):
				s.state.Users[i].PasswordScheme = "SCRYPT_V1"
				s.state.Users[i].NeedsPasswordReset = false
			default:
				s.state.Users[i].PasswordScheme = "LEGACY"
				s.state.Users[i].NeedsPasswordReset = true
			}
		}
	}
	for i := range s.state.Businesses {
		if s.state.Businesses[i].Status == "" {
			s.state.Businesses[i].Status = "ACTIVE"
		}
	}
	for i := range s.state.AIConnections {
		// Legacy credentials were encrypted with an earlier installation secret and cannot be safely reused.
		if s.state.AIConnections[i].EncAccess != "" && !strings.HasPrefix(s.state.AIConnections[i].EncAccess, "v4:") {
			s.state.AIConnections[i].Status = "RECONNECT_REQUIRED"
			s.state.AIConnections[i].IsDefault = false
			s.state.AIConnections[i].EncAccess = ""
			s.state.AIConnections[i].EncRefresh = ""
			s.state.AIConnections[i].EncIDToken = ""
		}
	}
	var paths legacyFileIndex
	for i := range s.state.Swagger {
		s.state.Swagger[i].Path = paths.resolve(s, s.state.Swagger[i].Path, s.state.Swagger[i].Filename)
	}
	for i := range s.state.Sources {
		s.state.Sources[i].Path = paths.resolve(s, s.state.Sources[i].Path, s.state.Sources[i].Filename)
	}

	// Repair invariants after upgrades. Older builds could display a Swagger version
	// while no record was flagged IsCurrent, causing Business/Analysis to report
	// "Swagger not loaded". The newest valid version now becomes current automatically.
	s.repairSwaggerStateLocked()
	s.repairSourceStateLocked()
	s.repairAIStateLocked()
}

func (s *Store) repairSwaggerStateLocked() {
	teamIDs := map[int]bool{}
	for _, v := range s.state.Swagger {
		teamIDs[v.TeamID] = true
	}
	for teamID := range teamIDs {
		best := -1
		current := -1
		for i := range s.state.Swagger {
			v := &s.state.Swagger[i]
			if v.TeamID != teamID {
				continue
			}
			// Recompute endpoint metadata when legacy state did not store it.
			if v.Path != "" {
				if v.EndpointCount <= 0 {
					if snap, err := parseSwaggerFile(v.Path); err == nil {
						v.EndpointCount = len(snap.Endpoints)
						if v.OpenAPIVersion == "" {
							v.OpenAPIVersion = snap.OpenAPIVersion
						}
					}
				}
			}
			if best < 0 || v.VersionNo > s.state.Swagger[best].VersionNo || (v.VersionNo == s.state.Swagger[best].VersionNo && v.ID > s.state.Swagger[best].ID) {
				best = i
			}
			if v.IsCurrent && (current < 0 || v.VersionNo > s.state.Swagger[current].VersionNo) {
				current = i
			}
		}
		if current < 0 {
			current = best
		}
		for i := range s.state.Swagger {
			if s.state.Swagger[i].TeamID == teamID {
				s.state.Swagger[i].IsCurrent = i == current
			}
		}
	}
}

func (s *Store) repairSourceStateLocked() {
	type key struct {
		BusinessID int
		Type       string
	}
	keys := map[key]bool{}
	for _, q := range s.state.Sources {
		keys[key{q.BusinessID, strings.ToUpper(q.SourceType)}] = true
	}
	for k := range keys {
		if k.Type == "UI_IMAGE" {
			continue
		}
		best := -1
		current := -1
		for i := range s.state.Sources {
			q := &s.state.Sources[i]
			if q.BusinessID != k.BusinessID || strings.ToUpper(q.SourceType) != k.Type {
				continue
			}
			if best < 0 || q.VersionNo > s.state.Sources[best].VersionNo || (q.VersionNo == s.state.Sources[best].VersionNo && q.ID > s.state.Sources[best].ID) {
				best = i
			}
			if q.IsCurrent && (current < 0 || q.VersionNo > s.state.Sources[current].VersionNo) {
				current = i
			}
		}
		if current < 0 {
			current = best
		}
		for i := range s.state.Sources {
			q := &s.state.Sources[i]
			if q.BusinessID == k.BusinessID && strings.ToUpper(q.SourceType) == k.Type {
				q.IsCurrent = i == current
			}
		}
	}
}

func (s *Store) repairAIStateLocked() {
	// Exactly one CONNECTED connection per user is the default.
	users := map[int]bool{}
	for _, c := range s.state.AIConnections {
		users[c.UserID] = true
	}
	for uid := range users {
		best := -1
		for i := range s.state.AIConnections {
			c := &s.state.AIConnections[i]
			if c.UserID != uid {
				continue
			}
			if !c.Disabled && c.Status == "CONNECTED" {
				if best < 0 || c.IsDefault || c.UpdatedAt > s.state.AIConnections[best].UpdatedAt {
					best = i
				}
			}
		}
		for i := range s.state.AIConnections {
			if s.state.AIConnections[i].UserID == uid {
				s.state.AIConnections[i].IsDefault = i == best
			}
		}
	}
}

// One lazy index per load, instead of walking the entire profile for each missing file.
type legacyFileIndex map[string]string

func (s *Store) resolveLegacyPath(oldPath, filename string) string {
	var paths legacyFileIndex
	return paths.resolve(s, oldPath, filename)
}

func (paths *legacyFileIndex) resolve(s *Store, oldPath, filename string) string {
	if oldPath != "" {
		if _, err := os.Stat(oldPath); err == nil {
			return oldPath
		}
		if !filepath.IsAbs(oldPath) {
			p := filepath.Join(s.root, oldPath)
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	if filename == "" {
		return oldPath
	}
	if *paths == nil {
		index := make(legacyFileIndex)
		_ = filepath.WalkDir(s.dataDir, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				key := strings.ToLower(d.Name())
				if index[key] == "" {
					index[key] = path
				}
			}
			return nil
		})
		*paths = index
	}
	if found := (*paths)[strings.ToLower(filepath.Base(filename))]; found != "" {
		return found
	}
	return oldPath
}

func newHostID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "urn:uuid:" + fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (s *Store) saveLocked() error {
	s.state.FormatVersion = 5
	if s.sqlite != nil {
		b, err := s.marshalSQLiteSnapshotLocked()
		if err != nil {
			return err
		}
		return s.sqliteSaveState(b)
	}
	b, err := json.Marshal(s.state)
	if err != nil {
		return err
	}
	p := filepath.Join(s.dataDir, "state.json")
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func (s *Store) save() error { s.mu.Lock(); defer s.mu.Unlock(); return s.saveLocked() }

func anyMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}
func asString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case json.Number:
		return x.String()
	default:
		return ""
	}
}
func asInt(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case json.Number:
		i, _ := x.Int64()
		return int(i)
	case string:
		i, _ := strconv.Atoi(x)
		return i
	default:
		return 0
	}
}
func asBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return strings.EqualFold(x, "true") || x == "1"
	case float64:
		return x != 0
	default:
		return false
	}
}
func asSlice(v any) []any {
	if v == nil {
		return nil
	}
	if a, ok := v.([]any); ok {
		return a
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return nil
	}
	out := make([]any, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		out[i] = rv.Index(i).Interface()
	}
	return out
}
func pick(m map[string]any, keys ...string) any {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			return v
		}
	}
	return nil
}
func pstr(m map[string]any, keys ...string) string { return asString(pick(m, keys...)) }
func pint(m map[string]any, keys ...string) int    { return asInt(pick(m, keys...)) }
func pbool(m map[string]any, keys ...string) bool  { return asBool(pick(m, keys...)) }

func (s *Store) migrateLegacy(b []byte) (State, error) {
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.UseNumber()
	var root map[string]any
	if err := dec.Decode(&root); err != nil {
		return State{}, err
	}
	st := State{FormatVersion: 5, NextID: 1, HostID: newHostID()}
	for _, v := range asSlice(root["users"]) {
		m := anyMap(v)
		u := User{ID: pint(m, "id", "ID"), Email: strings.ToLower(pstr(m, "email", "Email")), FullName: pstr(m, "fullName", "full_name", "FullName"), Role: pstr(m, "role", "Role"), PasswordHash: pstr(m, "passwordHash", "password_hash", "PasswordHash"), Salt: pstr(m, "salt", "Salt"), CreatedAt: pstr(m, "createdAt", "created_at"), Active: true, PasswordScheme: "LEGACY", NeedsPasswordReset: true}
		if strings.HasPrefix(u.PasswordHash, "scrypt$") {
			u.PasswordScheme = "SCRYPT_V1"
			u.NeedsPasswordReset = false
		}
		if u.FullName == "" {
			u.FullName = u.Email
		}
		st.Users = append(st.Users, u)
	}
	for _, v := range asSlice(root["teams"]) {
		m := anyMap(v)
		st.Teams = append(st.Teams, Team{ID: pint(m, "id"), Name: pstr(m, "name"), TitleFa: pstr(m, "titleFa", "title_fa"), Description: pstr(m, "description"), CreatedBy: pint(m, "createdBy", "created_by"), CreatedAt: pstr(m, "createdAt")})
	}
	for _, v := range asSlice(root["members"]) {
		m := anyMap(v)
		st.Members = append(st.Members, TeamMember{ID: pint(m, "id"), TeamID: pint(m, "teamId", "team_id"), UserID: pint(m, "userId", "user_id"), Role: pstr(m, "role")})
	}
	for _, v := range asSlice(root["businesses"]) {
		m := anyMap(v)
		var pid *int
		if x := pint(m, "parentId", "parent_id"); x > 0 {
			pid = &x
		}
		st.Businesses = append(st.Businesses, BusinessNode{ID: pint(m, "id"), TeamID: pint(m, "teamId", "team_id"), ParentID: pid, Name: pstr(m, "name"), NodeType: pstr(m, "nodeType", "node_type"), Description: pstr(m, "description"), Status: pstr(m, "status"), CreatedBy: pint(m, "createdBy"), CreatedAt: pstr(m, "createdAt")})
	}
	for _, v := range asSlice(root["swaggerVersions"]) {
		m := anyMap(v)
		st.Swagger = append(st.Swagger, SwaggerVersion{ID: pint(m, "id"), TeamID: pint(m, "teamId", "team_id"), VersionNo: pint(m, "versionNo", "version_no"), Filename: pstr(m, "filename"), Path: pstr(m, "path", "filePath", "file_path"), Checksum: pstr(m, "checksum"), OpenAPIVersion: pstr(m, "openapiVersion", "openapi_version"), EndpointCount: pint(m, "endpointCount", "endpoint_count"), IsCurrent: pbool(m, "isCurrent", "is_current"), UploadedBy: pint(m, "uploadedBy"), CreatedAt: pstr(m, "createdAt")})
	}
	for _, v := range asSlice(root["sources"]) {
		m := anyMap(v)
		st.Sources = append(st.Sources, BusinessSource{ID: pint(m, "id"), BusinessID: pint(m, "businessId", "business_id"), SourceType: pstr(m, "sourceType", "source_type"), VersionNo: pint(m, "versionNo", "version_no"), Filename: pstr(m, "filename"), Path: pstr(m, "path", "filePath", "file_path"), Checksum: pstr(m, "checksum"), IsCurrent: pbool(m, "isCurrent", "is_current"), UploadedBy: pint(m, "uploadedBy"), CreatedAt: pstr(m, "createdAt")})
	}
	for _, v := range asSlice(root["aiConnections"]) {
		m := anyMap(v)
		st.AIConnections = append(st.AIConnections, AIConnection{ID: pint(m, "id"), UserID: pint(m, "userId"), Provider: pstr(m, "provider"), Mode: pstr(m, "mode"), Label: pstr(m, "label"), Model: pstr(m, "model"), AccountEmail: pstr(m, "accountEmail"), ClientID: pstr(m, "clientId"), Status: "RECONNECT_REQUIRED", IsDefault: false, CreatedAt: pstr(m, "createdAt"), UpdatedAt: pstr(m, "updatedAt")})
	}
	for _, v := range asSlice(root["runs"]) {
		m := anyMap(v)
		r := AnalysisRun{ID: pint(m, "id"), TeamID: pint(m, "teamId"), BusinessID: pint(m, "businessId"), UserID: pint(m, "userId"), SwaggerVersionID: pint(m, "swaggerVersionId"), APIDocSourceID: pint(m, "apiDocSourceId"), AIConnectionID: pint(m, "aiConnectionId"), Status: pstr(m, "status"), Progress: pint(m, "progress"), Stage: pstr(m, "stage"), Error: pstr(m, "error"), DocumentationDir: pstr(m, "documentationDir"), CreatedAt: pstr(m, "createdAt"), CompletedAt: pstr(m, "completedAt")}
		if a := pick(m, "analysis"); a != nil {
			if mm, ok := a.(map[string]any); ok {
				r.Analysis = mm
			}
		}
		st.Runs = append(st.Runs, r)
	}
	for _, v := range asSlice(root["reviews"]) {
		m := anyMap(v)
		st.Reviews = append(st.Reviews, ReviewDecision{ID: pint(m, "id"), RunID: pint(m, "runId"), DecisionKey: pstr(m, "decisionKey"), Category: pstr(m, "category"), Title: pstr(m, "title"), Question: pstr(m, "question"), Options: toStringSlice(pick(m, "options")), SelectedOption: pstr(m, "selectedOption"), Status: pstr(m, "status")})
	}
	// If no explicit memberships existed, give each legacy team to the first user to preserve local access.
	if len(st.Members) == 0 && len(st.Users) > 0 {
		for _, t := range st.Teams {
			st.Members = append(st.Members, TeamMember{ID: 0, TeamID: t.ID, UserID: st.Users[0].ID, Role: "OWNER"})
		}
	}
	return st, nil
}

func toStringSlice(v any) []string {
	var out []string
	for _, x := range asSlice(v) {
		if s := asString(x); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (s *Store) Snapshot() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, _ := json.Marshal(s.state)
	var st State
	_ = json.Unmarshal(b, &st)
	return st
}

func (s *Store) userByEmailLocked(email string) *User {
	email = strings.ToLower(strings.TrimSpace(email))
	for i := range s.state.Users {
		if strings.EqualFold(s.state.Users[i].Email, email) {
			return &s.state.Users[i]
		}
	}
	return nil
}
func (s *Store) userByIDLocked(id int) *User {
	for i := range s.state.Users {
		if s.state.Users[i].ID == id {
			return &s.state.Users[i]
		}
	}
	return nil
}
func (s *Store) teamByIDLocked(id int) *Team {
	for i := range s.state.Teams {
		if s.state.Teams[i].ID == id {
			return &s.state.Teams[i]
		}
	}
	return nil
}
func (s *Store) businessByIDLocked(id int) *BusinessNode {
	for i := range s.state.Businesses {
		if s.state.Businesses[i].ID == id {
			return &s.state.Businesses[i]
		}
	}
	return nil
}
func (s *Store) swaggerByIDLocked(id int) *SwaggerVersion {
	for i := range s.state.Swagger {
		if s.state.Swagger[i].ID == id {
			return &s.state.Swagger[i]
		}
	}
	return nil
}
func (s *Store) sourceByIDLocked(id int) *BusinessSource {
	for i := range s.state.Sources {
		if s.state.Sources[i].ID == id {
			return &s.state.Sources[i]
		}
	}
	return nil
}
func (s *Store) runByIDLocked(id int) *AnalysisRun {
	for i := range s.state.Runs {
		if s.state.Runs[i].ID == id {
			return &s.state.Runs[i]
		}
	}
	return nil
}
func (s *Store) aiByIDLocked(id int) *AIConnection {
	for i := range s.state.AIConnections {
		if s.state.AIConnections[i].ID == id {
			return &s.state.AIConnections[i]
		}
	}
	return nil
}

func (s *Store) currentSwaggerLocked(teamID int) *SwaggerVersion {
	for i := range s.state.Swagger {
		if s.state.Swagger[i].TeamID == teamID && s.state.Swagger[i].IsCurrent {
			return &s.state.Swagger[i]
		}
	}
	return nil
}
func (s *Store) currentSourceLocked(businessID int, typ string) *BusinessSource {
	var best *BusinessSource
	for i := range s.state.Sources {
		q := &s.state.Sources[i]
		if q.BusinessID == businessID && strings.EqualFold(q.SourceType, typ) && q.IsCurrent {
			if best == nil || q.VersionNo > best.VersionNo {
				best = q
			}
		}
	}
	return best
}
func (s *Store) defaultAILocked(userID int) *AIConnection {
	for i := range s.state.AIConnections {
		c := &s.state.AIConnections[i]
		if c.UserID == userID && c.IsDefault && !c.Disabled && c.Status == "CONNECTED" {
			return c
		}
	}
	return nil
}

func (s *Store) hasTeamAccessLocked(userID int, role string, teamID int) bool {
	if role == "ADMIN" {
		return true
	}
	for _, m := range s.state.Members {
		if m.UserID == userID && m.TeamID == teamID {
			return true
		}
	}
	return false
}

func (s *Store) normalizeOrdering() {
	s.mu.Lock()
	defer s.mu.Unlock()
	sort.SliceStable(s.state.Swagger, func(i, j int) bool {
		if s.state.Swagger[i].TeamID != s.state.Swagger[j].TeamID {
			return s.state.Swagger[i].TeamID < s.state.Swagger[j].TeamID
		}
		return s.state.Swagger[i].VersionNo > s.state.Swagger[j].VersionNo
	})
	_ = s.saveLocked()
}

func randomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

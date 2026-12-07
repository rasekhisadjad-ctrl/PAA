package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// A source belongs to one team; passwords/tokens are encrypted using the
// installation's existing AES-GCM secret machinery. They are never sent to UI.
type SwaggerMonitorSource struct {
	ID                  int    `json:"id"`
	TeamID              int    `json:"teamId"`
	Name                string `json:"name"`
	URL                 string `json:"url"`
	AuthMode            string `json:"authMode"`
	Username            string `json:"username,omitempty"`
	EncPassword         string `json:"encPassword,omitempty"`
	EncToken            string `json:"encToken,omitempty"`
	TLSMode             string `json:"tlsMode"`
	CustomCA            string `json:"customCA,omitempty"`
	Enabled             bool   `json:"enabled"`
	Archived            bool   `json:"archived,omitempty"`
	IntervalSeconds     int    `json:"intervalSeconds"`
	LastChecked         string `json:"lastChecked,omitempty"`
	LastChanged         string `json:"lastChanged,omitempty"`
	Unavailable         bool   `json:"unavailable,omitempty"`
	LastError           string `json:"lastError,omitempty"`
	LastHTTPStatus      int    `json:"lastHttpStatus,omitempty"`
	LastETag            string `json:"lastEtag,omitempty"`
	LastModified        string `json:"lastModified,omitempty"`
	LastChecksum        string `json:"lastChecksum,omitempty"`
	LastPath            string `json:"lastPath,omitempty"`
	LastVersionID       int    `json:"lastVersionId,omitempty"`
	NextCheck           string `json:"nextCheck,omitempty"`
	ConsecutiveFailures int    `json:"consecutiveFailures,omitempty"`
	CreatedAt           string `json:"createdAt"`
}

type SwaggerMonitorFieldChange struct {
	Operation          string `json:"operation"`
	Kind               string `json:"kind"`               // OPERATION_ADDED, OPERATION_REMOVED, FIELD_ADDED, FIELD_REMOVED, FIELD_CHANGED
	Location           string `json:"location,omitempty"` // request/query, response/200, request/body
	Field              string `json:"field,omitempty"`
	FieldName          string `json:"sourceFieldName,omitempty"`
	FieldTitleFa       string `json:"fieldTitleFa,omitempty"`
	Before             string `json:"before,omitempty"`
	After              string `json:"after,omitempty"`
	Breaking           bool   `json:"breaking"`
	TeamHint           string `json:"teamHint,omitempty"`
	TeamHintConfidence string `json:"teamHintConfidence,omitempty"`
}
type SwaggerMonitorAffectedRun struct {
	RunID      int    `json:"runId"`
	Title      string `json:"title"`
	Service    string `json:"service"`
	Confidence string `json:"confidence"`
}

const swaggerUnavailableEvent = "SWAGGER_UNAVAILABLE"
const swaggerRecoveredEvent = "SWAGGER_RECOVERED"
const swaggerRecoveryDelay = time.Minute

func (e SwaggerMonitorEvent) availabilityEvent() bool {
	return e.Kind == swaggerUnavailableEvent || e.Kind == swaggerRecoveredEvent
}
func (a *App) appendSwaggerRecoveryLocked(s *SwaggerMonitorSource) {
	s.Unavailable = false
	a.store.state.SwaggerMonitorEvents = append(a.store.state.SwaggerMonitorEvents, SwaggerMonitorEvent{
		Kind: swaggerRecoveredEvent, ID: a.store.nextIDLocked(), TeamID: s.TeamID, SourceID: s.ID, SourceName: s.Name, CreatedAt: s.LastChecked,
	})
}
func (a *App) persistSwaggerRecoveryLocked(s *SwaggerMonitorSource) bool {
	if !s.Unavailable {
		return false
	}
	events, nextID := a.store.state.SwaggerMonitorEvents, a.store.state.NextID
	a.appendSwaggerRecoveryLocked(s)
	if err := a.store.saveLocked(); err != nil {
		s.Unavailable = true
		s.NextCheck = time.Now().Add(swaggerRecoveryDelay).UTC().Format(time.RFC3339Nano)
		a.store.state.NextID, a.store.state.SwaggerMonitorEvents = nextID, events
		a.store.resetSwaggerHistoryCacheLocked()
		log.Printf("persist Swagger recovery for source %d: %v", s.ID, err)
		return false
	}
	return true
}

type SwaggerMonitorEvent struct {
	Kind                string `json:"kind,omitempty"`
	changeViews         *swaggerChangeViews
	changeViewsIndexed  bool
	ComparisonRevision  int                         `json:"comparisonRevision,omitempty"`
	FromSourceChecksum  string                      `json:"fromSourceChecksum,omitempty"`
	ToSourceChecksum    string                      `json:"toSourceChecksum,omitempty"`
	ComparisonLimited   bool                        `json:"comparisonLimited,omitempty"`
	OriginalChangeCount int                         `json:"originalChangeCount,omitempty"`
	ID                  int                         `json:"id"`
	TeamID              int                         `json:"teamId"`
	SourceID            int                         `json:"sourceId"`
	SourceName          string                      `json:"sourceName"`
	FromVersionID       int                         `json:"fromVersionId,omitempty"`
	ToVersionID         int                         `json:"toVersionId"`
	CreatedAt           string                      `json:"createdAt"`
	Changes             []SwaggerMonitorFieldChange `json:"changes"`
	AffectedRuns        []SwaggerMonitorAffectedRun `json:"affectedRuns"`
	SharedTeamIDs       []int                       `json:"sharedTeamIds,omitempty"`
	Attribution         string                      `json:"attribution,omitempty"`
}
type SwaggerMonitorRead struct {
	EventID int    `json:"eventId"`
	UserID  int    `json:"userId"`
	At      string `json:"at"`
}

func (s *SwaggerMonitorSource) public() map[string]any {
	return map[string]any{
		"id": s.ID, "teamId": s.TeamID, "name": s.Name, "url": s.URL, "authMode": s.AuthMode, "username": s.Username,
		"hasPassword": s.EncPassword != "", "hasToken": s.EncToken != "", "tlsMode": s.TLSMode, "hasCustomCA": s.CustomCA != "",
		"enabled": s.Enabled, "intervalSeconds": s.IntervalSeconds, "lastChecked": s.LastChecked, "lastChanged": s.LastChanged,
		"lastError": swaggerUserError(s.LastError, s.LastHTTPStatus), "lastHttpStatus": s.LastHTTPStatus, "nextCheck": s.NextCheck, "lastVersionId": s.LastVersionID,
		"consecutiveFailures": s.ConsecutiveFailures,
	}
}
func (a *App) swaggerMonitorRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/swagger-monitor", a.auth(a.swaggerMonitorList))
	m.HandleFunc("GET /api/swagger-monitor/events", a.auth(a.swaggerMonitorEvents))
	m.HandleFunc("POST /api/swagger-monitor/notifications/clear", a.auth(a.swaggerClearBell))
	m.HandleFunc("GET /api/swagger-monitor/reports", a.auth(a.swaggerNotificationReport))
	m.HandleFunc("GET /api/swagger-monitor/stream", a.auth(a.swaggerMonitorStream))
	m.HandleFunc("GET /api/swagger-monitor/events/{id}", a.auth(a.swaggerMonitorEvent))
	m.HandleFunc("GET /api/swagger-monitor/events/{id}/changes", a.auth(a.swaggerMonitorEventChanges))
	m.HandleFunc("GET /api/swagger-monitor/events/{id}/download", a.auth(a.swaggerMonitorDownloadEvent))
	m.HandleFunc("POST /api/swagger-monitor/events/{id}/read", a.auth(a.swaggerMonitorMarkRead))
	m.HandleFunc("POST /api/teams/{id}/swagger-monitor", a.auth(a.swaggerMonitorSave))
	m.HandleFunc("PATCH /api/teams/{id}/swagger-monitor/{source}", a.auth(a.swaggerMonitorSave))
	m.HandleFunc("DELETE /api/teams/{id}/swagger-monitor/{source}", a.auth(a.swaggerMonitorDelete))
	m.HandleFunc("POST /api/teams/{id}/swagger-monitor/{source}/check", a.auth(a.swaggerMonitorCheck))
	m.HandleFunc("GET /api/teams/{id}/swagger-monitor/history", a.auth(a.swaggerMonitorHistory))
	m.HandleFunc("GET /api/teams/{id}/swagger-monitor/versions/{version}/download", a.auth(a.swaggerMonitorDownloadVersion))
	m.HandleFunc("GET /api/teams/{id}/swagger-monitor/{source}/snapshot", a.auth(a.swaggerMonitorDownloadSource))
	m.HandleFunc("GET /api/teams/{id}/swagger-monitor/{source}/discover", a.auth(a.swaggerMonitorDiscovery))
	m.HandleFunc("POST /api/teams/{id}/swagger-monitor/{source}/clone", a.auth(a.swaggerMonitorCloneDiscovered))
}
func (s *Store) canManageSwaggerSourceLocked(u *User, teamID int) bool {
	if u.Role == "ADMIN" {
		return true
	}
	for _, member := range s.state.Members {
		if member.TeamID == teamID && member.UserID == u.ID && (member.Role == "OWNER" || member.Role == "ADMIN") {
			return true
		}
	}
	return false
}

func (a *App) swaggerMonitorList(w http.ResponseWriter, r *http.Request, u *User) {
	a.store.mu.RLock()
	out := []map[string]any{}
	for _, s := range a.store.state.SwaggerMonitorSources {
		if !s.Archived && a.store.hasTeamAccessLocked(u.ID, u.Role, s.TeamID) &&
			(u.WorkspaceMode != "team" || s.TeamID == u.WorkspaceTeamID) {
			source := s.public()
			source["canDelete"] = a.store.canManageSwaggerSourceLocked(u, s.TeamID)
			out = append(out, source)
		}
	}
	a.store.mu.RUnlock()
	jsonWrite(w, 200, out)
}
func (a *App) swaggerMonitorHistory(w http.ResponseWriter, r *http.Request, u *User) {
	teamID, _ := strconv.Atoi(r.PathValue("id"))
	if !a.userTeamAccess(u, teamID) {
		jsonError(w, 403, "دسترسی ندارید")
		return
	}
	a.store.mu.RLock()
	events := []map[string]any{}
	versions := []SwaggerVersion{}
	for _, e := range a.store.state.SwaggerMonitorEvents {
		if e.TeamID == teamID && !e.availabilityEvent() {
			count := 0
			for _, affected := range e.AffectedRuns {
				if run := a.store.runByIDLocked(affected.RunID); run != nil && a.workspaceRunAllowed(u, *run) {
					count++
				}
			}
			events = append(events, map[string]any{"id": e.ID, "sourceId": e.SourceID, "sourceName": e.SourceName, "teamId": e.TeamID, "createdAt": e.CreatedAt, "changesCount": e.changeCount(), "comparisonStatus": e.comparisonStatus(), "affectedRunsCount": count})
		}
	}
	for _, v := range a.store.state.Swagger {
		if v.TeamID == teamID {
			versions = append(versions, v)
		}
	}
	a.store.mu.RUnlock()
	sort.Slice(events, func(i, j int) bool { return events[i]["id"].(int) > events[j]["id"].(int) })
	sort.Slice(versions, func(i, j int) bool { return versions[i].ID > versions[j].ID })
	fullHistory := r.URL.Query().Get("full") == "1"
	if !fullHistory && len(events) > 120 {
		events = events[:120]
	}
	jsonWrite(w, 200, map[string]any{"events": events, "versions": versions, "checks": a.swaggerMonitorRecentChecks(teamID)})
}
func (a *App) swaggerMonitorEvents(w http.ResponseWriter, r *http.Request, u *User) {
	teamFilter, _ := strconv.Atoi(r.URL.Query().Get("teamId"))
	grouped := r.URL.Query().Get("grouped") == "1"
	full := r.URL.Query().Get("full") == "1"
	const limit = 150
	categoryCounts := map[bool]int{}
	a.store.mu.RLock()
	events := []map[string]any{}
	cutoffs := a.store.swaggerBellWatermarksLocked(u)
	live := r.URL.Query().Get("live") == "1"
	unreadOnly := r.URL.Query().Get("unread") == "1"
	var scope swaggerNotificationSession
	if live {
		scope = a.store.swaggerNotificationSessionLocked(bearerToken(r), u.ID)
	}
	latest := make(map[int]bool)
	unread := 0
	read := map[int]bool{}
	for _, v := range a.store.state.SwaggerMonitorReads {
		if v.UserID == u.ID {
			read[v.EventID] = true
		}
	}
	for i := len(a.store.state.SwaggerMonitorEvents) - 1; i >= 0; i-- {
		if !full && ((!grouped && len(events) == limit) || len(events) == 2*limit) {
			break
		}
		e := a.store.state.SwaggerMonitorEvents[i]
		category := e.availabilityEvent()
		if live && !a.swaggerNotificationEventLocked(scope, e, latest) {
			continue
		}
		if (!full && categoryCounts[category] >= limit) || (teamFilter > 0 && e.TeamID != teamFilter) {
			continue
		}
		if !a.store.hasTeamAccessLocked(u.ID, u.Role, e.TeamID) || (u.WorkspaceMode == "team" && u.WorkspaceTeamID != e.TeamID) {
			continue
		}
		if unreadOnly {
			if !read[e.ID] && e.ID > cutoffs[swaggerBellCategory{e.TeamID, category}] {
				unread++
			}
			continue
		}
		teamName, teamCode := "", ""
		for _, team := range a.store.state.Teams {
			if team.ID == e.TeamID {
				teamName = team.TitleFa
				teamCode = team.Name
				if teamName == "" {
					teamName = team.Name
				}
				break
			}
		}
		visibleImpacts := 0
		for _, affected := range e.AffectedRuns {
			if run := a.store.runByIDLocked(affected.RunID); run != nil && a.workspaceRunAllowed(u, *run) {
				visibleImpacts++
			}
		}
		categoryCounts[category]++
		events = append(events, map[string]any{"id": e.ID, "kind": e.Kind, "teamId": e.TeamID, "teamName": teamName, "teamCode": teamCode, "sourceId": e.SourceID, "sourceName": e.SourceName, "sharedTeamIds": e.SharedTeamIDs, "attribution": e.Attribution, "createdAt": e.CreatedAt, "changesCount": e.changeCount(), "comparisonStatus": e.comparisonStatus(), "affectedRuns": visibleImpacts, "read": read[e.ID], "bellDismissed": e.ID <= cutoffs[swaggerBellCategory{e.TeamID, category}]})
	}
	a.store.mu.RUnlock()
	if unreadOnly {
		jsonWrite(w, 200, map[string]int{"unread": unread})
		return
	}
	jsonWrite(w, 200, events)
}
func (a *App) swaggerMonitorEvent(w http.ResponseWriter, r *http.Request, u *User) {
	if r.URL.Query().Get("summary") == "1" {
		a.swaggerMonitorEventSummary(w, r, u)
		return
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	event, ok := a.swaggerReportEvent(id, u)
	if !ok {
		jsonError(w, 404, "تغییر یافت نشد")
		return
	}
	jsonWrite(w, 200, event.changeView(r.URL.Query().Get("includeNested") == "1"))
}
func (a *App) swaggerMonitorMarkRead(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	accessible := false
	for _, e := range a.store.state.SwaggerMonitorEvents {
		if e.ID == id {
			accessible = a.store.hasTeamAccessLocked(u.ID, u.Role, e.TeamID) && (u.WorkspaceMode != "team" || u.WorkspaceTeamID == e.TeamID)
			break
		}
	}
	if !accessible {
		jsonError(w, 404, "اعلان یافت نشد")
		return
	}
	for _, v := range a.store.state.SwaggerMonitorReads {
		if v.EventID == id && v.UserID == u.ID {
			jsonWrite(w, 200, map[string]any{"ok": true})
			return
		}
	}
	a.store.state.SwaggerMonitorReads = append(a.store.state.SwaggerMonitorReads, SwaggerMonitorRead{EventID: id, UserID: u.ID, At: nowISO()})
	_ = a.store.saveLocked()
	jsonWrite(w, 200, map[string]any{"ok": true})
}
func validSwaggerMonitorURL(raw string) error {
	x, e := url.Parse(raw)
	if e != nil || (x.Scheme != "https" && x.Scheme != "http") || x.Hostname() == "" || x.User != nil || x.Fragment != "" {
		return errors.New("آدرس Swagger باید HTTP یا HTTPS معتبر و بدون اطلاعات ورود باشد")
	}
	host := strings.ToLower(x.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return errors.New("این دامنه برای دریافت خودکار مجاز نیست")
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.IsMulticast() {
			return errors.New("آدرس IP محلی یا غیرمجاز")
		}
	}
	return nil
}
func (a *App) swaggerMonitorSave(w http.ResponseWriter, r *http.Request, u *User) {
	teamID, _ := strconv.Atoi(r.PathValue("id"))
	if !a.userTeamAccess(u, teamID) {
		jsonError(w, 403, "دسترسی ندارید")
		return
	}
	if u.Role != "ADMIN" {
		a.store.mu.RLock()
		allowed := false
		for _, m := range a.store.state.Members {
			if m.TeamID == teamID && m.UserID == u.ID && (m.Role == "OWNER" || m.Role == "ADMIN") {
				allowed = true
			}
		}
		a.store.mu.RUnlock()
		if !allowed {
			jsonError(w, 403, "فقط مدیر تیم می‌تواند منبع را تنظیم کند")
			return
		}
	}
	var input struct {
		Name            string `json:"name"`
		URL             string `json:"url"`
		AuthMode        string `json:"authMode"`
		Username        string `json:"username"`
		Password        string `json:"password"`
		Token           string `json:"token"`
		TLSMode         string `json:"tlsMode"`
		CustomCA        string `json:"customCA"`
		EnableInsecure  bool   `json:"acknowledgeUnverifiedCertificate"`
		Enabled         bool   `json:"enabled"`
		IntervalSeconds int    `json:"intervalSeconds"`
	}
	if decodeJSON(r, &input) != nil {
		jsonError(w, 400, "داده اتصال نامعتبر است")
		return
	}
	// An existing CA is not transmitted to the browser. Keep it unchanged on
	// ordinary edits unless the operator explicitly replaces or clears it.
	if input.TLSMode == "CUSTOM_CA" && strings.TrimSpace(input.CustomCA) == "" {
		oldID, _ := strconv.Atoi(r.PathValue("source"))
		a.store.mu.RLock()
		for _, old := range a.store.state.SwaggerMonitorSources {
			if old.TeamID == teamID && old.ID == oldID {
				input.CustomCA = old.CustomCA
				break
			}
		}
		a.store.mu.RUnlock()
	}
	input.URL = strings.TrimSpace(input.URL)
	if err := validSwaggerMonitorURL(input.URL); err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	parsedInputURL, _ := url.Parse(input.URL)
	if parsedInputURL.Scheme == "http" {
		if input.AuthMode != "NONE" {
			jsonError(w, 400, "ارسال نام کاربری یا توکن روی HTTP مجاز نیست")
			return
		}
		input.TLSMode = "SYSTEM" // SSL verification is not applicable to plain HTTP.
	}
	if input.IntervalSeconds < 30 || input.IntervalSeconds > 86400 {
		jsonError(w, 400, "بازه مجاز از ۳۰ ثانیه تا ۲۴ ساعت است")
		return
	}
	switch input.AuthMode {
	case "NONE", "BASIC", "BEARER":
	default:
		jsonError(w, 400, "روش احراز هویت پشتیبانی نمی‌شود؛ SSO تعاملی باید از طریق توکن مجاز اتصال یابد")
		return
	}
	if input.TLSMode == "UNVERIFIED" && !input.EnableInsecure {
		jsonError(w, 400, "تأیید صریح ریسک گواهی نامعتبر ضروری است")
		return
	}
	if input.TLSMode == "UNVERIFIED" && input.AuthMode != "NONE" {
		jsonError(w, 400, "ارسال رمز یا توکن به سرور با گواهی تأییدنشده مجاز نیست؛ CA معتبر تعریف کنید")
		return
	}
	if input.TLSMode != "SYSTEM" && input.TLSMode != "CUSTOM_CA" && input.TLSMode != "UNVERIFIED" {
		jsonError(w, 400, "تنظیم TLS نامعتبر است")
		return
	}
	if input.TLSMode == "CUSTOM_CA" {
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM([]byte(input.CustomCA)) {
			jsonError(w, 400, "گواهی CA باید PEM معتبر باشد")
			return
		}
	}
	if len(input.CustomCA) > 64<<10 {
		jsonError(w, 400, "اندازه گواهی CA بیش از حد مجاز است")
		return
	}
	var encryptedPassword, encryptedToken string
	var err error
	if input.Password != "" {
		encryptedPassword, err = a.encryptSecret(input.Password)
		if err != nil {
			jsonError(w, 500, "ذخیره امن رمز ممکن نیست")
			return
		}
	}
	if input.Token != "" {
		encryptedToken, err = a.encryptSecret(input.Token)
		if err != nil {
			jsonError(w, 500, "ذخیره امن توکن ممکن نیست")
			return
		}
	}
	sourceID, _ := strconv.Atoi(r.PathValue("source"))
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	idx := -1
	for i, s := range a.store.state.SwaggerMonitorSources {
		if s.ID == sourceID && s.TeamID == teamID {
			idx = i
			break
		}
	}
	if sourceID > 0 && idx < 0 {
		jsonError(w, 404, "منبع یافت نشد")
		return
	}
	if idx < 0 {
		sourceID = a.store.nextIDLocked()
		a.store.state.SwaggerMonitorSources = append(a.store.state.SwaggerMonitorSources, SwaggerMonitorSource{ID: sourceID, TeamID: teamID, CreatedAt: nowISO()})
		idx = len(a.store.state.SwaggerMonitorSources) - 1
	}
	s := &a.store.state.SwaggerMonitorSources[idx]
	changed := s.URL != input.URL || s.AuthMode != input.AuthMode
	s.Name = strings.TrimSpace(input.Name)
	if s.Name == "" {
		s.Name = "Swagger"
	}
	if s.AuthMode != input.AuthMode {
		s.EncPassword = ""
		s.EncToken = ""
	}
	s.URL = input.URL
	s.AuthMode = input.AuthMode
	s.Username = input.Username
	s.TLSMode = input.TLSMode
	s.Enabled = input.Enabled
	s.IntervalSeconds = input.IntervalSeconds
	if encryptedPassword != "" {
		s.EncPassword = encryptedPassword
	}
	if encryptedToken != "" {
		s.EncToken = encryptedToken
	}
	if input.AuthMode == "NONE" {
		s.EncPassword = ""
		s.EncToken = ""
	}
	if input.TLSMode == "CUSTOM_CA" {
		s.CustomCA = input.CustomCA
	} else {
		s.CustomCA = ""
	}
	if changed {
		s.LastETag = ""
		s.LastModified = ""
		s.LastChecksum = ""
		s.LastPath = ""
		s.LastVersionID = 0
	}
	if s.Enabled {
		s.NextCheck = time.Now().Add(time.Duration(3+sourceID%17) * time.Second).UTC().Format(time.RFC3339Nano)
	} else {
		s.NextCheck = ""
	}
	_ = a.store.saveLocked()
	jsonWrite(w, 200, s.public())
}
func (a *App) swaggerMonitorDelete(w http.ResponseWriter, r *http.Request, u *User) {
	teamID, _ := strconv.Atoi(r.PathValue("id"))
	id, _ := strconv.Atoi(r.PathValue("source"))
	if teamID <= 0 || id <= 0 {
		jsonError(w, 400, "شناسهٔ منبع یا تیم معتبر نیست.")
		return
	}
	a.store.mu.Lock()
	if !a.store.hasTeamAccessLocked(u.ID, u.Role, teamID) || !a.store.canManageSwaggerSourceLocked(u, teamID) {
		a.store.mu.Unlock()
		jsonError(w, 403, "فقط مدیر سامانه یا مدیر تیم می‌تواند اتصال Swagger را حذف کند.")
		return
	}
	for i := range a.store.state.SwaggerMonitorSources {
		source := &a.store.state.SwaggerMonitorSources[i]
		if source.ID != id || source.TeamID != teamID {
			continue
		}
		if !source.Archived {
			original := *source
			source.Archived = true
			source.Enabled = false
			source.EncPassword, source.EncToken, source.NextCheck = "", "", ""
			if err := a.store.saveLocked(); err != nil {
				*source = original
				a.store.mu.Unlock()
				jsonError(w, 500, "حذف اتصال ذخیره نشد. دوباره تلاش کنید.")
				return
			}
		}
		a.store.mu.Unlock()
		jsonWrite(w, 200, map[string]any{"archived": true})
		return
	}
	a.store.mu.Unlock()
	jsonError(w, 404, "این منبع Swagger در تیم پیدا نشد.")
}
func (a *App) swaggerMonitorCheck(w http.ResponseWriter, r *http.Request, u *User) {
	teamID, _ := strconv.Atoi(r.PathValue("id"))
	id, _ := strconv.Atoi(r.PathValue("source"))
	if !a.userTeamAccess(u, teamID) {
		jsonError(w, 403, "دسترسی ندارید")
		return
	}
	a.store.mu.RLock()
	validSource := false
	for _, source := range a.store.state.SwaggerMonitorSources {
		if source.ID == id && source.TeamID == teamID && !source.Archived {
			validSource = true
			break
		}
	}
	a.store.mu.RUnlock()
	if !validSource {
		jsonError(w, 404, "منبع Swagger در این تیم پیدا نشد.")
		return
	}
	result, err := a.swaggerMonitorFetch(id)
	if err != nil {
		jsonError(w, 422, swaggerUserError(err.Error(), 0))
		return
	}
	jsonWrite(w, 200, result)
}

// Prevent unlimited copies, cross-origin redirects, and accidental execution of
// unauthenticated content. TLS exception affects this fetcher only, not PAA.
func (a *App) monitorHTTPClient(s SwaggerMonitorSource) (*http.Client, error) {
	if a.swaggerDialOverride == nil { // test-only dial hooks use local httptest addresses
		if err := validSwaggerMonitorURL(s.URL); err != nil {
			return nil, err
		}
	}
	originURL, _ := url.Parse(s.URL)
	if originURL.Scheme == "http" && s.AuthMode != "NONE" {
		return nil, errors.New("ارسال رمز و توکن با HTTP بدون TLS ممنوع است")
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if originURL.Scheme == "http" {
		tr.Proxy = nil
	} // never send unauthenticated HTTP via environment proxies

	// Validate every resolved destination (not only the configured URL) to stop
	// DNS aliases/rebinding from reaching loopback, metadata or link-local hosts.
	dialer := &net.Dialer{Timeout: 12 * time.Second, KeepAlive: 20 * time.Second}
	tr.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		hostname, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		addresses, err := net.DefaultResolver.LookupIPAddr(ctx, hostname)
		if err != nil {
			return nil, err
		}
		for _, item := range addresses {
			ip := item.IP
			if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.IsMulticast() {
				continue
			}
			conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
		}
		return nil, errors.New("هیچ آدرس DNS مجاز و قابل‌اتصالی برای این میزبان یافت نشد")
	}

	tr.MaxIdleConnsPerHost = 2
	tr.ResponseHeaderTimeout = 20 * time.Second
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if s.TLSMode == "UNVERIFIED" && originURL.Scheme == "https" {
		if s.AuthMode != "NONE" {
			return nil, errors.New("توکن یا رمز با TLS غیرقابل تأیید ارسال نمی‌شود")
		}
		tlsCfg.InsecureSkipVerify = true /* #nosec G402: explicitly approved per-source diagnostic exception */
	}
	if s.TLSMode == "CUSTOM_CA" {
		pool, e := x509.SystemCertPool()
		if e != nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM([]byte(s.CustomCA)) {
			return nil, errors.New("گواهی CA نامعتبر")
		}
		tlsCfg.RootCAs = pool
	}
	if a.swaggerDialOverride != nil {
		tr.DialContext = a.swaggerDialOverride
	}
	tr.TLSClientConfig = tlsCfg
	origin, _ := url.Parse(s.URL)
	client := &http.Client{Transport: tr, Timeout: 35 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 || req.URL.Scheme != origin.Scheme || !strings.EqualFold(req.URL.Host, origin.Host) {
			return errors.New("هدایت به میزبان متفاوت مجاز نیست")
		}
		return nil
	}}
	return client, nil
}
func (a *App) swaggerMonitorFetch(id int) (map[string]any, error) {
	a.swaggerMonitorMu.Lock()
	defer a.swaggerMonitorMu.Unlock()
	a.store.mu.RLock()
	var s SwaggerMonitorSource
	found := false
	for _, x := range a.store.state.SwaggerMonitorSources {
		if x.ID == id && !x.Archived {
			s = x
			found = true
			break
		}
	}
	a.store.mu.RUnlock()
	if !found {
		return nil, errors.New("منبع یافت نشد")
	}
	checkingAvailability := true
	fail := func(err error, status int) (map[string]any, error) {
		notify := false
		a.store.mu.Lock()
		for i := range a.store.state.SwaggerMonitorSources {
			v := &a.store.state.SwaggerMonitorSources[i]
			if v.ID == id && !v.Archived {
				v.LastChecked = time.Now().UTC().Format(time.RFC3339Nano)
				v.LastHTTPStatus = status
				v.LastError = err.Error()
				v.ConsecutiveFailures++
				delay := v.IntervalSeconds * (1 << min(v.ConsecutiveFailures, 4))
				if delay > 3600 {
					delay = 3600
				}
				if checkingAvailability || v.Unavailable {
					delay = int(swaggerRecoveryDelay / time.Second)
				}
				v.NextCheck = time.Now().Add(time.Duration(delay) * time.Second).UTC().Format(time.RFC3339Nano)
				if checkingAvailability && !v.Unavailable {
					events := a.store.state.SwaggerMonitorEvents
					nextID := a.store.state.NextID
					v.Unavailable = true
					event := SwaggerMonitorEvent{Kind: swaggerUnavailableEvent, ID: a.store.nextIDLocked(), TeamID: v.TeamID, SourceID: v.ID, SourceName: v.Name, CreatedAt: v.LastChecked}
					a.store.state.SwaggerMonitorEvents = append(events, event)
					if saveErr := a.store.saveLocked(); saveErr != nil {
						v.Unavailable = false
						a.store.state.NextID = nextID
						a.store.state.SwaggerMonitorEvents = events
						a.store.resetSwaggerHistoryCacheLocked()
						log.Printf("persist Swagger availability alert for source %d: %v", id, saveErr)
					} else {
						notify = true
					}
				}
				break
			}
		}
		// Per-check status is displayed from memory; the individual check is
		// written to the audit history without rewriting the SQLite snapshot.
		a.store.mu.Unlock()
		if notify {
			a.swaggerMonitorSignal()
		}
		a.swaggerMonitorAudit(s, "FAILED", status, 0, err.Error())
		return nil, err
	}
	client, err := a.monitorHTTPClient(s)
	if err != nil {
		return fail(err, 0)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, s.URL, nil)
	if err != nil {
		return fail(err, 0)
	}
	req.Header.Set("Accept", "application/json, application/yaml, text/yaml, */*")
	req.Header.Set("User-Agent", "PAA-Swagger-Monitor/1.7.10")
	if !swaggerIsUIURL(s.URL) {
		if s.LastETag != "" {
			req.Header.Set("If-None-Match", s.LastETag)
		}
		if s.LastModified != "" {
			req.Header.Set("If-Modified-Since", s.LastModified)
		}
	}
	if s.AuthMode == "BASIC" {
		pw, e := a.decryptSecret(s.EncPassword)
		if e != nil {
			return fail(errors.New("رمز اتصال نیازمند تنظیم مجدد است"), 0)
		}
		req.SetBasicAuth(s.Username, pw)
	}
	if s.AuthMode == "BEARER" {
		tok, e := a.decryptSecret(s.EncToken)
		if e != nil {
			return fail(errors.New("توکن نیازمند تنظیم مجدد است"), 0)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	// A single URL may be bound to several teams. Reuse only successful
	// snapshots from the same HTTPS URL, credentials, and TLS configuration
	// within one short sync burst. This avoids redundant downloads while
	// keeping each team's version history and notifications independent.
	cacheKey := swaggerSharedCacheKey(s)
	var resp *http.Response
	sharedCacheHit := false
	if c, ok := a.swaggerSharedCache[cacheKey]; ok && !s.Unavailable && c.SourceID != s.ID && time.Since(c.At) < 8*time.Second {
		sharedCacheHit = true
		resp = &http.Response{StatusCode: http.StatusOK, Header: c.Headers.Clone(), Body: io.NopCloser(bytes.NewReader(c.Data))}
	} else {
		resp, err = client.Do(req)
		if err != nil {
			return fail(fmt.Errorf("اتصال Swagger: %w", err), 0)
		}
	}
	defer func() {
		if resp != nil {
			resp.Body.Close()
		}
	}()
	// Swagger UI serves HTML rather than the machine-readable API contract.
	// Discover a single group automatically; with multiple groups require an
	// explicit selection so no contract silently wins over another.
	if resp.StatusCode == http.StatusOK && (swaggerIsUIURL(s.URL) || strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/html")) {
		resp.Body.Close()
		groups, discoveryErr := a.swaggerDiscoverDocumentGroups(client, s)
		if discoveryErr != nil {
			return fail(discoveryErr, 200)
		}
		if len(groups) == 0 {
			return fail(errors.New("سوئگر OpenAPI در Swagger UI شناسایی نشد؛ از کشف گروه‌ها یا URL مستقیم JSON استفاده کنید"), 200)
		}
		if len(groups) > 1 {
			return fail(fmt.Errorf("Swagger UI دارای %d گروه است؛ از «کشف گروه‌ها» هر گروه را جداگانه اضافه کنید", len(groups)), 200)
		}
		foundURL := groups[0].URL
		// The document request is distinct from the UI page request, and its
		// response is independently validated below.
		newReq, err := http.NewRequest(http.MethodGet, foundURL, nil)
		if err != nil {
			return fail(err, 0)
		}
		newReq.Header.Set("Accept", "application/json, application/yaml, */*")
		newReq.Header.Set("User-Agent", "PAA-Swagger-Monitor/1.7.10")
		if s.AuthMode == "BASIC" {
			pw, e := a.decryptSecret(s.EncPassword)
			if e != nil {
				return fail(e, 0)
			}
			newReq.SetBasicAuth(s.Username, pw)
		}
		if s.AuthMode == "BEARER" {
			tok, e := a.decryptSecret(s.EncToken)
			if e != nil {
				return fail(e, 0)
			}
			newReq.Header.Set("Authorization", "Bearer "+tok)
		}
		resp, err = client.Do(newReq)
		if err != nil {
			return fail(fmt.Errorf("دریافت گروه Swagger: %w", err), 0)
		}
	}
	checked := time.Now().UTC().Format(time.RFC3339Nano)
	if resp.StatusCode == http.StatusNotModified {
		a.store.mu.Lock()
		notify := false
		for i := range a.store.state.SwaggerMonitorSources {
			if a.store.state.SwaggerMonitorSources[i].ID == id && !a.store.state.SwaggerMonitorSources[i].Archived {
				v := &a.store.state.SwaggerMonitorSources[i]
				v.LastChecked = checked
				v.LastError = ""
				v.LastHTTPStatus = 304
				v.ConsecutiveFailures = 0
				v.NextCheck = time.Now().Add(time.Duration(v.IntervalSeconds) * time.Second).UTC().Format(time.RFC3339Nano)
				notify = a.persistSwaggerRecoveryLocked(v)
			}
		}
		// Per-check status is displayed from memory; the individual check is
		// written to the audit history without rewriting the SQLite snapshot.
		a.store.mu.Unlock()
		if notify {
			a.swaggerMonitorSignal()
		}
		a.swaggerMonitorAudit(s, "UNCHANGED", 304, 0, "")
		return map[string]any{"status": "UNCHANGED", "httpStatus": 304}, nil
	}
	if resp.StatusCode != 200 {
		return fail(fmt.Errorf("Swagger HTTP %d", resp.StatusCode), resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20+1))
	if err != nil {
		return fail(err, 200)
	}
	if len(raw) > 20<<20 {
		return fail(errors.New("Swagger بیش از ۲۰ مگابایت است"), 200)
	}
	if !json.Valid(raw) {
		return fail(errors.New("پاسخ JSON معتبر نیست؛ شاید صفحه SSO باشد"), 200)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fail(err, 200)
	}
	if doc["paths"] == nil || (doc["openapi"] == nil && doc["swagger"] == nil) {
		return fail(errors.New("پاسخ دریافت‌شده OpenAPI/Swagger نیست"), 200)
	}
	if a.swaggerSharedCache == nil {
		a.swaggerSharedCache = map[string]swaggerCachedDocument{}
	}
	if !sharedCacheHit {
		a.swaggerSharedCache[cacheKey] = swaggerCachedDocument{Data: append([]byte(nil), raw...), Headers: resp.Header.Clone(), At: time.Now(), SourceID: s.ID}
	}
	canonical, _ := json.Marshal(doc)
	checksum := sha256.Sum256(canonical)
	hash := hex.EncodeToString(checksum[:])
	if hash == s.LastChecksum {
		a.store.mu.Lock()
		notify := false
		for i := range a.store.state.SwaggerMonitorSources {
			if a.store.state.SwaggerMonitorSources[i].ID == id && !a.store.state.SwaggerMonitorSources[i].Archived {
				v := &a.store.state.SwaggerMonitorSources[i]
				v.LastChecked = checked
				v.LastError = ""
				v.LastHTTPStatus = 200
				v.LastETag = resp.Header.Get("ETag")
				v.LastModified = resp.Header.Get("Last-Modified")
				v.ConsecutiveFailures = 0
				v.NextCheck = time.Now().Add(time.Duration(v.IntervalSeconds) * time.Second).UTC().Format(time.RFC3339Nano)
				notify = a.persistSwaggerRecoveryLocked(v)
			}
		}
		// Per-check status is displayed from memory; the individual check is
		// written to the audit history without rewriting the SQLite snapshot.
		a.store.mu.Unlock()
		if notify {
			a.swaggerMonitorSignal()
		}
		a.swaggerMonitorAudit(s, "UNCHANGED", 200, 0, "")
		return map[string]any{"status": "UNCHANGED", "httpStatus": 200}, nil
	}
	// The remote document has been received. Local storage failures are not outages.
	checkingAvailability = false
	// Verify parser compatibility before ever changing the active contract.
	dir := filepath.Join(a.store.DataDir(), "storage", "swagger-monitor", strconv.Itoa(s.TeamID), strconv.Itoa(s.ID))
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fail(err, 200)
	}
	dest := filepath.Join(dir, hash+".json")
	if err := os.WriteFile(dest, canonical, 0600); err != nil {
		return fail(err, 200)
	}
	snap, err := parseSwaggerFile(dest)
	if err != nil || len(snap.Endpoints) == 0 {
		if err == nil {
			err = errors.New("هیچ سرویس معتبری یافت نشد")
		}
		return fail(fmt.Errorf("Swagger parser: %w", err), 200)
	}
	var previous map[string]any
	comparisonRevision := 0
	if s.LastPath != "" {
		previous = swaggerVerifiedSnapshot(filepath.Dir(dest), s.LastChecksum)
		if previous != nil {
			comparisonRevision = swaggerComparisonRevision
		} else if b, e := os.ReadFile(s.LastPath); e == nil && len(b) <= 20<<20 {
			// Legacy snapshots can still produce a recorded report, but it
			// cannot be treated as a source-verified comparison.
			_ = json.Unmarshal(b, &previous)
		}
	}
	changes, comparisonLimited := diffMonitoredSwagger(previous, doc)
	// The monitor serializes checks itself. Copy state needed for the merge,
	// then leave the store available while opening and parsing the files.
	a.store.mu.RLock()
	sources := append([]SwaggerMonitorSource(nil), a.store.state.SwaggerMonitorSources...)
	teams := append([]Team(nil), a.store.state.Teams...)
	a.store.mu.RUnlock()

	inputs := map[int]map[string]any{}
	for _, other := range sources {
		if other.TeamID != s.TeamID || other.Archived {
			continue
		}
		if other.ID == s.ID {
			inputs[other.ID] = doc
			continue
		}
		if other.LastPath == "" {
			continue
		}
		data, readErr := os.ReadFile(other.LastPath)
		if readErr != nil {
			continue
		}
		var previousDoc map[string]any
		if json.Unmarshal(data, &previousDoc) == nil {
			inputs[other.ID] = previousDoc
		}
	}
	combined, mergeErr := combineSwaggerContracts(inputs)
	if mergeErr != nil {
		return fail(mergeErr, 200)
	}
	combinedData, _ := json.Marshal(combined)
	combinedSHA := sha256.Sum256(combinedData)
	combinedHash := hex.EncodeToString(combinedSHA[:])
	mergedDir := filepath.Join(a.store.DataDir(), "storage", "swagger-monitor", strconv.Itoa(s.TeamID))
	combinedPath := filepath.Join(mergedDir, "team-"+combinedHash+".json")
	if err := os.WriteFile(combinedPath, combinedData, 0600); err != nil {
		return fail(err, 200)
	}
	combinedSnapshot, err := parseSwaggerFile(combinedPath)
	if err != nil || len(combinedSnapshot.Endpoints) == 0 {
		return fail(errors.New("نسخه تجمیعی Swagger معتبر نیست و نسخه قبلی حفظ شد"), 200)
	}
	sharedIDs := swaggerSharedTeamIDs(sources, s)
	if previous != nil && len(changes) > 0 && len(sharedIDs) > 1 {
		changes = swaggerAnnotateTeamHints(changes, doc, previous, teams, sharedIDs)
	}

	a.store.mu.Lock()
	var current *SwaggerMonitorSource
	latest := a.store.state.SwaggerMonitorSources
	for i := range latest {
		if latest[i].ID == s.ID {
			current = &latest[i]
			break
		}
	}
	if current == nil || current.Archived || swaggerSharedCacheKey(*current) != cacheKey || current.LastPath != s.LastPath || !sameSwaggerMergeInputs(s.TeamID, sources, latest) {
		a.store.mu.Unlock()
		return nil, errors.New("منابع Swagger هنگام بررسی تغییر کردند؛ دوباره بررسی کنید")
	}

	previousSource := *current
	previousNextID := a.store.state.NextID
	previousEvents := a.store.state.SwaggerMonitorEvents
	previousVersions := a.store.state.Swagger
	previousVersion := current.LastVersionID
	activeVersionID := 0
	var existingCurrent *SwaggerVersion
	maximum := 0
	for i := range a.store.state.Swagger {
		v := &a.store.state.Swagger[i]
		if v.TeamID == s.TeamID {
			if v.VersionNo > maximum {
				maximum = v.VersionNo
			}
			if v.IsCurrent {
				existingCurrent = v
			}
		}
	}
	if existingCurrent != nil && existingCurrent.Checksum == combinedHash {
		activeVersionID = existingCurrent.ID
	} else {
		a.store.state.Swagger = append([]SwaggerVersion(nil), previousVersions...)
		for i := range a.store.state.Swagger {
			if a.store.state.Swagger[i].TeamID == s.TeamID {
				a.store.state.Swagger[i].IsCurrent = false
			}
		}
		v := SwaggerVersion{ID: a.store.nextIDLocked(), TeamID: s.TeamID, VersionNo: maximum + 1, Filename: "team-auto-merged.json", Path: combinedPath, Checksum: combinedHash, OpenAPIVersion: combinedSnapshot.OpenAPIVersion, EndpointCount: len(combinedSnapshot.Endpoints), IsCurrent: true, CreatedAt: checked}
		a.store.state.Swagger = append(a.store.state.Swagger, v)
		activeVersionID = v.ID
	}
	current.LastPath = dest
	current.LastChecksum = hash
	current.LastVersionID = activeVersionID
	current.LastChanged = checked
	current.LastChecked = checked
	current.LastHTTPStatus = 200
	current.LastError = ""
	recovered := current.Unavailable
	if recovered {
		a.appendSwaggerRecoveryLocked(current)
	}
	current.LastETag = resp.Header.Get("ETag")
	current.LastModified = resp.Header.Get("Last-Modified")
	current.ConsecutiveFailures = 0
	current.NextCheck = time.Now().Add(time.Duration(current.IntervalSeconds) * time.Second).UTC().Format(time.RFC3339Nano)
	changeCount := 0
	if previous != nil && (len(changes) > 0 || comparisonLimited) {
		// Shared contracts legitimately trigger one team-specific event for
		// each affected team. Do not fabricate ownership based on vague names.
		attribution := "TEAM_SOURCE"
		if len(sharedIDs) > 1 {
			attribution = "SHARED_SOURCE_REVIEW"
		}
		e := SwaggerMonitorEvent{ID: a.store.nextIDLocked(), TeamID: s.TeamID, SourceID: s.ID, SourceName: s.Name, FromVersionID: previousVersion, ToVersionID: activeVersionID, Changes: changes, FromSourceChecksum: s.LastChecksum, ToSourceChecksum: hash, ComparisonRevision: comparisonRevision, ComparisonLimited: comparisonLimited, CreatedAt: checked, AffectedRuns: affectedRunsForChanges(a.store.state.Runs, a.store.state.Businesses, s.TeamID, changes), SharedTeamIDs: sharedIDs, Attribution: attribution}
		e.indexChangeViews()
		changeCount = e.changeCount()
		a.store.state.SwaggerMonitorEvents = append(a.store.state.SwaggerMonitorEvents, e)
	}
	if saveErr := a.store.saveLocked(); saveErr != nil {
		*current = previousSource
		a.store.state.NextID = previousNextID
		a.store.state.Swagger = previousVersions
		a.store.state.SwaggerMonitorEvents = previousEvents
		a.store.resetSwaggerHistoryCacheLocked()
		a.store.mu.Unlock()
		return fail(saveErr, 200)
	}
	a.store.mu.Unlock()
	if recovered || (previous != nil && (len(changes) > 0 || comparisonLimited)) {
		a.swaggerMonitorSignal()
	}
	a.swaggerMonitorAudit(s, "CREATED", 200, changeCount, "")
	return map[string]any{"status": "CREATED", "changes": changeCount, "endpointCount": len(snap.Endpoints), "activeVersionId": activeVersionID}, nil
}

// Group paths must still match the inputs used for the combined version.
func sameSwaggerMergeInputs(teamID int, before, after []SwaggerMonitorSource) bool {
	paths := func(sources []SwaggerMonitorSource) map[int]string {
		out := make(map[int]string)
		for _, source := range sources {
			if source.TeamID == teamID && !source.Archived {
				out[source.ID] = source.LastPath
			}
		}
		return out
	}
	return maps.Equal(paths(before), paths(after))
}

// The key does not expose the shared password/token and is unique per
// security context. Thus a public Swagger response can never satisfy a
// different authenticated team's request.
type swaggerCachedDocument struct {
	SourceID int
	Data     []byte
	Headers  http.Header
	At       time.Time
}

func swaggerSharedCacheKey(s SwaggerMonitorSource) string {
	identity := strings.Join([]string{s.URL, s.AuthMode, s.Username, s.EncPassword, s.EncToken, s.TLSMode, s.CustomCA}, "\x00")
	sum := sha256.Sum256([]byte(identity))
	return hex.EncodeToString(sum[:])
}
func swaggerSharedTeamIDs(sources []SwaggerMonitorSource, source SwaggerMonitorSource) []int {
	ids := map[int]bool{source.TeamID: true}
	for _, other := range sources {
		if !other.Archived && other.URL == source.URL && other.AuthMode == source.AuthMode && other.TLSMode == source.TLSMode {
			ids[other.TeamID] = true
		}
	}
	out := make([]int, 0, len(ids))
	for id := range ids {
		out = append(out, id)
	}
	sort.Ints(out)
	return out
}

// Assign a *suggested* owner only when a whole team identifier is present
// in this operation's tags, operationId or path. Never treat CMS as a
// substring of CCMS, and never hide an event based on this heuristic.
func swaggerAnnotateTeamHints(changes []SwaggerMonitorFieldChange, current, previous map[string]any, teams []Team, shared []int) []SwaggerMonitorFieldChange {
	currentOps := swaggerOperationMap(current)
	oldOps := swaggerOperationMap(previous)
	allowed := map[int]bool{}
	for _, id := range shared {
		allowed[id] = true
	}
	for i := range changes {
		c := &changes[i]
		op := currentOps[c.Operation]
		if op == nil {
			op = oldOps[c.Operation]
		}
		if op == nil {
			continue
		}
		indicators := c.Operation + " " + fmt.Sprint(op["operationId"]) + " " + fmt.Sprint(op["tags"])
		tokens := strings.FieldsFunc(strings.ToLower(indicators), func(r rune) bool { return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') })
		present := map[string]bool{}
		for _, token := range tokens {
			present[token] = true
		}
		matches := []string{}
		for _, team := range teams {
			if !allowed[team.ID] {
				continue
			}
			name := strings.ToLower(strings.TrimSpace(team.Name))
			// Only compact latin team identifiers are reliable evidence.
			if name != "" && !strings.ContainsAny(name, " -_/\t") && present[name] {
				matches = append(matches, team.TitleFa)
			}
			if len(matches) > 0 && matches[len(matches)-1] == "" {
				matches[len(matches)-1] = team.Name
			}
		}
		if len(matches) == 1 {
			c.TeamHint = matches[0]
			c.TeamHintConfidence = "EXPLICIT_IDENTIFIER"
		}
	}
	return changes
}

// Schedule a fresh comparison against the persisted baseline at startup.
// This is not a login-time SSL change. Each source retains its chosen TLS
// mode and all sources continue syncing regardless of whether a user is online.
func (a *App) swaggerMonitorStartupRecheck() {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	now := time.Now()
	order := 0
	for i := range a.store.state.SwaggerMonitorSources {
		s := &a.store.state.SwaggerMonitorSources[i]
		if s.Archived || !s.Enabled {
			continue
		}
		s.NextCheck = now.Add(time.Duration(order%12) * time.Second).UTC().Format(time.RFC3339Nano)
		order++
	}
}

// An authenticated user opening a new session causes a prompt freshness check
// only for their accessible teams. Existing queued checks can satisfy it.
func (a *App) swaggerMonitorLoginRecheck(userID int, role string) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	now := time.Now()
	order := 0
	for i := range a.store.state.SwaggerMonitorSources {
		s := &a.store.state.SwaggerMonitorSources[i]
		if s.Archived || !s.Enabled || !a.store.hasTeamAccessLocked(userID, role, s.TeamID) {
			continue
		}
		last, _ := time.Parse(time.RFC3339Nano, s.LastChecked)
		if a.swaggerLoginProbes == nil {
			a.swaggerLoginProbes = make(map[int]time.Time)
		}
		if pending := a.swaggerLoginProbes[s.ID]; pending.IsZero() || !last.Before(pending) {
			a.swaggerLoginProbes[s.ID] = now
		}
		when := now.Add(time.Duration(order%12) * time.Second)
		next, err := time.Parse(time.RFC3339Nano, s.NextCheck)
		if err != nil || next.After(when) {
			s.NextCheck = when.UTC().Format(time.RFC3339Nano)
		}
		order++
	}
}

// Choose one due source at a time, oldest first. The per-team interval remains
// authoritative; a source disabled in team settings is never polled.
// A bounded queue prevents a rush of large Swagger documents from competing
// with interactive page rendering when the application restarts.
func swaggerNextDueSource(sources []SwaggerMonitorSource, now time.Time) int {
	chosen := 0
	var oldest time.Time
	for _, s := range sources {
		if s.Archived || !s.Enabled {
			continue
		}
		when, err := time.Parse(time.RFC3339Nano, s.NextCheck)
		if err != nil {
			when = time.Time{} // New source without a schedule: check it once.
		}
		if when.After(now) {
			continue
		}
		if chosen == 0 || when.Before(oldest) || (when.Equal(oldest) && s.ID < chosen) {
			chosen, oldest = s.ID, when
		}
	}
	return chosen
}

func (a *App) swaggerMonitorLoop(ctx context.Context) {
	// Do not restart or block the monitoring loop on user login.
	// 10 seconds of startup grace lets the UI become responsive first.
	readyAt := time.Now().Add(10 * time.Second)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	done := make(chan struct{}, 1)
	running := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-done:
			running = false
		case <-ticker.C:
			if running || time.Now().Before(readyAt) {
				continue
			}
			a.store.mu.RLock()
			dueID := swaggerNextDueSource(a.store.state.SwaggerMonitorSources, time.Now())
			a.store.mu.RUnlock()
			if dueID == 0 {
				continue
			}
			running = true
			go func(id int) {
				// The network client has a bounded timeout. Keep the process
				// alive after errors; individual sources have retry backoff.
				_, _ = a.swaggerMonitorFetch(id)
				select {
				case done <- struct{}{}:
				case <-ctx.Done():
				}
			}(dueID)
		}
	}
}

// Diff operations, parameter schemas, and recursively referenced request/response
// fields. Component reference cycles and huge schemas are bounded.
func swaggerOperationMap(doc map[string]any) map[string]map[string]any {
	ops := map[string]map[string]any{}
	for p, v := range anyMap(doc["paths"]) {
		for m, raw := range anyMap(v) {
			switch strings.ToLower(m) {
			case "get", "post", "put", "delete", "patch", "options", "head", "trace":
				operation := maps.Clone(anyMap(raw))
				parameters, complete := swaggerOperationParameters(doc, anyMap(v)["parameters"], operation["parameters"])
				operation["parameters"] = parameters
				operation["parametersIncomplete"] = !complete || asBool(operation["compareParametersIncomplete"])
				ops[strings.ToUpper(m)+" "+p] = operation
			}
		}
	}
	return ops
}
func flattenSwaggerFields(doc map[string]any, op map[string]any, titles ...map[string]string) map[string]string {
	return flattenSwaggerFieldsBounded(doc, op, newSwaggerFieldCoverage(), titles...)
}

const swaggerWalkBudget = 8000

func flattenSwaggerFieldsBounded(doc map[string]any, op map[string]any, coverage *swaggerFieldCoverage, titles ...map[string]string) map[string]string {
	result := map[string]string{}
	limit := 0
	var visit func(prefix string, node any, required bool, depth int, seen map[string]bool, metadata map[string]any)
	visit = func(prefix string, node any, required bool, depth int, seen map[string]bool, metadata map[string]any) {
		if depth > 12 || limit >= swaggerWalkBudget {
			coverage.bounded = true
			return
		}
		limit++
		v := anyMap(node)
		if len(titles) > 0 {
			if title := swaggerPersianTitle(v); title != "" && titles[0][prefix] == "" {
				titles[0][prefix] = title
			}
		}
		if ref := pstr(v, "$ref"); ref != "" {
			if seen[ref] {
				return
			}
			schema := swaggerLocalReference(doc, ref)
			if len(schema) == 0 {
				coverage.unknown[prefix] = true
				return
			}
			newSeen := maps.Clone(seen)
			newSeen[ref] = true
			visit(prefix, schema, required, depth+1, newSeen, metadata)
			return
		}
		if !swaggerHasSchemaEvidence(v) || (coverage.requestMedia[prefix] && swaggerEmptyRequestObject(v)) {
			coverage.unknown[prefix] = true
			return
		}
		typeName := pstr(v, "type")
		if typeName == "" {
			if len(anyMap(v["properties"])) > 0 {
				typeName = "object"
			} else if v["items"] != nil {
				typeName = "array"
			}
		}
		signature := map[string]any{"type": typeName, "format": v["format"], "required": required, "nullable": v["nullable"], "enum": v["enum"], "default": v["default"], "minimum": v["minimum"], "maximum": v["maximum"], "minLength": v["minLength"], "maxLength": v["maxLength"], "pattern": v["pattern"]}
		maps.Copy(signature, metadata)
		switch typeName {
		case "string", "integer", "number", "boolean":
			delete(signature, "queryExplode")
		}
		b, _ := json.Marshal(signature)
		result[prefix] = string(b)
		reqs := map[string]bool{}
		for _, x := range asSlice(v["required"]) {
			reqs[fmt.Sprint(x)] = true
		}
		props := anyMap(v["properties"])
		for _, k := range slices.Sorted(maps.Keys(props)) {
			if limit >= swaggerWalkBudget {
				coverage.bounded = true
				break
			}
			visit(prefix+"."+k, props[k], reqs[k], depth+1, seen, nil)
		}
		if v["items"] != nil {
			visit(prefix+"[]", v["items"], false, depth+1, seen, nil)
		}
		for j, item := range asSlice(v["allOf"]) {
			visit(fmt.Sprintf("%s/allOf/%d", prefix, j), item, required, depth+1, seen, nil)
		}
		for _, kind := range []string{"oneOf", "anyOf"} {
			items := asSlice(v[kind])
			if len(items) == 0 {
				continue
			}
			coverage.alternatives[prefix] = true
			byID := map[string]any{}
			discriminator := anyMap(v["discriminator"])
			for _, item := range items {
				if limit >= swaggerWalkBudget {
					coverage.bounded = true
					break
				}
				limit++
				id := swaggerScenarioID(doc, discriminator, item)
				if id == "" {
					coverage.unknownScenario = true
					continue
				}
				if _, duplicate := byID[id]; duplicate {
					byID[id] = nil
					coverage.unknownScenario = true
					continue
				}
				byID[id] = item
			}
			for _, id := range slices.Sorted(maps.Keys(byID)) {
				if item := byID[id]; item != nil {
					branch := prefix + "/" + kind + "/" + strings.ReplaceAll(url.PathEscape(id), ".", "%2E")
					coverage.branches[branch] = true
					visit(branch, item, required, depth+1, seen, nil)
				}
			}
		}
	}
	if op["parametersIncomplete"] == true {
		for _, location := range []string{"path", "query", "header", "cookie"} {
			coverage.unknown["request/"+location] = true
		}
	}
	for _, v := range asSlice(op["parameters"]) {
		pm := anyMap(v)
		location, name := pstr(pm, "in"), pstr(pm, "name")
		if location == "header" {
			name = strings.ToLower(name)
		}
		base := "request/" + location + "/" + name
		if len(titles) > 0 {
			if title := swaggerPersianTitle(pm); title != "" {
				titles[0][base] = title
			}
		}
		schema := pm["schema"]
		var metadata map[string]any
		if location == "query" {
			schema, metadata = swaggerQueryEncoding(pm)
		}
		visit(base, schema, pm["required"] == true, 0, map[string]bool{}, metadata)
	}
	body := swaggerResolveObject(doc, op["requestBody"])
	requestMedia := anyMap(body["content"])
	if len(requestMedia) == 0 {
		coverage.unknown["request/body"] = true
	}
	for _, media := range slices.Sorted(maps.Keys(requestMedia)) {
		prefix := "request/body/" + media
		coverage.requestMedia[prefix] = true
		visit(prefix, anyMap(requestMedia[media])["schema"], body["required"] == true, 0, map[string]bool{}, nil)
	}
	responses := anyMap(op["responses"])
	for _, status := range slices.Sorted(maps.Keys(responses)) {
		response := swaggerResolveObject(doc, responses[status])
		if len(response) == 0 {
			coverage.unknown["response/"+status] = true
			continue
		}
		content := anyMap(response["content"])
		for _, media := range slices.Sorted(maps.Keys(content)) {
			visit("response/"+status+"/"+media, anyMap(content[media])["schema"], false, 0, map[string]bool{}, nil)
		}
	}
	return result
}
func diffSwaggerDocuments(before, after map[string]any, limited ...*bool) []SwaggerMonitorFieldChange {
	if before == nil {
		return []SwaggerMonitorFieldChange{}
	}
	oldOps, newOps := swaggerOperationMap(before), swaggerOperationMap(after)
	all := map[string]bool{}
	for k := range oldOps {
		all[k] = true
	}
	for k := range newOps {
		all[k] = true
	}
	changes := []SwaggerMonitorFieldChange{}
	keys := make([]string, 0, len(all))
	for k := range all {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, op := range keys {
		old, hadOld := oldOps[op]
		new, hadNew := newOps[op]
		if !hadOld {
			changes = append(changes, SwaggerMonitorFieldChange{Operation: op, Kind: "OPERATION_ADDED"})
			continue
		}
		if !hadNew {
			changes = append(changes, SwaggerMonitorFieldChange{Operation: op, Kind: "OPERATION_REMOVED", Breaking: true})
			continue
		}
		rows, incomplete := diffSwaggerOperation(before, after, op, old, new)
		if len(limited) > 0 && incomplete {
			*limited[0] = true
		}
		changes = append(changes, rows...)
	}
	return changes
}

func affectedRunsForChanges(runs []AnalysisRun, businesses []BusinessNode, teamID int, changes []SwaggerMonitorFieldChange) []SwaggerMonitorAffectedRun {
	affected := []SwaggerMonitorAffectedRun{}
	ops := map[string]bool{}
	for _, c := range changes {
		ops[c.Operation] = true
	}
	for _, r := range runs {
		if r.TeamID != teamID || r.Archived || r.Analysis == nil {
			continue
		}
		used := relevantServiceKeys(r.Analysis)
		for key := range used {
			if ops[key] {
				affected = append(affected, SwaggerMonitorAffectedRun{RunID: r.ID, Title: preferredRunDocumentTitle(r, businesses), Service: key, Confidence: "DIRECT"})
				break
			}
		}
	}
	return affected
}

// combineSwaggerContracts assembles the active team contract without silently
// losing Swagger UI groups. All component names are namespaced to avoid
// collision, and every internal component reference is rewritten consistently.
// Conflicting operations (same HTTP method+path but different definitions)
// require review rather than using last-writer-wins.
func combineSwaggerContracts(docs map[int]map[string]any) (map[string]any, error) {
	if len(docs) == 0 {
		return nil, errors.New("هیچ منبع Swagger معتبری موجود نیست")
	}
	ids := make([]int, 0, len(docs))
	for id := range docs {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	if len(ids) == 1 {
		return docs[ids[0]], nil
	}
	result := map[string]any{"openapi": "3.0.1", "info": map[string]any{"title": "PAA Team Swagger Bundle", "version": "1.0.0"}, "paths": map[string]any{}, "components": map[string]any{}}
	paths := result["paths"].(map[string]any)
	components := result["components"].(map[string]any)
	for _, id := range ids {
		src := docs[id]
		if src == nil {
			continue
		}
		raw, _ := json.Marshal(src)
		var copyDoc map[string]any
		if err := json.Unmarshal(raw, &copyDoc); err != nil {
			return nil, err
		}
		prefix := fmt.Sprintf("source%d__", id)
		var rewrite func(any)
		rewrite = func(node any) {
			switch x := node.(type) {
			case map[string]any:
				for k, v := range x {
					if k == "$ref" {
						if ref, ok := v.(string); ok && strings.HasPrefix(ref, "#/components/") {
							parts := strings.SplitN(strings.TrimPrefix(ref, "#/components/"), "/", 2)
							if len(parts) == 2 {
								x[k] = "#/components/" + parts[0] + "/" + prefix + parts[1]
							}
						}
					} else {
						rewrite(v)
					}
				}
			case []any:
				for _, item := range x {
					rewrite(item)
				}
			}
		}
		rewrite(copyDoc)
		for group, values := range anyMap(copyDoc["components"]) {
			dest, exists := components[group].(map[string]any)
			if !exists {
				dest = map[string]any{}
				components[group] = dest
			}
			for name, value := range anyMap(values) {
				dest[prefix+name] = value
			}
		}
		for path, rawPath := range anyMap(copyDoc["paths"]) {
			entry, exists := paths[path].(map[string]any)
			if !exists {
				entry = map[string]any{}
				paths[path] = entry
			}
			for method, spec := range anyMap(rawPath) {
				if method == "parameters" {
					if _, ok := entry[method]; !ok {
						entry[method] = spec
					}
					continue
				}
				if old, ok := entry[method]; ok {
					oldJSON, _ := json.Marshal(old)
					newJSON, _ := json.Marshal(spec)
					if string(oldJSON) != string(newJSON) {
						return nil, fmt.Errorf("تعارض در %s %s بین منابع Swagger؛ سوئگر فعال قبلی حفظ شد", strings.ToUpper(method), path)
					}
				} else {
					entry[method] = spec
				}
			}
		}
	}
	return result, nil
}

func (a *App) swaggerMonitorDownloadEvent(w http.ResponseWriter, r *http.Request, u *User) {
	a.swaggerMonitorDownloadReportV191(w, r, u)
}
func (a *App) swaggerMonitorDownloadVersion(w http.ResponseWriter, r *http.Request, u *User) {
	teamID, _ := strconv.Atoi(r.PathValue("id"))
	id, _ := strconv.Atoi(r.PathValue("version"))
	if !a.userTeamAccess(u, teamID) {
		jsonError(w, 403, "دسترسی ندارید")
		return
	}
	a.store.mu.RLock()
	var file string
	for _, v := range a.store.state.Swagger {
		if v.TeamID == teamID && v.ID == id {
			file = v.Path
			break
		}
	}
	a.store.mu.RUnlock()
	if file == "" {
		jsonError(w, 404, "نسخه یافت نشد")
		return
	}
	b, err := os.ReadFile(file)
	if err != nil {
		jsonError(w, 500, "فایل نسخه در دسترس نیست")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=swagger-version-%d.json", id))
	w.Write(b)
}
func (a *App) swaggerMonitorDownloadSource(w http.ResponseWriter, r *http.Request, u *User) {
	teamID, _ := strconv.Atoi(r.PathValue("id"))
	id, _ := strconv.Atoi(r.PathValue("source"))
	if !a.userTeamAccess(u, teamID) {
		jsonError(w, 403, "دسترسی ندارید")
		return
	}
	a.store.mu.RLock()
	var path string
	for _, s := range a.store.state.SwaggerMonitorSources {
		if s.TeamID == teamID && s.ID == id {
			path = s.LastPath
			break
		}
	}
	a.store.mu.RUnlock()
	if path == "" {
		jsonError(w, 404, "هنوز نسخه معتبری دریافت نشده")
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		jsonError(w, 500, "فایل در دسترس نیست")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=swagger-source-%d.json", id))
	w.Write(b)
}

// A Swagger UI URL can be an HTML shell (springdoc or older Springfox).
// Only absolute same-origin URLs derived from the configured source are fetched.
type swaggerDiscoveredGroup struct{ Name, URL string }

func swaggerIsUIURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	path := strings.ToLower(u.Path)
	return strings.Contains(path, "swagger-ui") || strings.HasSuffix(path, ".html")
}

func swaggerSameOriginRef(base *url.URL, raw string) string {
	ref, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || ref.User != nil || ref.Fragment != "" {
		return ""
	}
	resolved := base.ResolveReference(ref)
	if resolved.Scheme != base.Scheme || !strings.EqualFold(resolved.Host, base.Host) || resolved.User != nil {
		return ""
	}
	return resolved.String()
}

var swaggerInitializerRef = regexp.MustCompile(`(?m)(?:configUrl|url)\s*:\s*["']([^"']+)["']`)

func (a *App) swaggerDiscoverDocumentGroups(client *http.Client, s SwaggerMonitorSource) ([]swaggerDiscoveredGroup, error) {
	base, err := url.Parse(s.URL)
	if err != nil {
		return nil, err
	}
	// For /prefix/swagger-ui/index.html try /prefix/v3/api-docs/swagger-config.
	prefix := strings.Split(base.Path, "/swagger-ui")[0]
	if prefix == base.Path {
		prefix = ""
	}
	candidates := []string{}
	appendCandidate := func(u string) {
		if resolved := swaggerSameOriginRef(base, u); resolved != "" {
			for _, old := range candidates {
				if old == resolved {
					return
				}
			}
			candidates = append(candidates, resolved)
		}
	}
	appendCandidate(prefix + "/v3/api-docs/swagger-config")
	appendCandidate(prefix + "/swagger-resources")
	appendCandidate(prefix + "/v3/api-docs")
	appendCandidate(prefix + "/v2/api-docs")
	// springdoc's initializer can override configUrl or the document url.
	if swaggerIsUIURL(s.URL) {
		initURL := swaggerSameOriginRef(base, prefix+"/swagger-ui/swagger-initializer.js")
		if initURL != "" {
			if req, e := http.NewRequest("GET", initURL, nil); e == nil {
				resp, e := client.Do(req)
				if e == nil {
					raw, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
					resp.Body.Close()
					if resp.StatusCode == 200 {
						for _, m := range swaggerInitializerRef.FindAllStringSubmatch(string(raw), 32) {
							if len(m) > 1 {
								appendCandidate(m[1])
							}
						}
					}
				}
			}
		}
	}
	var groups []swaggerDiscoveredGroup
	seen := map[string]bool{}
	add := func(name, raw string) {
		u := swaggerSameOriginRef(base, raw)
		if u == "" || seen[u] {
			return
		}
		seen[u] = true
		if name == "" {
			name = "پیش‌فرض"
		}
		groups = append(groups, swaggerDiscoveredGroup{Name: name, URL: u})
	}
	for _, target := range candidates {
		req, err := http.NewRequest("GET", target, nil)
		if err != nil {
			continue
		}
		req.Header.Set("Accept", "application/json")
		if s.AuthMode == "BASIC" {
			pw, e := a.decryptSecret(s.EncPassword)
			if e != nil {
				return nil, e
			}
			req.SetBasicAuth(s.Username, pw)
		}
		if s.AuthMode == "BEARER" {
			tok, e := a.decryptSecret(s.EncToken)
			if e != nil {
				return nil, e
			}
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if resp.StatusCode != 200 || readErr != nil {
			continue
		}
		var item any
		if json.Unmarshal(raw, &item) != nil {
			continue
		}
		switch val := item.(type) {
		case []any: // Springfox /swagger-resources
			for _, x := range val {
				o, ok := x.(map[string]any)
				if !ok {
					continue
				}
				location, _ := o["location"].(string)
				name, _ := o["name"].(string)
				add(name, location)
			}
		case map[string]any:
			if val["paths"] != nil && (val["openapi"] != nil || val["swagger"] != nil) {
				add("پیش‌فرض", target)
				continue
			}
			if links, ok := val["urls"].([]any); ok {
				for _, x := range links {
					o, ok := x.(map[string]any)
					if !ok {
						continue
					}
					name, _ := o["name"].(string)
					loc, _ := o["url"].(string)
					add(name, loc)
				}
			}
			if len(groups) == 0 {
				if loc, ok := val["url"].(string); ok {
					add("پیش‌فرض", loc)
				}
			}
		}
		// An explicit list represents the configured groups; no need to probe other
		// generic paths that might add an unrelated default group.
		if len(groups) > 0 {
			return groups, nil
		}
	}
	return groups, nil
}

func (a *App) swaggerMonitorDiscovery(w http.ResponseWriter, r *http.Request, u *User) {
	teamID, _ := strconv.Atoi(r.PathValue("id"))
	id, _ := strconv.Atoi(r.PathValue("source"))
	if !a.userTeamAccess(u, teamID) {
		jsonError(w, 403, "دسترسی ندارید")
		return
	}
	a.store.mu.RLock()
	var s SwaggerMonitorSource
	ok := false
	for _, v := range a.store.state.SwaggerMonitorSources {
		if v.TeamID == teamID && v.ID == id {
			s = v
			ok = true
			break
		}
	}
	a.store.mu.RUnlock()
	if !ok {
		jsonError(w, 404, "منبع پیدا نشد")
		return
	}
	client, err := a.monitorHTTPClient(s)
	if err != nil {
		jsonError(w, 422, swaggerUserError(err.Error(), 0))
		return
	}
	groups, err := a.swaggerDiscoverDocumentGroups(client, s)
	if err != nil {
		jsonError(w, 422, swaggerUserError(err.Error(), 0))
		return
	}
	out := make([]map[string]string, 0, len(groups))
	for _, g := range groups {
		out = append(out, map[string]string{"name": g.Name, "url": g.URL})
	}
	jsonWrite(w, 200, map[string]any{"groups": out, "discoveryURL": s.URL})
}

func (a *App) swaggerMonitorCloneDiscovered(w http.ResponseWriter, r *http.Request, u *User) {
	teamID, _ := strconv.Atoi(r.PathValue("id"))
	sourceID, _ := strconv.Atoi(r.PathValue("source"))
	if !a.userTeamAccess(u, teamID) {
		jsonError(w, 403, "دسترسی ندارید")
		return
	}
	var input struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	}
	if decodeJSON(r, &input) != nil || validSwaggerMonitorURL(input.URL) != nil {
		jsonError(w, 400, "آدرس گروه نامعتبر است")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	var base *SwaggerMonitorSource
	for i := range a.store.state.SwaggerMonitorSources {
		v := &a.store.state.SwaggerMonitorSources[i]
		if v.ID == sourceID && v.TeamID == teamID {
			base = v
			break
		}
	}
	if base == nil {
		jsonError(w, 404, "منبع اصلی وجود ندارد")
		return
	}
	b, err := url.Parse(base.URL)
	if err != nil {
		jsonError(w, 400, "آدرس منبع اصلی نامعتبر است")
		return
	}
	v, _ := url.Parse(input.URL)
	if !strings.EqualFold(b.Host, v.Host) || b.Scheme != v.Scheme {
		jsonError(w, 403, "گروه جدید باید از همان میزبان باشد")
		return
	}
	if u.Role != "ADMIN" {
		allowed := false
		for _, m := range a.store.state.Members {
			if m.TeamID == teamID && m.UserID == u.ID && (m.Role == "OWNER" || m.Role == "ADMIN") {
				allowed = true
			}
		}
		if !allowed {
			jsonError(w, 403, "فقط مدیر تیم اجازه افزودن منبع دارد")
			return
		}
	}
	for _, existing := range a.store.state.SwaggerMonitorSources {
		if existing.TeamID == teamID && existing.URL == input.URL {
			jsonWrite(w, 200, existing.public())
			return
		}
	}
	next := *base
	next.ID = a.store.nextIDLocked()
	next.URL = input.URL
	next.Name = strings.TrimSpace(input.Name)
	next.CreatedAt = nowISO()
	next.LastChecked = ""
	next.LastChanged = ""
	next.LastError = ""
	next.Unavailable = false
	next.LastPath = ""
	next.LastChecksum = ""
	next.LastVersionID = 0
	next.LastETag = ""
	next.LastModified = ""
	next.NextCheck = time.Now().Add(time.Duration(10+next.ID%19) * time.Second).UTC().Format(time.RFC3339Nano)
	a.store.state.SwaggerMonitorSources = append(a.store.state.SwaggerMonitorSources, next)
	_ = a.store.saveLocked()
	jsonWrite(w, 200, next.public())
}

// A secured SSE stream broadcasts only a change signal. Detailed events
// are always obtained through the separately authorized events endpoint.
func (a *App) swaggerMonitorSignal() {
	a.swaggerWatchMu.Lock()
	defer a.swaggerWatchMu.Unlock()
	for ch := range a.swaggerWatchers {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
func (a *App) swaggerMonitorStream(w http.ResponseWriter, r *http.Request, u *User) {
	flush, ok := w.(http.Flusher)
	if !ok {
		jsonError(w, 500, "جریان رویداد پشتیبانی نمی‌شود")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	w.Write([]byte(": connected\n\n"))
	flush.Flush()
	ch := make(chan struct{}, 2)
	a.swaggerWatchMu.Lock()
	if a.swaggerWatchers == nil {
		a.swaggerWatchers = map[chan struct{}]bool{}
	}
	a.swaggerWatchers[ch] = true
	a.swaggerWatchMu.Unlock()
	defer func() { a.swaggerWatchMu.Lock(); delete(a.swaggerWatchers, ch); a.swaggerWatchMu.Unlock() }()
	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ch:
			w.Write([]byte("event: swagger\ndata: updated\n\n"))
			flush.Flush()
		case <-heartbeat.C:
			w.Write([]byte(": ping\n\n"))
			flush.Flush()
		}
	}
}

// Append-only, monthly-rotated check logs preserve unchanged checks and
// failures without rewriting the large state.json on every dashboard read.
// No auth material or document contents are written to this history.
type SwaggerMonitorCheckLog struct {
	TeamID     int    `json:"teamId"`
	SourceID   int    `json:"sourceId"`
	At         string `json:"at"`
	Status     string `json:"status"`
	HTTPStatus int    `json:"httpStatus"`
	Changes    int    `json:"changes"`
	Detail     string `json:"detail,omitempty"`
}

func (a *App) swaggerMonitorAudit(src SwaggerMonitorSource, status string, httpStatus, changes int, detail string) {
	path := filepath.Join(a.store.DataDir(), "logs", "swagger-monitor-checks-"+time.Now().Format("2006-01")+".jsonl")
	_ = os.MkdirAll(filepath.Dir(path), 0700)
	if len(detail) > 280 {
		detail = detail[:280]
	}
	record := SwaggerMonitorCheckLog{TeamID: src.TeamID, SourceID: src.ID, At: nowISO(), Status: status, HTTPStatus: httpStatus, Changes: changes, Detail: detail}
	b, _ := json.Marshal(record)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
	if err != nil {
		return
	}
	defer f.Close()
	f.Write(append(b, '\n'))
}
func (a *App) swaggerMonitorRecentChecks(teamID int) []SwaggerMonitorCheckLog {
	result := []SwaggerMonitorCheckLog{}
	now := time.Now()
	// Look back across six monthly log files, returning up to 100 recent checks.
	for month := 0; month < 6 && len(result) < 100; month++ {
		date := now.AddDate(0, -month, 0).Format("2006-01")
		path := filepath.Join(a.store.DataDir(), "logs", "swagger-monitor-checks-"+date+".jsonl")
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		stat, err := file.Stat()
		if err != nil {
			file.Close()
			continue
		}
		// The final 256KB suffices for the last 100 checks even with many teams;
		// scan from the newest end to avoid loading a month's entire history.
		offset := stat.Size() - 256*1024
		if offset < 0 {
			offset = 0
		}
		file.Seek(offset, io.SeekStart)
		raw, _ := io.ReadAll(io.LimitReader(file, 256*1024))
		file.Close()
		lines := strings.Split(string(raw), "\n")
		for i := len(lines) - 1; i >= 0 && len(result) < 100; i-- {
			var item SwaggerMonitorCheckLog
			if json.Unmarshal([]byte(lines[i]), &item) == nil && item.TeamID == teamID {
				item.Detail = swaggerUserError(item.Detail, item.HTTPStatus)
				result = append(result, item)
			}
		}
	}
	return result
}

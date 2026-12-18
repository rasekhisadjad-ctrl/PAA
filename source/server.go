package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var webFS embed.FS

type App struct {
	assistantInstallRun func() error
	resetMu             sync.Mutex
	resetCodes          map[string]passwordResetCode
	resetLimits         map[string]passwordResetLimit
	resetMailSend       func(context.Context, mailSettings, string, string) error

	meetingBusy           sync.Map
	meetingWorkers        sync.Map
	assistantMu           sync.Mutex
	assistantStartMu      sync.Mutex
	assistantApplyMu      sync.Mutex
	assistantInstallState assistantInstallState
	assistant             *assistantHub
	store                 *Store
	root                  string
	presentationMu        sync.Mutex
	swaggerMonitorMu      sync.Mutex
	swaggerReportMu       sync.Mutex
	swaggerVerifiedReport *SwaggerMonitorEvent
	swaggerSharedCache    map[string]swaggerCachedDocument
	swaggerLoginProbes    map[int]time.Time // guarded by store.mu
	swaggerWatchMu        sync.Mutex
	swaggerWatchers       map[chan struct{}]bool
	swaggerDialOverride   func(context.Context, string, string) (net.Conn, error)
}

var collectionJSONKeys = map[string]bool{"recentRuns": true, "businesses": true, "swaggerVersions": true, "members": true, "sources": true, "runs": true, "reviewItems": true, "services": true, "scenarios": true, "uiFields": true, "businessRules": true, "fieldMappings": true, "dependencies": true, "conflicts": true, "aggregateCandidates": true, "humanDecisions": true, "pages": true, "exports": true, "connections": true, "users": true, "models": true, "constraints": true, "fieldRefs": true, "enums": true, "configs": true, "uiEvidenceImages": true, "parentOf": true, "parentAggregateRefs": true, "options": true, "requestFields": true, "responseFields": true, "values": true, "evidence": true, "comments": true, "transformations": true, "traceability": true, "actions": true, "states": true}

func normalizeCollectionNulls(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			if val == nil && collectionJSONKeys[k] {
				x[k] = []any{}
				continue
			}
			x[k] = normalizeCollectionNulls(val)
		}
	case []any:
		for i := range x {
			x[i] = normalizeCollectionNulls(x[i])
		}
	}
	return v
}
func jsonWrite(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	raw, err := json.Marshal(v)
	if err == nil {
		var g any
		if json.Unmarshal(raw, &g) == nil {
			_ = json.NewEncoder(w).Encode(normalizeCollectionNulls(g))
			return
		}
	}
	_ = json.NewEncoder(w).Encode(v)
}
func jsonError(w http.ResponseWriter, status int, msg string) {
	localizedErrorResponse(w, status, msg)
}
func decodeJSON(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(v)
}

func (a *App) userTeamAccess(user *User, teamID int) bool {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	return a.store.hasTeamAccessLocked(user.ID, user.Role, teamID)
}

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	a.meetingRoutes(mux)
	mux.HandleFunc(developmentMCPPath, a.handleDevelopmentMCP)
	mux.HandleFunc("PUT /api/analysis/{id}/development-share", a.auth(a.handleDevelopmentShare))
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		jsonWrite(w, 200, map[string]any{"status": "ok", "app": "Product Analysis Agent", "version": appVersion, "runtimeMode": "WINDOWS_SELF_CONTAINED"})
	})
	mux.HandleFunc("POST /api/database/legacy-import", a.handleLegacyZIPImport)
	mux.HandleFunc("POST /api/auth/register", a.handleRegister)
	mux.HandleFunc("POST /api/auth/login", a.handleLogin)
	mux.HandleFunc("POST /api/auth/legacy-reset", disabledEmailRecovery)
	mux.HandleFunc("POST /api/auth/local-recovery", disabledEmailRecovery)
	mux.HandleFunc("GET /api/auth/me", a.auth(a.handleMe))
	mux.HandleFunc("GET /api/profile/photo", a.auth(a.handleProfilePhoto))
	mux.HandleFunc("PUT /api/profile/photo", a.auth(a.handleProfilePhoto))
	mux.HandleFunc("DELETE /api/profile/photo", a.auth(a.handleProfilePhoto))
	mux.HandleFunc("POST /api/auth/logout", a.auth(a.handleLogoutV190))
	mux.HandleFunc("GET /api/database/status", a.auth(a.handleDBStatus))
	mux.HandleFunc("GET /api/database/workspaces", a.auth(a.handleDBWorkspaces))
	mux.HandleFunc("POST /api/workspaces/select", a.auth(a.handleWorkspaceSelect))
	mux.HandleFunc("GET /api/workspaces/heartbeat", a.auth(a.handleSessionHeartbeat))
	mux.HandleFunc("POST /api/database/query", a.auth(a.handleDBQuery))
	mux.HandleFunc("GET /api/database/backups", a.auth(a.handleBackups))
	mux.HandleFunc("POST /api/database/workspace-export", a.auth(a.handleScopedBackupExport))
	mux.HandleFunc("POST /api/database/workspace-restore", a.auth(a.handleScopedBackupRestore))
	mux.HandleFunc("PUT /api/database/backup-settings", a.auth(a.handleBackupSettings))
	mux.HandleFunc("POST /api/database/backup-now", a.auth(a.handleBackupCreate))
	mux.HandleFunc("POST /api/database/restore", a.auth(a.handleBackupRestoreUpload))
	mux.HandleFunc("GET /api/database/backups/{name}", a.auth(a.handleBackupDownload))
	mux.HandleFunc("POST /api/database/backups/{name}", a.handleBackupDownloadForm)
	mux.HandleFunc("GET /api/dashboard", a.auth(a.handleDashboard))
	mux.HandleFunc("GET /api/dashboard/runs", a.auth(a.handleDashboardRuns))
	mux.HandleFunc("GET /api/dashboard/businesses", a.auth(a.handleDashboardBusinesses))
	mux.HandleFunc("GET /api/admin/users", a.auth(a.handleAdminUsersList))
	mux.HandleFunc("POST /api/admin/users", a.auth(a.handleAdminUserCreate))
	mux.HandleFunc("PATCH /api/admin/users/{id}", a.auth(a.handleAdminUserUpdate))
	mux.HandleFunc("POST /api/admin/users/{id}/reset-password", a.auth(a.handleAdminUserResetPassword))
	mux.HandleFunc("DELETE /api/admin/users/{id}", a.auth(a.handleAdminUserDelete))
	mux.HandleFunc("GET /api/teams", a.auth(a.handleTeamsList))
	mux.HandleFunc("POST /api/teams", a.auth(a.handleTeamCreate))
	mux.HandleFunc("GET /api/teams/{id}", a.auth(a.handleTeamGet))
	mux.HandleFunc("PATCH /api/teams/{id}", a.auth(a.handleTeamUpdate))
	mux.HandleFunc("DELETE /api/teams/{id}", a.auth(a.handleTeamDelete))
	mux.HandleFunc("POST /api/teams/{id}/businesses", a.auth(a.handleBusinessCreate))
	mux.HandleFunc("PATCH /api/teams/{id}/businesses/{bid}", a.auth(a.handleBusinessUpdate))
	mux.HandleFunc("DELETE /api/teams/{id}/businesses/{bid}", a.auth(a.handleBusinessDelete))
	mux.HandleFunc("POST /api/teams/{id}/swagger", a.auth(a.handleSwaggerUpload))
	mux.HandleFunc("GET /api/teams/{id}/swagger-impact", a.auth(a.handleTeamSwaggerImpact))
	mux.HandleFunc("POST /api/teams/{id}/swagger/{vid}/activate", a.auth(a.handleSwaggerActivate))
	mux.HandleFunc("DELETE /api/teams/{id}/swagger/{vid}", a.auth(a.handleSwaggerDelete))
	mux.HandleFunc("POST /api/teams/{id}/members", a.auth(a.handleMemberAdd))
	mux.HandleFunc("DELETE /api/teams/{id}/members/{mid}", a.auth(a.handleMemberDelete))
	mux.HandleFunc("POST /api/teams/{id}/discover-businesses", a.auth(a.handleTeamAPIDocPreview))
	mux.HandleFunc("POST /api/teams/{id}/apply-discovery", a.auth(a.handleTeamAPIDocApply))
	mux.HandleFunc("GET /api/businesses/{id}", a.auth(a.handleBusinessGet))
	mux.HandleFunc("GET /api/analysis/{id}/test-documents", a.auth(a.handleTestDocuments))
	mux.HandleFunc("POST /api/businesses/{id}/code-zip", a.auth(a.importCodeZIP))
	mux.HandleFunc("POST /api/businesses/{id}/code-files", a.auth(a.importCodeZIP))
	mux.HandleFunc("POST /api/businesses/{id}/analysis-hint", a.auth(a.uploadCombinedHint))
	mux.HandleFunc("POST /api/businesses/{id}/code-folder", a.auth(a.importFolder))
	mux.HandleFunc("GET /api/code/repositories", a.auth(a.codeCatalog))
	mux.HandleFunc("POST /api/businesses/{id}/code-repository", a.auth(a.importRepository))
	mux.HandleFunc("GET /api/businesses/{id}/service-preview", a.auth(a.handleServicePreview))
	mux.HandleFunc("POST /api/businesses/{id}/sources", a.auth(a.handleBusinessSourceUpload))
	mux.HandleFunc("DELETE /api/businesses/{id}/sources/{sid}", a.auth(a.handleBusinessSourceDelete))
	mux.HandleFunc("GET /api/ai/connections", a.auth(a.handleAIConnections))
	mux.HandleFunc("POST /api/ai/independent-review", a.auth(a.handleIndependentReview))
	mux.HandleFunc("POST /api/ai/analysis-tools", a.auth(a.handleAnalysisAITools))
	mux.HandleFunc("GET /api/ai/enterprise/config", a.auth(a.handleEnterpriseConfig))
	mux.HandleFunc("POST /api/ai/compatible", a.auth(a.handleAICompatibleCreate))
	mux.HandleFunc("POST /api/ai/enterprise", a.auth(a.handleEnterpriseSave))
	mux.HandleFunc("POST /api/ai/{id}/test", a.auth(a.handleEnterpriseRetest))
	mux.HandleFunc("POST /api/ai/{id}/availability", a.auth(a.handleAIAvailability))
	mux.HandleFunc("POST /api/ai/{id}/default", a.auth(a.handleAIDefaultSet))
	mux.HandleFunc("POST /api/ai/api-key", a.auth(a.handleAIAPIKey))
	mux.HandleFunc("DELETE /api/ai/{id}", a.auth(a.handleAIDelete))
	mux.HandleFunc("GET /api/ai/{id}/models", a.auth(a.handleAIModels))
	mux.HandleFunc("POST /api/ai/{id}/model", a.auth(a.handleAIModelSet))
	mux.HandleFunc("POST /api/ai/chatgpt/start", a.auth(a.handleChatGPTStart))
	mux.HandleFunc("GET /api/ai/chatgpt/callback", a.handleChatGPTCallback)
	a.assistantRoutes(mux)
	mux.HandleFunc("POST /api/auth/recovery-code", a.handleOfflineRecovery)
	mux.HandleFunc("POST /api/auth/password-reset/request", disabledEmailRecovery)
	mux.HandleFunc("POST /api/auth/password-reset/confirm", disabledEmailRecovery)
	a.swaggerMonitorRoutes(mux)
	mux.HandleFunc("POST /api/swagger-compare", a.auth(a.handleSwaggerCompare))
	mux.HandleFunc("/api/analysis/", a.handleAnalysisDispatch)
	mux.HandleFunc("/", a.serveSPA)
	return mux
}

func (a *App) handleAnalysisDispatch(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/analysis/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 3 && parts[0] == "business" && parts[2] == "run" && r.Method == http.MethodPost {
		u, ok := a.requireUser(w, r)
		if !ok {
			return
		}
		r.SetPathValue("id", parts[1])
		a.handleAnalysisStart(w, r, u)
		return
	}
	if len(parts) >= 1 {
		if _, err := strconv.Atoi(parts[0]); err == nil {
			r.SetPathValue("id", parts[0])
			if len(parts) == 1 && r.Method == http.MethodDelete {
				u, ok := a.requireUser(w, r)
				if !ok {
					return
				}
				a.handleAnalysisArchive(w, r, u)
				return
			}
			if len(parts) >= 2 && parts[1] == "sdd" && r.Method == http.MethodGet && (len(parts) == 2 || (len(parts) == 3 && parts[2] == "download")) {
				u, ok := a.requireUser(w, r)
				if !ok {
					return
				}
				a.handleAnalysisSDD(w, r, u, func() int { n, _ := strconv.Atoi(parts[0]); return n }(), len(parts) == 3)
				return
			}
			if len(parts) == 2 && parts[1] == "swagger-impact" && r.Method == http.MethodGet {
				u, ok := a.requireUser(w, r)
				if !ok {
					return
				}
				a.handleAnalysisSwaggerImpact(w, r, u)
				return
			}
			if len(parts) == 2 && (parts[1] == "pause" || parts[1] == "cancel" || parts[1] == "resume") && r.Method == http.MethodPost {
				u, ok := a.requireUser(w, r)
				if !ok {
					return
				}
				a.handleAnalysisJobControl(w, r, u, parts[1])
				return
			}
			if len(parts) == 2 && parts[1] == "technical-log" && r.Method == http.MethodGet {
				u, ok := a.requireUser(w, r)
				if !ok {
					return
				}
				a.handleAnalysisTechnicalLog(w, r, u)
				return
			}
			if len(parts) == 2 && parts[1] == "retry-ai" && r.Method == http.MethodPost {
				u, ok := a.requireUser(w, r)
				if !ok {
					return
				}
				a.handleAnalysisRetryAI(w, r, u)
				return
			}
			if len(parts) == 1 && r.Method == http.MethodGet {
				u, ok := a.requireUser(w, r)
				if !ok {
					return
				}
				a.handleAnalysisGet(w, r, u)
				return
			}
			if len(parts) == 3 && parts[1] == "review" && r.Method == http.MethodPost {
				u, ok := a.requireUser(w, r)
				if !ok {
					return
				}
				if parts[2] == "bulk" {
					a.handleSourceReviewBulk(w, r, u)
					return
				}
				r.SetPathValue("rid", parts[2])
				a.handleReviewResolve(w, r, u)
				return
			}
			if len(parts) == 4 && parts[1] == "document-export" && r.Method == http.MethodGet {
				r.SetPathValue("seq", parts[2])
				r.SetPathValue("format", parts[3])
				a.handleDocumentExport(w, r)
				return
			}
			if len(parts) == 3 && parts[1] == "aggregates" && r.Method == http.MethodPost {
				u, ok := a.requireUser(w, r)
				if !ok {
					return
				}
				r.SetPathValue("idx", parts[2])
				a.handleAggregateApprove(w, r, u)
				return
			}
			if len(parts) == 2 && parts[1] == "documents-zip" && r.Method == http.MethodGet {
				a.handleAllDocuments(w, r)
				return
			}
			if len(parts) == 2 && parts[1] == "documentation" && r.Method == http.MethodGet {
				u, ok := a.requireUser(w, r)
				if !ok {
					return
				}
				a.handleDocumentationList(w, r, u)
				return
			}
			if len(parts) == 3 && parts[1] == "documentation" && r.Method == http.MethodGet {
				r.SetPathValue("file", parts[2])
				a.handleDocumentationFile(w, r)
				return
			}
			if len(parts) == 3 && parts[1] == "export" && r.Method == http.MethodGet {
				r.SetPathValue("format", parts[2])
				a.handleAnalysisExport(w, r)
				return
			}
		}
	}
	jsonError(w, 404, "Page not found")
}

func (a *App) auth(next func(http.ResponseWriter, *http.Request, *User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := a.requireUser(w, r)
		if !ok {
			return
		}
		next(w, r, u)
	}
}

func (a *App) serveSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		jsonError(w, 404, "Page not found")
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "fonts/Vazirmatn-VariableFont_wght.ttf" {
		font, _ := webFS.ReadFile("web/Vazirmatn.ttf")
		w.Header().Set("Content-Type", "font/ttf")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, r, "Vazirmatn.ttf", time.Time{}, bytes.NewReader(font))
		return
	}
	if name == "" || !strings.Contains(filepath.Base(name), ".") {
		name = "index.html"
	}
	p := "web/" + name
	b, err := webFS.ReadFile(p)
	if err != nil {
		b, _ = webFS.ReadFile("web/index.html")
		name = "index.html"
	}
	ct := mime.TypeByExtension(filepath.Ext(name))
	if ct == "" {
		ct = "text/html; charset=utf-8"
	}
	// The localhost origin is reused across releases. Do not show stale scripts.
	if name == "index.html" || strings.HasSuffix(name, ".js") || strings.HasSuffix(name, ".css") {
		w.Header().Set("Cache-Control", "no-store, max-age=0")
		w.Header().Set("Pragma", "no-cache")
	}
	w.Header().Set("Content-Type", ct)
	_, _ = w.Write(b)
}

func (a *App) handleRegister(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		FirstNameFa string `json:"first_name_fa"`
		LastNameFa  string `json:"last_name_fa"`
	}
	if decodeJSON(r, &in) != nil {
		jsonError(w, 400, "درخواست نامعتبر است")
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	first, last, validName := validatePersianIdentity(in.FirstNameFa, in.LastNameFa)
	if !validName {
		jsonError(w, 422, "نام و نام خانوادگی فارسی معتبر، هر دو الزامی هستند")
		return
	}
	if len(in.Password) < 8 || !strings.Contains(in.Email, "@") {
		jsonError(w, 400, "ایمیل یا رمز عبور معتبر نیست")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	if a.store.userByEmailLocked(in.Email) != nil {
		jsonError(w, 409, "این ایمیل قبلاً ثبت شده است")
		return
	}
	h, salt := hashPasswordV4(in.Password)
	role := "ANALYST"
	if len(a.store.state.Users) == 0 {
		role = "ADMIN"
	}
	u := User{ID: a.store.nextIDLocked(), Email: in.Email, FullName: first + " " + last, FirstNameFa: first, LastNameFa: last, Role: role, PasswordScheme: "PBKDF2", PasswordHash: h, Salt: salt, Active: true, CreatedAt: nowISO()}
	code, digest, err := makeRecoveryCode()
	if err != nil {
		jsonError(w, 500, "صدور کد بازیابی ممکن نیست")
		return
	}
	u.RecoveryCodeDigest = digest
	a.store.state.Users = append(a.store.state.Users, u)
	if err = a.store.saveLocked(); err != nil {
		a.store.state.Users = a.store.state.Users[:len(a.store.state.Users)-1]
		jsonError(w, 500, "حساب ذخیره نشد")
		return
	}
	tok := a.store.createSessionLocked(u.ID)
	w.Header().Set("Cache-Control", "no-store")
	jsonWrite(w, 200, map[string]any{"token": tok, "user": publicUser(u), "recoveryCode": code})
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email             string `json:"email"`
		Password          string `json:"password"`
		RenewRecoveryCode bool   `json:"renewRecoveryCode"`
	}
	if decodeJSON(r, &in) != nil {
		jsonError(w, 400, "درخواست نامعتبر است")
		return
	}
	email := in.Email
	a.store.mu.RLock()
	record := a.store.userByEmailLocked(email)
	var candidate User
	if record != nil {
		candidate = *record
	}
	a.store.mu.RUnlock()
	if record == nil || !candidate.Active {
		jsonError(w, 401, "ایمیل یا رمز عبور نادرست است")
		return
	}

	var ok, upgrade bool
	switch {
	case candidate.PasswordScheme == "PBKDF2" || strings.HasPrefix(candidate.PasswordHash, "pbkdf2$"):
		ok = verifyPasswordV4(in.Password, candidate.PasswordHash)
	case candidate.PasswordScheme == "SCRYPT_V1" || strings.HasPrefix(candidate.PasswordHash, "scrypt$"):
		ok = verifyPasswordScryptV1(in.Password, candidate.PasswordHash)
		upgrade = ok
	default:
		ok = verifyLegacyPassword(in.Password, &candidate)
		upgrade = ok
	}
	if !ok {
		if candidate.PasswordScheme == "LEGACY" || candidate.NeedsPasswordReset {
			jsonWrite(w, 428, map[string]any{"detail": "حساب از نسخه قدیمی منتقل شده و برای حفظ امنیت باید رمز عبور یک‌بار بازنشانی شود.", "code": "LEGACY_PASSWORD_RESET_REQUIRED", "email": candidate.Email})
			return
		}
		jsonError(w, 401, "ایمیل یا رمز عبور نادرست است")
		return
	}
	var hash, salt string
	if upgrade {
		hash, salt = hashPasswordV4(in.Password)
	}

	a.store.mu.Lock()
	u := a.store.userByEmailLocked(email)
	if u == nil || !u.Active || u.ID != candidate.ID || u.PasswordHash != candidate.PasswordHash || u.PasswordScheme != candidate.PasswordScheme || u.Salt != candidate.Salt {
		a.store.mu.Unlock()
		jsonError(w, 401, "ایمیل یا رمز عبور نادرست است")
		return
	}
	if upgrade {
		u.PasswordHash, u.Salt = hash, salt
		u.PasswordScheme, u.NeedsPasswordReset = "PBKDF2", false
	}
	code := ""
	if u.RecoveryCodeDigest == "" || in.RenewRecoveryCode {
		issued, digest, err := makeRecoveryCode()
		if err == nil {
			previous := u.RecoveryCodeDigest
			u.RecoveryCodeDigest = digest
			if a.store.saveLocked() == nil {
				code = issued
			} else {
				u.RecoveryCodeDigest = previous
			}
		}
	}
	a.store.enterpriseDefaultOnLoginLocked(u.ID)
	tok := a.store.createSessionLocked(u.ID)
	public := publicUser(*u)
	userID, role := u.ID, u.Role
	a.store.mu.Unlock()
	a.swaggerMonitorLoginRecheck(userID, role)
	w.Header().Set("Cache-Control", "no-store")
	jsonWrite(w, 200, map[string]any{"token": tok, "user": public, "recoveryCode": code})
}

func (a *App) handleLegacyReset(w http.ResponseWriter, r *http.Request) {
	if os.Getenv("PAA_ALLOW_LEGACY_LOCAL_RESET") != "1" {
		jsonError(w, 410, "برای بازنشانی رمز، کد بازیابی آفلاین لازم است")
		return
	}
	if !loopbackRequest(r) {
		jsonError(w, 403, "بازنشانی حساب قدیمی فقط از همین سیستم مجاز است")
		return
	}
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if decodeJSON(r, &in) != nil || len(in.Password) < 8 {
		jsonError(w, 400, "رمز عبور جدید باید حداقل ۸ کاراکتر باشد")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	u := a.store.userByEmailLocked(in.Email)
	if u == nil || (!u.NeedsPasswordReset && u.PasswordScheme != "LEGACY") {
		jsonError(w, 400, "این حساب نیازمند بازیابی نسخه قدیمی نیست")
		return
	}
	h, salt := hashPasswordV4(in.Password)
	u.PasswordHash = h
	u.Salt = salt
	u.PasswordScheme = "PBKDF2"
	u.NeedsPasswordReset = false
	tok := a.store.createSessionLocked(u.ID)
	_ = a.store.saveLocked()
	jsonWrite(w, 200, map[string]any{"token": tok, "user": publicUser(*u), "message": "رمز عبور حساب قدیمی با موفقیت بازنشانی شد"})
}

func (a *App) handleLocalRecovery(w http.ResponseWriter, r *http.Request) {
	if os.Getenv("PAA_ALLOW_LEGACY_LOCAL_RESET") != "1" {
		jsonError(w, 410, "برای بازنشانی رمز، کد بازیابی آفلاین لازم است")
		return
	}
	if !loopbackRequest(r) {
		jsonError(w, 403, "بازیابی محلی فقط از همان سیستم مجاز است")
		return
	}
	var in struct {
		Email       string `json:"email"`
		NewPassword string `json:"new_password"`
	}
	if decodeJSON(r, &in) != nil || len(strings.TrimSpace(in.NewPassword)) < 8 {
		jsonError(w, 400, "ایمیل و رمز جدید حداقل ۸ کاراکتری لازم است")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	u := a.store.userByEmailLocked(strings.ToLower(strings.TrimSpace(in.Email)))
	if u == nil {
		jsonError(w, 404, "کاربری با این ایمیل در داده محلی پیدا نشد")
		return
	}
	h, salt := hashPasswordV4(in.NewPassword)
	u.PasswordHash = h
	u.Salt = salt
	u.PasswordScheme = "PBKDF2"
	u.NeedsPasswordReset = false
	u.Active = true
	valid := a.store.state.Sessions[:0]
	for _, ss := range a.store.state.Sessions {
		if ss.UserID != u.ID {
			valid = append(valid, ss)
		}
	}
	a.store.state.Sessions = valid
	tok := a.store.createSessionLocked(u.ID)
	_ = a.store.saveLocked()
	jsonWrite(w, 200, map[string]any{"token": tok, "user": publicUser(*u), "message": "رمز عبور حساب محلی با موفقیت بازنشانی شد"})
}

func publicUser(u User) map[string]any {
	return publicPersianIdentity(u)
}
func (a *App) handleMe(w http.ResponseWriter, r *http.Request, u *User) {
	jsonWrite(w, 200, publicUser(*u))
}

// Do not count AI transport incidents as business Review conflicts.
func isTechnicalAIIncident(d ReviewDecision, run AnalysisRun) bool {
	return strings.HasPrefix(d.DecisionKey, "DEC-AI-PARTIAL-") ||
		(pstr(run.Analysis, "evidenceStatus") == "PARTIAL_AI" && strings.HasPrefix(d.DecisionKey, "DEC-SEMANTIC-"))
}

func (a *App) handleDashboard(w http.ResponseWriter, r *http.Request, u *User) {
	st := a.store.DashboardSnapshot()
	teamSet := map[int]bool{}
	if u.Role == "ADMIN" {
		for _, t := range st.Teams {
			teamSet[t.ID] = true
		}
	} else {
		for _, m := range st.Members {
			if m.UserID == u.ID {
				teamSet[m.TeamID] = true
			}
		}
	}
	// A selected team workspace represents exactly one team, even for admins.
	// Personal mode keeps the user's eligible team catalogue as before.
	for teamID := range teamSet {
		valid := false
		for _, team := range st.Teams {
			if team.ID == teamID && !team.Archived && (u.WorkspaceMode != "team" || team.ID == u.WorkspaceTeamID) {
				valid = true
				break
			}
		}
		if !valid {
			delete(teamSet, teamID)
		}
	}
	bc := 0
	for _, b := range st.Businesses {
		if teamSet[b.TeamID] && b.Status != "ARCHIVED" {
			bc++
		}
	}
	var runs []AnalysisRun
	for _, x := range st.Runs {
		if teamSet[x.TeamID] && !x.Archived && a.workspaceRunAllowed(u, x) {
			runs = append(runs, x)
		}
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].ID > runs[j].ID })
	open := 0
	for _, d := range st.Reviews {
		if d.Status == "OPEN" {
			for _, rr := range runs {
				if d.RunID == rr.ID && !isTechnicalAIIncident(d, rr) {
					open++
					break
				}
			}
		}
	}
	active := 0
	allRecent := r.URL.Query().Get("allRecent") == "1"
	var recent []map[string]any
	for _, x := range runs {
		if x.Status == "QUEUED" || x.Status == "RUNNING" {
			active++
		}
		if allRecent || len(recent) < 8 {
			recent = append(recent, map[string]any{"title": displayRunTitle(x, st.Businesses), "id": x.ID, "businessId": x.BusinessID, "status": x.Status, "progress": x.Progress, "stage": x.Stage, "createdAt": x.CreatedAt, "startedAt": x.StartedAt, "processingSeconds": x.processingSeconds(), "aiProvider": x.AIProvider, "aiMode": x.AIMode, "aiModel": x.AIModel, "aiLabel": x.AILabel, "aiModelHistory": x.AIModelHistory})
		}
	}
	jsonWrite(w, 200, map[string]any{"teamCount": len(teamSet), "businessCount": bc, "openReviews": open, "activeRuns": active, "recentRuns": recent})
}

func (a *App) handleTeamsList(w http.ResponseWriter, r *http.Request, u *User) {
	a.store.mu.RLock()
	var out []map[string]any
	for _, t := range a.store.state.Teams {
		if t.Archived {
			continue
		}
		if !a.store.hasTeamAccessLocked(u.ID, u.Role, t.ID) || (u.WorkspaceMode == "team" && t.ID != u.WorkspaceTeamID) {
			continue
		}
		bc := 0
		for _, b := range a.store.state.Businesses {
			if b.TeamID == t.ID && b.Status != "ARCHIVED" {
				bc++
			}
		}
		var sw any
		if s := a.store.currentSwaggerLocked(t.ID); s != nil {
			sw = map[string]any{"id": s.ID, "versionNo": s.VersionNo, "filename": s.Filename, "endpointCount": s.EndpointCount, "createdAt": s.CreatedAt}
		}
		out = append(out, map[string]any{"id": t.ID, "name": t.Name, "titleFa": t.TitleFa, "description": t.Description, "businessCount": bc, "swagger": sw})
	}
	a.store.mu.RUnlock()
	jsonWrite(w, 200, out)
}
func (a *App) handleTeamCreate(w http.ResponseWriter, r *http.Request, u *User) {
	var in struct {
		Name        string `json:"name"`
		TitleFa     string `json:"title_fa"`
		Description string `json:"description"`
	}
	if decodeJSON(r, &in) != nil || strings.TrimSpace(in.Name) == "" {
		jsonError(w, 400, "نام فنی تیم الزامی است")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	id := a.store.nextIDLocked()
	t := Team{ID: id, Name: strings.TrimSpace(in.Name), TitleFa: strings.TrimSpace(in.TitleFa), Description: in.Description, CreatedBy: u.ID, CreatedAt: nowISO()}
	a.store.state.Teams = append(a.store.state.Teams, t)
	a.store.state.Members = append(a.store.state.Members, TeamMember{ID: a.store.nextIDLocked(), TeamID: id, UserID: u.ID, Role: "OWNER"})
	_ = a.store.saveLocked()
	jsonWrite(w, 200, map[string]any{"id": t.ID, "name": t.Name, "titleFa": t.TitleFa, "description": t.Description, "createdAt": t.CreatedAt})
}

func (a *App) handleTeamGet(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	t := a.store.teamByIDLocked(id)
	if t == nil || t.Archived || !a.store.hasTeamAccessLocked(u.ID, u.Role, id) {
		jsonError(w, 404, "تیم پیدا نشد")
		return
	}
	var biz []map[string]any
	for _, b := range a.store.state.Businesses {
		if b.TeamID == id && b.Status != "ARCHIVED" {
			biz = append(biz, map[string]any{"id": b.ID, "parentId": b.ParentID, "name": b.Name, "nodeType": b.NodeType, "description": b.Description, "status": b.Status})
		}
	}
	var vers []map[string]any
	for _, v := range a.store.state.Swagger {
		if v.TeamID == id {
			vers = append(vers, map[string]any{"id": v.ID, "versionNo": v.VersionNo, "filename": v.Filename, "checksum": v.Checksum, "openapiVersion": v.OpenAPIVersion, "endpointCount": v.EndpointCount, "isCurrent": v.IsCurrent, "createdAt": v.CreatedAt})
		}
	}
	sort.Slice(vers, func(i, j int) bool {
		ci, _ := vers[i]["isCurrent"].(bool)
		cj, _ := vers[j]["isCurrent"].(bool)
		if ci != cj {
			return ci
		}
		return asInt(vers[i]["versionNo"]) > asInt(vers[j]["versionNo"])
	})
	var mem []map[string]any
	for _, m := range a.store.state.Members {
		if m.TeamID == id {
			if uu := a.store.userByIDLocked(m.UserID); uu != nil {
				mem = append(mem, map[string]any{"userId": uu.ID, "email": uu.Email, "fullName": uu.FullName, "role": m.Role})
			}
		}
	}
	jsonWrite(w, 200, map[string]any{"id": t.ID, "name": t.Name, "titleFa": t.TitleFa, "description": t.Description, "businesses": biz, "swaggerVersions": vers, "members": mem})
}

func (a *App) handleBusinessCreate(w http.ResponseWriter, r *http.Request, u *User) {
	teamID, _ := strconv.Atoi(r.PathValue("id"))
	if !a.userTeamAccess(u, teamID) {
		jsonError(w, 403, "دسترسی ندارید")
		return
	}
	var in struct {
		Name        string `json:"name"`
		NodeType    string `json:"node_type"`
		ParentID    *int   `json:"parent_id"`
		Description string `json:"description"`
	}
	if decodeJSON(r, &in) != nil || strings.TrimSpace(in.Name) == "" {
		jsonError(w, 400, "عنوان بیزنس الزامی است")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	if in.ParentID != nil {
		p := a.store.businessByIDLocked(*in.ParentID)
		if p == nil || p.TeamID != teamID {
			jsonError(w, 400, "والد نامعتبر است")
			return
		}
	}
	nextID := a.store.state.NextID
	b := BusinessNode{ID: a.store.nextIDLocked(), TeamID: teamID, ParentID: in.ParentID, Name: strings.TrimSpace(in.Name), NodeType: strings.ToUpper(in.NodeType), Description: in.Description, Status: "ACTIVE", CreatedBy: u.ID, CreatedAt: nowISO()}
	if b.NodeType == "" {
		b.NodeType = "SUBMENU"
	}
	a.store.state.Businesses = append(a.store.state.Businesses, b)
	if err := a.store.saveLocked(); err != nil {
		a.store.state.Businesses = a.store.state.Businesses[:len(a.store.state.Businesses)-1]
		a.store.state.NextID = nextID
		log.Printf("persist business creation for team %d: %v", teamID, err)
		jsonError(w, http.StatusInternalServerError, "ثبت ساختار بیزنس ناموفق بود. دوباره تلاش کنید.")
		return
	}
	jsonWrite(w, 200, map[string]any{"id": b.ID, "parentId": b.ParentID, "name": b.Name, "nodeType": b.NodeType, "description": b.Description, "status": b.Status})
}
func (a *App) handleBusinessDelete(w http.ResponseWriter, r *http.Request, u *User) {
	teamID, _ := strconv.Atoi(r.PathValue("id"))
	bid, _ := strconv.Atoi(r.PathValue("bid"))
	if !a.userTeamAccess(u, teamID) {
		jsonError(w, 403, "دسترسی ندارید")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	b := a.store.businessByIDLocked(bid)
	if b == nil || b.TeamID != teamID {
		jsonError(w, 404, "بیزنس پیدا نشد")
		return
	}
	toArchive := map[int]bool{bid: true}
	changed := true
	for changed {
		changed = false
		for _, n := range a.store.state.Businesses {
			if n.ParentID != nil && toArchive[*n.ParentID] && !toArchive[n.ID] {
				toArchive[n.ID] = true
				changed = true
			}
		}
	}
	for i := range a.store.state.Businesses {
		if toArchive[a.store.state.Businesses[i].ID] {
			a.store.state.Businesses[i].Status = "ARCHIVED"
		}
	}
	_ = a.store.saveLocked()
	jsonWrite(w, 200, map[string]any{"ok": true, "archivedCount": len(toArchive)})
}

func saveMultipartFile(r *http.Request, dir string) (string, string, string, error) {
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		return "", "", "", err
	}
	f, h, err := r.FormFile("file")
	if err != nil {
		return "", "", "", err
	}
	defer f.Close()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", "", "", err
	}
	safe := filepath.Base(h.Filename)
	path := filepath.Join(dir, fmt.Sprintf("%d_%s", time.Now().UnixNano(), safe))
	out, err := os.Create(path)
	if err != nil {
		return "", "", "", err
	}
	size, err := io.Copy(out, io.LimitReader(f, 64<<20+1))
	closeErr := out.Close()
	if err != nil || closeErr != nil || size > 64<<20 {
		_ = os.Remove(path)
		if err == nil {
			err = closeErr
		}
		if err == nil {
			err = &http.MaxBytesError{Limit: 64 << 20}
		}
		return "", "", "", err
	}
	sum, err := fileSHA256(path)
	return path, safe, sum, err
}

func (a *App) handleSwaggerUpload(w http.ResponseWriter, r *http.Request, u *User) {
	teamID, _ := strconv.Atoi(r.PathValue("id"))
	if !a.userTeamAccess(u, teamID) {
		jsonError(w, 403, "دسترسی ندارید")
		return
	}
	path, name, sum, err := saveMultipartFile(r, filepath.Join(a.store.DataDir(), "storage", "swagger", strconv.Itoa(teamID)))
	if err != nil {
		jsonError(w, 400, "بارگذاری Swagger ناموفق بود: "+err.Error())
		return
	}
	// Normalize only a verified OpenAPI JSON document with trailing browser/UI text.
	// Keep the registered copy parseable for all later analysis and version diff runs.
	sanitized, discarded, preflightErr := swaggerImportPreflight(path)
	if preflightErr != nil {
		_ = os.Remove(path)
		jsonError(w, 400, "فایل Swagger قابل ثبت نیست: "+preflightErr.Error())
		return
	}
	if sanitized {
		sum, err = fileSHA256(path) // Deduplicate by valid contract, not discarded UI text.
		if err != nil {
			_ = os.Remove(path)
			jsonError(w, 500, "محاسبه اثرانگشت Swagger اصلاح‌شده ممکن نشد")
			return
		}
	}
	snap, err := parseSwaggerFile(path)
	if err != nil {
		_ = os.Remove(path)
		jsonError(w, 400, "Swagger قابل تحلیل نیست: "+err.Error())
		return
	}
	if len(snap.Endpoints) == 0 {
		_ = os.Remove(path)
		jsonError(w, 400, "هیچ endpoint در Swagger تشخیص داده نشد؛ نسخه فعال تغییر نکرد. ترجیحاً OpenAPI JSON/YAML بارگذاری شود.")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	for _, v := range a.store.state.Swagger {
		if v.TeamID == teamID && v.Checksum == sum {
			_ = os.Remove(path)
			jsonWrite(w, 200, map[string]any{"status": "UNCHANGED", "version": map[string]any{"id": v.ID, "versionNo": v.VersionNo, "filename": v.Filename, "endpointCount": v.EndpointCount, "isCurrent": v.IsCurrent}, "sanitized": sanitized, "discardedBytes": discarded, "warning": swaggerPDFWarning(snap, sanitized)})
			return
		}
	}
	maxv := 0
	for i := range a.store.state.Swagger {
		if a.store.state.Swagger[i].TeamID == teamID {
			if a.store.state.Swagger[i].VersionNo > maxv {
				maxv = a.store.state.Swagger[i].VersionNo
			}
			a.store.state.Swagger[i].IsCurrent = false
		}
	}
	v := SwaggerVersion{ID: a.store.nextIDLocked(), TeamID: teamID, VersionNo: maxv + 1, Filename: name, Path: path, Checksum: sum, OpenAPIVersion: snap.OpenAPIVersion, EndpointCount: len(snap.Endpoints), IsCurrent: true, UploadedBy: u.ID, CreatedAt: nowISO()}
	a.store.state.Swagger = append(a.store.state.Swagger, v)
	_ = a.store.saveLocked()
	jsonWrite(w, 200, map[string]any{"status": "CREATED", "version": map[string]any{"id": v.ID, "versionNo": v.VersionNo, "filename": v.Filename, "endpointCount": v.EndpointCount, "openapiVersion": v.OpenAPIVersion, "isCurrent": true}, "sanitized": sanitized, "discardedBytes": discarded, "warning": swaggerPDFWarning(snap, sanitized)})
}
func (a *App) handleSwaggerActivate(w http.ResponseWriter, r *http.Request, u *User) {
	teamID, _ := strconv.Atoi(r.PathValue("id"))
	vid, _ := strconv.Atoi(r.PathValue("vid"))
	if !a.userTeamAccess(u, teamID) {
		jsonError(w, 403, "دسترسی ندارید")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	v := a.store.swaggerByIDLocked(vid)
	if v == nil || v.TeamID != teamID {
		jsonError(w, 404, "نسخه پیدا نشد")
		return
	}
	if v.EndpointCount <= 0 && v.Path != "" {
		if snap, err := parseSwaggerFile(v.Path); err == nil {
			v.EndpointCount = len(snap.Endpoints)
			v.OpenAPIVersion = snap.OpenAPIVersion
		}
	}
	if v.EndpointCount <= 0 {
		jsonError(w, 400, "این نسخه Swagger endpoint قابل استفاده ندارد و نمی‌تواند فعال شود")
		return
	}
	for i := range a.store.state.Swagger {
		if a.store.state.Swagger[i].TeamID == teamID {
			a.store.state.Swagger[i].IsCurrent = a.store.state.Swagger[i].ID == vid
		}
	}
	_ = a.store.saveLocked()
	jsonWrite(w, 200, map[string]any{"ok": true})
}
func (a *App) handleMemberAdd(w http.ResponseWriter, r *http.Request, u *User) {
	teamID, _ := strconv.Atoi(r.PathValue("id"))
	if !a.userTeamAccess(u, teamID) {
		jsonError(w, 403, "دسترسی ندارید")
		return
	}
	var in struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	_ = decodeJSON(r, &in)
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	target := a.store.userByEmailLocked(in.Email)
	if target == nil {
		jsonError(w, 404, "کاربر ابتدا باید در سامانه ثبت‌نام کند")
		return
	}
	for i := range a.store.state.Members {
		m := &a.store.state.Members[i]
		if m.TeamID == teamID && m.UserID == target.ID {
			m.Role = in.Role
			_ = a.store.saveLocked()
			jsonWrite(w, 200, map[string]any{"ok": true})
			return
		}
	}
	a.store.state.Members = append(a.store.state.Members, TeamMember{ID: a.store.nextIDLocked(), TeamID: teamID, UserID: target.ID, Role: in.Role})
	_ = a.store.saveLocked()
	jsonWrite(w, 200, map[string]any{"ok": true})
}

func (a *App) handleBusinessGet(w http.ResponseWriter, r *http.Request, u *User) {
	bid, _ := strconv.Atoi(r.PathValue("id"))
	a.store.mu.RLock()

	b := a.store.businessByIDLocked(bid)
	if b == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, b.TeamID) {
		a.store.mu.RUnlock()
		jsonError(w, 404, "بیزنس پیدا نشد")
		return
	}
	t := a.store.teamByIDLocked(b.TeamID)
	var sw any
	if s := a.store.currentSwaggerLocked(b.TeamID); s != nil {
		sw = map[string]any{"id": s.ID, "versionNo": s.VersionNo, "filename": s.Filename, "endpointCount": s.EndpointCount}
	}
	var srcs []map[string]any
	for _, s := range a.store.state.Sources {
		if s.BusinessID == bid {
			srcs = append(srcs, map[string]any{"id": s.ID, "sourceType": s.SourceType, "versionNo": s.VersionNo, "filename": s.Filename, "isCurrent": s.IsCurrent, "createdAt": s.CreatedAt})
		}
	}
	var runs []map[string]any
	for _, rr := range a.store.state.Runs {
		if rr.BusinessID == bid && !rr.Archived {
			runs = append(runs, map[string]any{"id": rr.ID, "status": rr.Status, "progress": rr.Progress, "stage": rr.Stage, "createdAt": rr.CreatedAt, "startedAt": rr.StartedAt, "processingSeconds": rr.processingSeconds(), "completedAt": rr.CompletedAt, "title": displayRunTitle(rr, a.store.state.Businesses),
				"aiProvider": rr.AIProvider, "aiMode": rr.AIMode, "aiModel": rr.AIModel, "aiLabel": rr.AILabel, "aiModelHistory": rr.AIModelHistory})
		}
	}
	sort.Slice(runs, func(i, j int) bool { return asInt(runs[i]["id"]) > asInt(runs[j]["id"]) })
	out := map[string]any{"id": b.ID, "teamId": b.TeamID, "teamName": t.Name, "parentId": b.ParentID, "name": b.Name, "nodeType": b.NodeType, "description": b.Description, "swagger": sw, "sources": srcs, "runs": runs}
	team := b.TeamID
	a.store.mu.RUnlock()
	out["swaggerTargets"] = a.swaggerTeamTargets(r, team)
	jsonWrite(w, 200, out)
}
func (a *App) handleBusinessSourceUpload(w http.ResponseWriter, r *http.Request, u *User) {
	bid, _ := strconv.Atoi(r.PathValue("id"))
	a.store.mu.RLock()
	b := a.store.businessByIDLocked(bid)
	allowed := b != nil && a.store.hasTeamAccessLocked(u.ID, u.Role, b.TeamID)
	a.store.mu.RUnlock()
	if !allowed {
		jsonError(w, 404, "بیزنس پیدا نشد")
		return
	}
	// Bound aggregate input and spill multipart data to disk instead of keeping the batch in RAM.
	r.Body = http.MaxBytesReader(w, r.Body, maxUIEvidenceImages*(maxUIEvidenceBytes+1024)+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		jsonError(w, 400, "بارگذاری منبع ناموفق بود؛ فایل‌ها را بررسی کنید.")
		return
	}
	defer r.MultipartForm.RemoveAll()
	dir := filepath.Join(a.store.DataDir(), "storage", "business", strconv.Itoa(bid))
	typ := strings.ToUpper(r.FormValue("source_type"))
	if typ == "UI_IMAGE" {
		a.saveUIEvidenceBatch(w, u, bid, dir, r.MultipartForm.File["file"])
		return
	}
	if typ == "" {
		typ = "API_DOC"
	}
	path, name, sum, err := saveMultipartFile(r, dir)
	if err != nil {
		jsonError(w, 400, "بارگذاری منبع ناموفق بود: "+err.Error())
		return
	}
	if typ == "BACKEND_CODE" {
		if u.Role == "VIEWER" {
			os.Remove(path)
			jsonError(w, 403, "Access denied")
			return
		}
		index, e := collectCodeIndex(path)
		if e != nil {
			os.Remove(path)
			jsonError(w, 422, "Source archive: "+e.Error())
			return
		}
		if e = os.WriteFile(path, []byte(index), 0600); e != nil {
			os.Remove(path)
			jsonError(w, 500, "Could not save source index")
			return
		}
	}
	if typ == "ANALYSIS_HINT" {
		if u.Role == "VIEWER" {
			os.Remove(path)
			jsonError(w, 403, "Access denied")
			return
		}
		if err := normalizeAnalysisHint(path, name); err != nil {
			os.Remove(path)
			jsonError(w, 422, analysisHintMessage(err, r.FormValue("hint_language") == "en"))
			return
		}
	}
	if typ == "API_DOC" {
		ext := strings.ToLower(filepath.Ext(name))
		allowed := map[string]bool{".docx": true, ".pdf": true, ".rtf": true, ".txt": true, ".html": true, ".htm": true, ".md": true, ".json": true, ".yaml": true, ".yml": true, ".xml": true}
		if !allowed[ext] {
			_ = os.Remove(path)
			jsonError(w, 400, "فرمت مستند باید خوانا باشد (DOCX/PDF/RTF/TXT/HTML/MD/JSON/YAML/XML). فایل رمزگذاری‌شده قابل پردازش نیست.")
			return
		}
		text, perr := extractAPIDocText(path)
		if perr != nil {
			_ = os.Remove(path)
			jsonError(w, 400, "API Doc قابل تحلیل نیست: "+perr.Error())
			return
		}
		if len(strings.TrimSpace(text)) < 40 && !documentHasVisuals(path) {
			_ = os.Remove(path)
			jsonError(w, 400, "API Doc متن قابل تحلیل کافی ندارد؛ فایل DOCX اصلی یا PDF را بارگذاری کنید")
			return
		}
		// A valid business/API document is accepted even if the local deterministic
		// parser cannot see an endpoint URL. During Analysis, the connected AI
		// can discover relevant Team Swagger services semantically.
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	for _, s := range a.store.state.Sources {
		if s.BusinessID == bid && s.SourceType == typ && s.Checksum == sum && (s.IsCurrent || (typ != "ANALYSIS_HINT" && typ != "BACKEND_CODE")) {
			_ = os.Remove(path)
			jsonWrite(w, 200, map[string]any{"status": "UNCHANGED", "sourceId": s.ID})
			return
		}
	}
	original, nextID := append([]BusinessSource(nil), a.store.state.Sources...), a.store.state.NextID
	maxv := 0
	for i := range a.store.state.Sources {
		if a.store.state.Sources[i].BusinessID == bid && a.store.state.Sources[i].SourceType == typ {
			if a.store.state.Sources[i].VersionNo > maxv {
				maxv = a.store.state.Sources[i].VersionNo
			}
			a.store.state.Sources[i].IsCurrent = false
		}
	}
	s := BusinessSource{ID: a.store.nextIDLocked(), BusinessID: bid, SourceType: typ, VersionNo: maxv + 1, Filename: name, Path: path, Checksum: sum, IsCurrent: true, UploadedBy: u.ID, CreatedAt: nowISO()}
	a.store.state.Sources = append(a.store.state.Sources, s)
	if err := a.store.saveLocked(); err != nil {
		a.store.state.Sources, a.store.state.NextID = original, nextID
		os.Remove(path)
		jsonError(w, 500, "Could not save source")
		return
	}
	jsonWrite(w, 200, map[string]any{"status": "CREATED", "source": map[string]any{"id": s.ID, "sourceType": s.SourceType, "versionNo": s.VersionNo, "filename": s.Filename, "isCurrent": true}})
}

func publicAI(c AIConnection) map[string]any {
	return map[string]any{"id": c.ID, "provider": c.Provider, "mode": c.Mode, "label": c.Label, "model": c.Model, "accountEmail": c.AccountEmail, "status": c.Status, "disabled": c.Disabled, "isDefault": c.IsDefault, "updatedAt": c.UpdatedAt, "enterpriseThinking": c.EnterpriseThinking, "enterpriseReasoning": c.EnterpriseReasoning, "enterpriseDevModel": c.EnterpriseDevModel, "enterpriseTimeout": c.EnterpriseTimeout, "enterpriseMaxTokens": c.EnterpriseMaxTokens, "enterpriseTemperature": c.EnterpriseTemperature, "enterpriseProfile": c.EnterpriseProfile, "enterpriseStreaming": c.EnterpriseStreaming, "enterpriseDevVerifiedAt": c.EnterpriseDevVerifiedAt, "enterpriseAnalysisVerifiedAt": c.EnterpriseAnalysisVerifiedAt}
}
func (a *App) handleAIConnections(w http.ResponseWriter, r *http.Request, u *User) {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	out := make([]map[string]any, 0)
	for _, c := range a.store.state.AIConnections {
		if c.UserID == u.ID {
			out = append(out, publicAI(c))
		}
	}
	jsonWrite(w, 200, out)
}
func (a *App) handleAIAPIKey(w http.ResponseWriter, r *http.Request, u *User) {
	var in struct {
		APIKey    string `json:"api_key"`
		Label     string `json:"label"`
		Model     string `json:"model"`
		ReplaceID int    `json:"replace_id"`
	}
	if decodeJSON(r, &in) != nil || strings.TrimSpace(in.APIKey) == "" {
		jsonError(w, 400, "API Key الزامی است")
		return
	}
	models, err := listOpenAIModels(strings.TrimSpace(in.APIKey))
	if err != nil {
		jsonError(w, 400, "اتصال OpenAI ناموفق بود: "+err.Error())
		return
	}
	enc, err := a.encryptSecret(strings.TrimSpace(in.APIKey))
	if err != nil {
		jsonError(w, 500, err.Error())
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	for i := range a.store.state.AIConnections {
		if a.store.state.AIConnections[i].UserID == u.ID {
			a.store.state.AIConnections[i].IsDefault = false
		}
	}
	model := in.Model
	if model == "" {
		if len(models) > 0 {
			model = models[0]
		} else {
			model = "gpt-5.6-sol"
		}
	}
	c := AIConnection{ID: a.store.nextIDLocked(), UserID: u.ID, Provider: "OPENAI", Mode: "API_KEY", Label: in.Label, Model: model, EncAccess: enc, Status: "CONNECTED", IsDefault: true, CreatedAt: nowISO(), UpdatedAt: nowISO()}
	if c.Label == "" {
		c.Label = "OpenAI API"
	}
	if in.ReplaceID > 0 {
		if old := a.store.aiByIDLocked(in.ReplaceID); old != nil && old.UserID == u.ID {
			c.ID = old.ID
			c.CreatedAt = old.CreatedAt
			*old = c
			_ = a.store.saveLocked()
			jsonWrite(w, 200, map[string]any{"connection": publicAI(c), "models": models})
			return
		}
	}
	a.store.state.AIConnections = append(a.store.state.AIConnections, c)
	_ = a.store.saveLocked()
	jsonWrite(w, 200, map[string]any{"connection": publicAI(c), "models": models})
}

// A separate connection path for providers implementing OpenAI-compatible
// chat completions. It does not modify the working OpenAI Responses transport.
func (a *App) handleAICompatibleCreate(w http.ResponseWriter, r *http.Request, u *User) {
	var in struct {
		Provider string `json:"provider"`
		APIKey   string `json:"api_key"`
		Model    string `json:"model"`
		Label    string `json:"label"`
	}
	if decodeJSON(r, &in) != nil {
		jsonError(w, 400, "داده اتصال معتبر نیست")
		return
	}
	in.Provider = strings.ToUpper(strings.TrimSpace(in.Provider))
	if supportedCompatibleAI[in.Provider] == "" || strings.TrimSpace(in.APIKey) == "" || strings.TrimSpace(in.Model) == "" {
		jsonError(w, 400, "ارائه‌دهنده، API Key و مدل باید مشخص باشند")
		return
	}
	// Validate credentials; a 401 must not result in a misleading CONNECTED state.
	models, err := listCompatibleModels(in.Provider, strings.TrimSpace(in.APIKey))
	if err != nil {
		jsonError(w, 400, "تأیید اتصال ناموفق بود: "+err.Error())
		return
	}
	_ = models // Models can be manually entered when not enumerated by a provider.
	enc, err := a.encryptSecret(strings.TrimSpace(in.APIKey))
	if err != nil {
		jsonError(w, 500, "ذخیره ایمن اتصال ناموفق بود")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	for i := range a.store.state.AIConnections {
		if a.store.state.AIConnections[i].UserID == u.ID {
			a.store.state.AIConnections[i].IsDefault = false
		}
	}
	label := strings.TrimSpace(in.Label)
	if label == "" {
		label = in.Provider
	}
	c := AIConnection{ID: a.store.nextIDLocked(), UserID: u.ID, Provider: in.Provider, Mode: "COMPATIBLE_API", Label: label, Model: in.Model, EncAccess: enc, Status: "CONNECTED", IsDefault: true, CreatedAt: nowISO(), UpdatedAt: nowISO()}
	a.store.state.AIConnections = append(a.store.state.AIConnections, c)
	if e := a.store.saveLocked(); e != nil {
		jsonError(w, 500, "ذخیره اتصال ناموفق بود")
		return
	}
	jsonWrite(w, 200, map[string]any{"connection": publicAI(c), "models": models})
}
func (a *App) handleAIDelete(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	out := a.store.state.AIConnections[:0]
	found := false
	for _, c := range a.store.state.AIConnections {
		if c.ID == id && c.UserID == u.ID {
			found = true
			continue
		}
		out = append(out, c)
	}
	if !found {
		jsonError(w, 404, "اتصال پیدا نشد")
		return
	}
	a.store.state.AIConnections = out
	_ = a.store.saveLocked()
	jsonWrite(w, 200, map[string]any{"ok": true})
}
func (a *App) handleAIModels(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	a.store.mu.RLock()
	stored := a.store.aiByIDLocked(id)
	if stored == nil || stored.UserID != u.ID {
		a.store.mu.RUnlock()
		jsonError(w, 404, "اتصال پیدا نشد")
		return
	}
	c := *stored
	a.store.mu.RUnlock()
	before := c.EncRefresh
	tok, err := a.connectionTokenLocked(&c)
	if err == nil && c.EncRefresh != before {
		a.store.mu.Lock()
		if current := a.store.aiByIDLocked(id); current != nil && current.UserID == u.ID && current.EncRefresh == before {
			current.EncRefresh, current.EncAccess, current.AccessExpiresAt = c.EncRefresh, c.EncAccess, c.AccessExpiresAt
			_ = a.store.saveLocked()
		}
		a.store.mu.Unlock()
	}
	if err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	models, err := func() ([]string, error) {
		if c.Provider == enterpriseProvider {
			return []string{"assistance-model", "developer-model"}, nil
		}
		if c.Provider != "OPENAI" {
			return listCompatibleModels(c.Provider, tok)
		}
		return listOpenAIModels(tok)
	}()
	if err != nil {
		jsonError(w, 400, "دریافت مدل‌های AI ناموفق بود: "+err.Error())
		return
	}
	if len(models) == 0 {
		jsonError(w, 409, "این اتصال هیچ مدل قابل نمایش برنگرداند. اتصال AI را حذف و دوباره برقرار کنید و مطمئن شوید مجوز استفاده از ChatGPT plan/API فعال است.")
		return
	}
	items := make([]map[string]any, 0, len(models))
	for _, m := range models {
		items = append(items, map[string]any{"id": m, "name": m})
	}
	if h, e := a.assistantHub(); e == nil {
		h.mu.Lock()
		if h.models == nil {
			h.models = map[[2]int]assistantModelCache{}
		}
		h.models[[2]int{u.ID, c.ID}] = assistantModelCache{models: models, expiry: time.Now().Add(30 * time.Minute)}
		h.mu.Unlock()
	}
	jsonWrite(w, 200, items)
}
func (a *App) handleAIModelSet(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	var in struct {
		Model string `json:"model"`
	}
	_ = decodeJSON(r, &in)
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	c := a.store.aiByIDLocked(id)
	if c == nil || c.UserID != u.ID {
		jsonError(w, 404, "اتصال پیدا نشد")
		return
	}
	if c.Provider == enterpriseProvider && !validEnterpriseModel(in.Model) {
		jsonError(w, 400, "شناسه مدل سازمانی در مستند شرکت تعریف نشده است")
		return
	}
	c.Model = in.Model
	c.UpdatedAt = nowISO()
	_ = a.store.saveLocked()
	jsonWrite(w, 200, publicAI(*c))
}
func (a *App) handleChatGPTStart(w http.ResponseWriter, r *http.Request, u *User) {
	var in struct {
		ReplaceID int `json:"replace_id"`
	}
	_ = decodeJSON(r, &in)
	a.store.mu.Lock()
	url, err := a.chatGPTStartLocked(u.ID)
	if err == nil {
		if len(a.store.state.OAuth) > 0 {
			a.store.state.OAuth[len(a.store.state.OAuth)-1].ReplaceConnectionID = in.ReplaceID
		}
		_ = a.store.saveLocked()
	}
	a.store.mu.Unlock()
	if err != nil {
		jsonError(w, 500, err.Error())
		return
	}
	jsonWrite(w, 200, map[string]any{"authUrl": url})
}

func (a *App) handleChatGPTCallback(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")
	issued := r.URL.Query().Get("client_id")
	oauthErr := r.URL.Query().Get("error")
	a.store.mu.Lock()
	idx := -1
	var pending OAuthSession
	for i, s := range a.store.state.OAuth {
		if s.State == state {
			idx = i
			pending = s
			break
		}
	}
	if idx < 0 {
		a.store.mu.Unlock()
		http.Error(w, "OAuth session expired or invalid", 400)
		return
	}
	if oauthErr != "" || code == "" {
		a.store.state.OAuth = append(a.store.state.OAuth[:idx], a.store.state.OAuth[idx+1:]...)
		_ = a.store.saveLocked()
		a.store.mu.Unlock()
		http.Error(w, "ChatGPT connection was not authorized", 400)
		return
	}
	if issued == "" {
		issued = pending.RequestedClientID
	}
	if issued == "dynamic_agent_client" {
		a.store.mu.Unlock()
		http.Error(w, "Registration did not return an issued client ID", 400)
		return
	}
	a.store.mu.Unlock()
	tok, err := exchangeOAuthCode(issued, code, pending.Verifier, pending.RedirectURI)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	idToken := asString(tok["id_token"])
	claims, err := validateIDToken(idToken, issued, pending.Nonce)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	scopes := asString(tok["scope"])
	if !strings.Contains(scopes, "chatgpt.tokens.use.direct") {
		http.Error(w, "ChatGPT plan usage permission was not granted", 400)
		return
	}
	encA, _ := a.encryptSecret(asString(tok["access_token"]))
	encR, _ := a.encryptSecret(asString(tok["refresh_token"]))
	encI, _ := a.encryptSecret(idToken)
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	for i := range a.store.state.AIConnections {
		if a.store.state.AIConnections[i].UserID == pending.UserID {
			a.store.state.AIConnections[i].IsDefault = false
		}
	}
	c := AIConnection{ID: a.store.nextIDLocked(), UserID: pending.UserID, Provider: "OPENAI", Mode: "CHATGPT_OAUTH", Label: "ChatGPT", Model: "gpt-5.6-sol", AccountEmail: asString(claims["email"]), ClientID: issued, EncAccess: encA, EncRefresh: encR, EncIDToken: encI, Scopes: scopes, AccessExpiresAt: time.Now().UTC().Add(time.Duration(asInt(tok["expires_in"])) * time.Second).Format(time.RFC3339), Status: "CONNECTED", IsDefault: true, CreatedAt: nowISO(), UpdatedAt: nowISO()}
	if pending.ReplaceConnectionID > 0 {
		if old := a.store.aiByIDLocked(pending.ReplaceConnectionID); old != nil && old.UserID == pending.UserID {
			c.ID = old.ID
			c.CreatedAt = old.CreatedAt
			*old = c
		} else {
			a.store.state.AIConnections = append(a.store.state.AIConnections, c)
		}
	} else {
		a.store.state.AIConnections = append(a.store.state.AIConnections, c)
	}
	a.store.state.OAuth = append(a.store.state.OAuth[:idx], a.store.state.OAuth[idx+1:]...)
	_ = a.store.saveLocked()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, `<!doctype html><meta charset="utf-8"><link rel="stylesheet" href="/font_core_v194.css"><body style="font-family:var(--app-fa-font);background:#0b1220;color:#fff;display:grid;place-items:center;height:100vh"><div><h2>ChatGPT با موفقیت متصل شد</h2><p>این پنجره را می‌توانید ببندید.</p><script>setTimeout(()=>window.close(),1200)</script></div></body>`)
}

func (a *App) handleAnalysisStart(w http.ResponseWriter, r *http.Request, u *User) {
	bid, _ := strconv.Atoi(r.PathValue("id"))
	a.store.mu.Lock()
	b := a.store.businessByIDLocked(bid)
	if b == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, b.TeamID) {
		a.store.mu.Unlock()
		jsonError(w, 404, "بیزنس پیدا نشد")
		return
	}
	sw := a.store.currentSwaggerLocked(b.TeamID)
	src := a.store.currentSourceLocked(bid, "API_DOC")
	conn := a.store.defaultAILocked(u.ID)
	if sw == nil {
		// A legacy data set may contain Swagger history but no IsCurrent flag.
		a.store.repairSwaggerStateLocked()
		sw = a.store.currentSwaggerLocked(b.TeamID)
	}
	if src == nil {
		a.store.repairSourceStateLocked()
		src = a.store.currentSourceLocked(bid, "API_DOC")
	}
	if conn == nil {
		a.store.repairAIStateLocked()
		conn = a.store.defaultAILocked(u.ID)
	}
	code := a.store.currentSourceLocked(bid, "BACKEND_CODE")
	if sw == nil && src == nil && code == nil {
		a.store.mu.Unlock()
		jsonError(w, 400, "برای تحلیل، حداقل یک Swagger یا API Doc فعال لازم است.")
		return
	}
	if sw != nil && sw.EndpointCount <= 0 && src == nil && code == nil {
		a.store.mu.Unlock()
		jsonError(w, 400, "Swagger فعال صفر endpoint دارد؛ ابتدا Swagger معتبر بارگذاری کنید")
		return
	}
	if conn == nil {
		a.store.mu.Unlock()
		jsonError(w, 400, "هیچ AI Provider فعال نیست. ابتدا در «تنظیمات و هوش مصنوعی» ChatGPT یا OpenAI API را متصل کنید.")
		return
	}
	var selected struct {
		Goal               string `json:"goal"`
		Language           string `json:"language"`
		Priority           string `json:"priority"`
		SelectedServiceKey string `json:"selectedServiceKey"`
		FullDocument       bool   `json:"fullDocument"`
	}
	if r.Body != nil {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&selected); err != nil && err.Error() != "EOF" {
			a.store.mu.Unlock()
			jsonError(w, 400, "ساختار انتخاب سرویس معتبر نیست")
			return
		}
	}
	selectedKey := strings.TrimSpace(selected.SelectedServiceKey)
	selectedTitle := ""
	if src != nil && isDOCX(src.Path) && (selectedKey == "" || strings.HasPrefix(selectedKey, "section:")) {
		ops, _ := inspectLabeledDOCXOperations(src.Path)
		if selectedKey == "" && !selected.FullDocument {
			selectedKey = documentSectionKey(b.Name, ops)
		}
		if strings.HasPrefix(selectedKey, "section:") {
			if scoped := documentSectionOperations(ops, selectedKey); len(scoped) > 0 {
				selectedTitle = scoped[0].Section
			} else {
				a.store.mu.Unlock()
				jsonError(w, 422, "بخش انتخاب‌شده در نسخهٔ فعال مستند وجود ندارد.")
				return
			}
		}
	}
	if src == nil && sw != nil {
		snap, err := parseSwaggerFileMode(sw.Path, true)
		if err != nil {
			a.store.mu.Unlock()
			jsonError(w, 422, "فایل Swagger فعال قابل پردازش نیست.")
			return
		}
		ops := swaggerScopeOperations(snap.Endpoints, selectedKey)
		if len(ops) == 0 {
			a.store.mu.Unlock()
			jsonError(w, 422, "بخش یا سرویس معتبر Swagger را انتخاب کنید.")
			return
		}
		selectedTitle = swaggerOperationTitle(ops[0])
		if swaggerSectionKey(selectedKey) {
			selectedTitle = strings.TrimPrefix(selectedKey, swaggerTagPrefix)
			if selectedKey == swaggerUntaggedKey {
				selectedTitle = "بدون دسته‌بندی"
			}
		}
	}
	if selectedKey != "" && selectedTitle == "" {
		var services []Endpoint
		var err error
		if src != nil {
			services, err = previewSourceServices(src.Path)
		} else if code != nil {
			var data []byte
			data, err = os.ReadFile(code.Path)
			services = codeEndpoints(string(data))
		}

		if err != nil {
			a.store.mu.Unlock()
			jsonError(w, 422, "شناسایی سرویس برای تحلیل انتخابی ممکن نیست: "+err.Error())
			return
		}
		valid := false
		for _, service := range services {
			if serviceKey(service.Method, service.Path) == selectedKey {
				valid = true
				selectedTitle = service.BusinessName
				break
			}
		}
		if !valid {
			a.store.mu.Unlock()
			jsonError(w, 422, "سرویس انتخاب‌شده در نسخه فعال مستند مبدأ وجود ندارد؛ منابع را دوباره بررسی کنید")
			return
		}
	}
	// Preflight active source without creating a failed AnalysisRun. A .DOCX
	// extension does not guarantee an OOXML ZIP (e.g. corporate EPFS).
	if src != nil {
		if e := validateActiveAPIDocSource(src.Path); e != nil {
			a.store.mu.Unlock()
			jsonError(w, 422, "مستند فعال «"+src.Filename+"» قابل تحلیل نیست: "+e.Error()+". لطفاً منبع را در صفحه بیزنس جایگزین کنید؛ تحلیل تازه آغاز نشد.")
			return
		}
	}
	var swaggerID, docID int
	if sw != nil && sw.EndpointCount > 0 {
		swaggerID = sw.ID
	}
	if src != nil {
		docID = src.ID
	}
	codeID := 0
	if code != nil {
		codeID = code.ID
	}
	switch selected.Goal {
	case "", "compare", "current", "target":
	default:
		a.store.mu.Unlock()
		jsonError(w, 400, "Invalid goal")
		return
	}
	switch selected.Priority {
	case "", "auto", "swagger", "doc", "code":
	default:
		a.store.mu.Unlock()
		jsonError(w, 400, "Invalid priority")
		return
	}
	if selected.Priority == "code" && codeID == 0 {
		a.store.mu.Unlock()
		jsonError(w, 422, "ابتدا یک منبع کد ثبت کنید یا اولویت مرجع را تغییر دهید. / Register a code source or choose a different preferred source.")
		return
	}
	hintID := 0
	if hint := a.store.currentSourceLocked(bid, "ANALYSIS_HINT"); hint != nil {
		hintID = hint.ID
	}
	if selected.Language != "en" {
		selected.Language = "fa"
	}
	candidate := AnalysisRun{DocumentLanguage: selected.Language, HintSourceID: hintID, CodeSourceID: codeID, DocumentGoal: selected.Goal, PreferredSource: selected.Priority, SelectedServiceKey: selectedKey, SelectedServiceTitle: selectedTitle,
		TeamID: b.TeamID, BusinessID: bid, UserID: u.ID, WorkspaceMode: u.WorkspaceMode, SwaggerVersionID: swaggerID, APIDocSourceID: docID}
	// Retry or provider switch must remain bound to one run and one document
	// snapshot. A second Start for an unfinished identical scope reuses it.
	if existing := a.store.findMatchingPendingLocked(candidate); existing != nil {
		existingID, existingStatus := existing.ID, existing.Status
		a.store.mu.Unlock()
		jsonWrite(w, 200, map[string]any{"id": existingID, "status": existingStatus, "reused": true, "requiresRecovery": existingStatus == "AI_INTERRUPTED"})
		return
	}
	run := AnalysisRun{DocumentLanguage: selected.Language, HintSourceID: hintID, CodeSourceID: codeID, DocumentGoal: selected.Goal, PreferredSource: selected.Priority, SelectedServiceKey: selectedKey, SelectedServiceTitle: selectedTitle, WorkspaceMode: u.WorkspaceMode,
		ID: a.store.nextIDLocked(), TeamID: b.TeamID, BusinessID: bid, UserID: u.ID,
		SwaggerVersionID: swaggerID, APIDocSourceID: docID, Status: "QUEUED", Progress: 0,
		Stage: "Queued", CreatedAt: nowISO()}
	a.store.pinRunAILocked(&run, conn, "START")
	a.store.state.Runs = append(a.store.state.Runs, run)
	_ = a.store.saveLocked()
	a.store.mu.Unlock()
	go a.runAnalysis(run.ID)
	jsonWrite(w, 200, map[string]any{"id": run.ID, "status": run.Status})
}

// Retry ONLY the failed semantic chunks of a pinned analysis, with the same
// user's own credential. This never approves a review item automatically.
func (a *App) handleAnalysisRetryAI(w http.ResponseWriter, r *http.Request, u *User) {
	if u.Role == "VIEWER" {
		jsonError(w, 403, "کاربر مشاهده‌گر مجاز به ادامه تحلیل نیست")
		return
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	a.store.mu.Lock()
	run := a.store.runByIDLocked(id)
	if run == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID) {
		a.store.mu.Unlock()
		jsonError(w, 404, "تحلیل پیدا نشد")
		return
	}
	if run.UserID != u.ID {
		a.store.mu.Unlock()
		jsonError(w, 403, "ادامه تحلیل فقط با توکن شخصی سازنده همان تحلیل مجاز است")
		return
	}
	var choice struct {
		ConnectionID int `json:"connection_id"`
	}
	if r.Body != nil && r.ContentLength > 0 {
		if err := decodeJSON(r, &choice); err != nil {
			a.store.mu.Unlock()
			jsonError(w, 400, "انتخاب AI جایگزین معتبر نیست")
			return
		}
	}
	oldRecovery := anyMap(run.Analysis["aiRecovery"])
	legacyPartial := pstr(run.Analysis, "evidenceStatus") == "PARTIAL_AI"
	if (run.Status != "AI_INTERRUPTED" && !(run.Status == "NEEDS_REVIEW" && legacyPartial)) || run.Analysis == nil || (!asBool(oldRecovery["retryable"]) && !legacyPartial) {
		a.store.mu.Unlock()
		jsonError(w, 409, "این تحلیل در وضعیت قابل ادامه نیست؛ فقط پاسخ ناقص AI قابل تلاش مجدد است")
		return
	}
	chosenID := run.AIConnectionID
	if choice.ConnectionID > 0 {
		chosenID = choice.ConnectionID
	}
	conn := a.store.aiByIDLocked(chosenID)
	if conn == nil || conn.UserID != u.ID || conn.Disabled || conn.Status != "CONNECTED" {
		a.store.mu.Unlock()
		jsonError(w, 409, "اتصال AI انتخاب‌شده فعال و متعلق به حساب شما نیست")
		return
	}
	if chosenID != run.AIConnectionID && (conn.Provider == enterpriseProvider || conn.Mode == "ENTERPRISE_CHAT") {
		a.store.mu.Unlock()
		jsonError(w, 400, "برای جایگزینی، فقط اتصال فعال غیرسازمانی خودتان مجاز است")
		return
	}
	if conn.Model == "" {
		a.store.mu.Unlock()
		jsonError(w, 409, "ابتدا شناسه مدل اتصال انتخاب‌شده را در تنظیمات تکمیل کنید")
		return
	}
	if conn.Mode != "CHATGPT_OAUTH" && conn.EncAccess == "" {
		a.store.mu.Unlock()
		jsonError(w, 409, "کلید اتصال انتخاب‌شده وجود ندارد؛ اتصال را مجدداً برقرار کنید")
		return
	}
	// Only explicit user choice changes the run's own connection; account defaults stay intact.
	if chosenID != run.AIConnectionID {
		previousID := run.AIConnectionID
		a.store.historicalRunAIAttributionLocked(run)
		a.store.pinRunAILocked(run, conn, "PROVIDER_SWITCH")
		history := asSlice(run.Analysis["aiProviderSwitchHistory"])
		run.Analysis["aiProviderSwitchHistory"] = append(history, map[string]any{"fromConnectionId": previousID, "toConnectionId": chosenID, "at": nowISO()})
	} else {
		// A retry on the SAME connection may use a newly selected model.
		// Snapshot it without generating another analysis record.
		a.store.historicalRunAIAttributionLocked(run)
		a.store.pinRunAILocked(run, conn, "RETRY")
	}
	// The previous output and exact input versions remain attached to this run.
	run.Analysis["aiResumePending"] = true
	run.Status = "QUEUED"
	if run.Progress < 58 {
		run.Progress = 58
	}
	run.Stage = "ادامه مراحل تکمیل‌نشده تحلیل"
	run.Error = ""
	run.CompletedAt = ""
	if err := a.store.saveLocked(); err != nil {
		a.store.mu.Unlock()
		jsonError(w, 500, "ذخیره درخواست ادامه تحلیل انجام نشد")
		return
	}
	a.store.mu.Unlock()
	a.launchRecoveredAnalysis(id)
	jsonWrite(w, 200, map[string]any{"id": id, "status": "QUEUED", "resumed": true, "aiConnectionId": chosenID})
}

// Archive only: the analysis, its reviews, and files stay in state for auditability.
func (a *App) handleAnalysisArchive(w http.ResponseWriter, r *http.Request, u *User) {
	if u.Role == "VIEWER" {
		jsonError(w, 403, "امکان آرشیو برای کاربر مشاهده‌گر وجود ندارد")
		return
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	run := a.store.runByIDLocked(id)
	if run == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID) {
		jsonError(w, 404, "تحلیل پیدا نشد")
		return
	}
	if run.Status == "RUNNING" || run.Status == "QUEUED" {
		jsonError(w, 409, "آرشیو تحلیل در حال اجرا مجاز نیست")
		return
	}
	run.Archived = true
	if err := a.store.saveLocked(); err != nil {
		jsonError(w, 500, "ذخیره وضعیت آرشیو انجام نشد")
		return
	}
	jsonWrite(w, 200, map[string]any{"ok": true, "archived": true, "id": id})
}
func (a *App) handleAnalysisGet(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	// Keep progress polling read-only. The full view can recover legacy enum evidence.
	a.store.mu.RLock()
	run := a.store.runByIDLocked(id)
	if run == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID) {
		a.store.mu.RUnlock()
		jsonError(w, 404, "تحلیل پیدا نشد")
		return
	}
	docTitle := run.SelectedServiceTitle
	if docTitle == "" {
		if b := a.store.businessByIDLocked(run.BusinessID); b != nil {
			docTitle = b.Name
		}
	}
	if docTitle == "" {
		if sc := a.store.sourceByIDLocked(run.APIDocSourceID); sc != nil {
			docTitle = strings.TrimSuffix(sc.Filename, filepath.Ext(sc.Filename))
		}
	}
	if docTitle == "" {
		if b := a.store.businessByIDLocked(run.BusinessID); b != nil {
			docTitle = b.Name
		}
	}
	if r.URL.Query().Get("view") == "progress" {
		out := map[string]any{
			"id": run.ID, "documentTitle": docTitle, "status": run.Status, "progress": run.Progress, "stage": run.Stage, "startedAt": run.StartedAt, "processingSeconds": run.processingSeconds(),
			"teamId": run.TeamID, "businessId": run.BusinessID, "selectedServiceKey": run.SelectedServiceKey,
			"apiDocSourceId": run.APIDocSourceID, "swaggerVersionId": run.SwaggerVersionID,
			"stageHistory":      append([]AnalysisStage(nil), run.StageHistory...),
			"aiUsage":           run.AIUsage,
			"aiUsageOperations": append([]TokenUsageOperation(nil), run.AIUsageOperations...),
		}
		a.store.mu.RUnlock()
		jsonWrite(w, 200, out)
		return
	}

	var reviews []map[string]any
	hidden := hiddenExampleConflictIDs(run.Analysis)
	for _, d := range a.store.state.Reviews {
		if d.RunID == id {
			if hiddenExampleReview(d, hidden) || isTechnicalAIIncident(d, *run) {
				continue
			}
			reviews = append(reviews, map[string]any{"id": d.ID, "decisionKey": d.DecisionKey, "category": d.Category, "title": d.Title, "question": d.Question, "context": d.Context, "options": d.Options, "selectedOption": d.SelectedOption, "resolutionComment": d.ResolutionComment, "status": d.Status})
		}
	}
	out := map[string]any{"documentTitle": docTitle, "id": run.ID, "teamId": run.TeamID, "businessId": run.BusinessID, "status": run.Status, "progress": run.Progress, "stage": run.Stage, "error": publicDiagnostic(run.Error), "createdAt": run.CreatedAt, "startedAt": run.StartedAt, "processingSeconds": run.processingSeconds(), "completedAt": run.CompletedAt, "aiUsage": run.AIUsage, "aiUsageOperations": append([]TokenUsageOperation(nil), run.AIUsageOperations...), "selectedServiceKey": run.SelectedServiceKey, "apiDocSourceId": run.APIDocSourceID, "swaggerVersionId": run.SwaggerVersionID, "aiProvider": run.AIProvider, "aiMode": run.AIMode, "aiModel": run.AIModel, "aiLabel": run.AILabel, "aiModelHistory": run.AIModelHistory, "sddStatus": run.SDDStatus, "sddURL": fmt.Sprintf("/api/analysis/%d/sdd", id), "supersededByRunId": run.SupersededByRunID, "stageHistory": run.StageHistory, "analysis": run.Analysis, "review": run.Review, "reviewItems": reviews}
	if a.canManageDevelopmentShare(u, run) {
		key, _ := developmentMCPConfig()
		_, visible := a.developmentMCPRecord(run, nil, key)
		out["developmentShared"] = visible
		out["developmentShareAvailable"] = len(key) > 0 && u.Role != "VIEWER" &&
			!run.Archived && run.SupersededByRunID == 0 && developmentMCPHasDocuments(run)
	}
	team := run.TeamID
	hasScenarios := len(asSlice(run.Analysis["scenarios"])) != 0
	hasAggregateProposals := len(asSlice(run.Analysis["aggregateCandidates"])) != 0
	hasDocumentScope := false
	for _, item := range asSlice(run.Analysis["services"]) {
		if _, ok := anyMap(item)["publishedRequestNames"]; ok {
			hasDocumentScope = true
			break
		}
	}
	var legacyEnumSource string
	if run.Analysis != nil && run.Status != "RUNNING" && run.Status != "QUEUED" &&
		pstr(run.Analysis, "documentationPresentationVersion") != enumPresentationVersion && a.workspaceRunAllowed(u, *run) {
		if src := a.store.sourceByIDLocked(run.APIDocSourceID); src != nil && isDOCX(src.Path) {
			legacyEnumSource = src.Path
		}
	}
	for _, key := range []string{"analysis", "review", "reviewItems", "stageHistory", "aiModelHistory"} {
		data, err := json.Marshal(out[key])
		if err == nil {
			out[key] = json.RawMessage(data)
		} else {
			out[key] = nil
		}
	}
	a.store.mu.RUnlock()
	var display map[string]any
	if raw, ok := out["analysis"].(json.RawMessage); ok && (len(hidden) > 0 || hasScenarios || hasAggregateProposals || hasDocumentScope || legacyEnumSource != "") && json.Unmarshal(raw, &display) == nil && display != nil {
		if len(hidden) > 0 {
			display["conflicts"] = visibleAnalysisConflicts(display)
			summary := anyMap(display["analysisSummary"])
			summary["autoResolvedConflicts"] = summaryFromAnalysis(display)["autoResolvedConflicts"]
			display["analysisSummary"] = summary
		}
		if legacyEnumSource != "" {
			if rows, _, err := inspectSourceDOCX(legacyEnumSource); err == nil {
				reconcileDocumentRequests(display, rows)
			}
			annotateOutputEvidence(display, "", legacyEnumSource)
			applySourceTableRules(display, legacyEnumSource)
			linkDOCXEnumFields(display)
		}
		for _, raw := range asSlice(display["services"]) {
			service := anyMap(raw)
			if _, ok := service["publishedRequestNames"]; ok {
				service["publishedRequestFields"] = documentedInputFields(service)
			}
		}
		groundScenarioTitles(display)
		prepareAggregateCandidates(display)
		out["analysis"] = display
	}
	out["swaggerTargets"] = a.swaggerTeamTargets(r, team)
	jsonWrite(w, 200, out)
}
func (a *App) handleReviewResolve(w http.ResponseWriter, r *http.Request, u *User) {
	a.presentationMu.Lock()
	defer a.presentationMu.Unlock()
	runID, _ := strconv.Atoi(r.PathValue("id"))
	rid, _ := strconv.Atoi(r.PathValue("rid"))
	var in struct {
		Selected string `json:"selected_option"`
		Comment  string `json:"comment"`
		Edited   any    `json:"edited_aggregate"`
	}
	if decodeJSON(r, &in) != nil {
		jsonError(w, 400, "درخواست نظر نهایی معتبر نیست.")
		return
	}
	if isSourceReviewChoice(in.Selected) {
		a.resolveSourceReviews(w, u, runID, []int{rid}, in.Selected, map[string]string{strconv.Itoa(rid): in.Comment})
		return
	}
	if u.Role == "VIEWER" {
		jsonError(w, 403, "برای ثبت نظر نهایی دسترسی ویرایش لازم است.")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	run := a.store.runByIDLocked(runID)
	if run == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID) {
		jsonError(w, 404, "تحلیل پیدا نشد")
		return
	}
	var d *ReviewDecision
	for i := range a.store.state.Reviews {
		if a.store.state.Reviews[i].ID == rid && a.store.state.Reviews[i].RunID == runID {
			d = &a.store.state.Reviews[i]
			break
		}
	}
	if d == nil || hiddenExampleReview(*d, hiddenExampleConflictIDs(run.Analysis)) {
		jsonError(w, 404, "مورد Review پیدا نشد")
		return
	}
	if d.Category == "CONTRACT" {
		jsonError(w, 400, "مبنای نظر نهایی را از Swagger یا API Doc انتخاب کنید.")
		return
	}

	if run.Analysis != nil {
		if d.Category == "ARCHITECTURE" {
			aggs := asSlice(run.Analysis["aggregateCandidates"])
			idx := -1
			if _, present := d.Context["aggregateIndex"]; present {
				idx = asInt(d.Context["aggregateIndex"])
			}
			if idx < 0 || idx >= len(aggs) {
				for i, v := range aggs {
					if pstr(anyMap(v), "name") == d.Title {
						idx = i
						break
					}
				}
			}
			if idx >= 0 && idx < len(aggs) {
				am := anyMap(aggs[idx])
				switch strings.ToUpper(in.Selected) {
				case "APPROVE", "EDIT":
					if singleAnalysisService(run.SelectedServiceKey) {
						jsonError(w, 409, "پیشنهاد تجمیع برای تحلیل تک‌سرویس قابل تأیید نیست.")
						return
					}
					edited, _ := in.Edited.(map[string]any)
					if e := applyAggregateApproval(run.Analysis, idx, edited); e != nil {
						jsonError(w, 409, e.Error())
						return
					}
				case "REJECT":
					am["status"] = "REJECTED"
					aggs[idx] = am
					run.Analysis["aggregateCandidates"] = aggs
				}
			}
		}
	}

	d.SelectedOption = in.Selected
	d.ResolutionComment = in.Comment
	d.Status = "RESOLVED"
	d.ResolvedBy = u.ID
	d.ResolvedAt = nowISO()
	if run.Analysis != nil {
		recordAnalysisRevision(run, "ثبت تصمیم بازبینی تحلیل")
	}
	open := updateAnalysisReviewStatus(run, a.store.state.Reviews)
	_ = a.store.saveLocked()
	analysisCopy := assistantClone(run.Analysis)
	docsDir := run.DocumentationDir
	updatedRun := *run
	updatedRun.Analysis = analysisCopy
	a.store.mu.Unlock()
	updated := false
	var updateWarning string
	if docsDir != "" && analysisCopy != nil {
		if err := refreshOutputDocs(analysisCopy, docsDir, runID); err != nil {
			updateWarning = "تصمیم ذخیره شد ولی بازسازی مستندات انجام نشد: " + err.Error()
		} else {
			updated = true
		}
	} else {
		updateWarning = "تصمیم ثبت شد اما فایل‌های خروجی این تحلیل در دسترس نیستند"
	}
	if docsDir != "" && updatedRun.Analysis != nil {
		files, status, err := sddScopedFiles(updatedRun, open)
		if err == nil {
			err = sddWriteAnalysis(docsDir, files)
		}
		if err != nil {
			updateWarning += "؛ خطا در بازتولید مشخصات Spec Kit: " + err.Error()
		} else {
			updatedRun.SDDStatus = status
		}
	}
	a.store.mu.Lock()
	if latest := a.store.runByIDLocked(runID); latest != nil && updatedRun.SDDStatus != "" {
		latest.SDDStatus = updatedRun.SDDStatus
		_ = a.store.saveLocked()
	}
	jsonWrite(w, 200, map[string]any{"ok": true, "runStatus": run.Status, "documentsUpdated": updated, "warning": updateWarning})
}

func updateAnalysisReviewStatus(run *AnalysisRun, reviews []ReviewDecision) int {
	open := 0
	hidden := hiddenExampleConflictIDs(run.Analysis)
	for _, x := range reviews {
		if x.RunID == run.ID && x.Status == "OPEN" && !hiddenExampleReview(x, hidden) {
			open++
		}
	}
	if run.Analysis != nil {
		sum := anyMap(run.Analysis["analysisSummary"])
		sum["humanDecisionsRequired"] = open
		if open == 0 && run.Status != "AI_INTERRUPTED" {
			if run.Analysis["contractCoverage"] == "PARTIAL_PDF" || (run.Analysis["evidenceStatus"] != nil && run.Analysis["evidenceStatus"] != "") {
				sum["status"] = "APPROVED_WITH_EVIDENCE_LIMITATIONS"
			} else {
				sum["status"] = "APPROVED"
			}
		}
		run.Analysis["analysisSummary"] = sum
	}
	if open == 0 && run.Status != "AI_INTERRUPTED" {
		if run.Analysis != nil && (run.Analysis["contractCoverage"] == "PARTIAL_PDF" || (run.Analysis["evidenceStatus"] != nil && run.Analysis["evidenceStatus"] != "")) {
			run.Status = "PARTIAL"
			run.Stage = "Analysis complete, evidence limitations remain"
		} else {
			run.Status = "COMPLETED"
			run.Stage = "Completed"
		}
		run.Progress = 100
	}
	return open
}

func (a *App) handleDocumentationList(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	a.ensureRunPresentation(id, u)
	a.ensureV160Documentation(id, u)
	a.store.mu.RLock()
	run := a.store.runByIDLocked(id)
	if run == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID) {
		a.store.mu.RUnlock()
		jsonError(w, 404, "تحلیل پیدا نشد")
		return
	}
	dir := run.DocumentationDir
	var titles []string
	for _, v := range asSlice(run.Analysis["services"]) {
		titles = append(titles, pstr(anyMap(v), "businessName", "technicalName"))
	}
	a.store.mu.RUnlock()
	if dir == "" {
		jsonWrite(w, 200, map[string]any{"pages": []any{}})
		return
	}
	entries, _ := os.ReadDir(dir)
	var pages []map[string]any
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".html") {
			title := strings.TrimSuffix(strings.ReplaceAll(e.Name(), "-", " "), ".html")
			if e.Name() == "00-overview.html" {
				title = "خلاصه تحلیل و شاخص‌ها"
			}
			if strings.HasPrefix(e.Name(), "Product_Analysis_Report_") {
				title = "گزارش جامع تحلیل"
			}
			if strings.HasSuffix(e.Name(), "-service.html") && len(e.Name()) >= 2 {
				if n, err := strconv.Atoi(e.Name()[:2]); err == nil && n > 0 && n <= len(titles) {
					title = titles[n-1]
				}
			}
			page := map[string]any{"name": e.Name(), "title": title, "url": fmt.Sprintf("/api/analysis/%d/documentation/%s", id, e.Name())}
			if strings.HasSuffix(e.Name(), "-service.html") && len(e.Name()) >= 2 {
				if n, err := strconv.Atoi(e.Name()[:2]); err == nil && n <= len(titles) {
					page["serviceIndex"] = n
					page["formats"] = []string{"html", "docx", "pdf", "md"}
				}
			}
			pages = append(pages, page)
		}
	}
	if a.ambiguityReportAvailable(id, u) {
		url := fmt.Sprintf("/api/analysis/%d/documentation/%s", id, ambiguityReportFilename)
		pages = append(pages, map[string]any{"name": ambiguityReportFilename, "title": ambiguityReportTitle, "url": url, "downloadUrl": url + "?download=1", "kind": "ambiguities", "formats": []string{"html"}})
	}
	exports := []map[string]any{}
	base := documentationBaseName(id)
	for _, f := range []string{"html", "docx", "pdf", "md"} {
		p := filepath.Join(dir, base+"."+f)
		if st, err := os.Stat(p); err == nil && st.Size() > 0 {
			exports = append(exports, map[string]any{"format": f, "name": filepath.Base(p), "url": fmt.Sprintf("/api/analysis/%d/export/%s", id, f), "size": st.Size()})
		} else if f == "pdf" {
			exports = append(exports, map[string]any{"format": f, "name": base + ".pdf", "url": fmt.Sprintf("/api/analysis/%d/export/pdf", id), "onDemand": true})
		}
	}
	sort.Slice(pages, func(i, j int) bool { return pstr(pages[i], "name") < pstr(pages[j], "name") })
	jsonWrite(w, 200, map[string]any{"pages": pages, "exports": exports, "allDocumentsZip": fmt.Sprintf("/api/analysis/%d/documents-zip", id)})
}
func (a *App) handleDocumentationFile(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	u, ok := a.store.authenticateToken(token)
	if !ok {
		jsonError(w, 401, "Invalid token")
		return
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	if r.PathValue("file") == ambiguityReportFilename {
		a.writeAmbiguityReport(w, r, u, id)
		return
	}
	a.ensureRunPresentation(id, u)
	name := filepath.Base(r.PathValue("file"))
	if name == "00-overview.html" || name == documentationBaseName(id)+".html" || strings.HasSuffix(name, "-service.html") {
		a.ensureV160Documentation(id, u)
	}
	a.store.mu.RLock()
	run := a.store.runByIDLocked(id)
	if run == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID) {
		a.store.mu.RUnlock()
		jsonError(w, 404, "صفحه پیدا نشد")
		return
	}
	p := filepath.Join(run.DocumentationDir, name)
	team := run.TeamID
	services := append([]any(nil), asSlice(run.Analysis["services"])...)
	a.store.mu.RUnlock()
	if strings.EqualFold(filepath.Ext(name), ".html") {
		if !a.enforceWorkspaceRequest(w, r, u) {
			return
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			jsonError(w, 404, "صفحه پیدا نشد")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		query := r.URL.Query()
		query.Del("download")
		view := rewriteServiceDocumentLinks(string(raw), services, query.Encode())
		targets := a.swaggerTeamTargets(r, team)
		if strings.HasSuffix(name, "-service.html") {
			view = styleConfluenceService(view, targets, requestedExportStyle(r))
		} else {
			view = styleReportHTML(view, requestedExportStyle(r), targets)
		}
		_, _ = io.WriteString(w, view)
		return
	}
	http.ServeFile(w, r, p)
}

func (a *App) start(addr string) error {
	srv := &http.Server{Addr: addr, Handler: a.routes(), ReadHeaderTimeout: 15 * time.Second}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if host == "" || (net.ParseIP(host) != nil && !net.ParseIP(host).IsLoopback()) || (host != "localhost" && net.ParseIP(host) == nil) {
		cert, key := os.Getenv("PAA_TLS_CERT"), os.Getenv("PAA_TLS_KEY")
		if cert == "" || key == "" {
			return fmt.Errorf("team hosting requires TLS certificate and key; PAA_BIND=%s", addr)
		}
		return srv.ListenAndServeTLS(cert, key)
	}
	return srv.ListenAndServe()
}

func (a *App) handleAnalysisExport(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	u, ok := a.store.authenticateToken(token)
	if !ok {
		jsonError(w, 401, "Invalid token")
		return
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	a.ensureRunPresentation(id, u)
	a.ensureV160Documentation(id, u)
	format := strings.ToLower(strings.TrimSpace(r.PathValue("format")))
	if format != "html" && format != "docx" && format != "pdf" && format != "md" {
		jsonError(w, 400, "فرمت خروجی پشتیبانی نمی‌شود")
		return
	}
	if r.URL.Query().Has("exportStyle") {
		a.serveStyledAnalysis(w, r, u, id, 0, format)
		return
	}
	a.store.mu.RLock()
	run := a.store.runByIDLocked(id)
	if run == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID) {
		a.store.mu.RUnlock()
		jsonError(w, 404, "تحلیل پیدا نشد")
		return
	}
	dir := run.DocumentationDir
	analysis := run.Analysis
	a.store.mu.RUnlock()
	if dir == "" || analysis == nil {
		jsonError(w, 409, "خروجی تحلیل هنوز آماده نیست")
		return
	}
	base := documentationBaseName(id)
	path := filepath.Join(dir, base+"."+format)
	if format == "pdf" {
		if st, err := os.Stat(path); err != nil || st.Size() < 1000 {
			htmlPath := filepath.Join(dir, base+".html")
			if _, err := os.Stat(htmlPath); err != nil {
				_ = os.WriteFile(htmlPath, []byte(buildFullReportHTML(analysis)), 0644)
			}
			if err := renderPDFWithBrowser(htmlPath, path); err != nil {
				jsonError(w, 500, err.Error())
				return
			}
		}
	}
	if format == "docx" {
		if _, err := os.Stat(path); err != nil {
			if err := writeDOCXReport(path, analysis); err != nil {
				jsonError(w, 500, err.Error())
				return
			}
		}
	}
	if format == "md" {
		if err := writeDeveloperMarkdown(analysis, dir, id); err != nil {
			jsonError(w, 500, err.Error())
			return
		}
	}
	if format == "html" {
		if _, err := os.Stat(path); err != nil {
			if err := os.WriteFile(path, []byte(buildFullReportHTML(analysis)), 0644); err != nil {
				jsonError(w, 500, err.Error())
				return
			}
		}
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(path)))
	switch format {
	case "html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	case "docx":
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	case "pdf":
		w.Header().Set("Content-Type", "application/pdf")
	case "md":
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	}
	http.ServeFile(w, r, path)
}

func requireAdmin(w http.ResponseWriter, u *User) bool {
	if u == nil || strings.ToUpper(u.Role) != "ADMIN" {
		jsonError(w, 403, "این عملیات فقط برای مدیر سامانه مجاز است")
		return false
	}
	return true
}

func (a *App) handleTeamUpdate(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	var in struct {
		Name        string `json:"name"`
		TitleFa     string `json:"title_fa"`
		Description string `json:"description"`
	}
	_ = decodeJSON(r, &in)
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	t := a.store.teamByIDLocked(id)
	if t == nil || t.Archived || !a.store.hasTeamAccessLocked(u.ID, u.Role, id) {
		jsonError(w, 404, "تیم پیدا نشد")
		return
	}
	if strings.TrimSpace(in.Name) != "" {
		t.Name = strings.TrimSpace(in.Name)
	}
	if in.TitleFa != "" {
		t.TitleFa = strings.TrimSpace(in.TitleFa)
	}
	t.Description = in.Description
	_ = a.store.saveLocked()
	jsonWrite(w, 200, t)
}
func (a *App) handleTeamDelete(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	t := a.store.teamByIDLocked(id)
	if t == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, id) {
		jsonError(w, 404, "تیم پیدا نشد")
		return
	}
	t.Archived = true
	for i := range a.store.state.Businesses {
		if a.store.state.Businesses[i].TeamID == id {
			a.store.state.Businesses[i].Status = "ARCHIVED"
		}
	}
	_ = a.store.saveLocked()
	jsonWrite(w, 200, map[string]any{"ok": true})
}
func (a *App) handleBusinessUpdate(w http.ResponseWriter, r *http.Request, u *User) {
	teamID, _ := strconv.Atoi(r.PathValue("id"))
	bid, _ := strconv.Atoi(r.PathValue("bid"))
	var in struct {
		Name        string `json:"name"`
		NodeType    string `json:"node_type"`
		Description string `json:"description"`
		ParentID    *int   `json:"parent_id"`
	}
	_ = decodeJSON(r, &in)
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	if !a.store.hasTeamAccessLocked(u.ID, u.Role, teamID) {
		jsonError(w, 403, "دسترسی کافی نیست")
		return
	}
	var b *BusinessNode
	for i := range a.store.state.Businesses {
		if a.store.state.Businesses[i].ID == bid && a.store.state.Businesses[i].TeamID == teamID {
			b = &a.store.state.Businesses[i]
			break
		}
	}
	if b == nil || b.Status == "ARCHIVED" {
		jsonError(w, 404, "بیزنس پیدا نشد")
		return
	}
	if strings.TrimSpace(in.Name) != "" {
		b.Name = strings.TrimSpace(in.Name)
	}
	if in.NodeType != "" {
		b.NodeType = in.NodeType
	}
	b.Description = in.Description
	if in.ParentID != nil {
		b.ParentID = in.ParentID
	}
	_ = a.store.saveLocked()
	jsonWrite(w, 200, b)
}
func (a *App) handleSwaggerDelete(w http.ResponseWriter, r *http.Request, u *User) {
	teamID, _ := strconv.Atoi(r.PathValue("id"))
	vid, _ := strconv.Atoi(r.PathValue("vid"))
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	if !a.store.hasTeamAccessLocked(u.ID, u.Role, teamID) {
		jsonError(w, 403, "دسترسی کافی نیست")
		return
	}
	idx := -1
	wasCurrent := false
	for i, v := range a.store.state.Swagger {
		if v.ID == vid && v.TeamID == teamID {
			idx = i
			wasCurrent = v.IsCurrent
			break
		}
	}
	if idx < 0 {
		jsonError(w, 404, "نسخه Swagger پیدا نشد")
		return
	}
	a.store.state.Swagger = append(a.store.state.Swagger[:idx], a.store.state.Swagger[idx+1:]...)
	if wasCurrent {
		best := -1
		for i := range a.store.state.Swagger {
			if a.store.state.Swagger[i].TeamID == teamID && (best < 0 || a.store.state.Swagger[i].VersionNo > a.store.state.Swagger[best].VersionNo) {
				best = i
			}
		}
		if best >= 0 {
			a.store.state.Swagger[best].IsCurrent = true
		}
	}
	_ = a.store.saveLocked()
	jsonWrite(w, 200, map[string]any{"ok": true})
}
func (a *App) handleMemberDelete(w http.ResponseWriter, r *http.Request, u *User) {
	teamID, _ := strconv.Atoi(r.PathValue("id"))
	mid, _ := strconv.Atoi(r.PathValue("mid"))
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	if !a.store.hasTeamAccessLocked(u.ID, u.Role, teamID) {
		jsonError(w, 403, "دسترسی کافی نیست")
		return
	}
	out := a.store.state.Members[:0]
	found := false
	for _, m := range a.store.state.Members {
		if m.ID == mid && m.TeamID == teamID {
			found = true
			continue
		}
		out = append(out, m)
	}
	if !found {
		jsonError(w, 404, "عضو پیدا نشد")
		return
	}
	a.store.state.Members = out
	_ = a.store.saveLocked()
	jsonWrite(w, 200, map[string]any{"ok": true})
}
func (a *App) handleBusinessSourceDelete(w http.ResponseWriter, r *http.Request, u *User) {
	bid, _ := strconv.Atoi(r.PathValue("id"))
	sid, _ := strconv.Atoi(r.PathValue("sid"))
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	b := a.store.businessByIDLocked(bid)
	if b == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, b.TeamID) {
		jsonError(w, 404, "بیزنس پیدا نشد")
		return
	}
	idx := -1
	typ := ""
	wasCurrent := false
	for i, s := range a.store.state.Sources {
		if s.ID == sid && s.BusinessID == bid {
			idx = i
			typ = s.SourceType
			wasCurrent = s.IsCurrent
			break
		}
	}
	if idx < 0 {
		jsonError(w, 404, "منبع پیدا نشد")
		return
	}
	if typ == "BACKEND_CODE" || typ == "ANALYSIS_HINT" {
		if u.Role == "VIEWER" {
			jsonError(w, 403, "Access denied")
			return
		}
		// Preserve the pinned source for existing analyses; remove from the active workspace.
		original := a.store.state.Sources[idx]
		a.store.state.Sources[idx].IsCurrent = false
		if e := a.store.saveLocked(); e != nil {
			a.store.state.Sources[idx] = original
			jsonError(w, 500, "Could not remove source")
			return
		}
		jsonWrite(w, 200, map[string]bool{"ok": true})
		return
	}
	a.store.state.Sources = append(a.store.state.Sources[:idx], a.store.state.Sources[idx+1:]...)
	if wasCurrent && typ != "UI_IMAGE" {
		best := -1
		for i := range a.store.state.Sources {
			if a.store.state.Sources[i].BusinessID == bid && a.store.state.Sources[i].SourceType == typ && (best < 0 || a.store.state.Sources[i].VersionNo > a.store.state.Sources[best].VersionNo) {
				best = i
			}
		}
		if best >= 0 {
			a.store.state.Sources[best].IsCurrent = true
		}
	}
	_ = a.store.saveLocked()
	jsonWrite(w, 200, map[string]any{"ok": true})
}

func (a *App) handleAdminUsersList(w http.ResponseWriter, r *http.Request, u *User) {
	if !requireAdmin(w, u) {
		return
	}
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	var out []map[string]any
	for _, x := range a.store.state.Users {
		item := publicPersianIdentity(x)
		item["needsPasswordReset"] = x.NeedsPasswordReset
		item["createdAt"] = x.CreatedAt
		out = append(out, item)
	}
	jsonWrite(w, 200, out)
}
func (a *App) handleAdminUserCreate(w http.ResponseWriter, r *http.Request, u *User) {
	if !requireAdmin(w, u) {
		return
	}
	var in struct {
		Email       string `json:"email"`
		FirstNameFa string `json:"first_name_fa"`
		LastNameFa  string `json:"last_name_fa"`
		Role        string `json:"role"`
		Password    string `json:"password"`
	}
	if decodeJSON(r, &in) != nil || strings.TrimSpace(in.Email) == "" || len(in.Password) < 8 {
		jsonError(w, 400, "ایمیل و رمز حداقل ۸ کاراکتری الزامی است")
		return
	}
	first, last, validName := validatePersianIdentity(in.FirstNameFa, in.LastNameFa)
	if !validName {
		jsonError(w, 422, "نام و نام خانوادگی فارسی معتبر، هر دو الزامی هستند")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	for _, x := range a.store.state.Users {
		if strings.EqualFold(x.Email, in.Email) {
			jsonError(w, 409, "این ایمیل قبلاً ثبت شده است")
			return
		}
	}
	h, salt := hashPasswordV4(in.Password)
	role := strings.ToUpper(in.Role)
	if role == "" {
		role = "ANALYST"
	}
	x := User{ID: a.store.nextIDLocked(), Email: strings.ToLower(strings.TrimSpace(in.Email)), FullName: first + " " + last, FirstNameFa: first, LastNameFa: last, Role: role, PasswordScheme: "PBKDF2", PasswordHash: h, Salt: salt, Active: true, CreatedAt: nowISO()}
	a.store.state.Users = append(a.store.state.Users, x)
	_ = a.store.saveLocked()
	jsonWrite(w, 200, publicPersianIdentity(x))
}
func (a *App) handleAdminUserUpdate(w http.ResponseWriter, r *http.Request, u *User) {
	if !requireAdmin(w, u) {
		return
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	var in struct {
		FirstNameFa *string `json:"first_name_fa"`
		LastNameFa  *string `json:"last_name_fa"`
		Role        *string `json:"role"`
		Active      *bool   `json:"active"`
	}
	if err := decodeJSON(r, &in); err != nil {
		jsonError(w, 400, "درخواست ویرایش کاربر معتبر نیست")
		return
	}
	if (in.FirstNameFa == nil) != (in.LastNameFa == nil) {
		jsonError(w, 422, "نام و نام خانوادگی فارسی باید با هم ارسال شوند")
		return
	}
	first, last := "", ""
	if in.FirstNameFa != nil {
		var valid bool
		first, last, valid = validatePersianIdentity(*in.FirstNameFa, *in.LastNameFa)
		if !valid {
			jsonError(w, 422, "نام و نام خانوادگی فارسی معتبر، هر دو الزامی هستند")
			return
		}
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	var x *User
	for i := range a.store.state.Users {
		if a.store.state.Users[i].ID == id {
			x = &a.store.state.Users[i]
			break
		}
	}
	if x == nil {
		jsonError(w, 404, "کاربر پیدا نشد")
		return
	}
	if in.FirstNameFa != nil {
		x.FirstNameFa = first
		x.LastNameFa = last
		x.FullName = first + " " + last
	}
	if in.Role != nil && *in.Role != "" {
		x.Role = strings.ToUpper(*in.Role)
	}
	if in.Active != nil {
		x.Active = *in.Active
	}
	_ = a.store.saveLocked()
	jsonWrite(w, 200, publicPersianIdentity(*x))
}
func (a *App) handleAdminUserResetPassword(w http.ResponseWriter, r *http.Request, u *User) {
	if !requireAdmin(w, u) {
		return
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	var in struct {
		Password string `json:"password"`
	}
	if decodeJSON(r, &in) != nil || len(in.Password) < 8 {
		jsonError(w, 400, "رمز باید حداقل ۸ کاراکتر باشد")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	var x *User
	for i := range a.store.state.Users {
		if a.store.state.Users[i].ID == id {
			x = &a.store.state.Users[i]
			break
		}
	}
	if x == nil {
		jsonError(w, 404, "کاربر پیدا نشد")
		return
	}
	h, salt := hashPasswordV4(in.Password)
	previousUser, previousSessions := *x, a.store.state.Sessions
	x.PasswordScheme = "PBKDF2"
	x.PasswordHash = h
	x.Salt = salt
	x.NeedsPasswordReset = false
	x.RecoveryCodeDigest = ""
	var sessions []Session
	for _, sess := range a.store.state.Sessions {
		if sess.UserID != id {
			sessions = append(sessions, sess)
		}
	}
	a.store.state.Sessions = sessions
	if err := a.store.saveLocked(); err != nil {
		*x, a.store.state.Sessions = previousUser, previousSessions
		jsonError(w, http.StatusInternalServerError, "ذخیرهٔ رمز جدید انجام نشد. دوباره تلاش کنید.")
		return
	}
	jsonWrite(w, http.StatusOK, map[string]any{"ok": true, "requiresLogin": id == u.ID})
}
func (a *App) handleAdminUserDelete(w http.ResponseWriter, r *http.Request, u *User) {
	if !requireAdmin(w, u) {
		return
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	if id == u.ID {
		jsonError(w, 400, "حساب مدیر جاری قابل غیرفعال‌سازی نیست")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	for i := range a.store.state.Users {
		if a.store.state.Users[i].ID == id {
			a.store.state.Users[i].Active = false
			_ = a.store.saveLocked()
			jsonWrite(w, 200, map[string]any{"ok": true})
			return
		}
	}
	jsonError(w, 404, "کاربر پیدا نشد")
}

// Dashboard destinations show all accessible runs, not just the eight recent entries.
func (a *App) handleDashboardRuns(w http.ResponseWriter, r *http.Request, u *User) {
	filter := r.URL.Query().Get("filter")
	if filter != "active" && filter != "review" {
		jsonError(w, http.StatusBadRequest, "فیلتر تحلیل‌ها معتبر نیست")
		return
	}
	st := a.store.DashboardSnapshot()
	accessible := map[int]bool{}
	if u.Role == "ADMIN" {
		for _, t := range st.Teams {
			if !t.Archived {
				accessible[t.ID] = true
			}
		}
	} else {
		for _, m := range st.Members {
			if m.UserID == u.ID {
				accessible[m.TeamID] = true
			}
		}
	}
	open := map[int]int{}
	byRun := map[int]AnalysisRun{}
	for _, run := range st.Runs {
		byRun[run.ID] = run
	}
	for _, d := range st.Reviews {
		if d.Status == "OPEN" && !isTechnicalAIIncident(d, byRun[d.RunID]) {
			open[d.RunID]++
		}
	}
	var matches []map[string]any
	for _, run := range st.Runs {
		if run.Archived || !accessible[run.TeamID] || !a.workspaceRunAllowed(u, run) {
			continue
		}
		if filter == "active" && run.Status != "QUEUED" && run.Status != "RUNNING" && run.Status != "PAUSED" {
			continue
		}
		if filter == "review" && open[run.ID] == 0 {
			continue
		}
		matches = append(matches, map[string]any{"id": run.ID, "teamId": run.TeamID, "businessId": run.BusinessID, "selectedServiceKey": run.SelectedServiceKey, "apiDocSourceId": run.APIDocSourceID, "swaggerVersionId": run.SwaggerVersionID, "status": run.Status, "progress": run.Progress, "stage": run.Stage, "createdAt": run.CreatedAt, "startedAt": run.StartedAt, "processingSeconds": run.processingSeconds(), "openReviews": open[run.ID], "title": displayRunTitle(run, st.Businesses), "aiProvider": run.AIProvider, "aiMode": run.AIMode, "aiModel": run.AIModel, "aiLabel": run.AILabel, "aiModelHistory": run.AIModelHistory})
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i]["id"].(int) > matches[j]["id"].(int) })
	if matches == nil {
		matches = []map[string]any{}
	}
	jsonWrite(w, 200, map[string]any{"filter": filter, "runs": matches})
}

func (a *App) handleDashboardBusinesses(w http.ResponseWriter, r *http.Request, u *User) {
	st := a.store.DashboardSnapshot()
	accessible := map[int]bool{}
	names := map[int]string{}
	for _, t := range st.Teams {
		if t.Archived {
			continue
		}
		if u.Role == "ADMIN" {
			accessible[t.ID] = true
		}
		name := t.TitleFa
		if name == "" {
			name = t.Name
		}
		names[t.ID] = name
	}
	if u.Role != "ADMIN" {
		for _, m := range st.Members {
			if m.UserID == u.ID {
				accessible[m.TeamID] = true
			}
		}
	}
	var items []map[string]any
	for _, b := range st.Businesses {
		if !accessible[b.TeamID] || b.Status == "ARCHIVED" {
			continue
		}
		items = append(items, map[string]any{"id": b.ID, "name": b.Name, "nodeType": b.NodeType, "teamId": b.TeamID, "teamName": names[b.TeamID]})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i]["teamName"].(string) < items[j]["teamName"].(string) || (items[i]["teamName"] == items[j]["teamName"] && items[i]["name"].(string) < items[j]["name"].(string))
	})
	if items == nil {
		items = []map[string]any{}
	}
	jsonWrite(w, 200, map[string]any{"businesses": items})
}

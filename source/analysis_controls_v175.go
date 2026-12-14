package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// Prevent a second worker for the same run, including a pause -> resume race.
var analysisWorkerClaims sync.Map

func (s *Store) enterpriseDefaultOnLoginLocked(userID int) {
	if c := s.defaultAILocked(userID); c != nil && c.ExplicitDefault {
		return
	}
	chosen := -1
	for i := range s.state.AIConnections {
		c := &s.state.AIConnections[i]
		if c.UserID == userID && !c.Disabled && c.Status == "CONNECTED" && (c.Provider == enterpriseProvider || c.Mode == "ENTERPRISE_CHAT") {
			if chosen < 0 || c.UpdatedAt > s.state.AIConnections[chosen].UpdatedAt {
				chosen = i
			}
		}
	}
	if chosen < 0 {
		return
	}
	for i := range s.state.AIConnections {
		if s.state.AIConnections[i].UserID == userID {
			s.state.AIConnections[i].IsDefault = i == chosen
		}
	}
}

// Stop and cancel are cooperative: the server persists the state immediately.
// An in-flight HTTP request can take until its timeout, but may not commit results.
func (a *App) runHalted(id int) bool {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	run := a.store.runByIDLocked(id)
	return run != nil && (run.Status == "PAUSED" || run.Status == "CANCELLED" || run.Status == "SUPERSEDED")
}

func (a *App) handleAnalysisJobControl(w http.ResponseWriter, req *http.Request, user *User, action string) {
	id, err := strconv.Atoi(req.PathValue("id"))
	if err != nil {
		jsonError(w, 400, "شناسه تحلیل نامعتبر است")
		return
	}
	if user.Role == "VIEWER" {
		jsonError(w, 403, "این عملیات برای مشاهده‌گر مجاز نیست")
		return
	}
	a.store.mu.Lock()
	run := a.store.runByIDLocked(id)
	if run == nil || run.UserID != user.ID || !a.store.hasTeamAccessLocked(user.ID, user.Role, run.TeamID) {
		a.store.mu.Unlock()
		jsonError(w, 403, "تغییر این تحلیل فقط توسط ایجادکننده مجاز است")
		return
	}
	previous := run.Status
	switch action {
	case "pause", "cancel":
		if previous != "RUNNING" && previous != "QUEUED" {
			a.store.mu.Unlock()
			jsonError(w, 409, "تحلیل در وضعیت قابل توقف یا لغو نیست")
			return
		}
		if previous == "RUNNING" {
			run.finishProcessing(nowISO())
		}
		if action == "pause" {
			run.Status = "PAUSED"
			run.Stage = "متوقف‌شده به درخواست کاربر"
		} else {
			run.Status = "CANCELLED"
			run.Stage = "لغوشده به درخواست کاربر"
			run.CompletedAt = nowISO()
		}
		run.StageHistory = append(run.StageHistory, AnalysisStage{Stage: run.Stage, Progress: run.Progress, At: nowISO()})
	case "resume":
		if previous != "PAUSED" {
			a.store.mu.Unlock()
			jsonError(w, 409, "فقط تحلیل متوقف‌شده قابل ادامه است")
			return
		}
		if _, active := analysisWorkerClaims.Load(id); active {
			a.store.mu.Unlock()
			jsonError(w, 409, "درخواست قبلی در حال خاتمه است؛ پس از پایان درخواست جاری دوباره ادامه دهید")
			return
		}
		if run.Analysis != nil && len(anyMap(run.Analysis["aiSemanticCheckpoint"])) > 0 {
			run.Analysis["aiResumePending"] = true
		}
		run.Status = "QUEUED"
		run.Stage = "در صف ادامه تحلیل"
		run.CompletedAt = ""
	default:
		a.store.mu.Unlock()
		jsonError(w, 400, "عملیات نامعتبر است")
		return
	}
	if err := a.store.saveLocked(); err != nil {
		a.store.mu.Unlock()
		jsonError(w, 500, "ذخیره تغییر وضعیت ناموفق بود")
		return
	}
	a.store.mu.Unlock()
	if action == "pause" || action == "cancel" {
		if value, ok := analysisWorkerClaims.Load(id); ok {
			if cancel, valid := value.(context.CancelFunc); valid {
				cancel()
			}
		}
	}
	if action == "resume" {
		a.launchRecoveredAnalysis(id)
	}
	jsonWrite(w, 200, map[string]any{"id": id, "status": map[string]string{"pause": "PAUSED", "cancel": "CANCELLED", "resume": "QUEUED"}[action]})
}

// Export only persisted diagnostic metadata. Never export keys, tokens, HTTP headers,
// source documents, full model output, prompts or other secret-bearing payloads.
func (a *App) handleAnalysisTechnicalLog(w http.ResponseWriter, req *http.Request, user *User) {
	id, err := strconv.Atoi(req.PathValue("id"))
	if err != nil {
		jsonError(w, 400, "شناسه نامعتبر است")
		return
	}
	a.store.mu.RLock()
	run := a.store.runByIDLocked(id)
	if run == nil || (run.UserID != user.ID && user.Role != "ADMIN") || !a.store.hasTeamAccessLocked(user.ID, user.Role, run.TeamID) {
		a.store.mu.RUnlock()
		jsonError(w, 403, "دسترسی به لاگ مجاز نیست")
		return
	}
	if run.Status != "AI_INTERRUPTED" && run.Status != "FAILED" && run.Status != "NEEDS_AI" {
		a.store.mu.RUnlock()
		jsonError(w, 409, "لاگ خطای فنی برای تحلیل ناموفق قابل دریافت است")
		return
	}
	diagnoses := map[string]any{}
	recovery := []string{}
	for _, issue := range asSlice(anyMap(run.Analysis["aiRecovery"])["issues"]) {
		recovery = append(recovery, publicDiagnostic(asString(issue)))
	}
	for key, v := range anyMap(run.Analysis["aiChunkDiagnostics"]) {
		item := anyMap(v)
		diagnoses[key] = map[string]any{"category": strings.TrimSpace(pstr(item, "category")), "summary": publicDiagnostic(pstr(item, "category") + " " + pstr(item, "summary")),
			"recordedAt": pstr(item, "recordedAt"), "elapsedMs": asInt(item["elapsedMs"]),
			"httpStatus": asInt(item["httpStatus"]), "retryable": asBool(item["retryable"])}
	}
	// Keep the entire available sanitized error history, not one last toast message.
	report := map[string]any{
		"schema": "PAA-technical-diagnostics-1.7.6", "runId": run.ID, "createdAt": run.CreatedAt, "completedAt": run.CompletedAt,
		"status": run.Status, "progress": run.Progress, "stage": run.Stage, "error": publicDiagnostic(run.Error),
		"provider": run.AIProvider, "mode": run.AIMode, "model": run.AIModel, "modelHistory": run.AIModelHistory,
		"stageHistory": run.StageHistory, "aiChunkDiagnostics": diagnoses,
		"semanticRequestStats": semanticStatsForLog(run.Analysis), "visualCoverage": visualCoverage(asSlice(run.Analysis["documentVisuals"])),
		"semanticStatsUnits": "inputBytes counts serialized semantic payload bytes, not tokens or total HTTP bytes; elapsedMs includes transport wait",
		"recoveryIssues":     recovery,
		"totalSemanticParts": run.Analysis["aiSemanticTotalParts"],
		"successPartCount":   len(anyMap(run.Analysis["aiSemanticCheckpoint"])),
		"disclaimer":         "Only diagnostic metadata persisted by PAA is available; raw network traffic is not retained. Credentials and document content are excluded.",
	}
	a.store.mu.RUnlock()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="PAA-analysis-`+strconv.Itoa(id)+`-technical-log.json"`)
	w.Header().Set("Cache-Control", "no-store")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(report)
}

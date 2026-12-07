package main

import "strings"

// pinRunAILocked persists a point-in-time AI label/model. Later edits to an
// account connection must not rewrite the metadata of completed analyses.
// Caller holds Store.mu.
func (s *Store) pinRunAILocked(run *AnalysisRun, c *AIConnection, reason string) {
	if run == nil || c == nil {
		return
	}
	if reason == "" {
		reason = "START"
	}
	entry := AIModelTrace{ConnectionID: c.ID, Provider: c.Provider, Mode: c.Mode,
		Label: c.Label, Model: c.Model, At: nowISO(), Reason: reason}
	run.AIConnectionID = c.ID
	run.AIProvider, run.AIMode, run.AIModel, run.AILabel = entry.Provider, entry.Mode, entry.Model, entry.Label
	if n := len(run.AIModelHistory); n != 0 {
		last := run.AIModelHistory[n-1]
		if last.ConnectionID == entry.ConnectionID && last.Model == entry.Model && last.Provider == entry.Provider {
			return
		}
	}
	run.AIModelHistory = append(run.AIModelHistory, entry)
}

// historicalRunAIAttributionLocked fills snapshots only once, without ever
// writing secrets. For old persisted runs, use the available connection and
// previous switch IDs where possible; do not claim an unknown historical model.
func (s *Store) historicalRunAIAttributionLocked(r *AnalysisRun) {
	if r == nil || len(r.AIModelHistory) != 0 {
		return
	}
	originalID := r.AIConnectionID
	for _, raw := range asSlice(r.Analysis["aiProviderSwitchHistory"]) {
		id := asInt(anyMap(raw)["fromConnectionId"])
		if id > 0 && id != originalID {
			if c := s.aiByIDLocked(id); c != nil {
				s.pinRunAILocked(r, c, "LEGACY_INFERRED")
			}
		}
	}
	if c := s.aiByIDLocked(originalID); c != nil {
		s.pinRunAILocked(r, c, "LEGACY_INFERRED")
	} else {
		// The original connection is gone: do not misattribute the final
		// model to a previous provider found in the switch history.
		r.AIConnectionID = originalID
		r.AIProvider, r.AIMode, r.AIModel, r.AILabel = "", "", "", ""
	}
	// If the connection was deleted, retain the ID but never manufacture a model.
}

func sameRunScope(a, b AnalysisRun) bool {
	return a.TeamID == b.TeamID && a.BusinessID == b.BusinessID && a.UserID == b.UserID &&
		a.HintSourceID == b.HintSourceID && a.CodeSourceID == b.CodeSourceID && (a.DocumentLanguage == b.DocumentLanguage || a.DocumentLanguage == "" && b.DocumentLanguage == "fa") && a.DocumentGoal == b.DocumentGoal && a.PreferredSource == b.PreferredSource && a.APIDocSourceID == b.APIDocSourceID && a.SwaggerVersionID == b.SwaggerVersionID &&
		a.SelectedServiceKey == b.SelectedServiceKey
}

func completedRun(s string) bool { return s == "COMPLETED" || s == "NEEDS_REVIEW" || s == "PARTIAL" }
func pendingRun(s string) bool {
	return s == "RUNNING" || s == "QUEUED" || s == "AI_INTERRUPTED" || s == "PAUSED"
}

// reconcileAbandonedRunsLocked is invoked ONLY on loading a persisted store.
// No worker from the previous process is alive. A newer completed run replaces
// its abandoned predecessor. Otherwise an unfinished run cannot remain RUNNING.
func (s *Store) reconcileAbandonedRunsLocked() {
	for i := range s.state.Runs {
		r := &s.state.Runs[i]
		s.historicalRunAIAttributionLocked(r)
		if r.Archived || !pendingRun(r.Status) {
			continue
		}
		completedID := 0
		for j := range s.state.Runs {
			newer := s.state.Runs[j]
			if newer.ID > r.ID && !newer.Archived && completedRun(newer.Status) && sameRunScope(*r, newer) && newer.ID > completedID {
				completedID = newer.ID
			}
		}
		if completedID != 0 {
			supersedeRunLocked(r, completedID)
			continue
		}
		if r.Status == "RUNNING" || r.Status == "QUEUED" {
			r.CompletedAt = nowISO()
			if len(anyMap(r.Analysis["aiSemanticCheckpoint"])) > 0 {
				if r.Analysis == nil {
					r.Analysis = map[string]any{}
				}
				r.Analysis["aiRecovery"] = map[string]any{"retryable": true, "message": "اجرای قبلی با بسته‌شدن برنامه قطع شده؛ بخش‌های پردازش‌شده محفوظ‌اند."}
				r.Status = "AI_INTERRUPTED"
				r.Stage = "تحلیل نیمه‌تمام پس از بسته‌شدن برنامه — قابل ادامه"
			} else {
				r.Status = "FAILED"
				r.Stage = "اجرای ناتمام پس از بسته‌شدن برنامه"
			}
			r.Error = "اجرای قبلی در فرایند قبلی خاتمه پیدا نکرده و دیگر در حال اجرا نیست."
		}
	}
}

func supersedeRunLocked(old *AnalysisRun, completedID int) {
	if old == nil || old.Archived || completedID <= old.ID {
		return
	}
	old.Status = "SUPERSEDED"
	old.Archived = true // audit preserved, hidden from active/business run lists
	old.SupersededByRunID = completedID
	old.Stage = "ادامه تحلیل در اجرای جدید تکمیل شد"
	old.CompletedAt = nowISO()
	old.Error = "این اجرای ناتمام با تحلیل تکمیل‌شده شماره جدید جایگزین شده است."
	if old.Progress >= 100 {
		old.Progress = 99
	}
}

// Applied after a successful final write, including a completed run created by
// older clients that did not follow the explicit retry endpoint.
func (s *Store) supersedeEarlierPendingLocked(finished AnalysisRun) {
	if !completedRun(finished.Status) {
		return
	}
	for i := range s.state.Runs {
		old := &s.state.Runs[i]
		if old.ID < finished.ID && pendingRun(old.Status) && sameRunScope(*old, finished) {
			supersedeRunLocked(old, finished.ID)
		}
	}
}

func (s *Store) findMatchingPendingLocked(candidate AnalysisRun) *AnalysisRun {
	var best *AnalysisRun
	for i := range s.state.Runs {
		r := &s.state.Runs[i]
		if !r.Archived && pendingRun(r.Status) && sameRunScope(*r, candidate) && (best == nil || r.ID > best.ID) {
			best = r
		}
	}
	return best
}

func runAIAttribution(r AnalysisRun) map[string]any {
	return map[string]any{"aiProvider": strings.TrimSpace(r.AIProvider), "aiMode": strings.TrimSpace(r.AIMode),
		"aiModel": strings.TrimSpace(r.AIModel), "aiLabel": strings.TrimSpace(r.AILabel),
		"aiModelHistory": r.AIModelHistory, "aiConnectionId": r.AIConnectionID, "supersededByRunId": r.SupersededByRunID}
}

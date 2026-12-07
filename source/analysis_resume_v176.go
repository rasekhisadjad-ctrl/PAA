package main

import (
	"errors"
	"time"
)

// A user may click Retry while the old worker has persisted AI_INTERRUPTED
// but has not yet released its claim. Starting immediately would drop the new
// worker and leave the run QUEUED forever. Wait for the old claim to go away,
// then verify the same run is still queued (it may have been cancelled).
func (a *App) launchRecoveredAnalysis(runID int) {
	go func() {
		for attempt := 0; attempt < 300; attempt++ {
			a.store.mu.RLock()
			run := a.store.runByIDLocked(runID)
			queued := run != nil && run.Status == "QUEUED" && !run.Archived
			a.store.mu.RUnlock()
			if !queued {
				return
			}
			if _, busy := analysisWorkerClaims.Load(runID); !busy {
				a.runAnalysis(runID)
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		// Surface a real failure instead of a permanently queued spinner.
		a.failRun(runID, errors.New("مهلت آزاد شدن اجرای قبلی به پایان رسید؛ ادامه تحلیل آغاز نشد. لطفاً گزارش فنی را بررسی کنید"))
	}()
}

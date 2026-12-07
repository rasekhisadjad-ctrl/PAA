package main

import (
	"context"
	"testing"
	"time"
)

// The previous worker may still own its claim *after* it wrote AI_INTERRUPTED.
// Retry must not silently leave the run in QUEUED forever.
func TestV176RecoveryWaitsForPriorWorkerClaim(t *testing.T) {
	a := testApp(t, false)
	const id = 19760
	a.store.mu.Lock()
	a.store.state.Runs = append(a.store.state.Runs, AnalysisRun{ID: id, Status: "QUEUED", Stage: "در صف ادامه تحلیل", Progress: 87})
	a.store.mu.Unlock()
	analysisWorkerClaims.Store(id, context.CancelFunc(func() {}))
	defer analysisWorkerClaims.Delete(id)
	a.launchRecoveredAnalysis(id)
	time.Sleep(250 * time.Millisecond)
	a.store.mu.RLock()
	before := a.store.runByIDLocked(id).Status
	a.store.mu.RUnlock()
	if before != "QUEUED" {
		t.Fatalf("worker began before old claim released: %s", before)
	}
	analysisWorkerClaims.Delete(id)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		a.store.mu.RLock()
		st := a.store.runByIDLocked(id).Status
		a.store.mu.RUnlock()
		if st == "FAILED" {
			return
		} // The missing test-only sources are correctly detected.
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("recovered worker was not launched after previous claim released")
}

func TestV176RetryDoesNotLoseUserCancelledRun(t *testing.T) {
	a := testApp(t, false)
	const id = 19761
	a.store.mu.Lock()
	a.store.state.Runs = append(a.store.state.Runs, AnalysisRun{ID: id, Status: "QUEUED", Progress: 87})
	a.store.mu.Unlock()
	analysisWorkerClaims.Store(id, context.CancelFunc(func() {}))
	defer analysisWorkerClaims.Delete(id)
	a.launchRecoveredAnalysis(id)
	a.store.mu.Lock()
	a.store.runByIDLocked(id).Status = "CANCELLED"
	a.store.mu.Unlock()
	analysisWorkerClaims.Delete(id)
	time.Sleep(200 * time.Millisecond)
	a.store.mu.RLock()
	st := a.store.runByIDLocked(id).Status
	a.store.mu.RUnlock()
	if st != "CANCELLED" {
		t.Fatalf("recovery resurrected cancelled run: %s", st)
	}
}

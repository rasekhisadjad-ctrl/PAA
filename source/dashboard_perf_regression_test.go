package main

import (
	"testing"
)

// These tests protect the fast read path from accidentally cloning the full
// Swagger event archive on every floating-hub poll or navigation.
func TestDashboardSnapshotDoesNotCloneSwaggerHistory(t *testing.T) {
	s := &Store{}
	s.state.SwaggerMonitorEvents = []SwaggerMonitorEvent{{ID: 9, Changes: make([]SwaggerMonitorFieldChange, 50000)}}
	s.state.Runs = []AnalysisRun{{ID: 17, Status: "RUNNING", Analysis: map[string]any{"evidenceStatus": "PARTIAL_AI", "huge": make([]byte, 2<<20)}}}
	got := s.DashboardSnapshot()
	if len(got.SwaggerMonitorEvents) != 0 {
		t.Fatalf("large Swagger events copied to dashboard snapshot")
	}
	if len(got.Runs) != 1 || got.Runs[0].Status != "RUNNING" || pstr(got.Runs[0].Analysis, "evidenceStatus") != "PARTIAL_AI" {
		t.Fatalf("dashboard metadata missing")
	}
	if _, ok := got.Runs[0].Analysis["huge"]; ok {
		t.Fatalf("full analysis copied to lightweight snapshot")
	}
	s.state.Runs[0].Status = "COMPLETED"
	if got.Runs[0].Status != "RUNNING" {
		t.Fatalf("snapshot must be independent of subsequent source mutations")
	}
}
func TestSQLiteReportingFingerprintTracksOnlyProjectionChanges(t *testing.T) {
	s := &Store{}
	s.state.SwaggerMonitorEvents = []SwaggerMonitorEvent{{ID: 3}}
	a := s.sqliteReportingFingerprint()
	s.state.SwaggerMonitorEvents[0].Changes = append(s.state.SwaggerMonitorEvents[0].Changes, SwaggerMonitorFieldChange{Kind: "FIELD_ADDED", Field: "accountTitle"})
	if b := s.sqliteReportingFingerprint(); b != a {
		t.Fatalf("Swagger history must not force reporting table refresh")
	}
	s.state.Runs = []AnalysisRun{{ID: 3, Status: "RUNNING"}}
	if b := s.sqliteReportingFingerprint(); b == a {
		t.Fatalf("reporting table update was not detected")
	}
}

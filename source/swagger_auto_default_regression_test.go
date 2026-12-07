package main

import (
	"os"
	"testing"
	"time"
)

func TestSwaggerAutomaticMonitorDueScheduler(t *testing.T) {
	now := time.Now()
	earlier := now.Add(-2 * time.Minute).UTC().Format(time.RFC3339Nano)
	later := now.Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	future := now.Add(5 * time.Minute).UTC().Format(time.RFC3339Nano)
	sources := []SwaggerMonitorSource{
		{ID: 1, Enabled: true, NextCheck: future, IntervalSeconds: 600},
		{ID: 2, Enabled: true, NextCheck: later, IntervalSeconds: 600},
		{ID: 3, Enabled: false, NextCheck: earlier, IntervalSeconds: 600},
		{ID: 4, Enabled: true, Archived: true, NextCheck: earlier, IntervalSeconds: 600},
		{ID: 5, Enabled: true, NextCheck: earlier, IntervalSeconds: 600},
	}
	if got := swaggerNextDueSource(sources, now); got != 5 {
		t.Fatalf("expected earliest enabled due source 5, got %d", got)
	}
	sources[4].NextCheck = future
	if got := swaggerNextDueSource(sources, now); got != 2 {
		t.Fatalf("expected next due source 2, got %d", got)
	}
	sources[1].Enabled = false
	if got := swaggerNextDueSource(sources, now); got != 0 {
		t.Fatalf("expected no due enabled sources, got %d", got)
	}
	sources[1].NextCheck = ""
	sources[1].Enabled = true
	if got := swaggerNextDueSource(sources, now); got != 2 {
		t.Fatalf("expected unscheduled enabled source 2, got %d", got)
	}
}

func TestSwaggerAutomaticMonitoringEnabledByDefault(t *testing.T) {
	original, wasSet := os.LookupEnv("PAA_SWAGGER_AUTO")
	t.Cleanup(func() {
		if wasSet {
			_ = os.Setenv("PAA_SWAGGER_AUTO", original)
		} else {
			_ = os.Unsetenv("PAA_SWAGGER_AUTO")
		}
	})
	_ = os.Unsetenv("PAA_SWAGGER_AUTO")
	if !swaggerAutomaticMonitoringEnabled() {
		t.Fatal("default startup must enable automatic monitoring")
	}
	_ = os.Setenv("PAA_SWAGGER_AUTO", "1")
	if !swaggerAutomaticMonitoringEnabled() {
		t.Fatal("explicit enable must work")
	}
	_ = os.Setenv("PAA_SWAGGER_AUTO", "0")
	if swaggerAutomaticMonitoringEnabled() {
		t.Fatal("explicit diagnostic override must disable monitoring")
	}
}

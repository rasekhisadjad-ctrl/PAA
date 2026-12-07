package main

import (
	"os"
	"strings"
	"testing"
)

func TestGlobalAnalysisMonitorAndDashboardNavigationV168(t *testing.T) {
	js, err := os.ReadFile("web/analysis_floating.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{"paaGlobalAnalysisTick", "/dashboard/runs?filter=active", "/analysis/", "WAITING_REVIEW", "paaProceedDevelopment", "/studio/v2/jobs/", "sessionStorage", "paa-mini-orbit"} {
		if !strings.Contains(string(js), required) {
			t.Fatalf("cross-page monitor missing %s", required)
		}
	}
	app, _ := os.ReadFile("web/app.js")
	for _, required := range []string{"paaRememberRun(r.id)", "paaRefreshFloating()", "/runs?filter=active", "/runs?filter=review", "onclick=\"event.preventDefault();event.stopPropagation();go(this.getAttribute('href'))\""} {
		if !strings.Contains(string(app), required) {
			t.Fatalf("dashboard or navigation missing %s", required)
		}
	}
	html, _ := os.ReadFile("web/index.html")
	if !strings.Contains(string(html), `src="/analysis_floating.js?v=`) && !strings.Contains(string(html), `src="/analysis_floating.js"`) {
		t.Fatal("global monitor is not loaded")
	}
	p, _ := os.ReadFile("web/analysis_experience.js")
	if !strings.Contains(string(p), "analysisStageHistoryHTML") || !strings.Contains(string(p), "مرحله ثبت‌شده") {
		t.Fatal("historical substeps must display actual progress, not invented 100%")
	}
	studio, _ := os.ReadFile("studio_next.go")
	if !strings.Contains(string(studio), "func dsBootMonitor") || !strings.Contains(string(studio), "dsScan(a, started)") {
		t.Fatal("auto-development job scan must remain independent of browser")
	}
}

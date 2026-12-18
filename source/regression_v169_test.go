package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func Test169SourcePreviewAndSelectedEndpoint(t *testing.T) {
	path := "/mnt/data/CCMS-ManageFacilityAccounts.14050726 (1).docx"
	if _, err := os.Stat(path); err != nil {
		t.Skip("source fixture not mounted")
	}
	services, err := previewSourceServices(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(services) != 17 {
		t.Fatalf("expected 17 operations, got %d", len(services))
	}
	key := serviceKey("GET", "/facilityAccount/{id}")
	found := false
	for _, s := range services {
		if serviceKey(s.Method, s.Path) == key {
			found = true
			if !strings.Contains(strings.ToLower(s.BusinessName), "id") && !strings.Contains(s.BusinessName, "شناسه") {
				t.Errorf("unexpected title %s", s.BusinessName)
			}
		}
	}
	if !found {
		t.Fatal("GET by id unavailable before analysis")
	}
	if serviceKey("GET", "/CMS/rest/facilityAccount/{id}") != key {
		t.Fatal("unstable service identity")
	}
	section, err := serviceScopedDOCXText(path, Endpoint{Method: "GET", Path: "/facilityAccount/{id}"})
	if err != nil || !strings.Contains(section, "/facilityAccount/{id}") {
		t.Fatalf("selected Word section unavailable: %v", err)
	}
	if strings.Contains(section, "لغو انتقال طبقه") {
		t.Fatal("unrelated service content leaked into selected section")
	}
}

func Test169RequestIDPathReconciledAndResponseHeaderExcluded(t *testing.T) {
	swagger := SwaggerSnapshot{Endpoints: []Endpoint{{Method: "GET", Path: "/facilityAccount/{id}", Request: []map[string]any{{"technicalName": "id", "effectiveContract": map[string]any{"dataType": "integer", "required": true}, "requestBehavior": map[string]any{"parameterLocation": "PATH", "send": true}}}}}}
	source := []sourceService{{Path: "/facilityAccount/{id}", Method: "GET", Name: "جست‌وجوی پرونده", Input: []sourceField{{Name: "ID", Label: "شناسه", Type: "long", Required: true, RequiredKnown: true}}, Output: []sourceField{{Name: "x-trace-id", Location: "RESPONSE_HEADER", Type: "string", Label: "ردیاب پاسخ"}, {Name: "unverifiedBody", Type: "string", Label: "فیلد بدنه"}}}}
	eps := sourceServicesToEndpoints(source)
	services, _ := reconcileServices(eps, swagger)
	base := map[string]any{"services": []any{services[0]}}
	attachSourceEvidence(base, source, 1)
	svc := anyMap(asSlice(base["services"])[0])
	requests := asSlice(svc["requestFields"])
	if len(requests) != 1 {
		t.Fatalf("path id duplicated: %+v", requests)
	}
	if pstr(anyMap(requests[0]), "technicalName") != "id" {
		t.Fatalf("original Swagger name lost: %+v", requests[0])
	}
	conflicts := asSlice(base["conflicts"])
	hadHeader, hadBody, hadID := false, false, false
	for _, v := range conflicts {
		c := anyMap(v)
		switch pstr(c, "category") {
		case "RESPONSE_HEADERS_DOCUMENTED":
			hadHeader = true
			if asBool(c["humanReviewRequired"]) {
				t.Error("header triggered review")
			}
		case "FIELDS_NOT_VERIFIED_IN_SWAGGER":
			if strings.Contains(pstr(c, "apiDocValue"), "unverifiedBody") {
				hadBody = true
			}
			if strings.Contains(strings.ToLower(pstr(c, "apiDocValue")), "id") {
				hadID = true
			}
		}
	}
	if hadHeader || !hadBody || hadID {
		t.Fatalf("incorrect grouped conflicts %+v", conflicts)
	}
	if !strings.Contains(strings.Join(func() []string {
		var w []string
		for _, x := range asSlice(base["analysisWarnings"]) {
			w = append(w, asString(x))
		}
		return w
	}(), " "), "هدرهای پاسخ") {
		t.Fatal("header issue not recorded in overall warnings")
	}
}

func Test169OperationUsageTracksProviderRecords(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{store: store}
	store.mu.Lock()
	store.state.Runs = append(store.state.Runs, AnalysisRun{ID: 42, Stage: "تحلیل سناریوها"})
	store.mu.Unlock()
	meter := &UsageMeter{app: a, runID: 42}
	meter.Record(AIUsage{InputTokens: 132, OutputTokens: 40, TotalTokens: 172}, true)
	meter.Record(AIUsage{}, false)
	store.mu.RLock()
	run := store.runByIDLocked(42)
	if run == nil {
		store.mu.RUnlock()
		t.Fatal("no run")
	}
	got := *run
	store.mu.RUnlock()
	if len(got.AIUsageOperations) != 2 || got.AIUsage.TotalTokens != 172 || got.AIUsage.UnreportedRequests != 1 {
		t.Fatalf("wrong usage %+v %+v", got.AIUsageOperations, got.AIUsage)
	}
	if got.AIUsageOperations[1].Measured {
		t.Fatal("unknown usage reported measured")
	}
}

func Test169NavigationAndUXRegression(t *testing.T) {
	js, err := os.ReadFile(filepath.Join("web", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{"اشتراک با ایجنت توسعه", "nav-studio-arrow", "تنظیمات هوش مصنوعی", "loadPreAnalysisServices(", "scopeSelectorToggle()", "confirmStartAnalysis(", "usageBadge(r.aiUsage,r.aiUsageOperations)"} {
		if !strings.Contains(string(js), needle) {
			t.Errorf("missing UI %s", needle)
		}
	}
	ux, err := os.ReadFile(filepath.Join("web", "ux_quality.js"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(ux), `<span>انتخاب گروهی</span>`) {
		t.Error("redundant bulk label still in review cards")
	}
	if !strings.Contains(string(ux), `${paaT("مرجع فیلد:")} ${esc(srv.businessName`) {
		t.Error("service title not used in conflict field reference")
	}
}

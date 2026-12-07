package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAmbiguityReportEvidence(t *testing.T) {
	data := ambiguityReportData{
		title:   "پرداخت",
		swagger: "payments.json", apiDoc: "payments.docx",
		model: map[string]any{
			"services": []any{map[string]any{"serviceId": "SRV-001", "businessName": "پرداخت", "effectiveContract": map[string]any{"method": "POST", "endpoint": "/pay"}}},
			"conflicts": []any{
				map[string]any{"category": "REQUIRED", "targetRef": "SRV-001.amount", "apiDocValue": false, "swaggerValue": true, "comment": "تفاوت الزام"},
				map[string]any{"category": "SOURCE_DUPLICATE_OPERATION", "targetRef": "SRV-001", "apiDocValue": "جدول نخست «مبلغ»", "swaggerValue": "اختلاف داخلی", "comment": "دو جدول متفاوت"},
				map[string]any{"category": "SWAGGER_RESPONSE_EXAMPLE_ONLY", "targetRef": "SRV-001", "comment": "نمونهٔ پاسخ بدون Schema"},
			},
		},
	}
	got := renderAmbiguityReport(data, "default", swaggerTargets{})
	for _, match := range []string{"ابهام‌های Swagger", "ابهام‌های API Doc", "مغایرت‌های میان دو منبع", "payments.json", "payments.docx", "POST /pay", "amount", "اختیاری", "اجباری", "جدول نخست «مبلغ»"} {
		if !strings.Contains(got, match) {
			t.Errorf("missing %q", match)
		}
	}
	if strings.Contains(got, "SRV-001") || strings.Contains(got, "اختلاف داخلی") || strings.Contains(got, "نمونهٔ پاسخ بدون Schema") {
		t.Fatal("internal labels leaked into report")
	}
	data.apiDoc = ""
	got = renderAmbiguityReport(data, "default", swaggerTargets{})
	if !strings.Contains(got, "بررسی نشده") || strings.Contains(got, "تفاوت الزام") {
		t.Fatal("comparison must not run without API Doc")
	}
}

func TestAmbiguityReportDownloadScope(t *testing.T) {
	st, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	st.mu.Lock()
	st.state.Runs = append(st.state.Runs, AnalysisRun{
		ID: 71, TeamID: 4, UserID: 15, WorkspaceMode: "personal",
		DocumentationDir: t.TempDir(), SwaggerVersionID: 9,
		SelectedServiceTitle: "آزمون <demo>",
		Analysis:             map[string]any{"services": []any{}},
	})
	st.state.Swagger = append(st.state.Swagger, SwaggerVersion{ID: 9, TeamID: 4, Filename: "cards.json"})
	st.mu.Unlock()
	a := &App{store: st}
	req := httptest.NewRequest("GET", "http://localhost/api/analysis/71/documentation/"+ambiguityReportFilename+"?download=1&exportStyle=dotin", nil)
	out := httptest.NewRecorder()
	a.writeAmbiguityReport(out, req, &User{ID: 15, Role: "ADMIN", WorkspaceMode: "personal"}, 71)
	if out.Code != 200 || !strings.Contains(out.Header().Get("Content-Disposition"), ambiguityReportFilename) || !strings.Contains(out.Body.String(), "&lt;demo&gt;") || !strings.Contains(out.Body.String(), "#006839") {
		t.Fatalf("bad response %d, %v", out.Code, out.Header())
	}
	other := httptest.NewRecorder()
	a.writeAmbiguityReport(other, req, &User{ID: 16, Role: "ADMIN", WorkspaceMode: "personal"}, 71)
	if other.Code != 404 || strings.Contains(other.Body.String(), "cards.json") {
		t.Fatal("report available outside the owning workspace")
	}
}

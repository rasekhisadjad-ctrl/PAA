package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScenarioTitleSourceEvidence(t *testing.T) {
	data := map[string]any{
		"services": []any{
			map[string]any{"serviceId": "S1", "businessName": "سرویس جست و جو", "documentedOperationTitle": "سرویس جست و جو"},
			map[string]any{"serviceId": "S2", "businessName": "سرویس جست و جوی شعبه", "documentedOperationTitle": "سرویس جست و جوی شعبه"},
		},
		"scenarios": []any{
			map[string]any{"scenarioId": "SC1", "name": "جست و جوی قبوض پرداخت مستقیم آفلاین", "serviceRefs": []string{"S1"}, "description": "نتایج در گرید نمایش داده می‌شود."},
			map[string]any{"name": "مسیر جستجو", "serviceRefs": []string{"S1", "S2"}, "steps": []any{map[string]any{"serviceRef": "S2"}, map[string]any{"serviceRef": "S1"}}},
			map[string]any{"name": "عنوان صریح مستند", "documentedScenarioTitle": "عنوان صریح مستند", "serviceRefs": []string{"S1"}},
			map[string]any{"name": "عنوان بدون شاهد", "serviceRefs": []string{"UNKNOWN"}},
		},
	}
	groundScenarioTitles(data)
	groundScenarioTitles(data)
	rows := asSlice(data["scenarios"])
	expect := []string{"سرویس جست و جو", "سرویس جست و جوی شعبه، سپس سرویس جست و جو", "عنوان صریح مستند", "سناریوی نیازمند تطبیق با مستند"}
	for i, want := range expect {
		if got := pstr(anyMap(rows[i]), "name"); got != want {
			t.Errorf("scenario %d: got %q, want %q", i, got, want)
		}
	}
	if pstr(anyMap(rows[0]), "scenarioId") != "SC1" || pstr(anyMap(rows[0]), "description") != "نتایج در گرید نمایش داده می‌شود." {
		t.Fatal("scenario evidence changed")
	}
	if strings.Contains(buildFullReportHTML(data), "پرداخت مستقیم آفلاین") {
		t.Fatal("unsupported title in report")
	}
}

func TestStoredScenarioTitleView(t *testing.T) {
	store, app, token := v190Fixture(t)
	run := &store.state.Runs[0]
	run.DocumentationDir = t.TempDir()
	run.Analysis = map[string]any{
		"services":  []any{map[string]any{"serviceId": "S1", "documentedOperationTitle": "سرویس ثبت جدید"}},
		"scenarios": []any{map[string]any{"name": "ثبت قبض پرداخت مستقیم آفلاین", "serviceRefs": []string{"S1"}}},
	}
	code, out := assistantTestRequest(t, app, token, "GET", "/api/analysis/11", nil)
	if code != 200 {
		t.Fatalf("analysis view: %d %v", code, out)
	}
	row := anyMap(asSlice(anyMap(out["analysis"])["scenarios"])[0])
	if pstr(row, "name") != "سرویس ثبت جدید" {
		t.Fatalf("stored scenario not corrected in view: %+v", row)
	}
	u, ok := store.authenticateWorkspaceToken(token, false)
	if !ok {
		t.Fatal("fixture token")
	}
	report := filepath.Join(run.DocumentationDir, documentationBaseName(11)+".html")
	if err := os.WriteFile(report, []byte("پرداخت مستقیم آفلاین"), 0600); err != nil {
		t.Fatal(err)
	}
	app.ensureV160Documentation(11, u)
	output, err := os.ReadFile(report)
	if err != nil || strings.Contains(string(output), "پرداخت مستقیم آفلاین") || !strings.Contains(string(output), "سرویس ثبت جدید") {
		t.Fatalf("stored export not refreshed: %v", err)
	}

	if pstr(anyMap(asSlice(run.Analysis["scenarios"])[0]), "name") != "ثبت قبض پرداخت مستقیم آفلاین" {
		t.Fatal("view changed stored history")
	}
}

func TestReportPrefersDocumentedRequiredFlag(t *testing.T) {
	field := map[string]any{
		"technicalName": "page", "analysisFieldName": "PageNumber", "businessLabel": "صفحه",
		"effectiveContract": map[string]any{"required": false, "dataType": "integer"},
		"documentContract":  map[string]any{"requiredKnown": true, "required": true},
	}
	svc := map[string]any{"requestFields": []any{field}}
	rows := docInputRows(nil, svc)
	if rows[0][3] != "اجباری" || !strings.Contains(rows[0][6], "در Swagger اختیاری است") {
		t.Fatalf("documented pagination: %v", rows)
	}
	if got := serviceEvidenceFields(nil, []any{field}); !strings.Contains(got, ">اجباری<") || !strings.Contains(got, "در Swagger اختیاری است") {
		t.Fatalf("comprehensive report: %s", got)
	}
	if field["effectiveContract"].(map[string]any)["required"] != false {
		t.Fatal("Swagger required changed")
	}
	dc := anyMap(field["documentContract"])
	dc["requiredKnown"] = false
	if got := docRequired(field); got != "اختیاری" {
		t.Fatalf("unknown source falls back to Swagger: %s", got)
	}
}

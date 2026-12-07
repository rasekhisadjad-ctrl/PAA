package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestResponsesListInputProtocolRegression(t *testing.T) {
	calls := 0
	withMockResponses(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		var data map[string]any
		if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		messages, ok := data["input"].([]any)
		if !ok || len(messages) != 1 {
			http.Error(w, `{"detail":"input must be a list"}`, 400)
			return
		}
		msg := anyMap(messages[0])
		if msg["role"] != "user" {
			http.Error(w, "missing user role", 400)
			return
		}
		parts := asSlice(msg["content"])
		if len(parts) != 1 || anyMap(parts[0])["type"] != "input_text" {
			http.Error(w, "invalid input_text", 400)
			return
		}
		writeSSE(w, `{"scenarios":[]}`)
	})
	out, err := callBoundedAI("fake-token", "fake-model", "JSON only", "داده فارسی و English text", 1000)
	if err != nil {
		t.Fatalf("provider rejected input: %v", err)
	}
	if out != `{"scenarios":[]}` || calls != 1 {
		t.Fatalf("unexpected response=%s calls=%d", out, calls)
	}
}
func TestNonRetryable400IsNotRetried(t *testing.T) {
	calls := 0
	withMockResponses(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Error(w, `{"detail":"invalid input"}`, 400)
	})
	_, err := callBoundedAI("token", "model", "", "hello", 1000)
	if err == nil || calls != 1 {
		t.Fatalf("400 retry policy violated: calls %d err %v", calls, err)
	}
}
func TestOriginalBankDocumentIsFullyReadAndScenariosPersistOffline(t *testing.T) {
	path := "/mnt/data/اصلاحیه-مستند درخواست المثنی(3).DOCX"
	swagger := "/mnt/data/CMS_OpenAPI_recovered(1).json"
	if _, err := os.Stat(path); err != nil {
		t.Skip("actual uploaded document not mounted")
	}
	doc, err := extractAPIDocText(path)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := parseSwaggerFile(swagger)
	if err != nil {
		t.Fatal(err)
	}
	endpoints := detectDocServices(doc)
	if len(endpoints) != 10 {
		t.Fatalf("expected ten business endpoints, got %d", len(endpoints))
	}
	services, conflicts := reconcileServices(endpoints, snap)
	base := map[string]any{"services": []any{}, "conflicts": []any{}, "scenarios": []any{}, "uiFields": []any{}, "businessRules": []any{}, "fieldMappings": []any{}, "dependencies": []any{}}
	for _, s := range services {
		base["services"] = append(asSlice(base["services"]), s)
	}
	for _, c := range conflicts {
		base["conflicts"] = append(asSlice(base["conflicts"]), c)
	}
	s, prose, err := inspectSourceDOCX(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(s) != 10 {
		t.Errorf("DOCX service matrix count =%d", len(s))
	}
	attachSourceEvidence(base, s, 1)
	evidenceFromProse(prose, base, 1)
	if len(asSlice(base["scenarios"])) < 10 {
		t.Fatalf("documented scenarios missing: %d", len(asSlice(base["scenarios"])))
	}
	if len(asSlice(base["businessRules"])) < 3 {
		t.Fatalf("source business rules missing")
	}
	if countFields(base) < 200 {
		t.Fatalf("response fields were lost, total %d", countFields(base))
	}
	if len(asSlice(base["fieldMappings"])) < 15 {
		t.Fatalf("UI to API mappings absent")
	}
	if len(asSlice(base["conflicts"])) > 70 {
		t.Fatalf("conflicts not grouped: %d", len(asSlice(base["conflicts"])))
	}
	result := servicePageHTML(base, anyMap(asSlice(base["services"])[0]))
	for _, text := range []string{"ثبت با شماره کارت قبلی", "اعمال تخفیف", "فقط API Doc", "سوئگر خروجی", "مغایرت‌های قرارداد"} {
		if !strings.Contains(result, text) {
			t.Errorf("service page missing %q", text)
		}
	}
	report := buildFullReportHTML(base)
	if !strings.Contains(report, "سناریوها و قواعد") || !strings.Contains(report, "Swagger + API Doc") {
		t.Fatal("main report missing consolidated source evidence")
	}
	fmt.Printf("REGRESSION: %d services, %d scenarios, %d rules, %d mappings, %d deps, %d fields, %d grouped conflicts\n", len(services), len(asSlice(base["scenarios"])), len(asSlice(base["businessRules"])), len(asSlice(base["fieldMappings"])), len(asSlice(base["dependencies"])), countFields(base), len(asSlice(base["conflicts"])))
}

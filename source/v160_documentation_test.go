package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func demoV160() map[string]any {
	return map[string]any{
		"services": []any{
			map[string]any{"serviceId": "SRV-001", "businessName": "جست‌وجوی پرونده تسهیلاتی", "usageType": "SEARCH", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/example/search"}, "requestFields": []any{map[string]any{"technicalName": "payState", "businessLabel": "وضعیت پرداخت", "documentContract": map[string]any{"dataType": "integer", "enumName": "PayStateEnum", "requiredKnown": true, "required": false, "validation": "مقدار باید از مقادیر مجاز انتخاب شود."}}}, "responseFields": []any{}},
			map[string]any{"serviceId": "SRV-002", "businessName": "مشاهده جزئیات پرونده", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/example/{id}"}, "requestFields": []any{}, "responseFields": []any{}},
		},
		"enums":         []any{map[string]any{"name": "PayStateEnum", "fieldRefs": []any{"payState"}}},
		"businessRules": []any{map[string]any{"statement": "در صورت موفقیت SRV-001، مشاهده SRV-002 مجاز است."}},
	}
}
func TestV160MarkdownExports(t *testing.T) {
	a := demoV160()
	dir := t.TempDir()
	if err := writeDeveloperMarkdown(a, dir, 177); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"Product_Analysis_Report_177.md", "01-service.md", "02-service.md"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatal(err)
		}
	}
	b, e := os.ReadFile(filepath.Join(dir, "01-service.md"))
	if e != nil {
		t.Fatal(e)
	}
	md := string(b)
	for _, required := range []string{"PayStateEnum", "## 3. ورودی سرویس", "## 5. اعتبارسنجی‌ها", "## 7. نواقص", "## 9. نمونه Response"} {
		if !strings.Contains(md, required) {
			t.Errorf("missing %q", required)
		}
	}
	if strings.Contains(md, "Monorepo") || strings.Contains(md,"سوئگر BFF") || strings.Contains(md,"## کنترل کیفیت پیش از ادغام") {
		t.Error("hardcoded source content path used")
	}
	if name := serviceDisplayName(a, "SRV-002"); name != "مشاهده جزئیات پرونده" {
		t.Fatalf("wrong service name %q", name)
	}
}
func TestV160CleanFieldRules(t *testing.T) {
	a := demoV160()
	f := anyMap(asSlice(anyMap(asSlice(a["services"])[0])["requestFields"])[0])
	rule := cleanedFieldRule(a, f)
	if strings.Contains(rule, "PayStateEnum") {
		t.Fatal("enum should be in values only")
	}
	if !strings.Contains(rule, "مقدار باید") {
		t.Fatalf("expected validation %s", rule)
	}
	if got := fieldEnumName(a, f); got != "PayStateEnum" {
		t.Fatal(got)
	}
	blank := map[string]any{"technicalName": "noRule", "documentContract": map[string]any{}}
	if s := cleanedFieldRule(a, blank); s != "" {
		t.Fatalf("empty rules should stay empty: %q", s)
	}
}

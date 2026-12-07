package main

import (
	"strings"
	"testing"
)

func TestEmptyTablesRemainHeadingsOnly(t *testing.T) {
	if got := confTableHTML([]string{"نام فیلد"}, nil); got != "" {
		t.Fatalf("empty Confluence table visible: %s", got)
	}
	if got := confTableHTML([]string{"نام فیلد"}, [][]string{{"  ", ""}}); got != "" {
		t.Fatalf("blank Confluence table visible: %s", got)
	}
	if got := docxTable([]string{"نام فیلد"}, nil); got != "" {
		t.Fatalf("empty DOCX table visible: %s", got)
	}
	if got := docxTable([]string{"نام فیلد"}, [][]string{{" "}}); got != "" {
		t.Fatalf("blank DOCX table visible: %s", got)
	}
	for label, got := range map[string]string{
		"fields":    fieldsHTMLFull(nil),
		"ui":        uiFieldsHTML(nil),
		"mapping":   mappingHTML(nil, true),
		"deps":      mappingHTML(nil, false),
		"conflicts": conflictsHTML(nil),
		"service":   serviceEvidenceFields(map[string]any{}, nil),
	} {
		if strings.Contains(got, "<table") {
			t.Fatalf("%s left an empty table: %s", label, got)
		}
	}
	sample := map[string]any{"serviceId": "SRV-1", "businessName": "سرویس تست", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/api/demo"}, "requestFields": []any{}, "responseFields": []any{}}
	h := confluenceServiceHTML(map[string]any{}, sample, "")
	if !strings.Contains(h, "پارامترهای ورودی") || !strings.Contains(h, "پارامترهای خروجی") {
		t.Fatal("section titles must be preserved")
	}
	if strings.Contains(h, "<th dir=\"rtl\">مقادیر</th>") {
		t.Fatal("empty input table still visible")
	}
	w := confluenceDOCXBody(map[string]any{}, sample)
	if !strings.Contains(w, "پارامترهای ورودی") {
		t.Fatal("DOCX section heading lost")
	}
	if strings.Contains(w, "مقادیر</w:t>") {
		t.Fatal("empty input table still visible in DOCX")
	}
}

func TestPopulatedRowsStillRender(t *testing.T) {
	h := confTableHTML([]string{"نام"}, [][]string{{"مقدار"}})
	if !strings.Contains(h, "<table") || !strings.Contains(h, "مقدار") {
		t.Fatal("populated Confluence table missing")
	}
	w := docxTable([]string{"نام"}, [][]string{{"مقدار"}})
	if !strings.Contains(w, "<w:tbl>") {
		t.Fatal("populated DOCX table missing")
	}
	h = buildFullReportHTML(map[string]any{"enums": []any{}, "configs": []any{}})
	if strings.Contains(h, "<th>Enum</th>") || strings.Contains(h, "<th>کلید</th>") {
		t.Fatal("empty summary Enum/Config table still visible")
	}
	if !strings.Contains(h, "جداول Enum مستندشده") || !strings.Contains(h, "Config های مستندشده") {
		t.Fatal("summary section headings removed")
	}
}

package main

import (
	"slices"
	"strings"
	"testing"
)

func TestPersianFieldNotes(t *testing.T) {
	raw := "شرط: در 契约 Swagger نوع ResultData آرایه است.؛ شرط: در خطا ResultData برابر null است.\nشرط: در خطا ResultData برابر null است.؛ نمونه: `契约؛x`"
	got := fieldNoteLines(raw)
	want := []string{"شرط: در سوئگر نوع ResultData آرایه است.", "شرط: در خطا ResultData برابر null است.", "نمونه: `契约؛x`"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := fieldNoteLines("در متن فارسی 文字 آمده."); !slices.Equal(got, []string{"در متن فارسی «عبارت نیازمند بازبینی» آمده."}) {
		t.Fatalf("unexpected handling of unknown text: %q", got)
	}
}

func TestFieldNotesAcrossDocumentFormats(t *testing.T) {
	field := map[string]any{
		"technicalName":     "ResultData",
		"effectiveContract": map[string]any{"dataType": "array"},
		"documentContract": map[string]any{
			"description": "شرط: در 契約 Swagger آرایه است.؛ شرط: در خطا ResultData برابر null است.",
			"validation":  "مقدار <tag> معتبر است.",
		},
	}
	service := map[string]any{"serviceId": "SRV-001", "businessName": "سرویس آزمایشی", "responseFields": []any{field}}
	model := map[string]any{"services": []any{service}}
	explanation := reportFieldExplanation(model, field)
	if strings.Count(explanation, "\n") != 2 {
		t.Fatalf("wanted three notes, got %q", explanation)
	}
	html := confluenceServiceHTML(model, service, "")
	word := confluenceDOCXBody(model, service)
	md := developerServiceMarkdown(model, service, 1, 1)
	for format, artifact := range map[string]string{"html": html, "docx": word, "md": md} {
		for _, required := range []string{"در سوئگر آرایه است.", "مقدار &lt;tag&gt; معتبر است."} {
			if !strings.Contains(artifact, required) {
				t.Errorf("%s missing %q", format, required)
			}
		}
		if strings.Contains(artifact, "契約") {
			t.Errorf("%s retained stray characters", format)
		}
	}
	if strings.Count(html, `class="field-rule-line"`) != 3 || !strings.Contains(word, "<w:br/>") || !strings.Contains(md, "<br><span") {
		t.Fatal("conditions did not get separate lines")
	}
}

func TestFieldNotesStayWithTheirService(t *testing.T) {
	field := map[string]any{"technicalName": "ResultData"}
	first := map[string]any{"serviceId": "SRV-001", "responseFields": []any{field}}
	second := map[string]any{"serviceId": "SRV-002", "responseFields": []any{field}}
	model := map[string]any{
		"services": []any{first, second},
		"businessRules": []any{
			map[string]any{"statement": "ResultData در خطا خالی است.", "serviceRefs": []any{"SRV-001"}},
			map[string]any{"statement": "ResultData شناسه دارد.", "serviceRefs": []any{"SRV-002"}},
			map[string]any{"statement": "ResultData آرایه است."},
		},
	}
	if got := docOutputRows(model, first)[0][4]; got != "شرط: ResultData در خطا خالی است." {
		t.Fatalf("mixed rules from different services: %q", got)
	}
	single := map[string]any{"services": []any{first}, "businessRules": model["businessRules"]}
	if got := docOutputRows(single, first)[0][4]; !strings.Contains(got, "ResultData آرایه است.") {
		t.Fatalf("lost attributable legacy rule: %q", got)
	}
}

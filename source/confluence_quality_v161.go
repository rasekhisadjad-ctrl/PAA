package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// An evidence audit accompanies exports. It is intentionally NOT a substitute
// for business approval or pixel-level comparison to a source Confluence page.
func writeConfluenceQualityReport(a map[string]any, dir string) error {
	type ServiceCheck struct {
		Service                 string   `json:"service"`
		Endpoint                string   `json:"endpoint"`
		RequestRows             int      `json:"requestRows"`
		ResponseRows            int      `json:"responseRows"`
		MissingPersianLabels    []string `json:"missingPersianLabels"`
		DuplicateRequestFields  []string `json:"duplicateRequestFields"`
		DuplicateResponseFields []string `json:"duplicateResponseFields"`
		UnverifiedEnumNames     []string `json:"unverifiedEnumNames"`
		UIEvidenceImageCount    int      `json:"uiEvidenceImageCount"`
		NeedsHumanReview        bool     `json:"needsHumanReview"`
	}
	checks := []ServiceCheck{}
	for _, sr := range asSlice(a["services"]) {
		s := anyMap(sr)
		c := anyMap(s["effectiveContract"])
		check := ServiceCheck{Service: pstr(s, "businessName", "technicalName"), Endpoint: pstr(c, "endpoint"), RequestRows: len(asSlice(s["requestFields"])), ResponseRows: len(asSlice(s["responseFields"])), MissingPersianLabels: []string{}, DuplicateRequestFields: []string{}, DuplicateResponseFields: []string{}, UnverifiedEnumNames: []string{}, UIEvidenceImageCount: len(docRelatedImages(a, s))}
		for _, side := range []struct {
			key string
			out *[]string
		}{{"requestFields", &check.DuplicateRequestFields}, {"responseFields", &check.DuplicateResponseFields}} {
			seen := map[string]bool{}
			for _, raw := range asSlice(s[side.key]) {
				f := anyMap(raw)
				key := strings.ToLower(pstr(f, "technicalName"))
				if key == "" {
					continue
				}
				if seen[key] {
					*side.out = append(*side.out, key)
				}
				seen[key] = true
				if docUIName(a, s, f) == "" {
					check.MissingPersianLabels = append(check.MissingPersianLabels, pstr(f, "technicalName"))
				}
				if side.key == "requestFields" {
					enum := fieldEnumName(a, f)
					if enum != "" {
						found := false
						for _, rawEnum := range asSlice(a["enums"]) {
							if strings.EqualFold(pstr(anyMap(rawEnum), "name"), enum) {
								found = true
								break
							}
						}
						if !found {
							check.UnverifiedEnumNames = append(check.UnverifiedEnumNames, enum)
						}
					}
				}
			}
		}
		check.NeedsHumanReview = len(check.MissingPersianLabels) > 0 || len(check.DuplicateRequestFields) > 0 || len(check.DuplicateResponseFields) > 0 || len(check.UnverifiedEnumNames) > 0 || check.Endpoint == ""
		checks = append(checks, check)
	}
	obj := map[string]any{
		"template":        "Confluence Manage Facility Accounts / v2026-10-20",
		"sections":        confluenceSectionOrder,
		"requestColumns":  []string{"ردیف", "نام فارسی", "معادل لاتین", "اجباری / اختیاری", "مقادیر", "نوع", "توضیحات"},
		"responseColumns": []string{"ردیف", "Sorting", "نام فارسی", "معادل لاتین", "توضیحات"},
		"precedence":      []string{"نام اثبات‌شده در تصویر یا طرح UI", "نام جدول UI مستند مبدأ", "عنوان فارسی تحلیل", "نام فنی (فقط برای شناسایی داخلی)"},
		"checks":          checks,
		"note":            "خروجی از نظر ساختار قالب قابل سنجش است؛ تطابق محتوایی و ظاهری صددرصد با سند مرجع بدون بازبینی انسانی اثبات نمی‌شود. فیلدهای مبهم باید Review شوند.",
	}
	data, e := json.MarshalIndent(obj, "", "  ")
	if e != nil {
		return e
	}
	return os.WriteFile(filepath.Join(dir, "CONFLUENCE_QUALITY_GATE.json"), data, 0644)
}

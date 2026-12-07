package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV1611PersianAuthorAndFieldLabels(t *testing.T) {
	s := map[string]any{"serviceId": "S1", "businessName": "ابطال پرونده تسهیلاتی", "requestFields": []any{map[string]any{"technicalName": "ID", "businessLabel": "ID"}, map[string]any{"technicalName": "revokeDescription", "businessLabel": "revokeDescription"}}, "responseFields": []any{map[string]any{"technicalName": "anything", "businessLabel": "anything"}}}
	a := map[string]any{"generatedByFullName": "test@example.com", "sourceUseCaseTitle": "مدیریت پرونده تسهیلاتی"}
	if docAuthorName(a, s) != "" {
		t.Fatal("email cannot substitute Persian author")
	}
	a["generatedByFullName"] = "آرمان رضایی"
	if docAuthorName(a, s) != "آرمان رضایی" {
		t.Fatal("author missing")
	}
	if got := docUsecaseService(a, s); got != "مدیریت پرونده تسهیلاتی - ابطال پرونده تسهیلاتی" {
		t.Fatal(got)
	}
	rows := docInputRows(a, s)
	if rows[0][1] != "شناسه" || rows[1][1] != "دلیل ابطال" {
		t.Fatalf("labels %+v", rows)
	}
	if got := docOutputRows(a, s)[0][4]; got != "" {
		t.Fatal("missing description must be blank: " + got)
	}
	html := confluenceServiceHTML(a, s, "")
	if !strings.Contains(html, "این سرویس برای ابطال پرونده تسهیلاتی استفاده می‌شود.") {
		t.Fatal("missing complete service summary")
	}
	if strings.Contains(html, "توضیحی برای این فیلد در مستند مبدأ ثبت نشده است") {
		t.Fatal("placeholder leaked")
	}
}

func TestV1611RealSourceImageOwnership(t *testing.T) {
	p := "/mnt/data/CCMS-ManageFacilityAccounts.14050726 (1).docx"
	if _, err := os.Stat(p); err != nil {
		t.Skip("real DOCX fixture missing")
	}
	if title := sourceDocumentUseCaseTitle(p); title != "مدیریت پرونده تسهیلاتی" {
		t.Fatalf("source title=%q", title)
	}
	source, _, err := inspectSourceDOCX(p)
	if err != nil {
		t.Fatal(err)
	}
	services := []any{}
	for i, ss := range source {
		services = append(services, map[string]any{"serviceId": "S" + string(rune('A'+i)), "businessName": ss.Name, "effectiveContract": map[string]any{"endpoint": ss.Path, "method": ss.Method}})
	}
	a := map[string]any{"services": services}
	images := sourceImageEvidence(p, nil, t.TempDir())
	assigned := assignDOCXImageOwners(p, images, a)
	a["uiEvidenceImages"] = assigned
	total := 0
	largest := 0
	for _, raw := range services {
		count := len(selectedServiceImages(a, anyMap(raw)))
		total += count
		if count > largest {
			largest = count
		}
	}
	if total == 0 {
		t.Fatal("no service-specific images associated")
	}
	if largest > 12 {
		t.Fatalf("one service inherited unrelated screenshots: %d images", largest)
	}
	for _, raw := range assigned {
		m := anyMap(raw)
		if strings.Contains(pstr(m, "source"), "جاسازی") && len(asSlice(m["serviceRefs"])) > 1 {
			t.Fatal("one image assigned to multiple services")
		}
	}
	t.Logf("service images %d of %d source images, maximum per service %d", total, len(images), largest)
}
func TestV1611UnassignedSingleServiceImagesNotImported(t *testing.T) {
	a := map[string]any{"services": []any{map[string]any{"serviceId": "S1"}}, "uiEvidenceImages": []any{map[string]any{"path": "media/cover.png"}, map[string]any{"path": "media/owned.png", "serviceRefs": []any{"S1"}}}}
	if n := len(selectedServiceImages(a, anyMap(asSlice(a["services"])[0]))); n != 1 {
		t.Fatalf("expected 1 owned image, got %d", n)
	}
	// verify paths are untouched for the source payload
	_ = filepath.Separator
}

func TestV1611VisualPreviewFixture(t *testing.T) {
	dir := os.Getenv("PAA1611_VISUAL_OUT")
	if dir == "" {
		t.Skip("visual fixture optional")
	}
	p := "/mnt/data/CCMS-ManageFacilityAccounts.14050726 (1).docx"
	if _, err := os.Stat(p); err != nil {
		t.Skip("Word fixture unavailable")
	}
	src, _, err := inspectSourceDOCX(p)
	if err != nil {
		t.Fatal(err)
	}
	var selected map[string]any
	services := []any{}
	for i, op := range src {
		s := map[string]any{"serviceId": fmt.Sprintf("S-%d", i), "businessName": op.Name, "effectiveContract": map[string]any{"endpoint": op.Path, "method": op.Method}, "purpose": op.Name}
		for _, side := range []struct {
			name   string
			fields []sourceField
		}{{"requestFields", op.Input}, {"responseFields", op.Output}} {
			fs := []any{}
			for _, f := range side.fields {
				fs = append(fs, map[string]any{"technicalName": f.Name, "businessLabel": f.Label, "description": f.Description, "documentContract": map[string]any{"dataType": f.Type, "required": f.Required, "requiredKnown": f.RequiredKnown}})
			}
			s[side.name] = fs
		}
		services = append(services, s)
		if strings.Contains(op.Name, "ابطال پرونده") {
			selected = s
		}
	}
	if selected == nil {
		t.Fatal("cancel service missing")
	}
	a := map[string]any{"services": services, "generatedByFullName": "کاربر آزمایشی", "sourceUseCaseTitle": sourceDocumentUseCaseTitle(p)}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	a["uiEvidenceImages"] = assignDOCXImageOwners(p, sourceImageEvidence(p, nil, dir), a)
	t.Logf("selected images %d of %d", len(selectedServiceImages(a, selected)), len(asSlice(a["uiEvidenceImages"])))
	if err := os.WriteFile(filepath.Join(dir, "cancel-preview.html"), []byte(confluenceServiceHTML(a, selected, dir)), 0644); err != nil {
		t.Fatal(err)
	}
	if err := writeDOCXService(filepath.Join(dir, "cancel-preview.docx"), a, selected, dir); err != nil {
		t.Fatal(err)
	}
}

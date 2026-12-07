package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBusinessImageBatch(t *testing.T) {
	a, _, run, token := dsFixture(t)
	url := fmt.Sprintf("/api/businesses/%d/sources", run.BusinessID)
	upload := func(names []string, images ...[]byte) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		if err := writer.WriteField("source_type", "UI_IMAGE"); err != nil {
			t.Fatal(err)
		}
		for i, data := range images {
			part, err := writer.CreateFormFile("file", names[i])
			if err != nil {
				t.Fatal(err)
			}
			if _, err := part.Write(data); err != nil {
				t.Fatal(err)
			}
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", url, &body)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		out := httptest.NewRecorder()
		assistantFixtureHTTP(t, a, out, req)
		return out
	}
	picture := func(red uint8) []byte {
		img := image.NewRGBA(image.Rect(0, 0, 4, 4))
		img.SetRGBA(0, 0, color.RGBA{R: red, A: 255})
		var data bytes.Buffer
		if err := png.Encode(&data, img); err != nil {
			t.Fatal(err)
		}
		return data.Bytes()
	}
	first, second, third := picture(100), picture(200), picture(250)
	if out := upload([]string{"one.png", "two.png"}, first, second); out.Code != 200 {
		t.Fatalf("batch: %d %s", out.Code, out.Body.String())
	}
	if out := upload([]string{"three.png", "invalid.png"}, third, []byte("text")); out.Code != 400 {
		t.Fatalf("invalid batch: %d %s", out.Code, out.Body.String())
	}
	if out := upload([]string{"duplicate.png"}, first); out.Code != 200 || !strings.Contains(out.Body.String(), "UNCHANGED") {
		t.Fatalf("duplicate: %d %s", out.Code, out.Body.String())
	}
	a.store.mu.Lock()
	a.store.repairSourceStateLocked()
	sources := append([]BusinessSource(nil), a.store.state.Sources...)
	a.store.mu.Unlock()
	if len(sources) != 2 || !sources[0].IsCurrent || !sources[1].IsCurrent {
		t.Fatalf("active evidence after repair: %+v", sources)
	}
	dir := filepath.Dir(sources[0].Path)
	stored, err := os.ReadDir(dir)
	if err != nil || len(stored) != 2 {
		t.Fatalf("stored files: %v %v", stored, err)
	}
	if got := sourceImageEvidence("", []string{sources[0].Path, sources[1].Path}, t.TempDir()); len(got) != 2 {
		t.Fatalf("analysis evidence count: %d", len(got))
	}
	if code, body := dsReq(t, a, "DELETE", fmt.Sprintf("%s/%d", url, sources[0].ID), token, ""); code != 200 {
		t.Fatalf("delete: %d %s", code, body)
	}
	if after := a.store.state.Sources; len(after) != 1 || after[0].ID != sources[1].ID || !after[0].IsCurrent {
		t.Fatalf("remaining evidence: %+v", after)
	}
}

func TestAssistantDockAndStagePresentation(t *testing.T) {
	for file, markers := range map[string][]string{
		"assistant.css":        {"body.as-open:not(.as-full) .main", "margin-inline-end: 540px", "white-space: nowrap"},
		"app.js":               {`data-paa-field="stage" dir="ltr"`, "stageEnglish(r.stage, r.status)"},
		"analysis_floating.js": {"stageEnglish(r.stage, r.status)"},
	} {
		data, err := os.ReadFile(filepath.Join("web", file))
		if err != nil {
			t.Fatal(err)
		}
		for _, marker := range markers {
			if !strings.Contains(string(data), marker) {
				t.Errorf("%s missing %q", file, marker)
			}
		}
	}
}

func TestAutomaticExportTheme(t *testing.T) {
	data, err := os.ReadFile("web/export_identity.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "document.documentElement.dataset.theme") || strings.Contains(string(data), "showModal") {
		t.Fatal("downloads must use the active page theme")
	}
	for _, theme := range []string{"dotin", "system"} {
		r := httptest.NewRequest("GET", "/file?exportStyle="+theme, nil)
		if got := requestedExportStyle(r); got != theme {
			t.Errorf("theme %s: %s", theme, got)
		}
	}
}

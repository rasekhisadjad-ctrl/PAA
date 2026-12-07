package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDirectCodeAndCompressedSource(t *testing.T) {
	for _, name := range []string{"handler.go", "code.tar", "code.tgz"} {
		var source bytes.Buffer
		const body = "func evidence() {}\n"
		if name == "handler.go" {
			source.WriteString(body)
		} else {
			var destination io.Writer = &source
			var zip *gzip.Writer
			if name == "code.tgz" {
				zip = gzip.NewWriter(&source)
				destination = zip
			}
			writer := tar.NewWriter(destination)
			if err := writer.WriteHeader(&tar.Header{Name: "./src/handler.go", Mode: 0600, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(writer, body); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			if zip != nil {
				if err := zip.Close(); err != nil {
					t.Fatal(err)
				}
			}
		}
		file := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(file, source.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		index, err := indexSourceAsset(context.Background(), file, name)
		if err != nil || !strings.Contains(index, "handler.go:1 func evidence") {
			t.Fatalf("%s: %q %v", name, index, err)
		}
	}
}

func TestGitHubTrackedSourceSelection(t *testing.T) {
	for _, tc := range []struct{ url, branch, ref, file string }{
		{"acme/repo", "", "", ""},
		{"https://github.com/acme/repo/tree/main/src/service", "", "main", "src/service"},
		{"https://github.com/acme/repo/blob/release/v2/src/main.go#L8", "release/v2", "release/v2", "src/main.go"},
		{"https://raw.githubusercontent.com/acme/repo/main/src/main.go", "", "main", "src/main.go"},
		{"https://raw.githubusercontent.com/acme/repo/refs/heads/main/src/main.go", "", "main", "src/main.go"},
	} {
		got, ref, file, err := githubRepositorySelection(tc.url, tc.branch)
		if err != nil || got != "acme/repo" || ref != tc.ref || file != tc.file {
			t.Fatalf("%s got %s %s %s %v", tc.url, got, ref, file, err)
		}
	}
}

func TestSaveCombinedTextAndHintFiles(t *testing.T) {
	a := testApp(t, false)
	a.store.state.Teams = []Team{{ID: 1, Name: "Team"}}
	a.store.state.Businesses = []BusinessNode{{ID: 2, TeamID: 1, Name: "Business"}}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("hint", "typed clue"); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"first.txt", "second.md"} {
		part, err := writer.CreateFormFile("file", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(part, []string{"first clue", "second clue"}[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.SetPathValue("id", "2")
	out := httptest.NewRecorder()
	a.uploadCombinedHint(out, req, &User{ID: 1, Role: "ADMIN"})
	if out.Code != 200 {
		t.Fatalf("%d: %s", out.Code, out.Body.String())
	}
	hint := a.store.currentSourceLocked(2, "ANALYSIS_HINT")
	data, err := os.ReadFile(hint.Path)
	if err != nil {
		t.Fatal(err)
	}
	context := focusAnalysisHint(string(data), "")
	for _, text := range []string{"typed clue", "first clue", "second clue"} {
		if !strings.Contains(context, text) {
			t.Fatalf("missing %s from %s", text, context)
		}
	}
}

func TestFormalSwaggerReportNotes(t *testing.T) {
	a := map[string]any{"hasAPIDoc": false, "documentLanguage": "fa"}
	f := map[string]any{"technicalName": "code", "swaggerConstraints": map[string]any{"maxLength": "12"}}
	if got := reportFieldExplanation(a, f); !strings.Contains(got, "حداکثر طول: 12 نویسه") {
		t.Fatal(got)
	}
	if got := formalTechnicalNotes(a, "Condition must not be empty."); got != "فیلد «Condition» نباید خالی باشد." {
		t.Fatal(got)
	}
}

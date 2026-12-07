package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackendEvidenceSelection(t *testing.T) {
	index := "src/Card.java:4 @RequestMapping(\"/card\")\nsrc/Card.java:10 @GetMapping(\"/status\")\n"
	ops := codeEndpoints(index)
	if len(ops) != 1 || ops[0].Path != "/card/status" {
		t.Fatalf("routes: %+v", ops)
	}
	if got := scopedCodeIndex(strings.Repeat(index, 1000), "/card/status"); len(got) > 10000 || !strings.Contains(got, "GetMapping") {
		t.Fatal("evidence scope or limit")
	}
}
func TestProviderAvailabilityIsolation(t *testing.T) {
	a := testApp(t, false)
	a.store.state.AIConnections = []AIConnection{{ID: 15, UserID: 1, Status: "CONNECTED", EncAccess: "preserved", IsDefault: true}, {ID: 16, UserID: 1, Status: "CONNECTED"}}
	change := func(user int, body string) int {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.SetPathValue("id", "15")
		w := httptest.NewRecorder()
		a.handleAIAvailability(w, r, &User{ID: user})
		return w.Code
	}
	if change(2, `{"enabled":false}`) != 404 || change(1, `{"enabled":false}`) != 200 || a.store.defaultAILocked(1).ID != 16 {
		t.Fatal("user isolation or fallback")
	}
	if change(1, `{"enabled":true}`) != 200 || a.store.state.AIConnections[0].EncAccess != "preserved" || a.store.defaultAILocked(1).ID != 16 {
		t.Fatal("reenable disturbed credentials or priority")
	}
}

func TestCodeFolderStreamsManyFiles(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for i := 0; i < 47657; i++ {
		name := url.PathEscape(fmt.Sprintf("project/src/Card%d.java", i))
		part, err := writer.CreateFormFile("file", name)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(part, "@GetMapping(\"/card%d\")\n", i)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("POST", "/", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	folder, index, err := indexCodeFolder(request)
	if err != nil || folder != "project" || !strings.Contains(index, "Card47656.java:1") {
		t.Fatalf("folder=%q error=%v", folder, err)
	}
}

func TestCodeZIPKeepsLargeProjectSource(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "source.zip")
	file, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for n := 0; n < 47657; n++ {
		if _, err := writer.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("project/target/%d.class", n), Method: zip.Store}); err != nil {
			t.Fatal(err)
		}
	}
	src, err := writer.Create("project/src/Card.java")
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(src, `@GetMapping("/cards")`)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	index, err := collectCodeIndex(archive)
	if err != nil || !strings.Contains(index, "src/Card.java") {
		t.Fatalf("expected source, got %q: %v", index, err)
	}
}

func TestSourceIntakeErrorPresentationWiring(t *testing.T) {
	script, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"paa-error-dialog", "dialog.showModal()", "aria-describedby", "if(type==='error'){paaShowError(msg)", "method=\"dialog\""} {
		if !strings.Contains(string(script), expected) {
			t.Fatalf("error dialog wiring missing %q", expected)
		}
	}
}

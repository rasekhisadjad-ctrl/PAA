package main

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestV198PrimaryOperationRowsNotExamples(t *testing.T) {
	sample := `
2.1 پردازش درخواست دسته‌ای
POST /api/v1/batch/batch-requests/process Bearer Token
نمونه درخواست
POST /api/v1/batch/batch-requests/process
3.1 دریافت نام سرویس
GET }/api/v1/batch/service-names/{id Bearer Token
نمونه فراخوانی
GET /api/v1/batch/service-names/1
3.2 به‌روزرسانی نام سرویس
PUT }/api/v1/batch/service-names/{id Bearer Token
3.3 حذف نام سرویس
DELETE }/api/v1/batch/service-names/{id Bearer Token
نمونه فراخوانی
DELETE /api/v1/batch/service-names/1
3.4 جست‌وجوی نام‌های سرویس
GET /api/v1/batch/service-names Bearer Token
3.5 ایجاد نام سرویس
POST /api/v1/batch/service-names Bearer Token
4.1 دریافت آیتم دسته‌ای
GET /api/v1/batch/batch-items/{uuid} Bearer Token
نمونه فراخوانی
GET /api/v1/batch/batch-items/550e8400-e29b-41d4-a716-446655440000
4.2 به‌روزرسانی آیتم دسته‌ای
PUT }/api/v1/batch/batch-items/{uuid Bearer Token
4.3 حذف آیتم دسته‌ای
DELETE }/api/v1/batch/batch-items/{uuid Bearer Token
4.4 جست‌وجوی آیتم‌های دسته‌ای
GET /api/v1/batch/batch-items Bearer Token
4.5 ایجاد آیتم دسته‌ای
POST /api/v1/batch/batch-items Bearer Token
4.6 اجرای آیتم دسته‌ای
POST /api/v1/batch/batch-items/{uuid}/execute Bearer Token
نمونه فراخوانی
POST /api/v1/batch/batch-items/550e8400-e29b-41d4-a716-446655440000/execute
5.1 دریافت کلیدهای دسترسی
GET /api/v1/batch/access Bearer Token
`
	got := detectDocServices(sample)
	if len(got) != 13 {
		t.Fatalf("expected 13 distinct operations, got %d: %#v", len(got), got)
	}
	if got[1].Path != "/api/v1/batch/service-names/{id}" || got[1].BusinessName != "دریافت نام سرویس" {
		t.Fatalf("missing canonical route/title: %+v", got[1])
	}
	for _, s := range got {
		if strings.Contains(s.Path, "550e") || strings.HasSuffix(s.Path, "/1") {
			t.Fatalf("sample request selected: %+v", s)
		}
		if s.BusinessName == "" {
			t.Fatalf("missing service title: %+v", s)
		}
	}
}
func TestV198OzoneSourcePDF13(t *testing.T) {
	fixture := "/mnt/data/ozone_document.pdf"
	if _, err := os.Stat(fixture); err != nil {
		t.Skip("external document not mounted")
	}
	got, err := previewSourceServices(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 13 {
		for _, v := range got {
			t.Logf("%s %s %s", v.Method, v.Path, v.BusinessName)
		}
		t.Fatalf("document defined 13 operations but parsed %d", len(got))
	}
	counts := map[string]int{}
	for _, v := range got {
		t.Logf("operation: %s %s / %s", v.Method, v.Path, v.BusinessName)
	}
	for _, v := range got {
		if v.BusinessName == "" {
			t.Fatal("no title")
		}
		switch {
		case strings.Contains(v.Path, "batch-requests"):
			counts["request"]++
		case strings.Contains(v.Path, "service-names"):
			counts["name"]++
		case strings.Contains(v.Path, "batch-items"):
			counts["item"]++
		case strings.Contains(v.Path, "/access"):
			counts["access"]++
		}
	}
	if counts["request"] != 1 || counts["name"] != 5 || counts["item"] != 6 || counts["access"] != 1 {
		t.Fatalf("wrong group counts %#v", counts)
	}
}
func TestV198ScreensaverWaitsFullMinute(t *testing.T) {
	b, e := os.ReadFile("web/app.js")
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(b), "Date.now()-lastAnalysisInteraction<60000") {
		t.Fatal("screen-saver must wait 60 sec of inactivity")
	}
	if !strings.Contains(string(b), `if(/^\/analysis\/\d+$/.test(path))registerAnalysisInteraction();`) {
		t.Fatal("navigation must reset idle interval")
	}
}

func TestV198PickerUsesServiceTitlesOnly(t *testing.T) {
	b, e := os.ReadFile("web/app.js")
	if e != nil {
		t.Fatal(e)
	}
	text := string(b)
	if !strings.Contains(text, "${esc(s.title)} (${esc(s.method)})") {
		t.Fatal("service selector does not display document title")
	}
	if strings.Contains(text, "${esc(s.title)} — ${esc(s.method)} ${esc(s.endpoint)}") {
		t.Fatal("endpoint appended to operation label")
	}
}

func TestV198SemanticJSONRequiresMeaningfulKeys(t *testing.T) {
	if !completeSemanticJSON(`{"scenarios":[]}`) {
		t.Fatal("valid semantic JSON rejected")
	}
	if completeSemanticJSON(`{"foo":1}`) || completeSemanticJSON(`{"scenarios":[`) {
		t.Fatal("non-semantic/incomplete JSON accepted")
	}
}

func TestV198SSEDroppedTerminalEventKeepsValidJSON(t *testing.T) {
	withMockResponses(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"type":"response.output_text.delta","delta":"{\"scenarios\":[]}"}`+"\n\n")
	})
	out, err := callResponsesStreamOnce("test-key", map[string]any{"model": "test", "stream": true})
	if err != nil || out != `{"scenarios":[]}` {
		t.Fatalf("valid JSON discarded after SSE terminal event lost: %q %v", out, err)
	}
}

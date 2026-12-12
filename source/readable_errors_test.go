package main

import (
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
)

func TestPublicFailureClassification(t *testing.T) {
	for _, tc := range []struct{ raw, code string }{
		{`AI Provider is not usable: Post "https://auth.openai.com/api/accounts/oauth/token": dial tcp 192.0.2.1:443: connectex: No connection could be made because the target machine actively refused it. Reconnect it in Settings.`, "AI_OAUTH_NETWORK"},
		{"ChatGPT token refresh: context deadline exceeded", "AI_OAUTH_TIMEOUT"},
		{"ChatGPT token refresh failed: HTTP 400 invalid_grant", "AI_AUTH"},
		{"AI Provider is not usable: authorization failed", "AI_CONNECTION"},
		{"دریافت مدل‌های AI ناموفق بود: HTTP 429 with SECRET_FIXTURE", "RATE_LIMIT"},
		{"Documentation rendering failed: private/path", "OUTPUT_GENERATION"},
		{`Export rendering failed: write C:\private\SECRET_FIXTURE.html: There is not enough space on the disk.`, "STORAGE_FULL"},
		{"write /private/SECRET_FIXTURE: no space left on device", "STORAGE_FULL"},
		{"AI provider output: The disk is full.", "STORAGE_FULL"},
		{"دامنهٔ بخش در مستند مبنا پیدا نشد.", "ANALYSIS_SCOPE"},
		{"بارگذاری فایل الزامی است", ""},
	} {
		if issue := publicIssue(tc.raw); issue != tc.code {
			t.Errorf("%q: got %q want %q", tc.raw, issue, tc.code)
		}
	}
	if got := publicDiagnostic(`Export rendering failed: C:\private\SECRET_FIXTURE: There is not enough space on the disk.`); got != "STORAGE_FULL" {
		t.Fatalf("disk-full diagnostic must be safe: %q", got)
	}
	w := httptest.NewRecorder()
	localizedErrorResponse(w, 400, `اتصال OpenAI ناموفق بود: dial tcp 192.0.2.1:443: connect: connection refused SECRET_FIXTURE`)
	if body := w.Body.String(); !strings.Contains(body, "NETWORK_REFUSED") || strings.Contains(body, "SECRET_FIXTURE") || strings.Contains(body, "192.0.2.1") {
		t.Fatalf("unsafe technical response: %s", body)
	}
}

func TestReadableErrorPresentation(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is unavailable")
	}
	if out, err := exec.Command(node, "--test", "tests/readable-errors.test.cjs").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

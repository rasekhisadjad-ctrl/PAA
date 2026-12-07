package main

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestV176DiagnosticsSafeStructuredHTTP(t *testing.T) {
	base := map[string]any{}
	recordAIChunkFailure(base, 42, "DOC:0", errors.New("HTTP 503: token SECRET_DO_NOT_LOG"), 250*time.Millisecond)
	got := anyMap(anyMap(base["aiChunkDiagnostics"])["DOC:0"])
	if asInt(got["httpStatus"]) != 503 || asInt(got["elapsedMs"]) != 250 || pstr(got, "recordedAt") == "" {
		t.Fatalf("missing safe diagnostics: %v", got)
	}
	if !asBool(got["retryable"]) {
		t.Fatal("HTTP 503 should be marked retryable")
	}
	if strings.Contains(strings.ToLower(pstr(got, "summary")), "secret") {
		t.Fatal("sensitive provider text leaked")
	}
}

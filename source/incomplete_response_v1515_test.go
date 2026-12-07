package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestIncompleteAIReasonOutputCapRetriesOnceWithMoreTokens(t *testing.T) {
	calls := 0
	withMockResponses(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "text/event-stream")
		if calls == 1 {
			if asInt(body["max_output_tokens"]) != 8500 {
				t.Errorf("original budget changed %v", body)
			}
			fmt.Fprintln(w, `data: {"type":"response.incomplete","response":{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"}}}`)
			return
		}
		if asInt(body["max_output_tokens"]) != 16000 {
			t.Errorf("no bounded retry budget: %v", body)
		}
		writeSSE(w, `{"businessRules":[],"scenarios":[]}`)
	})
	out, err := callBoundedAI("key", "test", "instr", "input", 8500)
	if err != nil || !strings.Contains(out, "scenarios") || calls != 2 {
		t.Fatalf("failed safe retry %d: %q %v", calls, out, err)
	}
}
func TestIncompleteAIOutputCapStopsAfterSingleExpandedRetry(t *testing.T) {
	calls := 0
	withMockResponses(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"type":"response.incomplete","response":{"incomplete_details":{"reason":"max_output_tokens"}}}`)
	})
	_, err := callBoundedAI("key", "test", "instr", "input", 8500)
	if err == nil || calls != 2 || !strings.Contains(err.Error(), "سقف توکن") {
		t.Fatalf("unexpected repeats %d %v", calls, err)
	}
}
func TestIncompleteAIContentFilterNoRetry(t *testing.T) {
	calls := 0
	withMockResponses(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"type":"response.incomplete","response":{"incomplete_details":{"reason":"content_filter"}}}`)
	})
	_, err := callBoundedAI("key", "test", "instr", "input", 8500)
	if err == nil || calls != 1 || !strings.Contains(err.Error(), "content_filter") {
		t.Fatalf("unexpected retry %d %v", calls, err)
	}
}

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Kept injectable to test the actual Responses/SSE protocol without network access.
var analysisResponsesURL = openAIBase + "/responses"
var analysisRequestTimeout = 10 * time.Minute

// The Responses endpoint used by the configured provider requires an array of
// user messages. A raw string caused HTTP 400: "input must be a list".
func responsesUserInput(text string) []any {
	return []any{map[string]any{"role": "user", "content": []any{map[string]any{"type": "input_text", "text": text}}}}
}

// Errors from a single segment must not erase other already extracted segments.
// Retrying is only appropriate for transport/timeout and 429/5xx failures.
type transientAIError struct {
	message    string
	retryAfter time.Duration
}

func (e transientAIError) Error() string { return e.message }

// An incomplete streamed model response is a provider-side stop, not a transport
// timeout. Repeating the exact same request wastes tokens and returns the same error.
type incompleteAIError struct{ reason string }

func (e incompleteAIError) Error() string {
	if e.reason == "max_output_tokens" {
		return "پاسخ هوش مصنوعی به سقف توکن خروجی مدل رسید (response.incomplete: max_output_tokens)."
	}
	if e.reason == "content_filter" {
		return "پاسخ هوش مصنوعی به دلیل محدودیت محتوای سرویس متوقف شد (response.incomplete: content_filter)."
	}
	return "پاسخ هوش مصنوعی کامل نشد (response.incomplete: " + e.reason + ")."
}
func incompleteReason(m map[string]any) string {
	r := anyMap(m["response"])
	details := anyMap(r["incomplete_details"])
	if reason := pstr(details, "reason"); reason != "" {
		return reason
	}
	if e := anyMap(m["error"]); len(e) > 0 {
		return pstr(e, "code", "type", "message")
	}
	return "unknown"
}

func callBoundedAI(token, model, instructions, input string, maxTokens int, meters ...*UsageMeter) (string, error) {
	if maxTokens <= 0 {
		maxTokens = 3600
	}
	body := map[string]any{"model": model, "instructions": instructions, "input": responsesUserInput(input),
		"max_output_tokens": maxTokens, "stream": true, "store": false}
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if meter := pickMeter(meters); meter != nil && meter.ctx != nil && meter.ctx.Err() != nil {
			return "", meter.ctx.Err()
		}
		text, err := callResponsesStreamOnce(token, body, meters...)
		if err == nil {
			return text, nil
		}
		last = err
		var inc incompleteAIError
		if errors.As(err, &inc) {
			// Only a known output-token cap can benefit from a single larger retry.
			// Other causes need Review/provider action, not blind repeated billing.
			if inc.reason == "max_output_tokens" && !isCompatibleTransportToken(token) && asInt(body["max_output_tokens"]) < 16000 {
				body["max_output_tokens"] = 16000
				return callResponsesStreamOnce(token, body, meters...)
			}
			return "", err
		}
		var t transientAIError
		if !errors.As(err, &t) {
			return "", err
		}
		if attempt < 2 {
			pause := time.Duration(1<<attempt) * time.Second
			if t.retryAfter > pause {
				pause = t.retryAfter
			}
			if pause > 20*time.Second {
				pause = 20 * time.Second
			}
			if meter := pickMeter(meters); meter != nil && meter.ctx != nil {
				timer := time.NewTimer(pause)
				select {
				case <-timer.C:
				case <-meter.ctx.Done():
					if !timer.Stop() {
						<-timer.C
					}
					return "", meter.ctx.Err()
				}
			} else {
				time.Sleep(pause)
			}
		}
	}
	return "", fmt.Errorf("پس از ۳ تلاش، سرویس هوش مصنوعی پاسخ کامل نداد: %w", last)
}

// If a proxy drops the final SSE control event after a complete, valid JSON
// answer, the evidence must not be discarded and billed for again. Partial or
// arbitrary JSON is NOT accepted as a complete semantic result.
func completeSemanticJSON(s string) bool {
	var decoded map[string]any
	if json.Unmarshal([]byte(strings.TrimSpace(s)), &decoded) != nil || len(decoded) == 0 {
		return false
	}
	for _, key := range []string{"scenarios", "businessRules", "uiFields", "serviceEnrichments", "dependencies", "fieldMappings", "traceability", "aggregateCandidates", "configs", "enums"} {
		if _, ok := decoded[key]; ok {
			return true
		}
	}
	return false
}

func callResponsesStreamOnce(token string, body map[string]any, meters ...*UsageMeter) (string, error) {
	if isCompatibleTransportToken(token) {
		return compatibleChat(token, body, meters...)
	}
	bb, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	parent := context.Background()
	if meter := pickMeter(meters); meter != nil && meter.ctx != nil {
		parent = meter.ctx
	}
	ctx, cancel := context.WithTimeout(parent, analysisRequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", analysisResponsesURL, bytes.NewReader(bb))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", transientAIError{message: fmt.Sprintf("مهلت ارتباط با AI به پایان رسید یا ارتباط قطع شد: %v", err)}
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
		msg := fmt.Sprintf("HTTP %d: %s", resp.StatusCode, truncate(string(b), 400))
		return "", classifyHTTPStatus(resp.StatusCode, msg)
	}
	var observed AIUsage
	var measured bool
	defer func() {
		if m := pickMeter(meters); m != nil {
			m.Record(observed, measured)
		}
	}()
	typ := resp.Header.Get("Content-Type")
	if strings.Contains(typ, "application/json") {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			return "", fmt.Errorf("پاسخ JSON هوش مصنوعی معتبر نیست: %w", err)
		}
		observed, measured = usageFromPayload(m["usage"])
		if asString(m["status"]) == "incomplete" {
			return "", incompleteAIError{reason: incompleteReason(map[string]any{"response": m})}
		}
		if output := strings.TrimSpace(extractResponseText(m)); output != "" {
			return output, nil
		}
		return "", errors.New("پاسخ AI خالی است")
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64<<10), 8<<20)
	var output strings.Builder
	complete := false
	var failed string
	var incomplete *incompleteAIError
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" || payload == "[DONE]" {
			continue
		}
		var event map[string]any
		if json.Unmarshal([]byte(payload), &event) != nil {
			continue
		}
		etype := asString(event["type"])
		switch etype {
		case "response.output_text.delta":
			output.WriteString(asString(event["delta"]))
		case "response.completed":
			observed, measured = usageFromPayload(anyMap(event["response"])["usage"])
			complete = true
			if output.Len() == 0 {
				output.WriteString(extractResponseText(anyMap(event["response"])))
			}
		case "response.incomplete":
			v := anyMap(event["response"])
			observed, measured = usageFromPayload(v["usage"])
			incomplete = &incompleteAIError{reason: incompleteReason(event)}
		case "response.failed", "error":
			e := anyMap(event["response"])
			failed = asString(anyMap(e["error"])["message"])
			if failed == "" {
				failed = "سرویس هوش مصنوعی درخواست را ناموفق اعلام کرد"
			}
		}
	}
	streamErr := scanner.Err()
	if incomplete != nil {
		return "", *incomplete
	}
	if failed != "" {
		return "", errors.New("پاسخ ناموفق از سرویس AI: " + truncate(failed, 250))
	}
	if streamErr != nil {
		if completeSemanticJSON(output.String()) {
			return strings.TrimSpace(output.String()), nil
		}
		return "", transientAIError{message: fmt.Sprintf("پاسخ جریانی AI ناقص ماند: %v", streamErr)}
	}
	if !complete {
		if completeSemanticJSON(output.String()) {
			return strings.TrimSpace(output.String()), nil
		}
		return "", transientAIError{message: "پاسخ جریانی هوش مصنوعی پیش از دریافت رویداد پایان قطع شد"}
	}
	if strings.TrimSpace(output.String()) == "" {
		return "", errors.New("پاسخ هوش مصنوعی خالی بود")
	}
	return strings.TrimSpace(output.String()), nil
}

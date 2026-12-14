package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// OpenAI-compatible SSE handling, enabled only by a user's explicit streaming
// preference. Usage is provider-reported, never estimated.
func readEnterpriseSSE(reader io.Reader, meter *UsageMeter) (string, error) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64<<10), 4<<20)
	var output strings.Builder
	seen := false
	stopReason := ""
	finishedStream := false
	var usage map[string]any
	defer func() {
		if meter != nil {
			u, ok := usageFromPayload(usage)
			meter.Record(u, ok)
		}
	}()
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		content := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if content == "[DONE]" {
			finishedStream = true
			break
		}
		if content == "" {
			continue
		}
		var event struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Usage map[string]any `json:"usage"`
			Error map[string]any `json:"error"`
		}
		if json.Unmarshal([]byte(content), &event) != nil {
			continue
		}
		if len(event.Error) > 0 {
			return "", errors.New("سرویس سازمانی جریان پاسخ را با خطا متوقف کرد")
		}
		if len(event.Usage) > 0 {
			usage = event.Usage
		}
		for _, choice := range event.Choices {
			if choice.Delta.Content != "" {
				output.WriteString(choice.Delta.Content)
				seen = true
			}
			if choice.FinishReason != "" {
				finishedStream = true
				stopReason = choice.FinishReason
			}
		}
		if output.Len() > 8<<20 {
			return "", errors.New("پاسخ Streaming از سقف امن عبور کرد")
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	if !finishedStream {
		return "", transientAIError{message: "جریان پاسخ سازمانی بدون علامت پایان معتبر متوقف شد"}
	}
	if stopReason == "length" {
		return "", incompleteAIError{reason: "max_output_tokens"}
	}
	if !seen {
		return "", errors.New("جریان پاسخ مدل خالی است")
	}
	return strings.TrimSpace(output.String()), nil
}

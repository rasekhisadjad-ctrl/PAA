package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Explicit provider allowlist: the user cannot supply arbitrary network URLs.
// Existing OpenAI and ChatGPT transports remain unchanged.
var supportedCompatibleAI = map[string]string{
	"DEEPSEEK":   "https://api.deepseek.com/v1",
	"GROQ":       "https://api.groq.com/openai/v1",
	"OPENROUTER": "https://openrouter.ai/api/v1",
	"TOGETHER":   "https://api.together.xyz/v1",
	"XAI":        "https://api.x.ai/v1",
	"GEMINI":     "https://generativelanguage.googleapis.com/v1beta/openai",
}

const compatPrefix = "PAA-COMPAT-V1:"

func compatToken(provider, key string) string {
	return compatPrefix + base64.RawURLEncoding.EncodeToString([]byte(provider+"\n"+key))
}
func decodeCompatToken(token string) (provider, key string, ok bool) {
	if !strings.HasPrefix(token, compatPrefix) {
		return "", "", false
	}
	b, e := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(token, compatPrefix))
	if e != nil {
		return "", "", false
	}
	p, k, found := strings.Cut(string(b), "\n")
	if !found || supportedCompatibleAI[p] == "" || k == "" {
		return "", "", false
	}
	return p, k, true
}
func listCompatibleModels(provider, key string) ([]string, error) {
	url := supportedCompatibleAI[provider]
	if url == "" {
		return nil, errors.New("ارائه‌دهنده پشتیبانی نمی‌شود")
	}
	req, e := http.NewRequest(http.MethodGet, url+"/models", nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("Authorization", "Bearer "+key)
	response, e := (&http.Client{Timeout: 35 * time.Second}).Do(req)
	if e != nil {
		return nil, e
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if response.StatusCode/100 != 2 {
		return nil, fmt.Errorf("مدل‌های %s قابل دریافت نیستند (HTTP %d)", provider, response.StatusCode)
	}
	var body struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if e = json.Unmarshal(raw, &body); e != nil {
		return nil, e
	}
	models := []string{}
	for _, m := range body.Data {
		if strings.TrimSpace(m.ID) != "" {
			models = append(models, m.ID)
		}
	}
	sort.Strings(models)
	return models, nil
}
func compatibleChat(token string, body map[string]any, meters ...*UsageMeter) (string, error) {
	provider, key, enterprise, entOK := decodeEnterpriseToken(token)
	if !entOK {
		var ok bool
		provider, key, ok = decodeCompatToken(token)
		if !ok {
			return "", errors.New("اتصال مدل سازگار معتبر نیست")
		}
	}
	instructions := asString(body["instructions"])
	prompt := ""
	parts := []any{}
	switch input := body["input"].(type) {
	case string:
		prompt = input
	default:
		for _, msg := range asSlice(input) {
			m := anyMap(msg)
			for _, element := range asSlice(m["content"]) {
				item := anyMap(element)
				switch asString(item["type"]) {
				case "input_text":
					val := asString(item["text"])
					prompt += val + "\n"
					parts = append(parts, map[string]any{"type": "text", "text": val})
				case "input_image":
					if entOK {
						continue
					} // Organization guide does not document image inputs.
					url := asString(item["image_url"])
					if strings.HasPrefix(url, "data:image/") || strings.HasPrefix(url, "https://") {
						parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]any{"url": url}})
					}
					// input_file deliberately omitted: compatible chat endpoints do not share
					// OpenAI Responses file-upload semantics. The extracted document text is sent.
				}
			}
		}
	}
	if strings.TrimSpace(prompt) == "" && len(parts) == 0 {
		return "", errors.New("متن ورودی خالی است")
	}
	userContent := any(prompt)
	if len(parts) > 0 {
		userContent = parts
	}
	chat := map[string]any{"model": body["model"], "messages": []any{map[string]any{"role": "system", "content": instructions}, map[string]any{"role": "user", "content": userContent}}, "stream": false}
	if entOK && body["response_format"] != nil {
		chat["response_format"] = body["response_format"]
	}
	max := asInt(body["max_output_tokens"])
	if !entOK && max > 0 {
		if max > 8000 {
			max = 8000
		}
		chat["max_tokens"] = max
	}
	raw, e := json.Marshal(chat)
	if e != nil {
		return "", e
	}
	endpoint := supportedCompatibleAI[provider] + "/chat/completions"
	if entOK {
		endpoint, e = enterpriseConfiguredEndpoint()
		if e != nil {
			return "", e
		}
	}
	req, e := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(raw))
	if e != nil {
		return "", e
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	timeout := 240 * time.Second
	if entOK {
		chat["enable_thinking"] = enterprise.Thinking
		if enterprise.Reasoning != "" {
			chat["reasoning_effort"] = enterprise.Reasoning
		}
		chat["stream"] = enterprise.Streaming
		if enterprise.Streaming {
			chat["stream_options"] = map[string]any{"include_usage": true}
		}
		// Never use unverified /models or max_tokens for this company API.
		raw, e = json.Marshal(chat)
		if e != nil {
			return "", e
		}
		req, e = http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(raw))
		if e != nil {
			return "", e
		}
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-request-id", "paa-"+randomToken(12))
		req.Header.Set("x-user-id", strconv.Itoa(enterprise.UserID))
		req.Header.Set("x-session-id", enterprise.SessionID)
		if enterprise.Timeout >= 15 && enterprise.Timeout <= 900 {
			timeout = time.Duration(enterprise.Timeout) * time.Second
		}
	}
	if entOK {
		// Provider confirms both models accept up to one million combined tokens;
		// enforce a conservative size guard, do not assume an output-token field.
		if len(raw) > 2<<20 {
			return "", errors.New("درخواست سازمانی از سقف محافظه‌کارانه حجم متن عبور کرد؛ باید به بخش‌های کوچک‌تر تقسیم شود")
		}
		if timeout > 300*time.Second {
			timeout = 300 * time.Second
		}
		release, throttleErr := enterpriseEnter(enterprise.UserID)
		if throttleErr != nil {
			return "", throttleErr
		}
		defer release()
	}
	if meter := pickMeter(meters); meter != nil && meter.ctx != nil {
		req = req.WithContext(meter.ctx)
	}
	resp, e := (&http.Client{Timeout: timeout}).Do(req)
	if e != nil {
		return "", transientAIError{message: "ارتباط با مدل هوش مصنوعی قطع شد: " + e.Error()}
	}
	defer resp.Body.Close()
	if entOK && enterprise.Streaming && resp.StatusCode/100 == 2 && strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		return readEnterpriseSSE(resp.Body, pickMeter(meters))
	}
	response, _ := io.ReadAll(io.LimitReader(resp.Body, 12<<20))
	if resp.StatusCode/100 != 2 {
		msg := fmt.Sprintf("HTTP %d از %s", resp.StatusCode, provider)
		if entOK {
			switch resp.StatusCode {
			case 401:
				msg = "توکن شخصی هوش مصنوعی سازمانی نامعتبر یا منقضی شده است (HTTP 401). اتصال را مجدداً برقرار کنید."
			case 403:
				msg = "مجوز استفاده از مدل سازمانی برای حساب شما کافی نیست (HTTP 403)."
			case 429:
				msg = "سهمیه درخواست مدل سازمانی موقتاً تکمیل شده است (HTTP 429)."
			default:
				msg = fmt.Sprintf("خطای سرویس سازمانی (HTTP %d). شناسه رهگیری را در پاسخ سامانه بررسی کنید.", resp.StatusCode)
			}
		} else {
			msg += ": " + truncate(string(response), 400)
		}
		if entOK {
			traceID := strings.TrimSpace(resp.Header.Get("x-chat-id"))
			if len(traceID) > 0 && len(traceID) < 90 && !strings.ContainsAny(traceID, "\r\n\t") {
				msg += "؛ شناسه رهگیری سرویس: " + traceID
			}
		}
		if resp.StatusCode == 408 || resp.StatusCode == 429 || resp.StatusCode >= 500 {
			delay := time.Duration(0)
			if seconds, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && seconds > 0 {
				delay = time.Duration(seconds) * time.Second
			}
			return "", transientAIError{message: msg, retryAfter: delay}
		}
		return "", errors.New(msg)
	}
	var result struct {
		Usage   map[string]any `json:"usage"`
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if e = json.Unmarshal(response, &result); e != nil {
		return "", e
	}
	if m := pickMeter(meters); m != nil {
		usage, ok := usageFromPayload(result.Usage)
		m.Record(usage, ok)
	}
	if len(result.Choices) == 0 || strings.TrimSpace(result.Choices[0].Message.Content) == "" {
		return "", errors.New("پاسخ مدل خالی بود یا مدل به‌جای پاسخ متنی، درخواست ابزار ارسال کرد")
	}
	if result.Choices[0].FinishReason == "length" {
		return "", incompleteAIError{reason: "max_output_tokens"}
	}
	return strings.TrimSpace(result.Choices[0].Message.Content), nil
}

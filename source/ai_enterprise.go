package main

// Sandpod (Dotin) organization-specific OpenAI-compatible Chat Completions.
// No central token: this in-memory envelope is generated from the owning user's
// encrypted credential for each analysis run. It is never returned to the browser.
import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
)

const enterpriseProvider = "DOTIN_ENTERPRISE"
const enterpriseTokenPrefix = "PAA-ENTERPRISE-V1:"
const enterpriseSandboxURL = "https://aifa-chatbot.dev.dotin.ir/v1/chat/completions"

var enterpriseEndpoint = enterpriseSandboxURL // injectable only in Go tests
func enterpriseChatEndpoint() string          { return enterpriseEndpoint }

type enterpriseCallConfig struct {
	Key         string   `json:"key"`
	UserID      int      `json:"userId"`
	SessionID   string   `json:"sessionId"`
	Thinking    bool     `json:"thinking"`
	Reasoning   string   `json:"reasoning"`
	Timeout     int      `json:"timeout"`
	Streaming   bool     `json:"streaming"`
	MaxTokens   int      `json:"maxTokens,omitempty"`
	Temperature *float64 `json:"temperature,omitempty"`
}

func validEnterpriseModel(m string) bool { return m == "assistance-model" || m == "developer-model" }
func validEnterpriseReasoning(v string) bool {
	switch v {
	case "low", "medium", "high", "xhigh", "max", "xmax":
		return true
	}
	return false
}
func makeEnterpriseToken(key string, c AIConnection, userID int, sessionID string) (string, error) {
	if key == "" || userID <= 0 || sessionID == "" {
		return "", errors.New("اطلاعات اتصال سازمانی کامل نیست")
	}
	cfg := enterpriseCallConfig{Key: key, UserID: userID, SessionID: sessionID, Thinking: c.EnterpriseThinking, Reasoning: c.EnterpriseReasoning, Timeout: c.EnterpriseTimeout, Streaming: c.EnterpriseStreaming}
	cfg.MaxTokens, cfg.Temperature = c.EnterpriseMaxTokens, c.EnterpriseTemperature
	if cfg.Reasoning == "" {
		cfg.Reasoning = "medium"
	}
	b, e := json.Marshal(cfg)
	if e != nil {
		return "", e
	}
	return enterpriseTokenPrefix + base64.RawURLEncoding.EncodeToString(b), nil
}
func decodeEnterpriseToken(token string) (string, string, enterpriseCallConfig, bool) {
	if !strings.HasPrefix(token, enterpriseTokenPrefix) {
		return "", "", enterpriseCallConfig{}, false
	}
	raw, e := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(token, enterpriseTokenPrefix))
	if e != nil {
		return "", "", enterpriseCallConfig{}, false
	}
	var cfg enterpriseCallConfig
	if json.Unmarshal(raw, &cfg) != nil || cfg.Key == "" || cfg.UserID <= 0 || cfg.SessionID == "" || !validEnterpriseReasoning(cfg.Reasoning) {
		return "", "", enterpriseCallConfig{}, false
	}
	return enterpriseProvider, cfg.Key, cfg, true
}
func isCompatibleTransportToken(token string) bool {
	if _, _, ok := decodeCompatToken(token); ok {
		return true
	}
	_, _, _, ok := decodeEnterpriseToken(token)
	return ok
}

func isEnterpriseAITransport(token string) bool {
	_, _, _, ok := decodeEnterpriseToken(token)
	return ok
}

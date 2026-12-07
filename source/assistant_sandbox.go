package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type assistantSandboxState struct {
	Status  string `json:"status"`
	Pending bool   `json:"pending"`
	Detail  string `json:"detail,omitempty"`
	Code    string `json:"code,omitempty"`
}

func assistantSandboxRejected(message string) bool {
	message = strings.ToLower(message)
	return strings.Contains(message, "windows sandbox") ||
		strings.Contains(message, "windows unelevated restricted-token sandbox")
}

func assistantSandboxDiagnostic(raw string) (string, string) {
	reason := strings.ToLower(raw)
	switch {
	case strings.Contains(reason, "effective `:root` read access"), strings.Contains(reason, "only managed permission profiles"), strings.Contains(reason, "split filesystem read"):
		return "SANDBOX_PROFILE_UNSUPPORTED", "محیط امن قدیمی ویندوز از محدودیت خواندن فایل‌ها در این سامانه پشتیبانی نمی‌کند."
	case strings.Contains(reason, "1223") || strings.Contains(reason, "canceled by the user") || strings.Contains(reason, "cancelled by the user"):
		return "SANDBOX_APPROVAL_CANCELLED", "درخواست مجوز ویندوز تأیید نشد."
	case strings.Contains(reason, "1385") || strings.Contains(reason, "requested logon type"):
		return "SANDBOX_LOGON_POLICY", "سیاست ورود ویندوز اجازهٔ راه‌اندازی حساب محیط امن را نمی‌دهد."
	default:
		return "SANDBOX_SETUP_FAILED", "راه‌اندازی محیط امن کامل نشد. مجوز مدیر ویندوز و سیاست سازمان را بررسی کنید."
	}
}

func (c *assistantClient) sandboxReadiness(ctx context.Context) (assistantSandboxState, error) {
	var state assistantSandboxState
	raw, err := c.call(ctx, "windowsSandbox/readiness", map[string]any{})
	if err != nil {
		return state, err
	}
	if err = json.Unmarshal(raw, &state); err != nil {
		return state, err
	}
	switch state.Status {
	case "ready", "notConfigured", "updateRequired":
	default:
		return state, errors.New("نسخهٔ اجراگر وضعیت محیط امن را مشخص نکرد")
	}
	c.mu.Lock()
	state.Pending = time.Now().Before(c.sandboxPendingUntil)
	state.Detail = c.sandboxFailure
	state.Code = c.sandboxFailureCode
	c.mu.Unlock()
	return state, nil
}

func (c *assistantClient) startSandboxSetup(ctx context.Context) (bool, error) {
	c.mu.Lock()
	if time.Now().Before(c.sandboxPendingUntil) {
		c.mu.Unlock()
		return true, nil
	}
	c.sandboxPendingUntil = time.Now().Add(2 * time.Minute)
	c.sandboxFailure, c.sandboxFailureCode = "", ""
	c.mu.Unlock()
	raw, err := c.call(ctx, "windowsSandbox/setupStart", map[string]any{"mode": "elevated", "cwd": c.cmd.Dir})
	var result struct {
		Started bool `json:"started"`
	}
	if err == nil {
		err = json.Unmarshal(raw, &result)
	}
	if err != nil || !result.Started {
		c.mu.Lock()
		c.sandboxPendingUntil = time.Time{}
		c.mu.Unlock()
		if err == nil {
			err = errors.New("راه‌اندازی محیط امن آغاز نشد")
		}
	}
	return result.Started, err
}

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

func (a *App) assistantTextConnection(uid int) (cfg AIConnection) {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	if c := a.store.defaultAILocked(uid); c != nil {
		switch c.Mode {
		case "API_KEY", "ENTERPRISE_CHAT", "COMPATIBLE_API":
			if c.Model != "" && c.EncAccess != "" {
				return *c
			}
		}
	}
	return cfg
}

func (a *App) assistantProviderText(ctx context.Context, j *assistantJob, cfg AIConnection, input string) (string, error) {
	if !a.assistantScopeCurrent(j.token, j.user) {
		return "", errors.New("دسترسی فضای کاری تغییر کرده است")
	}
	token, err := a.decryptSecret(cfg.EncAccess)
	if err != nil {
		return "", errors.New("اعتبار اتصال هوش مصنوعی خوانده نشد")
	}
	switch cfg.Mode {
	case "ENTERPRISE_CHAT":
		token, err = makeEnterpriseToken(token, cfg, j.user.ID, "paa-assistant-"+assistantID())
		if err != nil {
			return "", errors.New("تنظیمات اتصال هوش مصنوعی سازمانی معتبر نیست")
		}
	case "COMPATIBLE_API":
		token = compatToken(cfg.Provider, token)
	}
	var history strings.Builder
	messages := j.convo.Messages
	start := max(0, len(messages)-9)
	for _, m := range messages[start : len(messages)-1] {
		if (m.Role != "user" && m.Role != "assistant") || asInt(m.Settings["textConnectionId"]) != cfg.ID {
			continue
		}
		fmt.Fprintf(&history, "%s: %s\n", m.Role, truncate(m.Text, 1500))
	}
	fmt.Fprintf(&history, "\nCurrent message:\n%s", input)
	answer, err := callBoundedAI(token, cfg.Model, "Reply in Persian by default. You are in text-only mode. You cannot inspect files or system resources or run actions. Do not claim to have accessed or changed them.", history.String(), 2400, &UsageMeter{ctx: ctx})
	if ctx.Err() != nil {
		return "", errors.New("گفتگوی متنی متوقف شد یا مهلت آن پایان یافت")
	}
	if err != nil {
		return "", errors.New("اتصال هوش مصنوعی PAA پاسخ نداد؛ وضعیت اتصال پیش‌فرض را بررسی کنید")
	}
	return answer, nil
}

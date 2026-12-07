package main

import (
	"errors"
	"net/url"
	"os"
	"strings"
)

// Endpoint choice belongs to the system operator, not end users or prompts.
// Until Production URL is delivered, the documented company Sandbox remains
// the only built-in destination. An operator may set a verified dotin.ir HTTPS
// URL through the process environment; arbitrary hosts are forbidden.
func enterpriseConfiguredEndpoint() (string, error) {
	candidate := strings.TrimSpace(os.Getenv("PAA_ENTERPRISE_ENDPOINT"))
	if candidate == "" {
		return enterpriseChatEndpoint(), nil
	}
	u, err := url.Parse(candidate)
	if err != nil || u.Scheme != "https" || !strings.HasSuffix(strings.ToLower(u.Hostname()), ".dotin.ir") || u.Path != "/v1/chat/completions" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || u.Port() != "" {
		return "", errors.New("نشانی سازمانی تعریف‌شده توسط مدیر امن یا معتبر نیست؛ فقط HTTPS با دامنه dotin.ir مجاز است")
	}
	return u.String(), nil
}

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"os"
	"strings"
	"time"
)

const managedPasswordMailEndpoint = "https://api.resend.com/emails"

var managedPasswordMailClient = &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func managedPasswordMailSettings() (mailSettings, bool, error) {
	key := strings.TrimSpace(os.Getenv("PAA_RESEND_API_KEY"))
	from := strings.TrimSpace(os.Getenv("PAA_RESEND_FROM"))
	if key == "" && from == "" {
		return mailSettings{}, false, nil
	}
	cfg := mailSettings{Provider: "resend", From: from, Password: key}
	address, err := mail.ParseAddress(from)
	if key == "" || strings.ContainsAny(key, " \r\n\t") || err != nil || address.Address != from {
		return cfg, true, errors.New("اتصال سرویس ارسال ایمیل در استقرار سامانه کامل نیست")
	}
	return cfg, true, nil
}

func sendManagedPasswordMail(ctx context.Context, client *http.Client, cfg mailSettings, recipient, text string) error {
	body, err := json.Marshal(struct {
		From    string   `json:"from"`
		To      []string `json:"to"`
		Subject string   `json:"subject"`
		Text    string   `json:"text"`
	}{cfg.From, []string{recipient}, "کد بازیابی رمز عبور", text})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, managedPasswordMailEndpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.Password)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "ProductAnalysisAgent/2.0")
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("ارتباط با سرویس ارسال ایمیل برقرار نشد")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("سرویس ارسال ایمیل درخواست را نپذیرفت (HTTP %d)", resp.StatusCode)
	}
	return nil
}

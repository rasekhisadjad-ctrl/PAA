package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Fixed company endpoint from General Chatbot v13. No caller-controlled URL,
// token pooling or cross-user lookup. A failed connection test never replaces
// a working credential. Sensitive headers/response bodies are not logged.
type enterpriseSaveInput struct {
	Token       string   `json:"token"`
	Label       string   `json:"label"`
	Model       string   `json:"model"`
	DevModel    string   `json:"devModel"`
	Thinking    bool     `json:"thinking"`
	Reasoning   string   `json:"reasoning"`
	Timeout     int      `json:"timeout"`
	Streaming   bool     `json:"streaming"`
	ReplaceID   int      `json:"replaceId"`
	MaxTokens   int      `json:"maxTokens"`
	Temperature *float64 `json:"temperature"`
	Profile     string   `json:"profile"`
}

func enterpriseInputValid(in *enterpriseSaveInput) bool {
	if in.MaxTokens == 0 {
		in.MaxTokens = enterpriseDefaultMaxTokens
	}
	if in.Temperature == nil {
		v := 0.1
		in.Temperature = &v
	}
	if in.Profile == "" {
		in.Profile = "balanced"
	}
	if !validEnterpriseQuality(in.MaxTokens, in.Temperature, in.Profile) {
		return false
	}
	in.Token = strings.TrimSpace(in.Token)
	in.Label = strings.TrimSpace(in.Label)
	if in.Model == "" {
		in.Model = "assistance-model"
	}
	if in.DevModel == "" {
		in.DevModel = "developer-model"
	}
	if in.Reasoning == "" {
		in.Reasoning = "medium"
	}
	if !validEnterpriseModel(in.Model) || !validEnterpriseModel(in.DevModel) {
		return false
	}
	if !validEnterpriseReasoning(in.Reasoning) {
		return false
	}
	if in.Timeout == 0 {
		in.Timeout = 300
	}
	if in.Timeout < 60 || in.Timeout > 300 {
		return false
	}
	if strings.ContainsAny(in.Token, "\r\n") || len(in.Token) > 16384 {
		return false
	}
	return true
}
func enterpriseConnectionConfig(in enterpriseSaveInput) AIConnection {
	label := in.Label
	if label == "" {
		label = "هوش مصنوعی سازمانی"
	}
	return AIConnection{EnterpriseMaxTokens: in.MaxTokens, EnterpriseTemperature: in.Temperature, EnterpriseProfile: in.Profile, Provider: enterpriseProvider, Mode: "ENTERPRISE_CHAT", Label: label, Model: in.Model, EnterpriseDevModel: in.DevModel, EnterpriseThinking: in.Thinking, EnterpriseReasoning: in.Reasoning, EnterpriseTimeout: in.Timeout, EnterpriseStreaming: in.Streaming, Status: "CONNECTED"}
}
func enterpriseCheck(key string, c AIConnection, userID int) (bool, error) {
	return enterpriseCheckModel(key, c, userID, c.Model)
}
func enterpriseCheckModel(key string, c AIConnection, userID int, model string) (bool, error) {
	c.EnterpriseStreaming = false
	c.EnterpriseTimeout = 30 // Connectivity probe must not stall for a long analysis timeout.
	token, err := makeEnterpriseToken(key, c, userID, "paa-verify-"+randomToken(12))
	if err != nil {
		return false, err
	}
	// A compact request verifies the actual model permission; /models is not
	// documented. It should not expose business documents or Swagger.
	result, err := compatibleChat(token, map[string]any{"model": model, "instructions": "You are an API connectivity test.", "input": responsesUserInput("Reply with OK."), "max_output_tokens": 64})
	return strings.TrimSpace(result) != "", err
}
func (a *App) handleEnterpriseSave(w http.ResponseWriter, r *http.Request, u *User) {
	var in enterpriseSaveInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&in); err != nil || !enterpriseInputValid(&in) {
		jsonError(w, 400, "مدل‌ها، سطح تحلیل، مهلت پاسخ و توکن را بررسی کنید")
		return
	}
	var existing AIConnection
	if in.ReplaceID > 0 {
		a.store.mu.RLock()
		found := a.store.aiByIDLocked(in.ReplaceID)
		if found == nil || found.UserID != u.ID || found.Provider != enterpriseProvider {
			a.store.mu.RUnlock()
			jsonError(w, 404, "اتصال سازمانی متعلق به کاربر یافت نشد")
			return
		}
		existing = *found
		a.store.mu.RUnlock()
	}
	key := in.Token
	if key == "" && in.ReplaceID > 0 {
		var e error
		key, e = a.decryptSecret(existing.EncAccess)
		if e != nil {
			jsonError(w, 409, "توکن قبلی قابل بازیابی نیست؛ توکن جدید ثبت کنید")
			return
		}
	}
	if key == "" {
		jsonError(w, 400, "توکن شخصی الزامی است")
		return
	}
	cfg := enterpriseConnectionConfig(in)
	success, err := enterpriseCheck(key, cfg, u.ID)
	if err != nil || !success {
		jsonError(w, 422, enterpriseErrorForUI(err))
		return
	}
	cfg.EnterpriseAnalysisVerifiedAt = nowISO()
	// A token may be restricted to a specific model. A failed developer check
	// must not invalidate an otherwise working analysis connection.
	devOK, _ := enterpriseCheckModel(key, cfg, u.ID, cfg.EnterpriseDevModel)
	if devOK {
		cfg.EnterpriseDevVerifiedAt = nowISO()
	}
	enc, err := a.encryptSecret(key)
	if err != nil {
		jsonError(w, 500, "ذخیره رمزگذاری‌شده توکن انجام نشد")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	if in.ReplaceID > 0 {
		existingPtr := a.store.aiByIDLocked(in.ReplaceID)
		if existingPtr == nil || existingPtr.UserID != u.ID || existingPtr.Provider != enterpriseProvider {
			jsonError(w, 409, "اتصال هنگام ذخیره تغییر کرده است")
			return
		}
	}
	for i := range a.store.state.AIConnections {
		if a.store.state.AIConnections[i].UserID == u.ID {
			a.store.state.AIConnections[i].IsDefault = false
		}
	}
	cfg.UserID = u.ID
	cfg.EncAccess = enc
	cfg.IsDefault = true
	cfg.UpdatedAt = nowISO()
	cfg.CreatedAt = cfg.UpdatedAt
	if in.ReplaceID > 0 {
		old := a.store.aiByIDLocked(in.ReplaceID)
		cfg.ID = old.ID
		cfg.CreatedAt = old.CreatedAt
		*old = cfg
	} else {
		cfg.ID = a.store.nextIDLocked()
		a.store.state.AIConnections = append(a.store.state.AIConnections, cfg)
	}
	if e := a.store.saveLocked(); e != nil {
		jsonError(w, 500, "ذخیره اتصال سازمانی انجام نشد")
		return
	}
	jsonWrite(w, 200, map[string]any{"connection": publicAI(cfg), "verified": true, "developerVerified": devOK, "message": "مدل سازمانی با توکن شخصی پاسخ معتبر داد"})
}
func enterpriseErrorForUI(err error) string {
	if err == nil {
		return "مدل پاسخ متنی معتبر برنگرداند؛ اتصال ثبت نشد"
	}
	msg := err.Error()
	if strings.Contains(msg, "401") || strings.Contains(msg, "نامعتبر یا منقضی") {
		return "توکن شخصی معتبر نیست یا منقضی شده است (HTTP 401). اتصال ثبت نشد"
	}
	if strings.Contains(msg, "403") {
		return "حساب شما مجوز استفاده از مدل انتخاب‌شده را ندارد (HTTP 403)"
	}
	if strings.Contains(msg, "429") {
		return "محدودیت سهمیه یا نرخ درخواست هوش مصنوعی سازمانی (HTTP 429)"
	}
	return "آزمون API سازمانی موفق نبود. وضعیت شبکه، مدل یا دسترسی سرویس را بررسی کنید."
}
func (a *App) handleEnterpriseRetest(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	a.store.mu.RLock()
	ptr := a.store.aiByIDLocked(id)
	if ptr == nil || ptr.UserID != u.ID || ptr.Provider != enterpriseProvider {
		a.store.mu.RUnlock()
		jsonError(w, 404, "اتصال سازمانی متعلق به کاربر پیدا نشد")
		return
	}
	c := *ptr
	a.store.mu.RUnlock()
	key, err := a.decryptSecret(c.EncAccess)
	if err != nil {
		jsonError(w, 409, "توکن قابل بازیابی نیست؛ اتصال را ویرایش کنید")
		return
	}
	ok, err := enterpriseCheck(key, c, u.ID)
	if err != nil || !ok {
		jsonError(w, 422, enterpriseErrorForUI(err))
		return
	}
	a.store.mu.Lock()
	devOK, _ := enterpriseCheckModel(key, c, u.ID, c.EnterpriseDevModel)
	if live := a.store.aiByIDLocked(id); live != nil && live.UserID == u.ID {
		live.EnterpriseAnalysisVerifiedAt = nowISO()
		live.EnterpriseDevVerifiedAt = ""
		if devOK {
			live.EnterpriseDevVerifiedAt = nowISO()
		}
		live.Status = "CONNECTED"
		live.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		_ = a.store.saveLocked()
	}
	a.store.mu.Unlock()
	jsonWrite(w, 200, map[string]any{"verified": true, "developerVerified": devOK, "message": "آزمون مدل تحلیل با توکن شخصی موفق بود؛ وضعیت مدل توسعه جداگانه بررسی شد"})
}
func (a *App) handleAIDefaultSet(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	chosen := a.store.aiByIDLocked(id)
	if chosen == nil || chosen.UserID != u.ID || chosen.Disabled || chosen.Status != "CONNECTED" {
		jsonError(w, 404, "اتصال فعال متعلق به کاربر یافت نشد")
		return
	}
	for i := range a.store.state.AIConnections {
		if a.store.state.AIConnections[i].UserID == u.ID {
			a.store.state.AIConnections[i].IsDefault = a.store.state.AIConnections[i].ID == id
			a.store.state.AIConnections[i].ExplicitDefault = a.store.state.AIConnections[i].IsDefault
		}
	}
	if err := a.store.saveLocked(); err != nil {
		jsonError(w, 500, "ثبت اتصال پیش‌فرض ناموفق بود")
		return
	}
	jsonWrite(w, 200, map[string]any{"ok": true, "connection": publicAI(*a.store.aiByIDLocked(id))})
}

func (a *App) handleEnterpriseConfig(w http.ResponseWriter, r *http.Request, u *User) {
	endpoint, err := enterpriseConfiguredEndpoint()
	if err != nil {
		jsonError(w, 503, err.Error())
		return
	}
	jsonWrite(w, 200, map[string]any{"endpoint": endpoint, "models": []string{"assistance-model", "developer-model"}, "contextTokensCombined": 1000000, "providerRPM": 110, "paaRPM": enterpriseRequestsPerMinute, "parallel": enterpriseMaxParallel, "maxTimeoutSeconds": 300, "customEndpointConfigured": endpoint != enterpriseSandboxURL, "productionEndpointVerified": false, "expiryManagedBy": "SSO – confirmation pending"})
}

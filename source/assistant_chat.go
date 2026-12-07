package main

import (
	"archive/zip"
	"context"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type assistantProviderChoice struct {
	Models   []string `json:"models"`
	ID       int      `json:"id"`
	Provider string   `json:"provider"`
	Label    string   `json:"label"`
	Model    string   `json:"model"`
	Default  bool     `json:"isDefault"`
}

type assistantModelCache struct {
	models []string
	expiry time.Time
}

func (a *App) assistantModelSupported(c AIConnection, model string) bool {
	if model == c.Model {
		return true
	}
	h, err := a.assistantHub()
	if err != nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	entry := h.models[[2]int{c.UserID, c.ID}]
	if time.Now().After(entry.expiry) {
		return false
	}
	for _, choice := range entry.models {
		if model == choice {
			return true
		}
	}
	return false
}

func assistantUsableConnection(c AIConnection, uid int) bool {
	if c.UserID != uid || c.Disabled || c.Status != "CONNECTED" || c.Model == "" {
		return false
	}
	switch c.Mode {
	case "API_KEY", "COMPATIBLE_API", "ENTERPRISE_CHAT", "CHATGPT_OAUTH":
		return true
	}
	return false
}
func (a *App) assistantProviderList(uid int) []assistantProviderChoice {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	out := []assistantProviderChoice{}
	for _, c := range a.store.state.AIConnections {
		if assistantUsableConnection(c, uid) {
			out = append(out, assistantProviderChoice{Models: []string{c.Model}, ID: c.ID, Provider: c.Provider, Label: c.Label, Model: c.Model, Default: c.IsDefault})
		}
	}
	return out
}
func (a *App) assistantConnectionForChat(uid, id int) (AIConnection, bool) {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	c := a.store.aiByIDLocked(id)
	if c == nil || !assistantUsableConnection(*c, uid) {
		return AIConnection{}, false
	}
	return *c, true
}

func assistantOfficeText(path string, extension string) (string, error) {
	archive, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer archive.Close()
	var out strings.Builder
	remaining := int64(2 << 20)
	for _, f := range archive.File {
		use := extension == ".xlsx" && (f.Name == "xl/sharedStrings.xml" || strings.HasPrefix(f.Name, "xl/worksheets/sheet"))
		use = use || extension == ".pptx" && strings.HasPrefix(f.Name, "ppt/slides/slide")
		if !use || !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		reader, err := f.Open()
		if err != nil {
			return "", err
		}
		limited := &io.LimitedReader{R: reader, N: remaining}
		decoder := xml.NewDecoder(limited)
		for out.Len() < 14000 {
			node, e := decoder.Token()
			if e != nil {
				break
			}
			if t, ok := node.(xml.CharData); ok && strings.TrimSpace(string(t)) != "" {
				out.WriteString(assistantLimitText(string(t), 14000-out.Len()))
				out.WriteByte('\n')
			}
		}
		remaining = limited.N
		reader.Close()
		if out.Len() >= 14000 || remaining <= 0 {
			break
		}
	}
	return out.String(), nil
}

func assistantAttachmentContent(ctx context.Context, c AIConnection, f assistantAttachment) (map[string]any, error) {
	ext := strings.ToLower(filepath.Ext(f.Path))
	if f.Image && c.Mode != "ENTERPRISE_CHAT" {
		raw, err := os.ReadFile(f.Path)
		if err != nil {
			return nil, err
		}
		media := "image/jpeg"
		if ext == ".png" {
			media = "image/png"
		}
		return map[string]any{"type": "input_image", "image_url": "data:" + media + ";base64," + base64.StdEncoding.EncodeToString(raw)}, nil
	}
	var content string
	var err error
	switch {
	case f.Image:
		binary := localOCRBinary("tesseract")
		if binary == "" {
			return nil, errors.New("این اتصال ورودی تصویری ندارد؛ برای استخراج متن تصویر Tesseract یا یک اتصال تصویری لازم است")
		}
		raw, e := exec.CommandContext(ctx, binary, f.Path, "stdout").Output()
		content, err = string(raw), e
	case ext == ".pdf" || ext == ".docx":
		content, err = extractAPIDocText(f.Path)
	case ext == ".xlsx" || ext == ".pptx":
		content, err = assistantOfficeText(f.Path, ext)
	default:
		raw, e := os.Open(f.Path)
		if e != nil {
			return nil, e
		}
		defer raw.Close()
		b, e := io.ReadAll(io.LimitReader(raw, 15001))
		content, err = string(b), e
	}
	if err != nil || strings.TrimSpace(content) == "" {
		return nil, errors.New("پیوست «" + f.Name + "» متن قابل خواندن ندارد")
	}
	return map[string]any{"type": "input_text", "text": "پیوست " + f.Name + "\n" + assistantLimitText(content, 14000)}, nil
}

func (a *App) assistantRunProvider(ctx context.Context, j *assistantJob, cfg AIConnection, prompt string, refs []assistantResource, parts []any) (string, error) {
	if !a.assistantScopeCurrent(j.token, j.user) {
		return "", errors.New("دسترسی فضای کاری تغییر کرده است")
	}
	if assistantEnumRequest.MatchString(prompt) && assistantRepairRequest.MatchString(prompt) {
		for _, ref := range refs {
			if ref.Kind == "analysis" {
				return a.assistantEnumRepair(j, ref.ID)
			}
		}
	}
	if len(parts) == 0 && !assistantMutationWords.MatchString(prompt) {
		if answer, ok := a.assistantWorkspaceAnswer(&j.user, prompt, refs, j.locale); ok {
			return answer, nil
		}
	}
	before := cfg.EncRefresh
	key, err := a.connectionTokenLocked(&cfg)
	if err != nil {
		return "", errors.New("اتصال هوش مصنوعی را دوباره بررسی کنید")
	}
	if cfg.Mode == "CHATGPT_OAUTH" && before != "" {
		a.store.mu.Lock()
		if current := a.store.aiByIDLocked(cfg.ID); current != nil && current.UserID == j.user.ID && current.EncRefresh == before && current.AccessExpiresAt != cfg.AccessExpiresAt {
			current.EncAccess, current.EncRefresh, current.AccessExpiresAt = cfg.EncAccess, cfg.EncRefresh, cfg.AccessExpiresAt
			_ = a.store.saveLocked()
		}
		a.store.mu.Unlock()
	}
	if cfg.Mode == "ENTERPRISE_CHAT" {
		key, err = makeEnterpriseToken(key, cfg, j.user.ID, "paa-assistant-"+assistantID())
		if err != nil {
			return "", errors.New("تنظیمات سرویس سازمانی معتبر نیست")
		}
	} else if cfg.Mode == "COMPATIBLE_API" {
		key = compatToken(cfg.Provider, key)
	}
	var base strings.Builder
	messages := j.convo.Messages
	for _, m := range messages[max(0, len(messages)-9) : len(messages)-1] {
		if asInt(m.Settings["connectionId"]) == cfg.ID && (m.Role == "user" || m.Role == "assistant") {
			fmt.Fprintf(&base, "%s: %s\n", m.Role, assistantLimitText(m.Text, 1400))
		}
	}
	fmt.Fprintf(&base, "\nدرخواست کاربر: %s\n", prompt)
	rows := a.assistantWorkspaceResources(&j.user, "", "", 0)
	catalog := strings.Builder{}
	byKind := map[string]int{}
	teamLabels := map[int]string{}
	for _, res := range rows {
		if res.Kind == "team" {
			teamLabels[res.Team] = res.Title
		}
	}
	// Rank named resources ahead of the bounded recent catalog.
	query := assistantWords(prompt)
	scores := make(map[string]int, len(rows))
	for _, row := range rows {
		title := assistantWords(row.Title)
		score := 0
		if len([]rune(title)) >= 3 && strings.Contains(query, title) {
			score += 25
		}
		for _, word := range strings.Fields(title) {
			if len([]rune(word)) >= 3 && strings.Contains(" "+query+" ", " "+word+" ") {
				score++
			}
		}
		scores[assistantResourceURI(row)] = score
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return scores[assistantResourceURI(rows[i])] > scores[assistantResourceURI(rows[j])]
	})
	for _, res := range rows {
		if catalog.Len() > 11000 {
			break
		}
		if byKind[res.Kind] >= 16 {
			continue
		}
		byKind[res.Kind]++
		fmt.Fprintf(&catalog, "%s %s | تیم: %s | وضعیت: %s\n", assistantResourceURI(res), assistantLimitText(res.Title, 180), teamLabels[res.Team], res.Status)
	}
	base.WriteString("\nنمونه‌ای از منابع مجاز (فهرست کامل نیست و برای شمارش استفاده نشود):\n" + catalog.String())
	read := map[string]bool{}
	add := func(uri string) error {
		if !a.assistantScopeCurrent(j.token, j.user) {
			return errors.New("دسترسی فضای کاری تغییر کرده است")
		}
		if read[uri] {
			return nil
		}
		content, e := a.assistantMCPResource(&j.user, uri)
		if e != nil {
			return e
		}
		read[uri] = true
		if id, ok := strings.CutPrefix(uri, "paa://workspace/analysis/"); ok && assistantSwaggerQuestion.MatchString(prompt) {
			if evidence := a.assistantPinnedSwagger(&j.user, id); evidence != "" {
				base.WriteString("\n" + evidence + "\n")
			}
		}
		fmt.Fprintf(&base, "\nمنبع %s\n%s\nپایان منبع\n", uri, assistantLimitText(content, 6000))
		return nil
	}
	for _, ref := range refs {
		if err := add(assistantResourceURI(ref)); err != nil {
			return "", err
		}
	}
	call := func(rules string) (string, error) {
		if !a.assistantScopeCurrent(j.token, j.user) {
			return "", errors.New("دسترسی فضای کاری تغییر کرده است")
		}
		input := append([]any{map[string]any{"type": "input_text", "text": base.String()}}, parts...)
		body := map[string]any{"model": cfg.Model, "instructions": rules, "input": []any{map[string]any{"role": "user", "content": input}}, "max_output_tokens": 3500, "stream": true, "store": false}
		answer, err := callResponsesStreamOnce(key, body, &UsageMeter{ctx: ctx})
		if err != nil {
			return "", errors.New(j.replyText("سرویس هوش مصنوعی پاسخ نداد. اتصال و قابلیت‌های مدل را بررسی کنید", "The AI provider did not respond. Check the connection and model capabilities."))
		}
		return answer, nil
	}
	return a.assistantWorkflow(j, prompt, &base, call)
}

func (a *App) assistantSendProvider(w http.ResponseWriter, r *http.Request, u *User, c *assistantConversation) {
	var in struct {
		Text         string              `json:"text"`
		Locale       string              `json:"locale"`
		ConnectionID int                 `json:"connectionId"`
		Model        string              `json:"model"`
		ClientID     string              `json:"clientId"`
		Resources    []assistantResource `json:"resources"`
	}
	work, err := a.assistantChatWork(u, c)
	if err != nil {
		jsonError(w, 500, "فضای موقت گفتگو در دسترس نیست")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, assistantFileCount*assistantFileLimit+(512<<10))
	files, cleanup, err := readAssistantSend(w, r, work, &in)
	handedOff := false
	defer func() {
		if !handedOff {
			cleanup()
		}
	}()
	if err != nil || len(in.Text) > 40000 || len(in.Resources) > 12 || len(in.ClientID) > 80 || (strings.TrimSpace(in.Text) == "" && len(files) == 0 && len(in.Resources) == 0) {
		detail := "متن، پیوست یا منابع پیام معتبر نیست"
		if err != nil {
			detail += ": " + err.Error()
		}
		jsonError(w, 400, detail)
		return
	}
	cfg, ok := a.assistantConnectionForChat(u.ID, in.ConnectionID)
	if !ok {
		jsonError(w, 409, "یک اتصال فعال متعلق به حساب خودتان انتخاب کنید")
		return
	}
	if in.Model != "" && in.Model != cfg.Model {
		if !a.assistantModelSupported(cfg, in.Model) {
			jsonError(w, 400, "این مدل برای اتصال انتخاب‌شده فعال نیست")
			return
		}
		cfg.Model = in.Model
	}
	for _, ref := range in.Resources {
		found := false
		for _, item := range a.assistantResources(u, ref.Kind, ref.ID) {
			if item.ID == ref.ID && item.Kind == ref.Kind {
				found = true
				break
			}
		}
		if !found {
			jsonError(w, 403, "یکی از منابع در این فضای کاری در دسترس نیست")
			return
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer func() {
		if !handedOff {
			cancel()
		}
	}()
	h, _ := a.assistantHub()
	a.assistantApplyMu.Lock()
	h.mu.Lock()
	if h.active[u.ID] != nil {
		h.mu.Unlock()
		a.assistantApplyMu.Unlock()
		jsonError(w, 409, "یک گفتگو در حال اجراست")
		return
	}
	select {
	case h.slots <- struct{}{}:
	default:
		h.mu.Unlock()
		a.assistantApplyMu.Unlock()
		jsonError(w, 429, "ظرفیت پردازش گفتگو تکمیل است")
		return
	}
	j := &assistantJob{replyID: assistantID(), locale: in.Locale, convo: c, user: *u, token: bearerToken(r), stopText: cancel, done: make(chan struct{})}
	h.active[u.ID] = j
	h.mu.Unlock()
	a.assistantApplyMu.Unlock()
	release := func() { h.mu.Lock(); delete(h.active, u.ID); <-h.slots; h.mu.Unlock() }
	defer func() {
		if !handedOff {
			release()
		}
	}()
	fresh, err := a.assistantConversation(u, c.ID)
	if err != nil || fresh.Archived || fresh.Trashed || len(fresh.Messages) >= 500 {
		jsonError(w, 409, "گفتگو در دسترس نیست یا به سقف پیام رسیده است")
		return
	}
	c = fresh
	j.mu.Lock()
	j.convo = c
	j.mu.Unlock()
	for _, m := range c.Messages {
		if in.ClientID != "" && m.ID == in.ClientID {
			jsonWrite(w, 200, map[string]bool{"accepted": true, "duplicate": true})
			return
		}
	}
	parts := []any{}
	names := []string{}
	for _, f := range files {
		part, e := assistantAttachmentContent(ctx, cfg, f)
		if e != nil {
			jsonError(w, 422, e.Error())
			return
		}
		parts = append(parts, part)
		names = append(names, f.Name)
	}
	if len(c.Messages) == 0 {
		title := in.Text
		if title == "" && len(names) > 0 {
			title = names[0]
		}
		if title == "" {
			title = "بررسی منابع"
		}
		runes := []rune(title)
		c.Title = string(runes[:min(len(runes), 55)])
	}
	id := in.ClientID
	if id == "" {
		id = assistantID()
	}
	attachmentKey := ""
	if len(files) > 0 {
		attachmentKey = assistantID()
		dir := filepath.Join(work, "saved", attachmentKey)
		if err := os.MkdirAll(dir, 0700); err != nil {
			jsonError(w, 500, "نگهداری پیوست انجام نشد")
			return
		}
		defer func() {
			if !handedOff {
				_ = os.RemoveAll(dir)
			}
		}()
		for index, file := range files {
			if err := os.Rename(file.Path, filepath.Join(dir, fmt.Sprint(index))); err != nil {
				jsonError(w, 500, "نگهداری پیوست انجام نشد")
				return
			}
		}
	}
	settings := map[string]any{"connectionId": cfg.ID, "provider": cfg.Provider, "model": cfg.Model}
	c.Resources = in.Resources
	c.Status = "running"
	c.Messages = append(c.Messages, assistantMessage{ID: id, Role: "user", Text: in.Text, Attachments: names, AttachmentKey: attachmentKey, At: nowISO(), Settings: settings})
	if h.saveConversation(c) != nil {
		jsonError(w, 500, "پیام ذخیره نشد")
		return
	}
	handedOff = true
	go func() {
		defer release()
		defer cancel()
		defer cleanup()
		text := strings.TrimSpace(in.Text)
		if text == "" {
			text = j.replyText("پیوست‌ها و منابع انتخاب‌شده را بررسی و خلاصه کن.", "Review and summarize the selected attachments and resources.")
		}
		answer, err := a.assistantRunProvider(ctx, j, cfg, text, in.Resources, parts)
		if err == nil && !a.assistantScopeCurrent(j.token, j.user) {
			err = errors.New("دسترسی فضای کاری تغییر کرده است")
		}
		role := "assistant"
		c.Status = "completed"
		if err != nil {
			role = "error"
			c.Status = "failed"
			answer = err.Error()
			if ctx.Err() != nil {
				answer = j.replyText("گفتگو متوقف شد یا مهلت پایان یافت", "The conversation was stopped or timed out.")
			}
			j.event("error", answer)
		}
		reply := assistantMessage{ID: j.replyID, Role: role, Text: answer, At: nowISO(), Settings: settings}
		if err == nil {
			reply.Attachments, reply.AttachmentKey = names, attachmentKey
		}
		c.Messages = append(c.Messages, reply)
		_ = h.saveConversation(c)
	}()
	jsonWrite(w, 202, map[string]any{"accepted": true, "conversationId": c.ID})
}

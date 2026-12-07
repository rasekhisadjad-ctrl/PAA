package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type assistantRPC struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}
type assistantClient struct {
	sandboxPendingUntil time.Time
	sandboxFailure      string
	sandboxFailureCode  string
	oauthRevision       uint64
	oauthRefreshed      uint64
	loginPending        bool
	accountVerified     bool
	loginFailure        string
	oauthFailures       map[string]string
	catalogMu           sync.Mutex
	catalog             map[string]assistantPluginRef
	mu                  sync.Mutex
	writeMu             sync.Mutex
	next                int
	lastCall            time.Time
	cmd                 *exec.Cmd
	input               io.WriteCloser
	pending             map[string]chan assistantRPC
	done                chan struct{}
	app                 *App
	uid                 int
}
type assistantEvent struct {
	Seq  int    `json:"seq"`
	Type string `json:"type"`
	Data any    `json:"data"`
}
type assistantJob struct {
	replyID    string
	locale     string
	mu         sync.Mutex
	convo      *assistantConversation
	user       User
	token      string
	events     []assistantEvent
	seq        int
	eventBytes int
	eventSizes []int
	turn       string
	text       strings.Builder
	failure    string
	done       chan struct{}
	finish     sync.Once
	pending    map[string]assistantRPC
	client     *assistantClient
	stopText   context.CancelFunc
}

func (j *assistantJob) event(kind string, data any) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.seq++
	raw, _ := json.Marshal(data)
	j.events = append(j.events, assistantEvent{j.seq, kind, data})
	j.eventSizes = append(j.eventSizes, len(raw))
	j.eventBytes += len(raw)
	for len(j.events) > 1 && (len(j.events) > 600 || j.eventBytes > 4<<20) {
		j.eventBytes -= j.eventSizes[0]
		j.events = j.events[1:]
		j.eventSizes = j.eventSizes[1:]
	}
}
func assistantExecutable(root string) (string, error) {
	configured := strings.TrimSpace(os.Getenv("PAA_CODEX_PATH"))
	if configured != "" {
		if info, e := os.Stat(configured); e == nil && !info.IsDir() {
			return configured, nil
		}
	}
	for _, name := range []string{filepath.Join("bin", "codex.exe"), "codex.exe", "codex"} {
		p := filepath.Join(root, "runtime", name)
		if info, e := os.Stat(p); e == nil && !info.IsDir() {
			return p, nil
		}
	}
	if configured != "" {
		return "", errors.New("مسیر تنظیم‌شدهٔ Codex موجود نیست؛ می‌توانید بستهٔ همراه را راه‌اندازی کنید")
	}
	p, err := exec.LookPath("codex")
	if err != nil {
		return "", errors.New("Codex نصب نیست. runtime/codex.exe را نصب کنید یا PAA_CODEX_PATH را تنظیم کنید")
	}
	return p, nil
}
func (a *App) assistantClient(u *User) (*assistantClient, error) {
	h, err := a.assistantHub()
	if err != nil {
		return nil, err
	}
	// Only runtime startup is serialized. This lock is independent of PAA state.
	a.assistantStartMu.Lock()
	defer a.assistantStartMu.Unlock()
	h.mu.Lock()
	existing := h.clients[u.ID]
	h.mu.Unlock()
	if existing != nil {
		select {
		case <-existing.done:
		default:
			return existing, nil
		}
	}
	binary, err := assistantExecutable(a.root)
	if err != nil {
		return nil, err
	}
	home := filepath.Join(a.store.DataDir(), "assistant-runtime", fmt.Sprintf("user-%d", u.ID))
	home, err = filepath.Abs(home)
	if err != nil {
		return nil, err
	}
	work := filepath.Join(home, "workspace")
	if err = os.MkdirAll(work, 0700); err != nil {
		return nil, err
	}
	credentialStore := "file"
	if runtime.GOOS == "windows" {
		credentialStore = "keyring"
	}
	configPath := filepath.Join(home, "config.toml")
	config, readErr := os.ReadFile(configPath)
	if readErr != nil && !os.IsNotExist(readErr) {
		return nil, readErr
	}
	if !strings.Contains(string(config), "[permissions.paa]") {
		file, e := os.OpenFile(configPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if e != nil {
			return nil, e
		}
		_, e = io.WriteString(file, `
[permissions.paa]
extends = ":workspace"
[permissions.paa.filesystem]
":root" = "deny"
":minimal" = "read"
":tmpdir" = "deny"
":slash_tmp" = "deny"
[permissions.paa.filesystem.":workspace_roots"]
"." = "write"
[permissions.paa.network]
enabled = false
`)
		closeErr := file.Close()
		if e != nil {
			return nil, e
		}
		if closeErr != nil {
			return nil, closeErr
		}
	}
	cmd := exec.Command(binary, "app-server", "-c", `default_permissions="paa"`,
		"-c", `shell_environment_policy.include_only=["PATH","SYSTEMROOT","WINDIR","COMSPEC","PATHEXT","TEMP","TMP","LANG"]`,
		"-c", "cli_auth_credentials_store=\""+credentialStore+"\"")
	assistantConfigureProcess(cmd)
	cmd.Dir = work
	// Never inherit host credentials or another user's Codex profile.
	for _, entry := range os.Environ() {
		key := strings.ToUpper(strings.SplitN(entry, "=", 2)[0])
		if key == "CODEX_HOME" || strings.HasPrefix(key, "OPENAI_") || strings.Contains(key, "TOKEN") || strings.Contains(key, "API_KEY") || strings.Contains(key, "SECRET") || strings.Contains(key, "PASSWORD") || strings.HasPrefix(key, "PAA_SMTP_") || strings.HasPrefix(key, "PAA_RESEND_") || strings.HasPrefix(key, "CODEX_") {
			continue
		}
		cmd.Env = append(cmd.Env, entry)
	}
	secrets := map[string]string{}
	_ = h.load(fmt.Sprintf("user/%d/mcp-secrets", u.ID), &secrets)
	for name, encrypted := range secrets {
		plain, e := a.decryptSecret(encrypted)
		if e == nil {
			cmd.Env = append(cmd.Env, "PAA_MCP_TOKEN_"+strings.ToUpper(name)+"="+plain)
		}
	}
	cmd.Env = append(cmd.Env, "CODEX_HOME="+home)
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = io.Discard
	c := &assistantClient{cmd: cmd, input: input, pending: map[string]chan assistantRPC{}, done: make(chan struct{}), app: a, uid: u.ID}
	if err = cmd.Start(); err != nil {
		return nil, errors.New("اجرای Codex موفق نبود. مسیر و نسخهٔ نصب‌شده را بررسی کنید")
	}
	go c.read(output)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, err = c.call(ctx, "initialize", map[string]any{"clientInfo": map[string]any{"name": "paa_workspace", "version": "1.0.0"}, "capabilities": map[string]any{"experimentalApi": true}})
	if err != nil {
		_ = cmd.Process.Kill()
		return nil, err
	}
	if err = c.write(map[string]any{"method": "initialized"}); err != nil {
		_ = cmd.Process.Kill()
		return nil, err
	}
	h.mu.Lock()
	h.clients[u.ID] = c
	h.mu.Unlock()
	go c.reapIdle()
	return c, nil
}

// The caller reserves configuration for this account before replacing its idle child.
func (a *App) stopAssistantForReconnect(ctx context.Context, h *assistantHub, uid int) error {
	a.assistantStartMu.Lock()
	defer a.assistantStartMu.Unlock()
	h.mu.Lock()
	c := h.clients[uid]
	h.mu.Unlock()
	if c == nil {
		return nil
	}
	select {
	case <-c.done:
		return nil
	default:
	}
	c.mu.Lock()
	busy := c.loginPending || time.Now().Before(c.sandboxPendingUntil)
	c.mu.Unlock()
	if busy {
		return errors.New("ابتدا ورود یا آماده‌سازی محیط امن را تکمیل کنید")
	}
	if err := c.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return errors.New("توقف پردازش قبلی Codex انجام نشد")
	}
	wait, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	select {
	case <-c.done:
		return nil
	case <-wait.Done():
		return errors.New("پردازش قبلی Codex هنوز متوقف نشده است")
	}
}

func (c *assistantClient) write(v any) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return json.NewEncoder(c.input).Encode(v)
}
func (c *assistantClient) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	c.lastCall = time.Now()
	c.next++
	id := fmt.Sprint(c.next)
	ch := make(chan assistantRPC, 1)
	c.pending[id] = ch
	c.mu.Unlock()
	defer func() { c.mu.Lock(); delete(c.pending, id); c.mu.Unlock() }()
	if err := c.write(map[string]any{"id": c.nextIDValue(id), "method": method, "params": params}); err != nil {
		return nil, err
	}
	select {
	case msg := <-ch:
		if msg.Error != nil {
			return nil, fmt.Errorf("Codex (%d): %s", msg.Error.Code, msg.Error.Message)
		}
		return msg.Result, nil
	case <-c.done:
		return nil, errors.New("ارتباط با پردازش Codex قطع شد")
	case <-ctx.Done():
		return nil, errors.New("پاسخ Codex در مهلت مقرر دریافت نشد")
	}
}
func (c *assistantClient) nextIDValue(id string) json.Number { return json.Number(id) }
func (c *assistantClient) read(r io.Reader) {
	defer close(c.done)
	defer c.cmd.Wait()
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64<<10), 8<<20)
	for scanner.Scan() {
		var m assistantRPC
		if json.Unmarshal(scanner.Bytes(), &m) != nil {
			continue
		}
		if m.Method == "" && len(m.ID) > 0 {
			c.mu.Lock()
			ch := c.pending[string(m.ID)]
			c.mu.Unlock()
			if ch != nil {
				select {
				case ch <- m:
				default:
				}
			}
			continue
		}
		c.notification(m)
	}
	h, _ := c.app.assistantHub()
	h.mu.Lock()
	j := h.active[c.uid]
	h.mu.Unlock()
	if j != nil && j.client == c {
		j.event("error", "ارتباط Codex قطع شد. پیام‌ها محفوظ هستند")
		j.finish.Do(func() { close(j.done) })
	}
}
func (c *assistantClient) notification(m assistantRPC) {
	if m.Method == "windowsSandbox/setupCompleted" {
		var result struct {
			Success bool   `json:"success"`
			Error   string `json:"error"`
		}
		if json.Unmarshal(m.Params, &result) != nil {
			return
		}
		c.mu.Lock()
		c.sandboxPendingUntil = time.Time{}
		c.sandboxFailure, c.sandboxFailureCode = "", ""
		if !result.Success {
			c.sandboxFailureCode, c.sandboxFailure = assistantSandboxDiagnostic(result.Error)
		}
		c.mu.Unlock()
		return
	}
	if m.Method == "account/login/completed" || m.Method == "mcpServer/oauth/login/completed" {
		var auth map[string]any
		_ = json.Unmarshal(m.Params, &auth)
		c.mu.Lock()
		if m.Method == "account/login/completed" {
			c.loginPending = false
			c.loginFailure = ""
			if auth["success"] == false {
				c.loginFailure = "ورود حساب تکمیل نشد؛ دوباره تلاش کنید"
			}
		} else {
			if c.oauthFailures == nil {
				c.oauthFailures = map[string]string{}
			}
			name := pstr(auth, "name")
			delete(c.oauthFailures, name)
			if auth["success"] == true {
				c.oauthRevision++
			}
			if auth["success"] == false {
				c.oauthFailures[name] = "ورود به سرویس تکمیل نشد؛ دوباره تلاش کنید"
			}
		}
		c.mu.Unlock()
		return
	}

	h, _ := c.app.assistantHub()
	h.mu.Lock()
	j := h.active[c.uid]
	h.mu.Unlock()
	if j == nil || j.client != c {
		if len(m.ID) > 0 {
			_ = c.write(map[string]any{"id": json.RawMessage(m.ID), "error": map[string]any{"code": -32000, "message": "No active authorized conversation"}})
		}
		return
	}
	var p map[string]any
	_ = json.Unmarshal(m.Params, &p)
	thread, _ := p["threadId"].(string)
	j.mu.Lock()
	currentThread := j.convo.Thread
	j.mu.Unlock()
	if thread != "" && thread != currentThread {
		return
	}
	if m.Method == "item/tool/call" {
		go c.app.assistantTool(j, m)
		return
	}
	if len(m.ID) > 0 {
		// Requests are resolved explicitly in the panel, never silently accepted.
		key := string(m.ID)
		j.mu.Lock()
		j.pending[key] = m
		j.mu.Unlock()
		j.event("approval", map[string]any{"id": key, "method": m.Method, "params": p})
		return
	}
	switch m.Method {
	case "item/agentMessage/delta":
		delta, _ := p["delta"].(string)
		j.mu.Lock()
		if j.text.Len() < 2<<20 {
			j.text.WriteString(delta)
		}
		j.mu.Unlock()
		j.event("delta", delta)
	case "item/started", "item/completed", "thread/tokenUsage/updated", "turn/started":
		j.event(m.Method, p)
	case "turn/completed":
		if turn, ok := p["turn"].(map[string]any); ok {
			if turn["status"] == "failed" {
				j.mu.Lock()
				raw, _ := json.Marshal(turn["error"])
				j.failure = "اجرای Codex ناموفق بود · " + string(raw)
				j.mu.Unlock()
			}
		}
		j.event("completed", p)
		j.finish.Do(func() { close(j.done) })
	case "error":
		j.event("error", p)
	}
}

func (c *assistantClient) reapIdle() {
	timer := time.NewTicker(time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-c.done:
			return
		case <-timer.C:
			c.mu.Lock()
			last := c.lastCall
			c.mu.Unlock()
			if time.Since(last) < 15*time.Minute {
				continue
			}
			h, e := c.app.assistantHub()
			if e != nil {
				return
			}
			h.mu.Lock()
			active := h.active[c.uid] != nil
			h.mu.Unlock()
			if !active {
				_ = c.cmd.Process.Kill()
				return
			}
		}
	}
}

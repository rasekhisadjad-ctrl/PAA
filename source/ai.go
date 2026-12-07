package main

import (
	"bufio"
	"bytes"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	openAIBase    = "https://api.openai.com/v1"
	authEndpoint  = "https://auth.openai.com/api/accounts/authorize"
	tokenEndpoint = "https://auth.openai.com/api/accounts/oauth/token"
	jwksEndpoint  = "https://auth.openai.com/.well-known/jwks.json"
	issuer        = "https://auth.openai.com"
)

func (a *App) secretKey() ([]byte, error) {
	p := filepath.Join(a.store.DataDir(), "app-secret.bin")
	if b, err := os.ReadFile(p); err == nil && len(b) >= 32 {
		return b[:32], nil
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	if err := os.WriteFile(p, b, 0600); err != nil {
		return nil, err
	}
	return b, nil
}

func (a *App) encryptSecret(plain string) (string, error) {
	key, err := a.secretKey()
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ct := gcm.Seal(nil, nonce, []byte(plain), nil)
	return "v4:" + base64.RawURLEncoding.EncodeToString(append(nonce, ct...)), nil
}
func (a *App) decryptSecret(enc string) (string, error) {
	if !strings.HasPrefix(enc, "v4:") {
		return "", errors.New("credential requires reconnection")
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(enc, "v4:"))
	if err != nil {
		return "", err
	}
	key, err := a.secretKey()
	if err != nil {
		return "", err
	}
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("invalid encrypted secret")
	}
	pt, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

func httpJSON(method, endpoint string, headers map[string]string, body any) (map[string]any, int, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, endpoint, rd)
	if err != nil {
		return nil, 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	cl := &http.Client{Timeout: 45 * time.Second}
	resp, err := cl.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	bb, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	var out map[string]any
	if len(bb) > 0 {
		_ = json.Unmarshal(bb, &out)
	}
	if out == nil {
		out = map[string]any{"raw": string(bb)}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out, resp.StatusCode, fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncate(string(bb), 1200))
	}
	return out, resp.StatusCode, nil
}

func parseOpenAIModelCatalog(m map[string]any) []string {
	seen := map[string]bool{}
	var out []string
	// ChatGPT plan usage returns {models:[{slug,display_name,visibility}]}.
	if models := asSlice(m["models"]); len(models) > 0 {
		for _, v := range models {
			mm := anyMap(v)
			if vis := asString(mm["visibility"]); vis != "" && vis != "list" {
				continue
			}
			id := pstr(mm, "slug", "id")
			if id != "" && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
		return out
	}
	// API key flow follows the standard Models API: {data:[{id:...}]}.
	for _, v := range asSlice(m["data"]) {
		id := pstr(anyMap(v), "id", "slug")
		if id == "" || seen[id] {
			continue
		}
		if strings.HasPrefix(id, "gpt-") || strings.HasPrefix(id, "o") || strings.Contains(id, "codex") {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Strings(out)
	if len(out) > 60 {
		out = out[:60]
	}
	return out
}

func listOpenAIModels(token string) ([]string, error) {
	m, _, err := httpJSON("GET", openAIBase+"/models", map[string]string{"Authorization": "Bearer " + token}, nil)
	if err != nil {
		return nil, err
	}
	return parseOpenAIModelCatalog(m), nil
}

func extractResponseText(m map[string]any) string {
	if s := asString(m["output_text"]); s != "" {
		return s
	}
	var b strings.Builder
	for _, ov := range asSlice(m["output"]) {
		om := anyMap(ov)
		for _, cv := range asSlice(om["content"]) {
			cm := anyMap(cv)
			if t := asString(cm["text"]); t != "" {
				b.WriteString(t)
			}
		}
	}
	return b.String()
}

func callResponses(token, model, instructions, input string) (string, error) {
	if isCompatibleTransportToken(token) {
		return compatibleChat(token, map[string]any{"model": model, "instructions": instructions, "input": responsesUserInput(input), "max_output_tokens": 12000})
	}
	body := map[string]any{"model": model, "instructions": instructions, "input": responsesUserInput(input), "max_output_tokens": 12000}
	m, _, err := httpJSON("POST", openAIBase+"/responses", map[string]string{"Authorization": "Bearer " + token}, body)
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(extractResponseText(m))
	if text == "" {
		return "", errors.New("AI response was empty")
	}
	return text, nil
}

func extractJSONObject(text string) (map[string]any, error) {
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(text, "```json")
	text = strings.TrimPrefix(text, "```")
	text = strings.TrimSuffix(text, "```")
	text = strings.TrimSpace(text)
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return nil, errors.New("AI did not return a JSON object")
	}
	text = text[start : end+1]
	var m map[string]any
	if err := json.Unmarshal([]byte(text), &m); err != nil {
		return nil, fmt.Errorf("invalid AI JSON: %w", err)
	}
	return m, nil
}

func (a *App) connectionTokenLocked(c *AIConnection) (string, error) {
	if c.Disabled {
		return "", errors.New("AI account disabled")
	}
	if c.Mode == "API_KEY" || c.Mode == "COMPATIBLE_API" || c.Mode == "ENTERPRISE_CHAT" {
		return a.decryptSecret(c.EncAccess)
	}
	if c.Mode != "CHATGPT_OAUTH" {
		return "", errors.New("unsupported AI connection mode")
	}
	if c.AccessExpiresAt != "" {
		if t, err := time.Parse(time.RFC3339, c.AccessExpiresAt); err == nil && time.Until(t) > 2*time.Minute {
			return a.decryptSecret(c.EncAccess)
		}
	}
	refresh, err := a.decryptSecret(c.EncRefresh)
	if err != nil {
		return "", err
	}
	vals := url.Values{"grant_type": {"refresh_token"}, "client_id": {c.ClientID}, "refresh_token": {refresh}, "resource": {openAIBase}}
	req, _ := http.NewRequest("POST", tokenEndpoint, strings.NewReader(vals.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return "", fmt.Errorf("ChatGPT token refresh: %w", err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("ChatGPT token refresh: %w", err)
	}
	if resp.StatusCode/100 != 2 {
		var denial struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(b, &denial)
		if denial.Error == "invalid_grant" {
			return "", fmt.Errorf("ChatGPT token refresh failed: HTTP %d invalid_grant", resp.StatusCode)
		}
		return "", fmt.Errorf("ChatGPT token refresh failed: HTTP %d", resp.StatusCode)
	}
	var tok map[string]any
	if err := json.Unmarshal(b, &tok); err != nil {
		return "", errors.New("ChatGPT token refresh: invalid AI JSON")
	}
	access := asString(tok["access_token"])
	if access == "" {
		return "", errors.New("ChatGPT token refresh: missing access token")
	}
	encA, _ := a.encryptSecret(access)
	c.EncAccess = encA
	if rr := asString(tok["refresh_token"]); rr != "" {
		c.EncRefresh, _ = a.encryptSecret(rr)
	}
	c.AccessExpiresAt = time.Now().UTC().Add(time.Duration(asInt(tok["expires_in"])) * time.Second).Format(time.RFC3339)
	c.Status = "CONNECTED"
	c.UpdatedAt = nowISO()
	return access, nil
}

func pkceChallenge(verifier string) string {
	h := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

func (a *App) chatGPTStartLocked(userID int) (string, error) {
	state := randomToken(24)
	nonce := randomToken(24)
	verifier := randomToken(48)
	requested := "dynamic_agent_client"
	var existing *AIConnection
	for i := range a.store.state.AIConnections {
		c := &a.store.state.AIConnections[i]
		if c.UserID == userID && c.Mode == "CHATGPT_OAUTH" && c.ClientID != "" {
			existing = c
			break
		}
	}
	if existing != nil {
		requested = existing.ClientID
	}
	id := a.store.nextIDLocked()
	redirect := "http://127.0.0.1:8765/api/ai/chatgpt/callback"
	sess := OAuthSession{ID: id, UserID: userID, State: state, Nonce: nonce, Verifier: verifier, RedirectURI: redirect, HostID: a.store.state.HostID, RequestedClientID: requested, CreatedAt: nowISO()}
	a.store.state.OAuth = append(a.store.state.OAuth, sess)
	q := url.Values{"client_id": {requested}, "response_type": {"code"}, "redirect_uri": {redirect}, "scope": {"openid profile email offline_access resource.invoke chatgpt.tokens.use.direct"}, "resource": {openAIBase}, "state": {state}, "nonce": {nonce}, "code_challenge_method": {"S256"}, "code_challenge": {pkceChallenge(verifier)}, "ext_agent_host_id": {sess.HostID}}
	if requested == "dynamic_agent_client" {
		q.Set("agent_name_hint", "Product Analysis Agent")
	}
	return authEndpoint + "?" + q.Encode(), nil
}

func exchangeOAuthCode(clientID, code, verifier, redirect string) (map[string]any, error) {
	vals := url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {code}, "code_verifier": {verifier}, "redirect_uri": {redirect}, "resource": {openAIBase}}
	req, _ := http.NewRequest("POST", tokenEndpoint, strings.NewReader(vals.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := (&http.Client{Timeout: 35 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("OAuth token exchange failed: %s", truncate(string(b), 1000))
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func parseJWTParts(token string) (map[string]any, map[string]any, []byte, string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, nil, nil, "", errors.New("invalid ID token")
	}
	hraw, err1 := base64.RawURLEncoding.DecodeString(parts[0])
	praw, err2 := base64.RawURLEncoding.DecodeString(parts[1])
	sig, err3 := base64.RawURLEncoding.DecodeString(parts[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return nil, nil, nil, "", errors.New("invalid ID token encoding")
	}
	var h, p map[string]any
	if json.Unmarshal(hraw, &h) != nil || json.Unmarshal(praw, &p) != nil {
		return nil, nil, nil, "", errors.New("invalid ID token JSON")
	}
	return h, p, sig, parts[0] + "." + parts[1], nil
}

func fetchJWKS() (map[string]any, error) {
	m, _, err := httpJSON("GET", jwksEndpoint, nil, nil)
	return m, err
}
func rsaKeyFromJWK(j map[string]any) (*rsa.PublicKey, error) {
	nRaw, err := base64.RawURLEncoding.DecodeString(asString(j["n"]))
	if err != nil {
		return nil, err
	}
	eRaw, err := base64.RawURLEncoding.DecodeString(asString(j["e"]))
	if err != nil {
		return nil, err
	}
	e := 0
	for _, b := range eRaw {
		e = e<<8 + int(b)
	}
	if e == 0 {
		return nil, errors.New("bad JWK exponent")
	}
	return &rsa.PublicKey{N: new(big.Int).SetBytes(nRaw), E: e}, nil
}

func validateIDToken(token, clientID, nonce string) (map[string]any, error) {
	h, p, sig, input, err := parseJWTParts(token)
	if err != nil {
		return nil, err
	}
	if asString(h["alg"]) != "RS256" {
		return nil, errors.New("unexpected ID token algorithm")
	}
	kid := asString(h["kid"])
	jwks, err := fetchJWKS()
	if err != nil {
		return nil, err
	}
	var key *rsa.PublicKey
	for _, kv := range asSlice(jwks["keys"]) {
		jm := anyMap(kv)
		if asString(jm["kid"]) == kid {
			k, er := rsaKeyFromJWK(jm)
			if er == nil {
				key = k
				break
			}
		}
	}
	if key == nil {
		return nil, errors.New("matching JWKS key not found")
	}
	hash := sha256.Sum256([]byte(input))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, hash[:], sig); err != nil {
		return nil, errors.New("ID token signature validation failed")
	}
	if asString(p["iss"]) != issuer {
		return nil, errors.New("ID token issuer mismatch")
	}
	audOK := false
	switch av := p["aud"].(type) {
	case string:
		audOK = av == clientID
	case []any:
		for _, x := range av {
			if asString(x) == clientID {
				audOK = true
			}
		}
	}
	if !audOK {
		return nil, errors.New("ID token audience mismatch")
	}
	if asInt(p["exp"]) > 0 && time.Now().Unix() >= int64(asInt(p["exp"])) {
		return nil, errors.New("ID token expired")
	}
	if nonce != "" && asString(p["nonce"]) != "" && asString(p["nonce"]) != nonce {
		return nil, errors.New("ID token nonce mismatch")
	}
	return p, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// keep x509 linked in builds that trim crypto implementations used by Windows TLS stacks
var _ = x509.Certificate{}
var _ = binary.BigEndian

// callResponsesMultimodal sends text plus optional UI evidence images to the user's connected AI provider.
// The images are never persisted in the Analysis Model; they are transient request evidence.
func callResponsesMultimodal(token, model, instructions, input string, imageDataURLs []string) (string, error) {
	if isCompatibleTransportToken(token) {
		content := []any{map[string]any{"type": "input_text", "text": input}}
		for _, u := range imageDataURLs {
			content = append(content, map[string]any{"type": "input_image", "image_url": u})
		}
		return compatibleChat(token, map[string]any{"model": model, "instructions": instructions, "input": []any{map[string]any{"role": "user", "content": content}}, "max_output_tokens": 12000})
	}
	if len(imageDataURLs) == 0 {
		return callResponses(token, model, instructions, input)
	}
	content := []any{map[string]any{"type": "input_text", "text": input}}
	for _, u := range imageDataURLs {
		content = append(content, map[string]any{"type": "input_image", "image_url": u})
	}
	body := map[string]any{
		"model":             model,
		"instructions":      instructions,
		"input":             []any{map[string]any{"role": "user", "content": content}},
		"max_output_tokens": 14000,
	}
	m, _, err := httpJSON("POST", openAIBase+"/responses", map[string]string{"Authorization": "Bearer " + token}, body)
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(extractResponseText(m))
	if text == "" {
		return "", errors.New("AI response was empty")
	}
	return text, nil
}

func mimeForFile(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".pdf":
		return "application/pdf"
	case ".docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case ".json":
		return "application/json"
	case ".yaml", ".yml":
		return "text/yaml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	default:
		return "application/octet-stream"
	}
}

// callResponsesWithEvidenceFiles sends the authoritative source files directly to the user's AI provider.
// PDF inputs are interpreted by supported vision models as both text and page images.
func callResponsesWithEvidenceFiles(token, model, instructions, input string, imageDataURLs []string, filePaths []string) (string, error) {
	return callResponsesWithEvidenceFilesMode(token, model, instructions, input, imageDataURLs, filePaths, false)
}

func callResponsesWithEvidenceFilesMode(token, model, instructions, input string, imageDataURLs []string, filePaths []string, chatGPTPlan bool) (string, error) {
	if isCompatibleTransportToken(token) {
		return callResponsesMultimodal(token, model, instructions, input, imageDataURLs)
	}
	content := []any{map[string]any{"type": "input_text", "text": input}}
	var total int64
	for _, path := range filePaths {
		st, err := os.Stat(path)
		if err != nil {
			continue
		}
		if st.Size() > 48<<20 || total+st.Size() > 49<<20 {
			continue
		}
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		total += int64(len(b))
		mime := mimeForFile(path)
		item := map[string]any{"type": "input_file", "filename": filepath.Base(path), "file_data": "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b)}
		if strings.EqualFold(filepath.Ext(path), ".pdf") {
			item["detail"] = "high"
		}
		content = append(content, item)
	}
	for _, u := range imageDataURLs {
		content = append(content, map[string]any{"type": "input_image", "image_url": u})
	}
	body := map[string]any{"model": model, "instructions": instructions, "input": []any{map[string]any{"role": "user", "content": content}}, "max_output_tokens": 16000}
	if chatGPTPlan {
		body["store"] = false
		body["stream"] = true
		return callResponsesStream(token, body)
	}
	m, _, err := httpJSON("POST", openAIBase+"/responses", map[string]string{"Authorization": "Bearer " + token}, body)
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(extractResponseText(m))
	if text == "" {
		return "", errors.New("AI response was empty")
	}
	return text, nil
}

func callResponsesStream(token string, body map[string]any) (string, error) {
	if isCompatibleTransportToken(token) {
		return compatibleChat(token, body)
	}
	bb, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequest("POST", openAIBase+"/responses", bytes.NewReader(bb))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	resp, err := (&http.Client{Timeout: 180 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncate(string(b), 1200))
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	var out strings.Builder
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" || payload == "[DONE]" {
			continue
		}
		var ev map[string]any
		if json.Unmarshal([]byte(payload), &ev) != nil {
			continue
		}
		typ := asString(ev["type"])
		if typ == "response.output_text.delta" {
			out.WriteString(asString(ev["delta"]))
		}
		if typ == "response.completed" && out.Len() == 0 {
			if r := anyMap(ev["response"]); len(r) > 0 {
				out.WriteString(extractResponseText(r))
			}
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	text := strings.TrimSpace(out.String())
	if text == "" {
		return "", errors.New("AI streaming response was empty")
	}
	return text, nil
}

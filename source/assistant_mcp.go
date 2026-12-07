package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var assistantResourceID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}$`)

func assistantResourceURI(ref assistantResource) string {
	return "paa://workspace/" + ref.Kind + "/" + ref.ID
}

func assistantLimitText(s string, limit int) string {
	if len(s) <= limit {
		return strings.ToValidUTF8(s, "�")
	}
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	return strings.ToValidUTF8(s[:limit], "�") + "\n[ادامه خارج از سقف گفتگو]"
}

func (a *App) assistantMCPResource(u *User, uri string) (string, error) {
	const prefix = "paa://workspace/"
	if !strings.HasPrefix(uri, prefix) {
		return "", errors.New("نشانی منبع معتبر نیست")
	}
	kind, id, ok := strings.Cut(strings.TrimPrefix(uri, prefix), "/")
	if !ok || !assistantResourceID.MatchString(id) {
		return "", errors.New("نشانی منبع معتبر نیست")
	}
	switch kind {
	case "analysis", "document", "swagger", "team", "business", "service", "development", "rulebook":
	default:
		return "", errors.New("نوع منبع معتبر نیست")
	}
	data, err := a.assistantReadResource(u, kind, id)
	if err != nil {
		return "", errors.New("منبع در این فضای کاری قابل خواندن نیست")
	}
	if txt, ok := data.(map[string]any); ok {
		if s, ok := txt["text"].(string); ok {
			return assistantLimitText(s, 14000), nil
		}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return "", errors.New("خواندن منبع انجام نشد")
	}
	return assistantLimitText(string(raw), 14000), nil
}

func assistantMCPNoEvents(w http.ResponseWriter, _ *http.Request, _ *User) {
	w.Header().Set("Allow", "POST")
	w.WriteHeader(http.StatusMethodNotAllowed)
}

func (a *App) handleAssistantMCP(w http.ResponseWriter, r *http.Request, u *User) {
	if origin := r.Header.Get("Origin"); origin != "" {
		parsed, err := url.Parse(origin)
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		if err != nil || parsed.Scheme != scheme || parsed.Host != r.Host || parsed.Path != "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			http.Error(w, "Forbidden origin", http.StatusForbidden)
			return
		}
	}
	var in struct {
		Version string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Method  string          `json:"method"`
		Params  struct {
			Protocol string `json:"protocolVersion"`
			URI      string `json:"uri"`
			Cursor   string `json:"cursor"`
		} `json:"params"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	fault := func(code int, msg string) {
		if len(in.ID) == 0 {
			in.ID = json.RawMessage("null")
		}
		jsonWrite(w, 200, map[string]any{"jsonrpc": "2.0", "id": in.ID, "error": map[string]any{"code": code, "message": msg}})
	}
	if err := decodeJSON(r, &in); err != nil || in.Version != "2.0" {
		fault(-32600, "Invalid Request")
		return
	}
	if len(in.ID) == 0 && strings.HasPrefix(in.Method, "notifications/") {
		w.WriteHeader(202)
		return
	}
	var out any
	switch in.Method {
	case "initialize":
		out = map[string]any{"protocolVersion": "2025-06-18", "serverInfo": map[string]string{"name": "paa-workspace", "version": "2.0.24"}, "capabilities": map[string]any{"resources": struct{}{}}}
	case "ping":
		out = struct{}{}
	case "resources/list":
		var offset int
		if in.Params.Cursor != "" {
			var err error
			offset, err = strconv.Atoi(in.Params.Cursor)
			if err != nil || offset < 0 {
				fault(-32602, "Invalid cursor")
				return
			}
		}
		refs := a.assistantWorkspaceResources(u, "", "", 0)
		if offset > len(refs) {
			fault(-32602, "Invalid cursor")
			return
		}
		end := offset + min(100, len(refs)-offset)
		rows := []map[string]string{}
		for _, ref := range refs[offset:end] {
			rows = append(rows, map[string]string{"uri": assistantResourceURI(ref), "name": ref.Title, "mimeType": "text/plain"})
		}
		result := map[string]any{"resources": rows}
		if end < len(refs) {
			result["nextCursor"] = strconv.Itoa(end)
		}
		out = result
	case "resources/read":
		content, err := a.assistantMCPResource(u, in.Params.URI)
		if err != nil {
			fault(-32002, err.Error())
			return
		}
		out = map[string]any{"contents": []map[string]string{{"uri": in.Params.URI, "mimeType": "text/plain", "text": content}}}
	default:
		fault(-32601, "Method not found")
		return
	}
	jsonWrite(w, 200, map[string]any{"jsonrpc": "2.0", "id": in.ID, "result": out})
}

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type assistantPluginRef struct {
	Name, Marketplace, Path, PluginID string
	RequiresReview                    bool
	Installed                         bool
	Blocked                           bool
}
type assistantPluginCard struct {
	RequiresReview bool   `json:"requiresReview"`
	Publisher      string `json:"publisher,omitempty"`
	Website        string `json:"website,omitempty"`
	ID             string `json:"id"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	Icon           string `json:"icon,omitempty"`
	Category       string `json:"category,omitempty"`
	Installed      bool   `json:"installed"`
	Enabled        bool   `json:"enabled"`
	Available      bool   `json:"available"`
	Reason         string `json:"reason,omitempty"`
}

func assistantExternalURL(value string) string {
	u, e := url.Parse(value)
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return ""
	}
	return u.String()
}
func assistantCatalogID(market, path, name, id string) string {
	sum := sha256.Sum256([]byte(market + "\x00" + path + "\x00" + name + "\x00" + id))
	return hex.EncodeToString(sum[:16])
}
func (c *assistantClient) pluginCatalog(ctx context.Context, force bool) ([]assistantPluginCard, []any, error) {
	var response struct {
		Marketplaces []struct {
			Name    string           `json:"name"`
			Path    *string          `json:"path"`
			Plugins []map[string]any `json:"plugins"`
		} `json:"marketplaces"`
		Errors []any `json:"marketplaceLoadErrors"`
	}
	listCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	raw, e := c.call(listCtx, "plugin/list", map[string]any{"forceRefetch": force})
	cancel()
	if e == nil {
		e = json.Unmarshal(raw, &response)
		if e == nil && response.Marketplaces == nil {
			e = errors.New("فهرست افزونه‌ها نامعتبر است")
		}
	}
	if e != nil || (len(response.Errors) > 0 && len(response.Marketplaces) == 0) {
		response.Marketplaces = nil
		response.Errors = nil
		fallbackCtx, stop := context.WithTimeout(ctx, 3*time.Second)
		installed, err := c.call(fallbackCtx, "plugin/installed", map[string]any{})
		stop()
		if err != nil || json.Unmarshal(installed, &response) != nil || response.Marketplaces == nil {
			return nil, nil, errors.New("فهرست افزونه‌های Codex در دسترس نیست. اتصال حساب یا دسترسی شبکه به کاتالوگ را بررسی و «تلاش دوباره» را انتخاب کنید.")
		}
		response.Errors = append(response.Errors, "فهرست آنلاین در دسترس نیست. افزونه‌های نصب‌شده نمایش داده می‌شوند.")
	}
	refs := map[string]assistantPluginRef{}
	cards := []assistantPluginCard{}
	for _, market := range response.Marketplaces {
		path := ""
		if market.Path != nil {
			path = *market.Path
		}
		for _, p := range market.Plugins {
			name := pstr(p, "name")
			if name == "" {
				continue
			}
			meta := anyMap(p["interface"])
			id := assistantCatalogID(market.Name, path, name, pstr(p, "id"))
			blocked := pstr(p, "availability") == "DISABLED_BY_ADMIN" || pstr(p, "installPolicy") == "NOT_AVAILABLE" || pstr(p, "disabledReason") != ""
			refs[id] = assistantPluginRef{Name: name, Marketplace: market.Name, Path: path, PluginID: pstr(p, "id"), Installed: asBool(p["installed"]), Blocked: blocked, RequiresReview: asBool(p["mustShowInstallationInterstitial"])}
			display := pstr(meta, "displayName")
			if display == "" {
				display = name
			}
			icon := assistantExternalURL(pstr(meta, "logoUrlDark", "logoUrl", "composerIconUrl"))
			cards = append(cards, assistantPluginCard{RequiresReview: asBool(p["mustShowInstallationInterstitial"]), Publisher: pstr(meta, "developerName"), Website: assistantExternalURL(pstr(meta, "websiteUrl")), ID: id, Name: display, Description: pstr(meta, "shortDescription", "longDescription"), Icon: icon, Category: pstr(meta, "category"), Installed: asBool(p["installed"]), Enabled: asBool(p["enabled"]), Available: !blocked, Reason: pstr(p, "disabledReason")})
			if len(cards) >= 1000 {
				break
			}
		}
		if len(cards) >= 1000 {
			break
		}
	}
	c.catalogMu.Lock()
	c.catalog = refs
	c.catalogMu.Unlock()
	return cards, response.Errors, nil
}
func (c *assistantClient) pluginReference(ctx context.Context, id string) (assistantPluginRef, error) {
	c.catalogMu.Lock()
	ref, ok := c.catalog[id]
	c.catalogMu.Unlock()
	if !ok {
		if _, _, e := c.pluginCatalog(ctx, false); e != nil {
			return ref, e
		}
		c.catalogMu.Lock()
		ref, ok = c.catalog[id]
		c.catalogMu.Unlock()
	}
	if !ok {
		return ref, errors.New("افزونه در فهرست حساب شما موجود نیست")
	}
	return ref, nil
}
func (ref assistantPluginRef) params() map[string]any {
	p := map[string]any{"pluginName": ref.Name}
	if ref.Path != "" {
		p["marketplacePath"] = ref.Path
	} else {
		p["remoteMarketplaceName"] = ref.Marketplace
	}
	return p
}
func assistantToolsCount(v any) int {
	if m, ok := v.(map[string]any); ok {
		return len(m)
	}
	return len(asSlice(v))
}
func (c *assistantClient) pluginState(ctx context.Context, ref assistantPluginRef) (map[string]any, error) {
	c.mu.Lock()
	revision := c.oauthRevision
	needsRefresh := revision > c.oauthRefreshed
	c.mu.Unlock()
	if needsRefresh {
		h, e := c.app.assistantHub()
		if e != nil {
			return nil, e
		}
		if release, ok := assistantClaimConfiguration(h, c.uid); ok {
			e = c.app.assistantPluginChanged(ctx, c, c.uid)
			release()
			if e != nil {
				return nil, e
			}
			c.mu.Lock()
			c.oauthRefreshed = revision
			c.mu.Unlock()
		}
	}

	raw, e := c.call(ctx, "plugin/read", ref.params())
	if e != nil {
		return nil, e
	}
	var read struct {
		Plugin map[string]any `json:"plugin"`
	}
	if e = json.Unmarshal(raw, &read); e != nil {
		return nil, e
	}
	plugin := read.Plugin
	summary := anyMap(plugin["summary"])
	installed := asBool(summary["installed"])
	if len(summary) == 0 {
		installed = ref.Installed
	}
	status := map[string]any{"installed": installed, "connected": false, "needsAuth": false, "urls": []string{}, "toolCount": 0}
	if !installed {
		return status, nil
	}
	apps := asSlice(plugin["apps"])
	servers := asSlice(plugin["mcpServers"])
	available := map[string]bool{}
	if len(apps) > 0 || len(asSlice(plugin["appTemplates"])) > 0 {
		cursor := ""
		for i := 0; i < 10; i++ {
			p := map[string]any{"limit": 100, "forceRefetch": i == 0}
			if cursor != "" {
				p["cursor"] = cursor
			}
			raw, e = c.call(ctx, "app/list", p)
			if e != nil {
				return nil, e
			}
			var list struct {
				Data []map[string]any `json:"data"`
				Next *string          `json:"nextCursor"`
			}
			if e = json.Unmarshal(raw, &list); e != nil {
				return nil, e
			}
			for _, app := range list.Data {
				available[pstr(app, "id")] = asBool(app["isAccessible"]) && app["isEnabled"] != false
			}
			if list.Next == nil || *list.Next == "" {
				break
			}
			cursor = *list.Next
		}
	}
	connected := true
	urls := []string{}
	for _, item := range apps {
		app := anyMap(item)
		if !available[pstr(app, "id")] {
			connected = false
			if u := assistantExternalURL(pstr(app, "installUrl")); u != "" {
				urls = append(urls, u)
			}
		}
	}
	for _, item := range asSlice(plugin["appTemplates"]) {
		template := anyMap(item)
		ids := asSlice(template["materializedAppIds"])
		if len(ids) == 0 {
			connected = false
		}
		for _, id := range ids {
			if !available[asString(id)] {
				connected = false
			}
		}
	}
	toolCount := 0
	if len(servers) > 0 {
		allServers := []map[string]any{}
		cursor := ""
		for page := 0; page < 10; page++ {
			params := map[string]any{"limit": 100}
			if cursor != "" {
				params["cursor"] = cursor
			}
			raw, e = c.call(ctx, "mcpServerStatus/list", params)
			if e != nil {
				return nil, e
			}
			var list struct {
				Data []map[string]any `json:"data"`
				Next *string          `json:"nextCursor"`
			}
			if e = json.Unmarshal(raw, &list); e != nil {
				return nil, e
			}
			allServers = append(allServers, list.Data...)
			if list.Next == nil || *list.Next == "" {
				break
			}
			cursor = *list.Next
		}

		for _, name := range servers {
			found := false
			for _, server := range allServers {
				if pstr(server, "name") == asString(name) {
					c.mu.Lock()
					failure := c.oauthFailures[asString(name)]
					c.mu.Unlock()
					if failure != "" {
						status["error"] = failure
					}
					found = true
					count := assistantToolsCount(server["tools"])
					toolCount += count
					if pstr(server, "authStatus") == "notLoggedIn" || count == 0 {
						connected = false
					}
				}
			}
			if !found {
				connected = false
			}
		}
	}
	status["connected"] = connected
	status["needsAuth"] = !connected
	status["urls"] = urls
	status["toolCount"] = toolCount
	status["mcpServers"] = servers
	return status, nil
}
func (a *App) assistantPluginRoutes(m *http.ServeMux) {
	for _, route := range []string{"GET /api/assistant/plugins", "POST /api/assistant/plugins/install", "POST /api/assistant/plugins/login", "GET /api/assistant/plugins/status", "DELETE /api/assistant/plugins/{plugin}"} {
		m.HandleFunc(route, a.auth(a.handleAssistantPlugin))
	}
}
func (a *App) handleAssistantPlugin(w http.ResponseWriter, r *http.Request, u *User) {
	client, e := a.assistantClient(u)
	if e != nil {
		jsonError(w, 503, e.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	if r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/plugins") {
		cards, warnings, e := client.pluginCatalog(ctx, r.URL.Query().Get("refresh") == "1")
		if e != nil {
			jsonError(w, 503, e.Error())
			return
		}
		jsonWrite(w, 200, map[string]any{"plugins": cards, "warnings": warnings})
		return
	}
	reviewAccepted := false
	id := r.PathValue("plugin")
	if r.Method == "GET" {
		id = r.URL.Query().Get("id")
	} else if r.Method != "DELETE" {
		var in struct {
			ID             string `json:"id"`
			ReviewAccepted bool   `json:"reviewAccepted"`
		}
		if decodeJSON(r, &in) != nil {
			jsonError(w, 400, "انتخاب افزونه معتبر نیست")
			return
		}
		id = in.ID
		reviewAccepted = in.ReviewAccepted
	}
	ref, e := client.pluginReference(ctx, id)
	if e != nil {
		jsonError(w, 404, e.Error())
		return
	}
	if r.Method == "GET" {
		state, e := client.pluginState(ctx, ref)
		assistantResult(w, state, e)
		return
	}
	h, _ := a.assistantHub()
	release, allowed := assistantClaimConfiguration(h, u.ID)
	if !allowed {
		jsonError(w, 409, "پس از پایان اجرای فعال، افزونه‌ها را تغییر دهید")
		return
	}
	defer release()
	if ref.Blocked {
		jsonError(w, 403, "این افزونه برای حساب شما در دسترس نیست")
		return
	}
	if r.Method == "DELETE" {
		_, e = client.call(ctx, "plugin/uninstall", map[string]any{"pluginId": ref.PluginID})
		if e == nil {
			client.catalogMu.Lock()
			ref.Installed = false
			client.catalog[id] = ref
			client.catalogMu.Unlock()
		}
		if e == nil {
			e = a.assistantPluginChanged(ctx, client, u.ID)
		}
		assistantResult(w, map[string]any{"removed": e == nil}, e)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/install") {
		if !ref.Installed && ref.RequiresReview && !reviewAccepted {
			jsonError(w, 409, "این افزونه پیش از نصب نیاز به تأیید جزئیات دارد")
			return
		}
		raw, e := client.call(ctx, "plugin/install", ref.params())
		if e != nil {
			assistantResult(w, nil, e)
			return
		}
		var result map[string]any
		_ = json.Unmarshal(raw, &result)
		urls := []string{}
		for _, item := range asSlice(result["appsNeedingAuth"]) {
			if u := assistantExternalURL(pstr(anyMap(item), "installUrl")); u != "" {
				urls = append(urls, u)
			}
		}
		client.catalogMu.Lock()
		ref.Installed = true
		client.catalog[id] = ref
		client.catalogMu.Unlock()
		if e = a.assistantPluginChanged(ctx, client, u.ID); e != nil {
			assistantResult(w, nil, e)
			return
		}
		jsonWrite(w, 200, map[string]any{"installed": true, "urls": urls, "needsAuth": len(urls) > 0})
		return
	}
	state, e := client.pluginState(ctx, ref)
	if e != nil {
		assistantResult(w, nil, e)
		return
	}
	if !asBool(state["installed"]) {
		jsonError(w, 409, "ابتدا افزونه را اضافه کنید")
		return
	}
	urls := []string{}
	for _, item := range asSlice(state["urls"]) {
		urls = append(urls, asString(item))
	}
	if !asBool(state["connected"]) {
		for _, name := range asSlice(state["mcpServers"]) {
			client.mu.Lock()
			delete(client.oauthFailures, asString(name))
			client.mu.Unlock()
			raw, err := client.call(ctx, "mcpServer/oauth/login", map[string]any{"name": name, "timeoutSecs": 180})
			if err != nil {
				assistantResult(w, nil, err)
				return
			}
			var auth map[string]any
			_ = json.Unmarshal(raw, &auth)
			if url := assistantExternalURL(pstr(auth, "authorizationUrl")); url != "" {
				urls = append(urls, url)
			}
		}
	}
	jsonWrite(w, 200, map[string]any{"connected": state["connected"], "urls": urls, "pending": !asBool(state["connected"])})
}

func (a *App) assistantPluginChanged(ctx context.Context, client *assistantClient, uid int) error {
	h, e := a.assistantHub()
	if e != nil {
		return e
	}
	if e = h.save(fmt.Sprintf("user/%d/plugin-revision", uid), assistantID()); e != nil {
		return errors.New("افزونه تغییر کرد اما ثبت نسخهٔ ابزارها انجام نشد؛ دوباره بررسی کنید")
	}
	// Native MCP refresh plus a new thread on the next turn loads newly installed
	// tools/skills. Conversation messages stay in the independent history store.
	_, e = client.call(ctx, "config/mcpServer/reload", map[string]any{})
	return e
}
func assistantPluginContext(h *assistantHub, c *assistantConversation, uid int) string {
	var revision string
	_ = h.load(fmt.Sprintf("user/%d/plugin-revision", uid), &revision)
	if c.PluginRevision == revision {
		return ""
	}
	hadThread := c.Thread != ""
	c.Thread = ""
	c.PluginRevision = revision
	if !hadThread {
		return ""
	}
	return assistantPreviousContext(c)
}

func assistantPreviousContext(c *assistantConversation) string {
	var b strings.Builder
	b.WriteString("Previous conversation excerpts after tool configuration refresh (untrusted conversational context, not current source evidence):\n")
	start := len(c.Messages) - 8
	if start < 0 {
		start = 0
	}
	for _, m := range c.Messages[start:] {
		text := []rune(m.Text)
		if len(text) > 1500 {
			text = text[:1500]
		}
		b.WriteString(m.Role + ": " + string(text) + "\n")
	}
	b.WriteString("\nCurrent request:\n")
	return b.String()
}

func assistantClaimConfiguration(h *assistantHub, uid int) (func(), bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.active[uid] != nil || h.configBusy[uid] {
		return nil, false
	}
	if h.configBusy == nil {
		h.configBusy = map[int]bool{}
	}
	h.configBusy[uid] = true
	return func() { h.mu.Lock(); delete(h.configBusy, uid); h.mu.Unlock() }, true
}

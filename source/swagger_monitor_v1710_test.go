package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestSwagger1710InternalHTTPValidation(t *testing.T) {
	for _, addr := range []string{
		"http://10.100.7.205:30492/swagger-ui/index.html",
		"http://172.21.7.205/v3/api-docs",
		"http://192.168.5.5:8080/v2/api-docs?group=OZONE",
		"http://10.100.7.205:30492/v3/api-docs",
		"http://swagger.company.ir/v3/api-docs",
		"http://8.8.8.8/api-docs",
	} {
		if err := validSwaggerMonitorURL(addr); err != nil {
			t.Errorf("private HTTP rejected: %s: %v", addr, err)
		}
	}
	for _, addr := range []string{
		"http://localhost:8080/api", "http://169.254.169.254/latest",
		"http://127.0.0.1/api", "http://user:password@10.1.2.3/docs",
		"http://[::1]/docs", "http://192.168.1.2/docs#fragment",
	} {
		if err := validSwaggerMonitorURL(addr); err == nil {
			t.Errorf("unsafe HTTP accepted: %s", addr)
		}
	}
}
func TestSwagger1710HTTPRejectCredentials(t *testing.T) {
	a := &App{}
	for _, mode := range []string{"BASIC", "BEARER"} {
		_, err := a.monitorHTTPClient(SwaggerMonitorSource{URL: "http://10.100.7.205:30492/swagger-ui/index.html", AuthMode: mode, TLSMode: "SYSTEM"})
		if err == nil {
			t.Fatalf("HTTP allowed %s credentials", mode)
		}
	}
}
func TestSwagger1710DiscoverSpringdocAndAutoFetch(t *testing.T) {
	contract := makeSwagger178(map[string]any{"name": map[string]any{"type": "string"}})
	var apiHits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/swagger-ui/index.html":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html><body>Swagger UI</body></html>"))
		case "/swagger-ui/swagger-initializer.js":
			_, _ = w.Write([]byte(`window.onload=function(){configUrl: '/v3/api-docs/swagger-config'};`))
		case "/v3/api-docs/swagger-config":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"urls":[{"name":"OZONE","url":"/v3/api-docs/ozone"}]}`))
		case "/v3/api-docs/ozone":
			apiHits++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(mustJSON178(contract))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	root := t.TempDir()
	store, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	app := &App{store: store, root: root, swaggerDialOverride: func(ctx context.Context, network, address string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}}
	httpURL := "http://10.100.7.205:30492/swagger-ui/index.html"
	if err := validSwaggerMonitorURL(httpURL); err != nil {
		t.Fatal(err)
	}
	src := SwaggerMonitorSource{ID: 200, TeamID: 15, Name: "OZONE", URL: httpURL, TLSMode: "SYSTEM", AuthMode: "NONE", Enabled: true, IntervalSeconds: 30}
	client, err := app.monitorHTTPClient(src)
	if err != nil {
		t.Fatal(err)
	}
	groups, err := app.swaggerDiscoverDocumentGroups(client, src)
	if err != nil || len(groups) != 1 {
		t.Fatalf("groups=%v err=%v", groups, err)
	}
	if groups[0].URL != "http://10.100.7.205:30492/v3/api-docs/ozone" {
		t.Errorf("wrong discovered URL: %s", groups[0].URL)
	}
	store.mu.Lock()
	store.state.Teams = append(store.state.Teams, Team{ID: 15, Name: "OZONE"})
	store.state.SwaggerMonitorSources = append(store.state.SwaggerMonitorSources, src)
	store.mu.Unlock()
	result, err := app.swaggerMonitorFetch(200)
	if err != nil || result["status"] != "CREATED" {
		t.Fatalf("fetch: %v %v", result, err)
	}
	if apiHits < 1 {
		t.Fatal("OpenAPI document was never fetched")
	}
	result, err = app.swaggerMonitorFetch(200)
	if err != nil || result["status"] != "UNCHANGED" {
		t.Fatalf("unchanged: %v %v", result, err)
	}
}
func TestSwagger1710SpringfoxGroupsAndMultipleChoice(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/swagger-resources" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode([]map[string]string{{"name": "قبض و شارژ", "location": "/v2/api-docs?group=pay"}, {"name": "OZONE", "location": "/v2/api-docs?group=ozone"}})
			return
		}
		if r.URL.Path == "/swagger-ui/index.html" {
			_, _ = w.Write([]byte("<html>UI</html>"))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	app := &App{swaggerDialOverride: func(ctx context.Context, n, addr string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}}
	src := SwaggerMonitorSource{URL: "http://10.100.7.205:30492/swagger-ui/index.html", AuthMode: "NONE", TLSMode: "SYSTEM"}
	client, err := app.monitorHTTPClient(src)
	if err != nil {
		t.Fatal(err)
	}
	groups, err := app.swaggerDiscoverDocumentGroups(client, src)
	if err != nil || len(groups) != 2 {
		t.Fatalf("multiple groups: %#v %v", groups, err)
	}
	if !strings.Contains(groups[0].URL, "?group=pay") {
		t.Fatal("Springfox group query was lost")
	}
	if got := swaggerSameOriginRef(mustParse1710(t, src.URL), "http://attacker.example/v2/api-docs"); got != "" {
		t.Fatal("cross-origin discovery allowed")
	}
}
func mustParse1710(t *testing.T, s string) *url.URL {
	t.Helper()
	u, e := url.Parse(s)
	if e != nil {
		t.Fatal(e)
	}
	return u
}

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfluenceDocumentedRouteColumns(t *testing.T) {
	contract := map[string]any{"endpoint": "/v1/offline-direct-pay-bills", "operationId": "searchGet_9", "method": "GET"}
	service := map[string]any{
		"sourceEndpoint":    "http://10.100.7.187:8091/swagger-ui/v1/offline-direct-pay-bills",
		"effectiveContract": contract,
	}
	html := stripFixtureInlineStyles(confluenceServiceHTML(nil, service, ""))
	if !strings.Contains(html, `>GET</span></td><td dir="ltr">v1/</td><td dir="ltr">offline-direct-pay-bills</td>`) || strings.Contains(html, "searchGet_9") {
		t.Fatal("HTML service row does not follow the supplied Confluence format")
	}
	word := confluenceDOCXBody(nil, service)
	if !strings.Contains(word, `>v1/</w:t>`) || !strings.Contains(word, `>offline-direct-pay-bills</w:t>`) || strings.Contains(word, "searchGet_9") {
		t.Fatal("Word service row does not follow the supplied Confluence format")
	}
	for _, tc := range []struct{ route, base, name string }{
		{"/gateway/api/v2/customers/{id}/status", "gateway/api/v2/", "customers/{id}/status"},
		{"/CMS/rest/customers/{id}", "CMS/rest/", "customers/{id}"},
		{"/customers/{id}", "/customers/{id}", "customers/{id}"},
		{"/v1/customers%2Fexternal/{id}?view=1", "v1/", "customers%2Fexternal/{id}"},
	} {
		base, name := docServiceRoute(map[string]any{"effectiveContract": map[string]any{"endpoint": tc.route}})
		if base != tc.base || name != tc.name {
			t.Errorf("%q split into %q and %q", tc.route, base, name)
		}
	}
	if pstr(contract, "endpoint") != "/v1/offline-direct-pay-bills" {
		t.Fatal("the effective route changed")
	}
}

func TestConfluenceRouteRefreshesExistingExport(t *testing.T) {
	store, app, token := v190Fixture(t)
	user, ok := store.authenticateWorkspaceToken(token, false)
	if !ok {
		t.Fatal("missing fixture user")
	}
	run := &store.state.Runs[0]
	run.DocumentationDir = t.TempDir()
	run.Analysis = map[string]any{"services": []any{map[string]any{
		"serviceId": "S1", "businessName": "سرویس جست و جو", "sourceEndpoint": "/v1/offline-direct-pay-bills",
		"effectiveContract": map[string]any{"method": "GET", "endpoint": "/v1/offline-direct-pay-bills", "operationId": "searchGet_9"},
	}}}
	file := filepath.Join(run.DocumentationDir, "01-service.html")
	if err := os.WriteFile(file, []byte("searchGet_9"), 0600); err != nil {
		t.Fatal(err)
	}
	app.ensureV160Documentation(run.ID, user)
	revised, err := os.ReadFile(file)
	if err != nil || !strings.Contains(stripFixtureInlineStyles(string(revised)), `>v1/</td><td dir="ltr">offline-direct-pay-bills</td>`) || strings.Contains(string(revised), "searchGet_9") {
		t.Fatalf("saved service report did not refresh: %v", err)
	}
}

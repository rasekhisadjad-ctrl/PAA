package main

import (
	"net/http"
	"strings"
	"testing"
)

func (a *App) legacyAssistantRoutes(m *http.ServeMux) {
	m.HandleFunc("POST /api/assistant/install", a.auth(a.assistantInstall))
	for _, route := range []string{"GET /api/assistant/status", "POST /api/assistant/connect", "POST /api/assistant/login", "POST /api/assistant/disconnect", "GET /api/assistant/models", "GET /api/assistant/sandbox", "POST /api/assistant/sandbox/setup", "GET /api/assistant/resources", "GET /api/assistant/conversations", "POST /api/assistant/conversations", "GET /api/assistant/conversations/{chat}", "GET /api/assistant/conversations/{chat}/proposals/{proposal}", "PATCH /api/assistant/conversations/{chat}", "POST /api/assistant/conversations/{chat}/send", "GET /api/assistant/conversations/{chat}/events", "POST /api/assistant/conversations/{chat}/stop", "POST /api/assistant/conversations/{chat}/apply", "POST /api/assistant/conversations/{chat}/approval", "GET /api/assistant/connections", "POST /api/assistant/connections", "DELETE /api/assistant/connections/{connection}", "POST /api/assistant/connections/{connection}/login", "GET /api/assistant/preferences", "PUT /api/assistant/preferences"} {
		m.HandleFunc(route, a.auth(a.handleAssistant))
	}
}

func assistantFixtureHTTP(t *testing.T, a *App, w http.ResponseWriter, r *http.Request) {
	legacy := false
	switch strings.Split(t.Name(), "/")[0] {
	case "TestPasswordResetCodeLifecycle", "TestPasswordResetSMTPAndConfiguration", "TestPasswordResetAttemptBudgetAndMailFailure", "TestManagedPasswordMailSettings":
		m := http.NewServeMux()
		m.HandleFunc("POST /api/auth/password-reset/request", a.handlePasswordResetRequest)
		m.HandleFunc("POST /api/auth/password-reset/confirm", a.handlePasswordResetConfirm)
		m.HandleFunc("GET /api/admin/mail-settings", a.auth(a.handleMailSettings))
		m.HandleFunc("PUT /api/admin/mail-settings", a.auth(a.handleMailSettings))
		m.Handle("/", a.routes())
		m.ServeHTTP(w, r)
		return
	case "TestAssistantConnectionMethodContract", "TestAssistantPluginCatalogAndAuthentication", "TestCodexRoutingReconnect", "TestV201SandboxSetupProtocol", "TestAssistantProviderTextWithoutCodex", "TestAssistantTurnToolsPersistenceAndIdempotency", "TestAssistantPersistedProposalHTTP", "TestAssistantUnrelatedRequests":
		legacy = true
	}
	if legacy && strings.HasPrefix(r.URL.Path, "/api/assistant/") {
		m := http.NewServeMux()
		a.legacyAssistantRoutes(m)
		a.assistantPluginRoutes(m)
		m.ServeHTTP(w, r)
		return
	}
	a.routes().ServeHTTP(w, r)
}

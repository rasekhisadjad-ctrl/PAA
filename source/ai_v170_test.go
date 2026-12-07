package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV170DevModelGeneratesControlledPatchAndUsage(t *testing.T) {
	previous := enterpriseEndpoint
	defer func() { enterpriseEndpoint = previous }()
	calls := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer dev-user-secret" {
			t.Errorf("wrong user token")
			w.WriteHeader(401)
			return
		}
		var req map[string]any
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
			t.Error(e)
			return
		}
		calls = append(calls, asString(req["model"]))
		if _, ok := req["response_format"]; !ok {
			t.Errorf("JSON schema not sent")
		}
		message := asSlice(req["messages"])
		prompt := pstr(anyMap(message[len(message)-1]), "content")
		path := "src/pages/items/items-page.tsx"
		if i := strings.Index(prompt, "File: "); i >= 0 {
			path = strings.Split(strings.TrimPrefix(prompt[i:], "File: "), "\n")[0]
		}
		payload := map[string]any{"path": path, "content": "// قرارداد BFF نامشخص است؛ اتصال غیرفعال می‌ماند.\nexport const BusinessPage = () => <div>نمونه تست کنترل‌شده، اتصال BFF غیرفعال و فقط پیش‌نویس توسعه</div>;\n// " + strings.Repeat("valid ", 18), "notes": "نمونه آزمون"}
		raw, _ := json.Marshal(payload)
		response := map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]any{"content": string(raw)}}}, "usage": map[string]any{"prompt_tokens": 98, "completion_tokens": 32, "total_tokens": 130}}
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()
	enterpriseEndpoint = server.URL
	a, u, run, _ := dsFixture(t)
	key, _ := a.encryptSecret("dev-user-secret")
	a.store.mu.Lock()
	a.store.state.AIConnections = append(a.store.state.AIConnections, AIConnection{ID: a.store.nextIDLocked(), UserID: u.ID, Provider: enterpriseProvider, Mode: "ENTERPRISE_CHAT", Model: "assistance-model", EnterpriseDevModel: "developer-model", EnterpriseReasoning: "medium", EnterpriseTimeout: 120, EnterpriseDevVerifiedAt: nowISO(), Status: "CONNECTED", IsDefault: true, EncAccess: key})
	a.store.mu.Unlock()
	files, warn, err := dsBuildAllFiles(a, run, nil, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	j := DSJob{ID: "dev-test-probe", Owner: u.ID, GenerationMode: dsModeDeveloper, ReviewMode: dsReviewNone}
	if err = dsAIProcess(a, run, &j, files, &warn); err != nil {
		t.Fatal(err)
	}
	if len(j.AIChangedFiles) < 1 || j.ModelUsed != "developer-model" || j.TokenInput == 0 || j.TokenOutput == 0 {
		t.Fatalf("ai generation not measured: %#v", j)
	}
	if len(calls) != 1 || calls[0] != "developer-model" {
		t.Fatalf("wrong model calls: %v", calls)
	}
	if _, ok := files["evidence/ai-baseline/src_pages_items_items-page.tsx"]; !ok {
		t.Fatal("baseline not retained")
	}
}
func TestV170DevRequiresOwnerVerifiedModel(t *testing.T) {
	a, u, _, _ := dsFixture(t)
	encrypted, _ := a.encryptSecret("only-owner-key")
	a.store.mu.Lock()
	a.store.state.AIConnections = append(a.store.state.AIConnections, AIConnection{ID: a.store.nextIDLocked(), UserID: u.ID, Provider: enterpriseProvider, Mode: "ENTERPRISE_CHAT", Model: "assistance-model", EnterpriseDevModel: "developer-model", Status: "CONNECTED", EncAccess: encrypted})
	a.store.mu.Unlock()
	if _, _, err := dsAITransport(a, u.ID, "job-one", true); err == nil {
		t.Fatal("unverified developer model was allowed")
	}
	if _, _, err := dsAITransport(a, u.ID+999, "job-two", false); err == nil {
		t.Fatal("another user consumed token")
	}
}
func TestV170StreamAndReadOnlyTools(t *testing.T) {
	sample := "data: {\"choices\":[{\"delta\":{\"content\":\"سلام \"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"دنیا\"},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":6,\"completion_tokens\":3}}\n\ndata: [DONE]\n"
	total := AIUsage{}
	meter := &UsageMeter{capture: func(u AIUsage, ok bool) {
		if ok {
			total = u
		}
	}}
	out, err := readEnterpriseSSE(strings.NewReader(sample), meter)
	if err != nil || out != "سلام دنیا" || total.TotalTokens != 9 {
		t.Fatalf("SSE %q %+v %v", out, total, err)
	}
	a := map[string]any{"services": []any{map[string]any{"serviceId": "S1", "businessName": "خدمت", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/items"}, "requestFields": []any{map[string]any{"technicalName": "id", "businessLabel": "شناسه"}}}}}
	contract := anyMap(aiExecuteReadOnlyTool(a, "get_service_contract", map[string]any{"serviceId": "S1"}))
	if pstr(anyMap(contract["effectiveContract"]), "method") != "GET" {
		t.Errorf("tool did not return authorized evidence: %#v", contract)
	}
	if len(a) != 1 {
		t.Error("read only tool mutated analysis")
	}
}
func TestV170ExternalReviewUserConsentAndScopedReports(t *testing.T) {
	a, u, run, tok := dsFixture(t)
	base := a.store.DataDir()
	if _, err := os.Stat(base); err != nil {
		t.Fatal(err)
	}
	secret, _ := a.encryptSecret("key-external")
	a.store.mu.Lock()
	c := AIConnection{ID: a.store.nextIDLocked(), UserID: u.ID, Provider: "GROQ", Mode: "COMPATIBLE_API", Model: "my-model", Status: "CONNECTED", EncAccess: secret}
	a.store.state.AIConnections = append(a.store.state.AIConnections, c)
	a.store.mu.Unlock()
	prior := supportedCompatibleAI["GROQ"]
	defer func() { supportedCompatibleAI["GROQ"] = prior }()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer key-external" {
			t.Error("wrong independent credential")
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"findings\":[],\"risks\":[],\"recommendations\":[],\"limitations\":[\"summary only\"]}"},"finish_reason":"stop"}],"usage":{"prompt_tokens":14,"completion_tokens":9}}`)
	}))
	defer api.Close()
	supportedCompatibleAI["GROQ"] = api.URL
	endpoint := "/api/ai/independent-review"
	data := fmt.Sprintf(`{"target":"ANALYSIS","runId":%d,"connectionId":%d,"scope":"SUMMARY"}`, run.ID, c.ID)
	status, _ := dsReq(t, a, "POST", endpoint, tok, data)
	if status != 400 {
		t.Errorf("review without consent allowed %d", status)
	}
	data = fmt.Sprintf(`{"target":"ANALYSIS","runId":%d,"connectionId":%d,"scope":"SUMMARY","consent":true,"policyApproved":true}`, run.ID, c.ID)
	status, body := dsReq(t, a, "POST", endpoint, tok, data)
	if status != 200 {
		t.Fatalf("consensual review failed: %d %s", status, body)
	}
	if strings.Contains(string(body), "key-external") {
		t.Fatal("secret leaked")
	}
	matches, _ := filepath.Glob(filepath.Join(base, "ai-reviews", fmt.Sprint(run.ID), "REVIEW_*.json"))
	if len(matches) != 1 {
		t.Errorf("review audit file missing %v", matches)
	}
}
func TestV170EndpointAllowlist(t *testing.T) {
	t.Setenv("PAA_ENTERPRISE_ENDPOINT", "https://attacker.invalid/v1/chat/completions")
	if _, err := enterpriseConfiguredEndpoint(); err == nil {
		t.Fatal("untrusted provider URL accepted")
	}
	t.Setenv("PAA_ENTERPRISE_ENDPOINT", "https://aifa-chatbot.dotin.ir/v1/chat/completions")
	if _, err := enterpriseConfiguredEndpoint(); err != nil {
		t.Fatal(err)
	}
}

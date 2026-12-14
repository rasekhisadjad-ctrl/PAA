package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestEnterpriseHeadersModelsAndUsage(t *testing.T) {
	orig := enterpriseEndpoint
	defer func() { enterpriseEndpoint = orig }()
	var mu sync.Mutex
	seen := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Method != http.MethodPost {
			t.Errorf("wrong endpoint/method: %s %s", r.Method, r.URL.Path)
		}
		for _, h := range []string{"Authorization", "Content-Type", "x-request-id", "x-user-id", "x-session-id"} {
			if r.Header.Get(h) == "" {
				t.Errorf("missing %s", h)
			}
		}
		if r.Header.Get("Authorization") != "Bearer secret_user_one" {
			t.Errorf("wrong secret")
		}
		if r.Header.Get("x-user-id") != "41" {
			t.Errorf("wrong scoped user id")
		}
		if r.Header.Get("x-session-id") != "run-42" {
			t.Errorf("wrong scoped session id")
		}
		mu.Lock()
		seen = append(seen, r.Header.Get("x-request-id"))
		mu.Unlock()
		var body map[string]any
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
		}
		if body["model"] != "assistance-model" {
			t.Errorf("model %v", body["model"])
		}
		if body["enable_thinking"] != true || body["reasoning_effort"] != "high" {
			t.Errorf("thinking settings absent: %v", body)
		}
		if body["stream"] != false {
			t.Error("unexpected streaming")
		}
		if asInt(body["max_tokens"]) != 8500 {
			t.Error("documented output budget not sent")
		}
		if _, ok := body["tools"]; ok {
			t.Error("tool calls sent without approval")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"{\"scenarios\":[]}"}}],"usage":{"prompt_tokens":100,"completion_tokens":12,"total_tokens":112}}`)
	}))
	defer server.Close()
	enterpriseEndpoint = server.URL + "/v1/chat/completions"
	c := AIConnection{EnterpriseThinking: true, EnterpriseReasoning: "high", EnterpriseTimeout: 100}
	tok, e := makeEnterpriseToken("secret_user_one", c, 41, "run-42")
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		out, e := compatibleChat(tok, map[string]any{"model": "assistance-model", "instructions": "valid JSON", "input": responsesUserInput("Hi"), "max_output_tokens": 8500})
		if e != nil || !strings.Contains(out, "scenarios") {
			t.Fatalf("unexpected response %q %v", out, e)
		}
	}
	if len(seen) != 2 || seen[0] == seen[1] {
		t.Errorf("request ID was reused: %v", seen)
	}
}
func TestEnterpriseUserIsolationAndFailedCredentialsDoNotReplace(t *testing.T) {
	orig := enterpriseEndpoint
	defer func() { enterpriseEndpoint = orig }()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer permitted" {
			w.WriteHeader(401)
			fmt.Fprint(w, `{"error":{"message":"Not authenticated"}}`)
			return
		}
		fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"OK"}}],"usage":{"prompt_tokens":3,"completion_tokens":1,"total_tokens":4}}`)
	}))
	defer server.Close()
	enterpriseEndpoint = server.URL
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app := &App{store: store}
	call := func(uid int, body string) (int, map[string]any) {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/ai/enterprise", strings.NewReader(body))
		app.handleEnterpriseSave(rr, req, &User{ID: uid, FullName: "کاربر"})
		var reply map[string]any
		_ = json.Unmarshal(rr.Body.Bytes(), &reply)
		return rr.Code, reply
	}
	good := `{"token":"permitted","model":"assistance-model","devModel":"developer-model","reasoning":"medium","timeout":240}`
	if status, _ := call(1, good); status != 200 {
		t.Fatalf("valid token rejected: %d", status)
	}
	if status, _ := call(2, good); status != 200 {
		t.Fatalf("second user rejected: %d", status)
	}
	list1 := httptest.NewRecorder()
	app.handleAIConnections(list1, httptest.NewRequest("GET", "/api/ai/connections", nil), &User{ID: 1})
	var c1 []map[string]any
	_ = json.Unmarshal(list1.Body.Bytes(), &c1)
	if len(c1) != 1 {
		t.Fatalf("user1 sees %d connections", len(c1))
	}
	if strings.Contains(list1.Body.String(), "permitted") || strings.Contains(list1.Body.String(), "encAccess") {
		t.Fatal("credential leak in public response")
	}
	badReplace := fmt.Sprintf(`{"replaceId":%v,"token":"invalid","model":"assistance-model","devModel":"developer-model","reasoning":"high","timeout":240}`, c1[0]["id"])
	if status, _ := call(1, badReplace); status != 422 {
		t.Errorf("bad credential was not rejected %d", status)
	}
	list2 := httptest.NewRecorder()
	app.handleAIConnections(list2, httptest.NewRequest("GET", "/api/ai/connections", nil), &User{ID: 1})
	if !strings.Contains(list2.Body.String(), `"enterpriseReasoning":"medium"`) {
		t.Errorf("invalid update replaced working settings: %s", list2.Body.String())
	}
	if status, _ := call(3, fmt.Sprintf(`{"replaceId":%v,"token":"permitted","model":"assistance-model","devModel":"developer-model","reasoning":"medium"}`, c1[0]["id"])); status != 404 {
		t.Errorf("cross-user overwrite allowed %d", status)
	}
	id := int(c1[0]["id"].(float64))
	req := httptest.NewRequest("POST", "/api/ai/1/default", strings.NewReader(`{}`))
	req.SetPathValue("id", fmt.Sprint(id))
	rr := httptest.NewRecorder()
	app.handleAIDefaultSet(rr, req, &User{ID: 3})
	if rr.Code != 404 {
		t.Errorf("cross-user default allowed %d", rr.Code)
	}
}
func TestEnterpriseBadInputsAndDocumentedModelList(t *testing.T) {
	for _, v := range []string{"", "gpt-test", "other-model"} {
		if validEnterpriseModel(v) {
			t.Errorf("bad model allowed %q", v)
		}
	}
	if !validEnterpriseModel("assistance-model") || !validEnterpriseModel("developer-model") {
		t.Fatal("documented models unavailable")
	}
	cfg := AIConnection{EnterpriseReasoning: "medium", EnterpriseTimeout: 120}
	tok, _ := makeEnterpriseToken("personal", cfg, 7, "analysis-session")
	if !isCompatibleTransportToken(tok) {
		t.Fatal("analysis router did not recognize company token")
	}
	if _, _, _, ok := decodeEnterpriseToken(tok); !ok {
		t.Fatal("could not decode safe run-scoped envelope")
	}
	if isCompatibleTransportToken("garbage") {
		t.Fatal("untrusted token accepted")
	}
}

func TestEnterpriseAnalysisUsesIndividualCredentials(t *testing.T) {
	old := enterpriseEndpoint
	defer func() { enterpriseEndpoint = old }()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uid := r.Header.Get("x-user-id")
		expected := map[string]string{"27": "Bearer personal-27", "83": "Bearer personal-83"}[uid]
		if expected == "" || r.Header.Get("Authorization") != expected {
			t.Errorf("cross-account token leakage for %q", uid)
			w.WriteHeader(401)
			return
		}
		fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"{\"ok\":true}"}}]}`)
	}))
	defer server.Close()
	enterpriseEndpoint = server.URL
	c := AIConnection{EnterpriseReasoning: "medium", EnterpriseTimeout: 120}
	for _, uid := range []int{27, 83} {
		token, _ := makeEnterpriseToken(fmt.Sprintf("personal-%d", uid), c, uid, fmt.Sprintf("session-%d", uid))
		out, err := callBoundedAI(token, "assistance-model", "return JSON", "hello", 100)
		if err != nil || !strings.Contains(out, "ok") {
			t.Fatalf("transport user %d: %v %q", uid, err, out)
		}
	}
}

func TestEnterpriseUIAndHealthServed(t *testing.T) {
	app := testApp(t, false)
	for _, path := range []string{"/enterprise_ui.js", "/styles.css", "/index.html"} {
		rec := httptest.NewRecorder()
		app.routes().ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 200 {
			t.Errorf("asset %s: status %d", path, rec.Code)
		}
	}
	health := httptest.NewRecorder()
	app.routes().ServeHTTP(health, httptest.NewRequest("GET", "/api/health", nil))
	if health.Code != 200 || !strings.Contains(health.Body.String(), appVersion) {
		t.Errorf("health version %d %s", health.Code, health.Body.String())
	}
}

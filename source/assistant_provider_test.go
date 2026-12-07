package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestProviderAssistantTransport(t *testing.T) {
	s, a, token := v190Fixture(t)
	secret, err := a.encryptSecret("fixture-provider-key")
	if err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.state.AIConnections = []AIConnection{
		{ID: 17, UserID: 1, Provider: "OPENAI", Mode: "API_KEY", Model: "fixture-model", Status: "CONNECTED", EncAccess: secret},
		{ID: 18, UserID: 2, Provider: "OPENAI", Mode: "API_KEY", Model: "private-model", Status: "CONNECTED", EncAccess: secret},
	}
	s.mu.Unlock()
	requests := make(chan string, 10)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body := string(raw)
		requests <- body
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer fixture-provider-key" || !strings.Contains(body, "fixture-model") {
			t.Error("wrong provider credentials or model")
		}
		if strings.Contains(body, "auto lookup") && !strings.Contains(body, "The application is set to English.") {
			t.Error("expected English reply instructions")
		}
		if strings.Contains(body, "auto lookup") && !strings.Contains(body, "پایان منبع") {
			_, _ = io.WriteString(w, `{"output_text":"{\"paa_read\":[\"paa://workspace/analysis/11\"]}","status":"completed"}`)
		} else {
			_, _ = io.WriteString(w, `{"output_text":"fixture reply","status":"completed"}`)
		}
	}))
	defer backend.Close()
	original := analysisResponsesURL
	analysisResponsesURL = backend.URL
	defer func() { analysisResponsesURL = original }()
	code, raw := dsReq(t, a, "GET", "/api/assistant/providers", token, "")
	if code != 200 || !bytes.Contains(raw, []byte("fixture-model")) || bytes.Contains(raw, []byte("private-model")) || bytes.Contains(raw, []byte(secret)) {
		t.Fatal(code, string(raw))
	}
	for _, old := range []string{"plugins", "sandbox", "connect", "install"} {
		code, _ := dsReq(t, a, "POST", "/api/assistant/"+old, token, "{}")
		if code < 400 {
			t.Fatalf("legacy route reachable: %s = %d", old, code)
		}
	}
	for _, tc := range []struct {
		name, text, ref, file string
		provider, want        int
	}{
		{"another user's provider", "x", "", "", 18, 409},
		{"another user's resource", "", "13", "", 17, 403},
		{"only resource", "", "11", "", 17, 202},
		{"only file", "", "", "attachment marker", 17, 202},
		{"native PNG", "", "", "png", 17, 202},
		{"text, resource and file", "combined request", "11", "combined file", 17, 202},
		{"model looks up source", "auto lookup", "", "", 17, 202},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, raw := dsReq(t, a, "POST", "/api/assistant/conversations", token, "{}")
			var c assistantConversation
			if (code != 201 && code != 200) || json.Unmarshal(raw, &c) != nil || c.ID == "" {
				t.Fatal(code, string(raw))
			}
			path := "/api/assistant/conversations/" + c.ID
			refs := []assistantResource{}
			if tc.ref != "" {
				refs = append(refs, assistantResource{Kind: "analysis", ID: tc.ref})
			}
			msg, _ := json.Marshal(map[string]any{"text": tc.text, "connectionId": tc.provider, "resources": refs, "locale": "en"})
			if tc.file == "" {
				code, raw = dsReq(t, a, "POST", path+"/send", token, string(msg))
			} else {
				var b bytes.Buffer
				form := multipart.NewWriter(&b)
				_ = form.WriteField("message", string(msg))
				if tc.file == "png" {
					part, _ := form.CreateFormFile("files", "fixture.png")
					pixel, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+nmioAAAAASUVORK5CYII=")
					_, _ = part.Write(pixel)
				} else {
					part, _ := form.CreateFormFile("files", "fixture.txt")
					_, _ = io.WriteString(part, tc.file)
				}
				_ = form.Close()
				req := httptest.NewRequest("POST", path+"/send", &b)
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", form.FormDataContentType())
				w := httptest.NewRecorder()
				a.routes().ServeHTTP(w, req)
				code, raw = w.Code, w.Body.Bytes()
			}
			if code != tc.want {
				t.Fatal(code, string(raw))
			}
			if code != 202 {
				return
			}
			checkRequest := func(needle string) {
				select {
				case body := <-requests:
					if !strings.Contains(body, needle) || strings.Contains(body, "/analysis/13") {
						t.Fatal("unexpected input", body)
					}
				case <-time.After(3 * time.Second):
					t.Fatal("provider not reached")
				}
			}
			switch {
			case tc.text == "auto lookup":
				checkRequest(tc.text)
				checkRequest("پایان منبع")
			case tc.file == "png":
				checkRequest("data:image/png;base64,")
			case tc.file != "":
				checkRequest(tc.file)
			default:
				checkRequest("پایان منبع")
			}
			h, _ := a.assistantHub()
			deadline := time.Now().Add(3 * time.Second)
			for time.Now().Before(deadline) {
				h.mu.Lock()
				running := h.active[1] != nil
				h.mu.Unlock()
				if !running {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			code, raw = dsReq(t, a, "GET", path, token, "")
			if code != 200 || !bytes.Contains(raw, []byte("fixture reply")) {
				t.Fatal(code, string(raw))
			}
			if tc.file != "" {
				var history struct{ Conversation assistantConversation }
				if err := json.Unmarshal(raw, &history); err != nil {
					t.Fatal(err)
				}
				reply := history.Conversation.Messages[len(history.Conversation.Messages)-1]
				code, raw = dsReq(t, a, "POST", "/api/assistant/private", token, `{"chat":"`+c.ID+`","message":"`+reply.ID+`"}`)
				if code != 201 || !bytes.Contains(raw, []byte("fixture.")) {
					t.Fatal(code, string(raw))
				}
			}
		})
	}
}

func TestAssistantMCPWorkspace(t *testing.T) {
	s, a, token := v190Fixture(t)
	const path = "/api/assistant/mcp"
	if code, _ := dsReq(t, a, "GET", path, token, ""); code != 405 {
		t.Fatal("MCP does not support a server-initiated event stream", code)
	}
	call := func(method, uri, auth, origin string) (int, string) {
		body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": map[string]string{"uri": uri}})
		r := httptest.NewRequest("POST", path, bytes.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+auth)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	if code, raw := call("initialize", "", token, ""); code != 200 || !strings.Contains(raw, "paa-workspace") {
		t.Fatal(code, raw)
	}
	if code, raw := call("resources/list", "", token, ""); code != 200 || !strings.Contains(raw, "/analysis/11") || strings.Contains(raw, "/analysis/12") || strings.Contains(raw, "/analysis/13") {
		t.Fatal(code, raw)
	}
	if code, raw := call("resources/read", "paa://workspace/analysis/11", token, ""); code != 200 || !strings.Contains(raw, "private run") {
		t.Fatal(code, raw)
	}
	if code, raw := call("resources/read", "paa://workspace/analysis/13", token, ""); code != 200 || !strings.Contains(raw, `"error"`) {
		t.Fatal(code, raw)
	}
	if code, _ := call("resources/list", "", "bad-token", ""); code != 401 {
		t.Fatal(code)
	}
	if code, _ := call("resources/list", "", token, "https://untrusted.test"); code != 403 {
		t.Fatal(code)
	}
	s.mu.Lock()
	for i := 1000; i < 1110; i++ {
		s.state.Runs = append(s.state.Runs, AnalysisRun{ID: i, UserID: 1, TeamID: 10, WorkspaceMode: "personal", Status: "COMPLETED"})
	}
	s.mu.Unlock()
	if code, raw := call("resources/list", "", token, ""); code != 200 || !strings.Contains(raw, `"nextCursor":"100"`) || !strings.Contains(raw, "/analysis/1109") {
		t.Fatal(code, raw)
	}
	code, raw := dsReq(t, a, "POST", path, token, `{"jsonrpc":"2.0","id":1,"method":"resources/list","params":{"cursor":"100"}}`)
	if code != 200 || !strings.Contains(string(raw), `/analysis/11"`) || strings.Contains(string(raw), "/analysis/1109") {
		t.Fatal(code, string(raw))
	}
	if err := s.selectWorkspace(token, "team", 10); err != nil {
		t.Fatal(err)
	}
	if code, raw := call("resources/list", "", token, ""); code != 200 || strings.Contains(raw, "/analysis/11") || !strings.Contains(raw, "/analysis/12") {
		t.Fatal(code, raw)
	}
}

func TestAssistantProviderUI(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is required for the UI regression test")
	}
	if out, err := exec.Command(node, "--test", "tests/assistant-provider-chat.test.cjs").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

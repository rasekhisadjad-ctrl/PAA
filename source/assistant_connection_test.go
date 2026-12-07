package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	// Windows cannot start the Python fixture directly from its shebang.
	if script := os.Getenv("PAA_TEST_CODEX_FIXTURE"); script != "" &&
		len(os.Args) > 1 && os.Args[1] == "app-server" {
		cmd := exec.Command("python", "-X", "utf8", script)
		// Copy through the wrapper so Python does not retain either endpoint of
		// the app's protocol pipes when a reconnect terminates this process.
		cmd.Stdin = bufio.NewReader(os.Stdin)
		cmd.Stdout = io.MultiWriter(os.Stdout)
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestAssistantConnectionMethodContract(t *testing.T) {
	_, a, token := v190Fixture(t)
	raw, e := os.ReadFile("web/assistant.js")
	if e != nil {
		t.Fatal(e)
	}
	if regexp.MustCompile(`asAPI\(['"]connect['"]\)`).Match(raw) {
		t.Fatal("connect defaults to GET but route is POST")
	}
	mockAssistantRuntime(t, a)
	code, b := dsReq(t, a, "POST", "/api/assistant/connect", token, "{}")
	if code != 200 || !bytes.Contains(b, []byte("account")) {
		t.Fatalf("connect %d %s", code, b)
	}
}
func mockAssistantRuntime(t *testing.T, a *App) {
	t.Helper()
	if a.root == "" {
		a.root = t.TempDir()
	}
	script := filepath.Join(t.TempDir(), "codex")
	code := `#!/usr/bin/env python3
import sys,json,pathlib,os
connected=False
tools_ready=False
installed=False
routing_marker=os.getenv('PAA_TEST_ROUTING_MARKER')
for line in sys.stdin:
 m=json.loads(line);method=m.get('method','');params=m.get('params',{});out={}
 if method=='account/read' and routing_marker and not pathlib.Path(routing_marker).exists():
  pathlib.Path(routing_marker).write_text('fixture',encoding='utf8')
  print(json.dumps({'id':m['id'],'error':{'code':-32603,'message':'workspace routing discovery timed out'}}),flush=True)
  continue
 elif method=='account/read':out={'account':{'type':'chatgpt','email':'fixture@example.test'}}
 elif os.getenv('PAA_TEST_PLUGIN_UNAVAILABLE')=='1' and method=='plugin/list':
  print(json.dumps({'id':m['id'],'error':{'code':-32603,'message':'catalog unavailable'}}),flush=True)
  continue
 elif os.getenv('PAA_TEST_PLUGIN_UNAVAILABLE')=='1' and method=='plugin/installed':out={'marketplaces':[{'name':'official','plugins':[{'id':'fixture','name':'fixture','installed':True}]}]}
 elif method=='windowsSandbox/readiness':out={'status':'notConfigured'}
 elif method=='windowsSandbox/setupStart':
  out={'started':True}
  print(json.dumps({'method':'windowsSandbox/setupCompleted','params':{'success':False,'mode':'elevated'}}),flush=True)
 elif method in ['plugin/list','plugin/installed']:out={'marketplaces':[{'name':'official','plugins':[{'id':'fixture','name':'fixture','installed':installed,'enabled':installed,'availability':'AVAILABLE','installPolicy':'AVAILABLE','authPolicy':'ON_INSTALL','mustShowInstallationInterstitial':True,'source':{'type':'remote'},'interface':{'displayName':'Fixture Plugin','shortDescription':'Controlled protocol fixture'}}]}]}
 elif method=='plugin/install':installed=True;out={'appsNeedingAuth':[{'id':'fixture-app','name':'Fixture','installUrl':'https://chatgpt.com/apps/fixture'}],'authPolicy':'ON_INSTALL'}
 elif method=='plugin/read':out={'plugin':{'summary':{'id':'fixture','installed':installed,'enabled':installed},'apps':[{'id':'fixture-app','name':'Fixture','installUrl':'https://chatgpt.com/apps/fixture'}],'appTemplates':[],'mcpServers':['fixture-server'],'skills':[]}}
 elif method=='app/list':out={'data':[{'id':'fixture-app','name':'Fixture','isAccessible':connected,'isEnabled':True,'installUrl':'https://chatgpt.com/apps/fixture'}]}
 elif method=='mcpServerStatus/list':out={'data':[],'nextCursor':'page2'} if not params.get('cursor') else {'data':[{'name':'fixture-server','tools':({'fixture_tool':{}} if tools_ready else {}),'authStatus':'loggedIn' if connected else 'notLoggedIn'}]}
 elif method=='config/mcpServer/reload':tools_ready=connected
 elif method=='fixture/completeOAuth':
  connected=True
  print(json.dumps({'method':'mcpServer/oauth/login/completed','params':{'name':'fixture-server','success':True}}),flush=True)
 elif method=='plugin/uninstall':installed=False
 elif method=='model/list':out={'data':[{'model':'mock','isDefault':True,'defaultReasoningEffort':'medium'}]}
 elif method=='thread/start':out={'thread':{'id':'fixture-thread'}}
 elif method=='turn/start':
  images=[i for i in params['input'] if i.get('type')=='localImage']
  assert len(images)==1 and pathlib.Path(images[0]['path']).is_file()
  assert any('sample contents' in i.get('text','') for i in params['input'])
  print(json.dumps({'id':m['id'],'result':{'turn':{'id':'fixture-turn'}}}),flush=True)
  print(json.dumps({'method':'item/agentMessage/delta','params':{'threadId':'fixture-thread','delta':'Fixture received image and text'}}),flush=True)
  print(json.dumps({'method':'turn/completed','params':{'threadId':'fixture-thread','turn':{'id':'fixture-turn','status':'completed'}}}),flush=True)
  continue
 if 'id' in m:print(json.dumps({'id':m['id'],'result':out}),flush=True)
`
	if e := os.WriteFile(script, []byte(code), 0700); e != nil {
		t.Fatal(e)
	}
	binary := script
	if runtime.GOOS == "windows" {
		var err error
		binary, err = os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("PAA_TEST_CODEX_FIXTURE", script)
	}
	t.Setenv("PAA_CODEX_PATH", binary)
	h, e := a.assistantHub()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		h.mu.Lock()
		clients := []*assistantClient{}
		for _, c := range h.clients {
			clients = append(clients, c)
		}
		h.mu.Unlock()
		for _, c := range clients {
			_ = c.input.Close()
			_ = c.cmd.Process.Kill()
			<-c.done
		}
	})
}
func TestAssistantInstallerVerifiedAndRetryable(t *testing.T) {
	a := testApp(t, false)
	var data bytes.Buffer
	gz := gzip.NewWriter(&data)
	tw := tar.NewWriter(gz)
	content := []byte("fixture exe")
	_ = tw.WriteHeader(&tar.Header{Name: "bin/codex.exe", Mode: 0755, Size: int64(len(content))})
	_, _ = tw.Write(content)
	tw.Close()
	gz.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(data.Bytes()) }))
	defer server.Close()
	sum := sha256.Sum256(data.Bytes())
	want := hex.EncodeToString(sum[:])
	if e := a.installAssistantRuntimeFrom(context.Background(), server.URL, "wrong", int64(data.Len())); e == nil {
		t.Fatal("bad hash installed")
	}
	if _, e := os.Stat(filepath.Join(a.root, "runtime")); !os.IsNotExist(e) {
		t.Fatal("bad package published")
	}
	if e := os.MkdirAll(filepath.Join(a.root, "runtime"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := a.installAssistantRuntimeFrom(context.Background(), server.URL, want, int64(data.Len())); e != nil {
		t.Fatal("partial runtime retry", e)
	}
	if b, e := os.ReadFile(filepath.Join(a.root, "runtime", "bin", "codex.exe")); e != nil || !bytes.Equal(b, content) {
		t.Fatal("installation incomplete", e)
	}
	a.assistantMu.Lock()
	state := a.assistantInstallState
	a.assistantMu.Unlock()
	if state.Total != int64(data.Len()) || state.Phase != "ready" {
		t.Fatal("progress did not reach verified ready", state)
	}
}
func TestAssistantPluginCatalogAndAuthentication(t *testing.T) {
	s, a, token := v190Fixture(t)
	mockAssistantRuntime(t, a)
	code, b := dsReq(t, a, "GET", "/api/assistant/plugins", token, "")
	if code != 200 {
		t.Fatalf("catalog %d %s", code, b)
	}
	var catalog struct {
		Plugins []assistantPluginCard `json:"plugins"`
	}
	if e := json.Unmarshal(b, &catalog); e != nil || len(catalog.Plugins) != 1 {
		t.Fatal("actual catalog missing", string(b), e)
	}
	id := catalog.Plugins[0].ID
	code, _ = dsReq(t, a, "POST", "/api/assistant/plugins/install", token, `{"id":"unknown"}`)
	if code != 404 {
		t.Fatal("unlisted plugin installed", code)
	}
	code, _ = dsReq(t, a, "POST", "/api/assistant/plugins/install", token, `{"id":"`+id+`"}`)
	if code != 409 {
		t.Fatal("required native install review bypassed", code)
	}
	payload := `{"id":"` + id + `","reviewAccepted":true}`
	code, b = dsReq(t, a, "POST", "/api/assistant/plugins/install", token, payload)
	if code != 200 {
		t.Fatalf("install %d %s", code, b)
	}
	code, b = dsReq(t, a, "GET", "/api/assistant/plugins/status?id="+id, token, "")
	if code != 200 || !bytes.Contains(b, []byte(`"connected":false`)) {
		t.Fatal("installation falsely connected", string(b))
	}
	u, _ := s.authenticateWorkspaceToken(token, false)
	client, e := a.assistantClient(u)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = client.call(context.Background(), "fixture/completeOAuth", map[string]any{}); e != nil {
		t.Fatal(e)
	}
	code, b = dsReq(t, a, "GET", "/api/assistant/plugins/status?id="+id, token, "")
	if code != 200 || !bytes.Contains(b, []byte(`"connected":true`)) {
		t.Fatal("OAuth state not recognized", string(b))
	}
	code, _ = dsReq(t, a, "DELETE", "/api/assistant/plugins/"+id, token, "")
	if code != 200 {
		t.Fatal("uninstall", code)
	}
}
func TestAuthPresentationAndRecoveryEndpoints(t *testing.T) {
	b, e := os.ReadFile("web/app.js")
	if e != nil {
		t.Fatal(e)
	}
	start := strings.Index(string(b), "function authPage()")
	end := strings.Index(string(b), "async function dashboard()")
	auth := string(b)[start:end]
	for _, old := range []string{"مثلاً محمد", "مثلاً رضایی", "اولین حساب ایجادشده، مدیر سامانه خواهد بود.", "درون‌ریزی اطلاعات نسخه قدیمی"} {
		if strings.Contains(auth, old) {
			t.Fatal("old login presentation", old)
		}
	}
	s, a, token := v190Fixture(t)
	s.mu.Lock()
	s.state.Users[0].Role = "ADMIN"
	s.mu.Unlock()
	code, _ := dsReq(t, a, "POST", "/api/auth/local-recovery", "", `{"email":"x@example.test","new_password":"newpass123"}`)
	if code == 200 {
		t.Fatal("reset without email proof")
	}
	code, _ = dsReq(t, a, "GET", "/api/admin/mail-settings", token, "")
	if code < 400 {
		t.Fatal("admin mail configuration still reachable", code)
	}
}

// Opt-in browser fixture: actual PAA HTTP routes and verified archive extraction,
// with a controlled Codex subprocess and SMTP sink. Never compiled into the app.
func TestAssistantBrowserHTTPFlow(t *testing.T) {
	output := os.Getenv("PAA_BROWSER_FIXTURE")
	if output == "" {
		t.Skip("browser driver opt-in")
	}
	s, a, _ := v190Fixture(t)
	mockAssistantRuntime(t, a)
	hash, salt := hashPasswordV4("FixturePass123")
	s.mu.Lock()
	s.state.Users[0].Role = "ADMIN"
	s.state.Users[0].PasswordHash = hash
	s.state.Users[0].Salt = salt
	s.state.Users[0].PasswordScheme = "PBKDF2"
	_ = s.saveLocked()
	s.mu.Unlock()
	script, e := os.ReadFile(os.Getenv("PAA_CODEX_PATH"))
	if e != nil {
		t.Fatal(e)
	}
	t.Setenv("PAA_CODEX_PATH", filepath.Join(a.root, "runtime", "bin", "codex.exe"))
	var archive bytes.Buffer
	gz := gzip.NewWriter(&archive)
	tarWriter := tar.NewWriter(gz)
	_ = tarWriter.WriteHeader(&tar.Header{Name: "bin/codex.exe", Mode: 0755, Size: int64(len(script))})
	_, _ = tarWriter.Write(script)
	tarWriter.Close()
	gz.Close()
	digest := sha256.Sum256(archive.Bytes())
	download := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(archive.Len()))
		chunkSize := max(25, archive.Len()/20)
		for i := 0; i < archive.Len(); i += chunkSize {
			end := i + chunkSize
			if end > archive.Len() {
				end = archive.Len()
			}
			_, _ = w.Write(archive.Bytes()[i:end])
			w.(http.Flusher).Flush()
			time.Sleep(250 * time.Millisecond)
		}
	}))
	defer download.Close()
	var mu sync.Mutex
	installs := 0
	statuses := 0
	methods := []string{}
	lastCode := ""
	a.assistantInstallRun = func() error {
		mu.Lock()
		installs++
		mu.Unlock()
		return a.installAssistantRuntimeFrom(context.Background(), download.URL, hex.EncodeToString(digest[:]), int64(archive.Len()))
	}
	// SMTP sink uses the same transport exercised separately by wire/TLS-policy tests.
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	go func() {
		for {
			conn, e := listener.Accept()
			if e != nil {
				return
			}
			go func() {
				defer conn.Close()
				reader := bufio.NewReader(conn)
				fmt.Fprint(conn, "220 fixture SMTP\r\n")
				for {
					line, e := reader.ReadString('\n')
					if e != nil {
						return
					}
					cmd := strings.ToUpper(strings.TrimSpace(line))
					if cmd == "DATA" {
						fmt.Fprint(conn, "354 send data\r\n")
						body := ""
						for {
							line, e = reader.ReadString('\n')
							if e != nil {
								return
							}
							if line == ".\r\n" {
								break
							}
							body += line
						}
						code := regexp.MustCompile(`[0-9]{6}`).FindString(body)
						mu.Lock()
						lastCode = code
						mu.Unlock()
						fmt.Fprint(conn, "250 queued\r\n")
					} else if cmd == "QUIT" {
						fmt.Fprint(conn, "221 bye\r\n")
						return
					} else {
						fmt.Fprint(conn, "250 OK\r\n")
					}
				}
			}()
		}
	}()
	if e = a.saveMailSettings(mailSettings{Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Mode: "local", From: "sender@example.test"}); e != nil {
		t.Fatal(e)
	}
	done := make(chan struct{})
	var once sync.Once
	routes := a.routes()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/qa/complete-auth":
			s.mu.RLock()
			u := s.state.Users[0]
			s.mu.RUnlock()
			client, e := a.assistantClient(&u)
			if e != nil {
				t.Error(e)
				jsonError(w, 500, "fixture unavailable")
				return
			}
			_, e = client.call(r.Context(), "fixture/completeOAuth", map[string]any{})
			jsonWrite(w, 200, map[string]any{"completed": e == nil})
		case "/qa/state":
			mu.Lock()
			defer mu.Unlock()
			jsonWrite(w, 200, map[string]any{"installCalls": installs, "statusCalls": statuses, "connectMethods": methods, "code": lastCode})
		case "/qa/stop":
			once.Do(func() { close(done) })
			jsonWrite(w, 200, map[string]any{"stopped": true})
		default:
			if r.URL.Path == "/api/assistant/status" {
				mu.Lock()
				statuses++
				mu.Unlock()
			}
			if r.URL.Path == "/api/assistant/connect" {
				mu.Lock()
				methods = append(methods, r.Method)
				mu.Unlock()
			}
			routes.ServeHTTP(w, r)
		}
	}))
	defer server.Close()
	raw, _ := json.Marshal(map[string]any{"url": server.URL, "email": "alpha@company.test", "password": "FixturePass123"})
	if e = os.WriteFile(output, raw, 0600); e != nil {
		t.Fatal(e)
	}
	select {
	case <-done:
	case <-time.After(4 * time.Minute):
		t.Fatal("browser driver did not finish")
	}
}

func TestAssistantPluginChangesRefreshThread(t *testing.T) {
	_, a, _ := v190Fixture(t)
	h, e := a.assistantHub()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(h.db.close)
	c := &assistantConversation{Thread: "old-thread", Messages: []assistantMessage{{Role: "user", Text: "previous request"}}}
	if e = h.save("user/1/plugin-revision", "new-tools"); e != nil {
		t.Fatal(e)
	}
	context := assistantPluginContext(h, c, 1)
	if c.Thread != "" || c.PluginRevision != "new-tools" || !strings.Contains(context, "previous request") || len(c.Messages) != 1 {
		t.Fatal("plugin update lost context or kept stale runtime thread")
	}
	c.Thread = "fresh-thread"
	if assistantPluginContext(h, c, 1) != "" || c.Thread != "fresh-thread" {
		t.Fatal("unchanged tools restart every turn")
	}
}

func TestAssistantPluginConfigurationExcludesConcurrentTurns(t *testing.T) {
	_, a, token := v190Fixture(t)
	mockAssistantRuntime(t, a)
	h, _ := a.assistantHub()
	release, ok := assistantClaimConfiguration(h, 1)
	if !ok {
		t.Fatal("config reservation rejected")
	}
	defer release()
	status, conversation := assistantTestRequest(t, a, token, "POST", "/api/assistant/conversations", map[string]any{"title": "fixture"})
	if status != 200 {
		t.Fatal(status, conversation)
	}
	status, _ = assistantTestRequest(t, a, token, "POST", "/api/assistant/conversations/"+conversation["id"].(string)+"/send", map[string]any{"text": "test", "clientId": "busy-config"})
	if status != 409 {
		t.Fatal("turn started during native configuration change", status)
	}
	if _, ok = assistantClaimConfiguration(h, 1); ok {
		t.Fatal("parallel config mutation permitted")
	}
}

func TestAssistantOAuthCompletionOutsideConversation(t *testing.T) {
	c := &assistantClient{loginPending: true}
	c.notification(assistantRPC{Method: "account/login/completed", Params: json.RawMessage(`{"success":false}`)})
	if c.loginPending || c.loginFailure == "" {
		t.Fatal("login failure lost without active chat")
	}
	c.notification(assistantRPC{Method: "account/login/completed", Params: json.RawMessage(`{"success":true}`)})
	if c.loginPending || c.loginFailure != "" {
		t.Fatal("verified account completion not cleared")
	}
	c.notification(assistantRPC{Method: "mcpServer/oauth/login/completed", Params: json.RawMessage(`{"name":"fixture","success":false}`)})
	if c.oauthFailures["fixture"] == "" {
		t.Fatal("MCP rejection ignored outside active turn")
	}
	c.notification(assistantRPC{Method: "mcpServer/oauth/login/completed", Params: json.RawMessage(`{"name":"fixture","success":true}`)})
	if c.oauthFailures["fixture"] != "" {
		t.Fatal("MCP success did not clear error")
	}
}

func TestCodexRoutingReconnect(t *testing.T) {
	_, a, token := v190Fixture(t)
	mockAssistantRuntime(t, a)
	t.Setenv("PAA_TEST_ROUTING_MARKER", filepath.Join(t.TempDir(), "routing-first-failure"))
	status, raw := dsReq(t, a, "POST", "/api/assistant/connect", token, "{}")
	if status != 503 || !bytes.Contains(raw, []byte("CODEX_ROUTING_TIMEOUT")) || bytes.Contains(raw, []byte("workspace routing discovery")) {
		t.Fatalf("routing response %d %s", status, raw)
	}
	u, _ := a.store.authenticateWorkspaceToken(token, false)
	current, err := a.assistantClient(u)
	if err != nil {
		t.Fatal(err)
	}
	h, _ := a.assistantHub()
	marker := filepath.Join(current.cmd.Dir, "keep.txt")
	if err = os.WriteFile(marker, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	h.active[u.ID] = &assistantJob{}
	h.mu.Unlock()
	status, raw = dsReq(t, a, "POST", "/api/assistant/connect?restart=1", token, "{}")
	h.mu.Lock()
	delete(h.active, u.ID)
	h.mu.Unlock()
	if status != 409 {
		t.Fatalf("active turn allowed restart: %d %s", status, raw)
	}
	status, raw = dsReq(t, a, "GET", "/api/assistant/status", token, "")
	if status != 200 || !bytes.Contains(raw, []byte(`"accountConnected":false`)) {
		t.Fatalf("stale account status %d %s", status, raw)
	}
	status, raw = dsReq(t, a, "POST", "/api/assistant/connect?restart=1", token, "{}")
	if status != 200 || !bytes.Contains(raw, []byte("fixture@example.test")) {
		t.Fatalf("reconnect %d %s", status, raw)
	}
	replacement, err := a.assistantClient(u)
	if err != nil || replacement == current {
		t.Fatal("did not replace child process", err)
	}
	if b, err := os.ReadFile(marker); err != nil || string(b) != "keep" {
		t.Fatal("workspace changed", err)
	}
	status, raw = dsReq(t, a, "GET", "/api/assistant/status", token, "")
	if status != 200 || !bytes.Contains(raw, []byte(`"accountConnected":true`)) {
		t.Fatalf("account not confirmed %d %s", status, raw)
	}
}

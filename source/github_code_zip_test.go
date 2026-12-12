package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestGitHubPublicRepositoryWithoutGit(t *testing.T) {
	for _, tc := range []struct {
		name, branch, ref string
		status            int
	}{
		{"default", "", "HEAD", 200},
		{"branch", "release/v2", "release/v2", 200},
		{"alternate", "", "HEAD", 200},
		{"failed", "", "HEAD", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, app, _ := v190Fixture(t)
			s.state.Businesses = []BusinessNode{{ID: 30, TeamID: 10, Name: "fixture"}}
			s.state.Sources = []BusinessSource{{ID: 40, BusinessID: 30, SourceType: "BACKEND_CODE", IsCurrent: true}}
			t.Setenv("PATH", t.TempDir())
			var archive bytes.Buffer
			writer := zip.NewWriter(&archive)
			part, err := writer.Create("project-commit/src/Card.java")
			if err != nil {
				t.Fatal(err)
			}
			fmt.Fprintln(part, `@GetMapping("/cards")`)
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			oldTransport := http.DefaultTransport
			t.Cleanup(func() { http.DefaultTransport = oldTransport })
			requests := 0
			http.DefaultTransport = githubZIPTransport(func(req *http.Request) (*http.Response, error) {
				requests++
				host, path := "api.github.com", "/repos/acme/project/zipball/"+tc.ref
				if requests == 2 {
					host, path = "codeload.github.com", "/acme/project/zip/"+tc.ref
				}
				if req.URL.Scheme != "https" || req.URL.Host != host || req.URL.Path != path || req.Header.Get("Authorization") != "" {
					t.Fatalf("unexpected public archive request: %s", req.URL)
				}
				status := tc.status
				if tc.name == "alternate" && requests == 1 {
					status = 403
				}
				return &http.Response{StatusCode: status, ContentLength: int64(archive.Len()), Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(archive.Bytes()))}, nil
			})
			body, err := json.Marshal(map[string]any{"name": "https://github.com/acme/project.git", "github": true, "branch": tc.branch})
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest("POST", "/api/businesses/30/code-repository", bytes.NewReader(body))
			request.SetPathValue("id", "30")
			response := httptest.NewRecorder()
			app.importRepository(response, request, &s.state.Users[0])
			wantRequests := 1
			if tc.name == "alternate" || tc.name == "failed" {
				wantRequests = 2
			}
			if requests != wantRequests {
				t.Fatalf("archive requests=%d
				response=%d %s", requests, response.Code, response.Body.String())
			}
			if tc.status != 200 {
				if response.Code < 400 || len(s.state.Sources) != 1 || !s.state.Sources[0].IsCurrent {
					t.Fatal("failed transfer replaced prior source")
				}
				return
			}
			if response.Code != 200 || len(s.state.Sources) != 2 || s.state.Sources[0].IsCurrent || !s.state.Sources[1].IsCurrent {
				t.Fatalf("import failed: %d %s", response.Code, response.Body.String())
			}
			index, err := os.ReadFile(s.state.Sources[1].Path)
			if err != nil || !strings.Contains(string(index), "/cards") {
				t.Fatalf("missing imported source: %v", err)
			}
		})
	}
}

func TestGitHubPublicRepositoryRedirects(t *testing.T) {
	for _, target := range []string{
		"https://codeload.github.com/acme/project/legacy.zip/HEAD",
		"https://example.test/archive.zip",
		"http://codeload.github.com/archive.zip",
		"https://name@codeload.github.com/archive.zip",
		"https://codeload.github.com.example.test/archive.zip",
	} {
		t.Run(target, func(t *testing.T) {
			requests := 0
			client := githubCodeZIPClient(githubZIPTransport(func(req *http.Request) (*http.Response, error) {
				requests++
				if req.Header.Get("Authorization") != "" {
					t.Fatal("public archive sent authorization")
				}
				status, headers := 200, make(http.Header)
				if requests == 1 {
					status = 302
					headers.Set("Location", target)
				}
				return &http.Response{StatusCode: status, Header: headers, Body: io.NopCloser(strings.NewReader(""))}, nil
			}))
			response, err := githubCodeZIPResponse(context.Background(), client, githubCodeZIP{repo: "acme/project", ref: "HEAD"}, "")
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			want := 1
			if target == "https://codeload.github.com/acme/project/legacy.zip/HEAD" {
				want = 2
			}
			if requests != want {
				t.Fatalf("followed unsafe redirect: requests=%d want=%d", requests, want)
			}
		})
	}
}

func TestGitHubCodeZIPLink(t *testing.T) {
	for _, tc := range []struct {
		link, branch, ref, file string
	}{
		{"https://github.com/acme/project/blob/main/project.zip", "", "main", "project.zip"},
		{"https://github.com/acme/project/blob/release/v2/docs/Project%20SDD.ZIP", "release/v2", "release/v2", "docs/Project SDD.ZIP"},
		{"https://github.com/acme/project/blob/release%2Fv2/project.zip", "", "release/v2", "project.zip"},
		{"https://github.com/acme/project/blob/main/project.zip?raw=true", "main", "main", "project.zip"},
		{"https://github.com/acme/project/blob/main/project.zip", "other", "", ""},
		{"https://github.com/acme/project/blob/main/%2e%2e/project.zip", "", "", ""},
		{"https://github.com.example/acme/project/blob/main/project.zip", "", "", ""},
	} {
		got, _, err := parseGitHubCodeZIP(tc.link, tc.branch)
		if tc.ref == "" {
			if err == nil {
				t.Fatalf("accepted %q", tc.link)
			}
		} else if err != nil || got.repo != "acme/project" || got.ref != tc.ref || got.file != tc.file {
			t.Fatalf("%q: got %+v (%v)", tc.link, got, err)
		}
	}
	_, isZIP, err := parseGitHubCodeZIP("https://github.com/acme/project.git", "main")
	if isZIP || err != nil {
		t.Fatal("ordinary repository should use the existing import")
	}
}

type githubZIPTransport func(*http.Request) (*http.Response, error)

func (f githubZIPTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestGitHubCodeZIPDownload(t *testing.T) {
	var contents bytes.Buffer
	z := zip.NewWriter(&contents)
	file, err := z.Create("src/Card.java")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.WriteString(file, "@GetMapping(\"/cards\")\n"); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	target := githubCodeZIP{repo: "acme/project", ref: "release/v2", file: "export/Project SDD.zip"}
	for _, tc := range []struct {
		name, token string
		status      int
		length      int64
		body        []byte
		wantStatus  int
	}{
		{"public", "", 200, int64(contents.Len()), contents.Bytes(), 0},
		{"public-forbidden", "", 403, 0, nil, 422},
		{"private", "test-token", 200, -1, contents.Bytes(), 0},
		{"not-found", "", 404, 0, nil, 422},
		{"token-rejected", "test-token", 401, 0, nil, 422},
		{"too-large", "", 200, githubCodeZIPLimit + 1, nil, 413},
		{"bad-zip", "", 200, 3, []byte("bad"), 422},
		{"rate-limit", "", 429, 0, nil, 429},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := target
			if tc.name == "public" || tc.name == "public-forbidden" {
				target.ref = "main"
			}
			requests := 0
			client := githubCodeZIPClient(githubZIPTransport(func(req *http.Request) (*http.Response, error) {
				requests++
				host := "api.github.com"
				escapedPath := "/repos/acme/project/contents/export/Project%20SDD.zip"
				ref := target.ref
				want, accept := "", "application/vnd.github.raw+json"
				if tc.token != "" {
					want = "Bearer " + tc.token
				} else if target.ref == "main" && requests == 1 {
					host = "raw.githubusercontent.com"
					escapedPath = "/acme/project/main/export/Project%20SDD.zip"
					ref, accept = "", "application/octet-stream"
				}
				if req.URL.Host != host || req.URL.EscapedPath() != escapedPath || req.URL.Query().Get("ref") != ref {
					t.Fatalf("unexpected request URL %s", req.URL)
				}
				if req.Header.Get("Authorization") != want || req.Header.Get("Accept") != accept {
					t.Fatal("unexpected request headers")
				}
				return &http.Response{StatusCode: tc.status, ContentLength: tc.length, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(tc.body))}, nil
			}))
			index, problem := readGitHubCodeZIP(context.Background(), client, target, tc.token, t.TempDir())
			if tc.name == "public-forbidden" && problem.message != githubZIPPublicAccessError {
				t.Fatalf("unexpected public download error: %+v", problem)
			}
			if tc.wantStatus != 0 {
				if problem.status != tc.wantStatus || (tc.token != "" && strings.Contains(problem.message, tc.token)) {
					t.Fatalf("unexpected error: %+v", problem)
				}
			} else if problem.status != 0 || !strings.Contains(index, "src/Card.java:1") {
				t.Fatalf("index %q, error %+v", index, problem)
			}
		})
	}
}

func TestGitHubPublicZIPAlternateEndpoint(t *testing.T) {
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	part, err := writer.Create("src/Card.java")
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(part, `@GetMapping("/cards")`)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	var hosts []string
	client := githubCodeZIPClient(githubZIPTransport(func(req *http.Request) (*http.Response, error) {
		hosts = append(hosts, req.URL.Host)
		if req.Header.Get("Authorization") != "" {
			t.Fatal("unexpected auth")
		}
		status, body := 200, archive.Bytes()
		if req.URL.Host == "raw.githubusercontent.com" {
			status, body = 403, nil
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)), Header: make(http.Header)}, nil
	}))
	index, problem := readGitHubCodeZIP(context.Background(), client, githubCodeZIP{repo: "acme/project", ref: "main", file: "source.zip"}, "", t.TempDir())
	if problem.status != 0 || !strings.Contains(index, "src/Card.java") || strings.Join(hosts, ",") != "raw.githubusercontent.com,api.github.com" {
		t.Fatalf("hosts=%v problem=%+v index=%q", hosts, problem, index)
	}
}

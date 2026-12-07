package main

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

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

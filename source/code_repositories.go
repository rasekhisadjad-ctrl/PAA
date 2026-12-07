package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type codeRepository struct {
	Name     string `json:"name"`
	Location string `json:"location"`
	Login    string `json:"login"`
	UserID   int    `json:"userId"`
}

func codeRepositories() []codeRepository {
	var repos []codeRepository
	_ = json.Unmarshal([]byte(os.Getenv("PAA_CODE_REPOSITORIES")), &repos)
	return repos
}
func (a *App) codeCatalog(w http.ResponseWriter, r *http.Request, u *User) {
	out := []map[string]string{}
	for _, p := range codeRepositories() {
		if p.UserID != u.ID {
			continue
		}
		login, _ := url.Parse(p.Login)
		link := ""
		if login != nil && login.Scheme == "https" && login.Host != "" && login.User == nil {
			link = login.String()
		}
		kind := "remote"
		if filepath.IsAbs(p.Location) {
			kind = "local"
			link = ""
		} else if u, e := url.Parse(p.Location); e == nil && u.Scheme == "https" {
			kind = "https"
		}
		out = append(out, map[string]string{"name": p.Name, "login": link, "kind": kind})
	}
	jsonWrite(w, 200, out)
}
func (a *App) importRepository(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	a.store.mu.RLock()
	b := a.store.businessByIDLocked(id)
	ok := b != nil && a.store.hasTeamAccessLocked(u.ID, u.Role, b.TeamID)
	a.store.mu.RUnlock()
	if !ok || u.Role == "VIEWER" {
		jsonError(w, 403, "Access denied")
		return
	}
	var in struct {
		Name, Branch, Token string
		GitHub              bool
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	if decodeJSON(r, &in) != nil || strings.HasPrefix(in.Branch, "-") {
		jsonError(w, 400, "Invalid branch")
		return
	}
	var repo codeRepository
	for _, p := range codeRepositories() {
		if p.Name == in.Name && p.UserID == u.ID {
			repo = p
			break
		}
	}
	if in.GitHub {
		target, isZIP, err := parseGitHubCodeZIP(in.Name, in.Branch)
		if err != nil {
			jsonError(w, 400, err.Error())
			return
		}
		if isZIP {
			dir, err := os.MkdirTemp("", "paa-github-zip-")
			if err != nil {
				jsonError(w, 500, githubZIPStorage)
				return
			}
			defer os.RemoveAll(dir)
			index, problem := readGitHubCodeZIP(r.Context(), githubCodeZIPClient(nil), target, in.Token, dir)
			if problem.status != 0 {
				jsonError(w, problem.status, problem.message)
				return
			}
			a.saveCodeIndex(w, u, id, target.repo+" @ "+target.ref+":"+target.file, index)
			return
		}
		name, err := canonicalGitHubRepository(in.Name)
		if err != nil {
			jsonError(w, 400, "Enter a GitHub repository URL or owner/repository.")
			return
		}
		repo = codeRepository{Name: name, Location: "https://github.com/" + name + ".git"}
	}
	if repo.Name == "" {
		jsonError(w, 404, "Repository unavailable")
		return
	}
	tmp, e := os.MkdirTemp("", "paa-repo-")
	if e != nil {
		jsonError(w, 500, "Temporary storage unavailable")
		return
	}
	defer os.RemoveAll(tmp)
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	git := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=file:https:ssh")
		if in.GitHub {
			cmd.Env = append(cmd.Env, "GIT_ALLOW_PROTOCOL=https", "GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=http.followRedirects", "GIT_CONFIG_VALUE_0=false", "GIT_CONFIG_KEY_1=credential.helper", "GIT_CONFIG_VALUE_1=")
		}

		if in.Token != "" {
			remote, err := url.Parse(repo.Location)
			if err != nil || remote.Scheme != "https" || remote.User != nil || strings.ContainsAny(in.Token, "\r\n") {
				return "", fmt.Errorf("Invalid HTTPS authorization")
			}
			username := "oauth2"
			if in.GitHub {
				username = "x-access-token"
			}
			cmd.Env = append(cmd.Env, "GIT_CONFIG_COUNT=3", "GIT_CONFIG_KEY_0=http."+repo.Location+".extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Basic "+base64.StdEncoding.EncodeToString([]byte(username+":"+in.Token)), "GIT_CONFIG_KEY_1=http.followRedirects", "GIT_CONFIG_VALUE_1=false", "GIT_CONFIG_KEY_2=credential.helper", "GIT_CONFIG_VALUE_2=")
		}
		o, e := cmd.Output()
		return strings.TrimSpace(string(o)), e
	}
	root := repo.Location
	ref := "HEAD"
	if in.Branch != "" {
		if _, e = git("check-ref-format", "refs/heads/"+in.Branch); e != nil {
			jsonError(w, 400, "Invalid branch")
			return
		}
		ref = "refs/heads/" + in.Branch
	}
	if !filepath.IsAbs(root) {
		dest := filepath.Join(tmp, "source")
		args := []string{"clone", "--depth=1", "--no-tags", "--no-checkout"}
		if in.Branch != "" {
			args = append(args, "--branch", in.Branch)
		}
		args = append(args, "--", root, dest)
		if _, e = git(args...); e != nil {
			jsonError(w, 422, "Check repository access and branch")
			return
		}
		root = dest
		ref = "HEAD"
	}
	commit, e := git("-C", root, "rev-parse", "--verify", ref+"^{commit}")
	if e != nil {
		jsonError(w, 422, "Branch unavailable")
		return
	}
	archive := filepath.Join(tmp, "source.zip")
	if _, e = git("-C", root, "archive", "--format=zip", "-o", archive, commit); e != nil {
		jsonError(w, 422, "Cannot read source")
		return
	}
	index, e := collectCodeIndex(archive)
	if e != nil {
		if in.GitHub && errors.Is(e, errCodeIndexEmpty) {
			jsonError(w, 422, "در شاخهٔ GitHub کد قابل پردازش پیدا نشد. اگر سورس داخل ZIP است، لینک همان فایل را وارد کنید.")
			return
		}
		jsonError(w, 422, e.Error())
		return
	}
	a.saveCodeIndex(w, u, id, repo.Name+" @ "+commit, index)
}
func (a *App) saveCodeIndex(w http.ResponseWriter, u *User, id int, name, index string) {
	var e error
	dir := filepath.Join(a.store.DataDir(), "storage", "business", strconv.Itoa(id))
	if e = os.MkdirAll(dir, 0700); e != nil {
		jsonError(w, 500, "Cannot save index")
		return
	}
	f, e := os.CreateTemp(dir, "index-")
	if e != nil {
		jsonError(w, 500, "Cannot save index")
		return
	}
	_, e = f.WriteString(index)
	ce := f.Close()
	if e != nil || ce != nil {
		os.Remove(f.Name())
		jsonError(w, 500, "Cannot save index")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	b := a.store.businessByIDLocked(id)
	if b == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, b.TeamID) || u.Role == "VIEWER" {
		os.Remove(f.Name())
		jsonError(w, 403, "Access denied")
		return
	}
	original, nextID := append([]BusinessSource(nil), a.store.state.Sources...), a.store.state.NextID
	v := 1
	for i := range a.store.state.Sources {
		s := &a.store.state.Sources[i]
		if s.BusinessID == id && s.SourceType == "BACKEND_CODE" {
			if s.VersionNo >= v {
				v = s.VersionNo + 1
			}
			s.IsCurrent = false
		}
	}
	s := BusinessSource{ID: a.store.nextIDLocked(), BusinessID: id, SourceType: "BACKEND_CODE", VersionNo: v, IsCurrent: true, Path: f.Name(), Filename: name, Checksum: fmt.Sprintf("%x", sha256.Sum256([]byte(index))), UploadedBy: u.ID, CreatedAt: nowISO()}
	a.store.state.Sources = append(a.store.state.Sources, s)
	if e = a.store.saveLocked(); e != nil {
		a.store.state.Sources, a.store.state.NextID = original, nextID
		os.Remove(f.Name())
		jsonError(w, 500, "Save failed")
		return
	}
	jsonWrite(w, 200, map[string]bool{"ok": true})
}

func (a *App) importFolder(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	a.store.mu.RLock()
	b := a.store.businessByIDLocked(id)
	ok := b != nil && a.store.hasTeamAccessLocked(u.ID, u.Role, b.TeamID)
	a.store.mu.RUnlock()
	if !ok || u.Role == "VIEWER" {
		jsonError(w, 403, "Access denied")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
	if e := r.ParseMultipartForm(4 << 20); e != nil {
		jsonError(w, 400, "Select a smaller module")
		return
	}
	defer r.MultipartForm.RemoveAll()
	files := r.MultipartForm.File["file"]
	paths := r.MultipartForm.Value["path"]
	if len(files) == 0 || len(files) != len(paths) {
		jsonError(w, 400, "Invalid source folder")
		return
	}
	f, e := os.CreateTemp("", "paa-folder-*.zip")
	if e != nil {
		jsonError(w, 500, "Temporary storage unavailable")
		return
	}
	defer os.Remove(f.Name())
	defer f.Close()
	z := zip.NewWriter(f)
	for i, h := range files {
		name := paths[i]
		if !sourceFile(name) || !fs.ValidPath(name) || strings.ContainsAny(name, "\\\r\n") {
			jsonError(w, 400, "Invalid source path")
			return
		}
		dst, e := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if e != nil {
			jsonError(w, 500, "Archive error")
			return
		}
		in, e := h.Open()
		if e != nil {
			jsonError(w, 400, "Unreadable file")
			return
		}
		_, e = io.Copy(dst, in)
		in.Close()
		if e != nil {
			jsonError(w, 500, "Archive error")
			return
		}
	}
	if z.Close() != nil || f.Close() != nil {
		jsonError(w, 500, "Archive error")
		return
	}
	index, e := collectCodeIndex(f.Name())
	if e != nil {
		jsonError(w, 422, e.Error())
		return
	}
	a.saveCodeIndex(w, u, id, strings.Split(paths[0], "/")[0], index)
}

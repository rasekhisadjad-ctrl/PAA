package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	id, ok := a.codeImportBusiness(r, u)
	if !ok {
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
	var subpath string
	var importPublicArchive func()
	branchProvided := in.Branch != ""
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
		name, ref, folder, err := githubRepositorySelection(in.Name, in.Branch)
		if err != nil {
			jsonError(w, 400, err.Error())
			return
		}
		repo = codeRepository{Name: name, Location: "https://github.com/" + name + ".git"}
		subpath, in.Branch = folder, ref
		// Public repository roots must work on portable installations without Git.
		if subpath == "" && in.Token == "" {
			importPublicArchive = func() {
				if ref == "" {
					ref = "HEAD"
				}
				if !validCodePath(ref) || strings.ContainsAny(ref, " ~^:?*[\t") {
					jsonError(w, 400, "Invalid branch")
					return
				}
				dir, err := os.MkdirTemp("", "paa-github-repository-")
				if err != nil {
					jsonError(w, 500, githubZIPStorage)
					return
				}
				defer os.RemoveAll(dir)
				archiveContext, cancelArchive := context.WithTimeout(r.Context(), 2*time.Minute)
				defer cancelArchive()
				index, problem := readGitHubCodeZIP(archiveContext, githubCodeZIPClient(nil), githubCodeZIP{repo: name, ref: ref}, "", dir)
				if problem.status != 0 {
					jsonError(w, problem.status, problem.message)
					return
				}
				a.saveCodeIndex(w, u, id, name+" @ "+ref, index)
			}
			if _, gitErr := exec.LookPath("git"); gitErr != nil {
				importPublicArchive()
				return
			}
		}
	}
	if repo.Name == "" {
		jsonError(w, 404, "Repository unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Minute)
	defer cancel()
	if filepath.IsAbs(repo.Location) && !in.GitHub && in.Branch == "" {
		if _, err := os.Lstat(filepath.Join(repo.Location, ".git")); errors.Is(err, os.ErrNotExist) {
			if _, bareErr := os.Stat(filepath.Join(repo.Location, "HEAD")); errors.Is(bareErr, os.ErrNotExist) {
				index, err := collectHostCodeFolder(ctx, repo.Location)
				if err != nil {
					codeImportError(w, err)
					return
				}
				a.saveCodeIndex(w, u, id, repo.Name, index)
				return
			}
		}
	}
	tmp, e := os.MkdirTemp("", "paa-repo-")
	if e != nil {
		jsonError(w, 500, "Temporary storage unavailable")
		return
	}
	defer os.RemoveAll(tmp)
	gitCommand := func(args ...string) (*exec.Cmd, error) {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_LITERAL_PATHSPECS=1", "GIT_ALLOW_PROTOCOL=file:https:ssh")
		if in.GitHub {
			cmd.Env = append(cmd.Env, "GIT_ALLOW_PROTOCOL=https", "GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=http.followRedirects", "GIT_CONFIG_VALUE_0=false", "GIT_CONFIG_KEY_1=credential.helper", "GIT_CONFIG_VALUE_1=")
		}

		if in.Token != "" {
			remote, err := url.Parse(repo.Location)
			if err != nil || remote.Scheme != "https" || remote.User != nil || strings.ContainsAny(in.Token, "\r\n") {
				return nil, fmt.Errorf("Invalid HTTPS authorization")
			}
			username := "oauth2"
			if in.GitHub {
				username = "x-access-token"
			}
			cmd.Env = append(cmd.Env, "GIT_CONFIG_COUNT=3", "GIT_CONFIG_KEY_0=http."+repo.Location+".extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Basic "+base64.StdEncoding.EncodeToString([]byte(username+":"+in.Token)), "GIT_CONFIG_KEY_1=http.followRedirects", "GIT_CONFIG_VALUE_1=false", "GIT_CONFIG_KEY_2=credential.helper", "GIT_CONFIG_VALUE_2=")
		}
		cmd.Dir = tmp
		return cmd, nil
	}
	git := func(args ...string) (string, error) {
		cmd, err := gitCommand(args...)
		if err != nil {
			return "", err
		}
		o, e := cmd.Output()
		return strings.TrimSpace(string(o)), e
	}
	if in.GitHub && subpath != "" && !branchProvided {
		segments := strings.Split(in.Branch+"/"+subpath, "/")
		if len(segments) <= 32 {
			args := []string{"ls-remote", "--heads", "--tags", repo.Location}
			for i := 1; i < len(segments); i++ {
				candidate := strings.Join(segments[:i], "/")
				args = append(args, "refs/heads/"+candidate, "refs/tags/"+candidate)
			}
			if refs, err := git(args...); err == nil {
				for _, line := range strings.Split(refs, "\n") {
					_, ref, ok := strings.Cut(line, "\t")
					if !ok {
						continue
					}
					name := strings.TrimPrefix(strings.TrimPrefix(ref, "refs/heads/"), "refs/tags/")
					if rest, ok := strings.CutPrefix(in.Branch+"/"+subpath, name+"/"); ok && len(name) > len(in.Branch) {
						in.Branch, subpath = name, rest
					}
				}
			}
		}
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
		args := []string{"clone", "--depth=1", "--single-branch", "--no-tags", "--no-checkout"}
		if in.Branch != "" {
			args = append(args, "--branch", in.Branch)
		}
		args = append(args, "--", root, dest)
		_, decodeErr := hex.DecodeString(in.Branch)
		pinnedCommit := in.GitHub && len(in.Branch) == 40 && decodeErr == nil
		if pinnedCommit {
			if _, e = git("init", "--", dest); e == nil {
				_, e = git("-C", dest, "fetch", "--depth=1", "--no-tags", "--", root, in.Branch)
			}
		} else {
			_, e = git(args...)
		}
		if e != nil {
			if ctx.Err() == nil && importPublicArchive != nil {
				importPublicArchive()
				return
			}
			if ctx.Err() != nil {
				jsonError(w, 504, "مهلت خواندن مخزن تمام شد. دسترسی شبکه و اندازهٔ مخزن را بررسی کنید.")
			} else {
				jsonError(w, 422, "خواندن مخزن انجام نشد. دسترسی میزبان سامانه به Git، مجوز خواندن و نام شاخه را بررسی کنید.")
			}
			return
		}
		root = dest
		ref = "HEAD"
		if pinnedCommit {
			ref = "FETCH_HEAD"
		}
	}
	commit, e := git("-C", root, "rev-parse", "--verify", ref+"^{commit}")
	if e != nil {
		jsonError(w, 422, "Branch unavailable")
		return
	}
	archive := filepath.Join(tmp, "source.zip")
	args := []string{"-C", root, "archive", "--format=zip", commit}
	if subpath != "" {
		args = append(args, "--", subpath)
	}
	cmd, err := gitCommand(args...)
	if err != nil {
		codeImportError(w, err)
		return
	}
	file, err := os.OpenFile(archive, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		codeImportError(w, err)
		return
	}
	destination := &codeArchiveWriter{file: file, remaining: maxCodeTransfer}
	cmd.Stdout = destination
	err = cmd.Run()
	closeErr := file.Close()
	if destination.remaining < 0 {
		codeImportError(w, errCodeIndexLimit)
		return
	}
	if err != nil {
		codeImportError(w, err)
		return
	}
	if closeErr != nil {
		codeImportError(w, closeErr)
		return
	}
	index, e := collectCodeIndexContext(ctx, archive)
	if in.GitHub && errors.Is(e, errCodeIndexEmpty) {
		index, e = indexSinglePackagedSource(ctx, archive)
	}
	if e != nil {
		if in.GitHub && errors.Is(e, errCodeIndexEmpty) {
			jsonError(w, 422, "در مسیر انتخاب‌شدهٔ GitHub شواهد کد شناسایی نشد. پوشهٔ سورس را بررسی کنید.")
			return
		}
		codeImportError(w, e)
		return
	}
	a.saveCodeIndex(w, u, id, repo.Name+" @ "+commit, index)
}
func (a *App) saveCodeIndex(w http.ResponseWriter, u *User, id int, name, index string) {
	a.saveImportedEvidence(w, u, id, "BACKEND_CODE", name, index)
}

func (a *App) saveImportedEvidence(w http.ResponseWriter, u *User, id int, kind, name, index string) {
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
		if s.BusinessID == id && s.SourceType == kind {
			if s.VersionNo >= v {
				v = s.VersionNo + 1
			}
			s.IsCurrent = false
		}
	}
	s := BusinessSource{ID: a.store.nextIDLocked(), BusinessID: id, SourceType: kind, VersionNo: v, IsCurrent: true, Path: f.Name(), Filename: name, Checksum: fmt.Sprintf("%x", sha256.Sum256([]byte(index))), UploadedBy: u.ID, CreatedAt: nowISO()}
	a.store.state.Sources = append(a.store.state.Sources, s)
	if e = a.store.saveLocked(); e != nil {
		a.store.state.Sources, a.store.state.NextID = original, nextID
		os.Remove(f.Name())
		jsonError(w, 500, "Save failed")
		return
	}
	jsonWrite(w, 200, map[string]bool{"ok": true})
}

const (
	codeUploadLimit      = "حجم منبع کد از ظرفیت پردازش بیشتر است. فقط ماژول مرتبط را انتخاب کنید."
	codeUploadInvalid    = "فایل یا پوشهٔ کد کامل دریافت نشد یا قابل خواندن نیست."
	codeUploadStorage    = "سامانه نتوانست فایل را در فضای موقت ذخیره کند."
	codeUploadNoEvidence = "در منبع انتخابی کد قابل شناسایی برای تحلیل پیدا نشد."
)

func (a *App) codeImportBusiness(r *http.Request, u *User) (int, bool) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	business := a.store.businessByIDLocked(id)
	return id, business != nil && u.Role != "VIEWER" && a.store.hasTeamAccessLocked(u.ID, u.Role, business.TeamID)
}

func codeImportError(w http.ResponseWriter, err error) {
	var limit *http.MaxBytesError
	var disk *os.PathError
	switch {
	case errors.As(err, &limit), errors.Is(err, errCodeIndexLimit):
		jsonError(w, 413, codeUploadLimit)
	case errors.Is(err, errCodeUnsupported), errors.Is(err, errMultiplePackagedSources):
		jsonError(w, 422, err.Error())
	case errors.Is(err, errCodeIndexEmpty):
		jsonError(w, 422, codeUploadNoEvidence)
	case errors.As(err, &disk):
		jsonError(w, 500, codeUploadStorage)
	default:
		jsonError(w, 422, codeUploadInvalid)
	}
}

func (a *App) importCodeZIP(w http.ResponseWriter, r *http.Request, u *User) {
	id, ok := a.codeImportBusiness(r, u)
	if !ok {
		jsonError(w, 403, "Access denied")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxCodeTransfer+1<<20)
	parts, err := r.MultipartReader()
	if err != nil {
		codeImportError(w, err)
		return
	}
	index := codeIndexBuilder{ctx: r.Context()}
	var names []string
	for {
		part, err := parts.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			codeImportError(w, err)
			return
		}
		name := part.FileName()
		if part.FormName() != "file" || !validCodePath(name) || (!sourceFile(name) && codeArchiveFormat(name) == "") {
			codeImportError(w, errCodeUnsupported)
			return
		}
		if len(names) >= 128 {
			codeImportError(w, errCodeIndexLimit)
			return
		}
		names = append(names, name)
		if codeArchiveFormat(name) == "" {
			err = index.add(name, part)
		} else {
			err = indexUploadedCodeArchive(&index, part, name)
		}
		if err != nil {
			codeImportError(w, err)
			return
		}
	}
	result, err := index.result()
	if err != nil {
		codeImportError(w, err)
		return
	}
	name := names[0]
	if len(names) > 1 {
		name = fmt.Sprintf("%s + %d", name, len(names)-1)
	}
	a.saveCodeIndex(w, u, id, name, result)
}

func indexUploadedCodeArchive(index *codeIndexBuilder, source io.Reader, name string) error {
	file, err := os.CreateTemp("", "paa-code-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	size, err := io.Copy(file, io.LimitReader(source, maxCodeTransfer+1))
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if size > maxCodeTransfer {
		return errCodeIndexLimit
	}
	return indexCodeAsset(index, file.Name(), name)
}

func indexCodeFolder(r *http.Request) (string, string, error) {
	parts, err := r.MultipartReader()
	if err != nil {
		return "", "", err
	}
	index := codeIndexBuilder{ctx: r.Context()}
	var folder string
	for count := 0; ; count++ {
		part, err := parts.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", "", err
		}
		if count >= maxCodeEntries {
			return "", "", errCodeIndexLimit
		}
		name, err := url.PathUnescape(part.FileName())
		if err != nil || part.FormName() != "file" || !validCodePath(name) || !sourceFile(name) {
			return "", "", errors.New("invalid folder entry")
		}
		root, _, ok := strings.Cut(name, "/")
		if !ok || (folder != "" && root != folder) {
			return "", "", errors.New("invalid folder root")
		}
		folder = root
		if err := index.add(name, part); err != nil {
			return "", "", err
		}
	}
	result, err := index.result()
	return folder, result, err
}

func (a *App) importFolder(w http.ResponseWriter, r *http.Request, u *User) {
	id, ok := a.codeImportBusiness(r, u)
	if !ok {
		jsonError(w, 403, "Access denied")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxCodeTransfer+64<<20)
	name, index, err := indexCodeFolder(r)
	if err != nil {
		codeImportError(w, err)
		return
	}
	a.saveCodeIndex(w, u, id, name, index)
}

type codeArchiveWriter struct {
	file      *os.File
	remaining int
}

func (w *codeArchiveWriter) Write(data []byte) (int, error) {
	if len(data) > w.remaining {
		w.remaining = -1
		return 0, errCodeIndexLimit
	}
	n, err := w.file.Write(data)
	w.remaining -= n
	return n, err
}

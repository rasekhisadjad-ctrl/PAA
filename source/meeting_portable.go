package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Original upstream downloads. No account, room, speech or model credentials
// are included in these requests. A pre-staged voices/ folder also works offline.
const speechOrigin = "https://huggingface.co/rhasspy/piper-voices/resolve/375a0fe641dea077c2a47b4e9a056d6da521eed3/"

type speechFile struct {
	url, digest string
	size        int64
}

var voiceRuntime = speechFile{"https://github.com/rhasspy/piper/releases/download/2023.11.14-2/piper_windows_amd64.zip", "f3c58906402b24f3a96d92145f58acba6d86c9b5db896d207f78dc80811efcea", 22477236}
var voiceSets = map[string][]speechFile{
	"fa": {
		{speechOrigin + "fa/fa_IR/amir/medium/fa_IR-amir-medium.onnx.json", "75f918a3bf0f57a9179abe725af529f2a5c79d6c899e2a84aec76c685d5dfb9a", 4958},
		{speechOrigin + "fa/fa_IR/amir/medium/fa_IR-amir-medium.onnx", "fb815380d969ea372b0b21b0de14421f58fe481047e153e69685d079b6e1a9d1", 63531379},
		{speechOrigin + "fa/fa_IR/ganji/medium/fa_IR-ganji-medium.onnx.json", "9d3e0c0cf00156d8bf38fb7f96bdfbcb21911b37e062a328da0632e3c2cbc465", 4958},
		{speechOrigin + "fa/fa_IR/ganji/medium/fa_IR-ganji-medium.onnx", "6a98504bb77dc2fd3a863c977d37e67a6a525fdf661917385d569a3ff78e6cae", 63516050}},
	"en": {
		{speechOrigin + "en/en_US/ljspeech/medium/en_US-ljspeech-medium.onnx.json", "141d612cc0a95ed7efc1ca936b845c2364967f2e9217c5dbfcf69fc4d6c65860", 4972},
		{speechOrigin + "en/en_US/ljspeech/medium/en_US-ljspeech-medium.onnx", "6f52a751e2349abe7a76735eb09dc1875298c77ea2342ffd2fef79ff81b87f22", 63531379}},
}
var voiceInstall sync.Mutex
var badSpeechFile = errors.New("speech dependency unavailable")

func (s speechFile) valid(path string) bool {
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Size() != s.size {
		return false
	}
	f, e := os.Open(path)
	if e != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	_, e = io.Copy(h, f)
	return e == nil && hex.EncodeToString(h.Sum(nil)) == s.digest
}

type speechProgress struct {
	Stage   string   `json:"stage"`
	File    string   `json:"file,omitempty"`
	Index   int      `json:"index"`
	Count   int      `json:"count"`
	Bytes   int64    `json:"bytes"`
	Total   int64    `json:"total"`
	Code    string   `json:"code,omitempty"`
	Status  int      `json:"status,omitempty"`
	Sources []string `json:"sources,omitempty"`
}
type speechReport func(speechProgress) error

func speechStream(w http.ResponseWriter) speechReport {
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	enc := json.NewEncoder(w)
	return func(p speechProgress) error {
		if err := enc.Encode(p); err != nil {
			return err
		}
		return http.NewResponseController(w).Flush()
	}
}

// Keep the response active while the upstream download has no bytes to report.
func speechStreamHeartbeat(ctx context.Context, interval time.Duration, write speechReport) (context.Context, speechReport, func()) {
	ctx, cancel := context.WithCancel(ctx)
	var mu sync.Mutex
	send := func(progress speechProgress) error {
		mu.Lock()
		defer mu.Unlock()
		if err := ctx.Err(); err != nil {
			return err
		}
		err := write(progress)
		if err != nil || progress.Stage == "ready" || progress.Stage == "error" {
			cancel()
		}
		return err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if send(speechProgress{Stage: "heartbeat"}) != nil {
					return
				}
			}
		}
	}()
	return ctx, send, func() {
		cancel()
		<-done
	}
}

type speechFailure struct {
	code   string
	status int
}

func (e speechFailure) Error() string { return e.code }

func speechProblem(err error) speechFailure {
	var problem speechFailure
	var dns *net.DNSError
	var cert *tls.CertificateVerificationError
	var network net.Error
	var path *os.PathError
	switch {
	case errors.As(err, &problem):
		return problem
	case errors.Is(err, context.Canceled):
		return speechFailure{"cancelled", 0}
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &network) && network.Timeout():
		return speechFailure{"timeout", 0}
	case errors.As(err, &cert):
		return speechFailure{"certificate", 0}
	case errors.As(err, &dns):
		return speechFailure{"dns", 0}
	case errors.Is(err, os.ErrPermission):
		return speechFailure{"permission", 0}
	case errors.Is(err, syscall.ENOSPC):
		return speechFailure{"disk", 0}
	case errors.As(err, &path):
		return speechFailure{"storage", 0}
	case errors.Is(err, io.ErrUnexpectedEOF):
		return speechFailure{"incomplete", 0}
	default:
		return speechFailure{"network", 0}
	}
}

func (s speechFile) acquire(ctx context.Context, cache, portable string, progress func(string, int64) error) error {
	name := filepath.Base(s.url)
	path := filepath.Join(cache, name)
	if s.valid(path) {
		return progress("cached", s.size)
	}
	var src io.ReadCloser
	stage := "copy"
	// A healthy slow transfer must not expire just because the file is large.
	var idle *time.Timer
	if local := filepath.Join(portable, name); s.valid(local) {
		f, e := os.Open(local)
		if e != nil {
			return e
		}
		src = f
	} else {
		stage = "download"
		if e := progress("connect", 0); e != nil {
			return e
		}
		transfer, cancel := context.WithCancelCause(ctx)
		defer cancel(nil)
		idle = time.AfterFunc(75*time.Second, func() { cancel(context.DeadlineExceeded) })
		defer idle.Stop()
		req, e := http.NewRequestWithContext(transfer, "GET", s.url, nil)
		if e != nil {
			return e
		}
		client := http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if r.URL.Scheme != "https" || len(via) > 8 {
				return badSpeechFile
			}
			return nil
		}}
		response, e := client.Do(req)
		if e != nil {
			if cause := context.Cause(transfer); cause != nil {
				return cause
			}
			return e
		}
		ctx = transfer
		if response.StatusCode != 200 {
			response.Body.Close()
			return speechFailure{"http", response.StatusCode}
		}
		src = response.Body
	}
	defer src.Close()
	f, e := os.CreateTemp(cache, "download-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	buf := make([]byte, 64*1024)
	var n int64
	var last time.Time
	for {
		if cause := context.Cause(ctx); cause != nil {
			return cause
		}
		count, err := src.Read(buf)
		if count > 0 {
			if idle != nil {
				idle.Reset(75 * time.Second)
			}
			n += int64(count)
			if n > s.size {
				return speechFailure{"integrity", 0}
			}
			if _, e = f.Write(buf[:count]); e != nil {
				return e
			}
			if time.Since(last) >= 180*time.Millisecond || n == s.size {
				if e = progress(stage, n); e != nil {
					return e
				}
				last = time.Now()
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			if cause := context.Cause(ctx); cause != nil {
				return cause
			}
			return err
		}
	}
	if idle != nil {
		idle.Stop()
	}
	if e = f.Close(); e != nil {
		return e
	}
	if n != s.size {
		return speechFailure{"incomplete", 0}
	}
	if e = progress("verify", n); e != nil {
		return e
	}
	if !s.valid(f.Name()) {
		return speechFailure{"integrity", 0}
	}
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	return os.Rename(f.Name(), path)
}

func receiveSpeech(ctx context.Context, root, cache string, parts []speechFile, emit speechReport) error {
	return receiveSpeechFrom(ctx, filepath.Join(root, "voices"), cache, parts, emit)
}

func receiveSpeechFrom(ctx context.Context, portable, cache string, parts []speechFile, emit speechReport) error {
	p := speechProgress{Count: len(parts)}
	for _, part := range parts {
		p.Total += part.size
	}
	fail := func(err error) error {
		problem := speechProblem(err)
		p.Stage, p.Code, p.Status = "error", problem.code, problem.status
		_ = emit(p)
		return err
	}
	if e := os.MkdirAll(cache, 0700); e != nil {
		return fail(e)
	}
	var completed int64
	for i, part := range parts {
		if e := ctx.Err(); e != nil {
			return fail(e)
		}
		p.File, p.Index, p.Stage = filepath.Base(part.url), i+1, "check"
		if e := emit(p); e != nil {
			return e
		}
		if e := part.acquire(ctx, cache, portable, func(stage string, n int64) error {
			p.Stage, p.Bytes = stage, completed+n
			return emit(p)
		}); e != nil {
			return fail(e)
		}
		completed += part.size
	}
	p.Stage = "ready"
	return emit(p)
}
func installSpeech(ctx context.Context, root, cache, lang string) error {
	if len(voiceSets[lang]) == 0 {
		return badSpeechFile
	}
	return receiveSpeech(ctx, root, cache, append([]speechFile{voiceRuntime}, voiceSets[lang]...), func(speechProgress) error { return nil })
}
func speechCache() (string, error) {
	cache, e := os.UserCacheDir()
	if e != nil || !filepath.IsAbs(cache) {
		return "", badSpeechFile
	}
	return filepath.Join(cache, "PAA", "voices-v1"), nil
}
func (a *App) setupSpeech(w http.ResponseWriter, r *http.Request, u *User) {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	var in struct {
		Locale    string
		Install   bool
		Dictation bool
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	if runtime.GOOS != "windows" || !net.ParseIP(host).IsLoopback() || !a.assistantScopeCurrent(bearerToken(r), *u) || decodeJSON(r, &in) != nil || !in.Install || voiceSets[in.Locale] == nil {
		jsonError(w, 403, "نصب محلی در دسترس نیست")
		return
	}
	if !voiceInstall.TryLock() {
		jsonError(w, 409, "دریافت صدا در حال اجراست")
		return
	}
	defer voiceInstall.Unlock()
	cache, e := speechCache()
	portable := filepath.Join(a.root, "voices")
	parts := append([]speechFile{voiceRuntime}, voiceSets[in.Locale]...)
	if in.Dictation {
		portable, _ = dictationPack(a.root, in.Locale)
		target, model := dictationPack(cache, in.Locale)
		cache, parts = target, []speechFile{dictationRuntime, model}
	}
	if r.Header.Get("Accept") == "application/x-ndjson" {
		emit := speechStream(w)
		if e != nil {
			_ = emit(speechProgress{Stage: "error", Code: "storage"})
			return
		}
		ctx, emit, stop := speechStreamHeartbeat(r.Context(), 5*time.Second, emit)
		defer stop()
		_ = receiveSpeechFrom(ctx, portable, cache, parts, func(p speechProgress) error {
			if p.Stage == "error" {
				// Original public sources only. Never return redirect URLs or raw transport errors.
				for _, part := range parts {
					p.Sources = append(p.Sources, part.url)
				}
			}
			return emit(p)
		})
		return
	}
	if e != nil || receiveSpeechFrom(r.Context(), portable, cache, parts, func(speechProgress) error { return nil }) != nil {
		jsonError(w, 503, "دریافت یا بررسی فایل صدا انجام نشد")
		return
	}
	jsonWrite(w, 200, map[string]bool{"ready": true})
}

// Expand only the pinned archive in an empty private directory. No executable
// or DLL beside the application, in a backup, or in PATH can override the runtime.
var speechRuntimeMu sync.Mutex
var speechRuntimeDir, speechRuntimeExe string

func clearSpeechRuntime() {
	speechRuntimeMu.Lock()
	defer speechRuntimeMu.Unlock()
	if speechRuntimeDir != "" {
		os.RemoveAll(speechRuntimeDir)
		speechRuntimeDir, speechRuntimeExe = "", ""
	}
}

// The portable directory is fixed by the executable, never supplied by a request.
// Config and model must be verified together, even on a read-only installation.
func voiceLocations(cache, root string) []string {
	var dirs []string
	if filepath.IsAbs(root) {
		dirs = append(dirs, filepath.Join(root, "voices"))
	}
	if filepath.IsAbs(cache) {
		dirs = append(dirs, cache)
	}
	return dirs
}
func voicePair(cache, root string, config, model speechFile) string {
	for _, dir := range voiceLocations(cache, root) {
		path := filepath.Join(dir, filepath.Base(model.url))
		if config.valid(path+".json") && model.valid(path) {
			return path
		}
	}
	return ""
}
func portableSpeech(cache, locale, role string) (string, string, error) {
	return offlineSpeech(cache, "", locale, role)
}
func offlineSpeech(cache, root, locale, role string) (string, string, error) {
	speechRuntimeMu.Lock()
	defer speechRuntimeMu.Unlock()
	parts := voiceSets[locale]
	if len(parts) == 0 {
		return "", "", badSpeechFile
	}
	i := 0
	if locale == "fa" && strings.Contains(" ba arch data security dev review ", " "+role+" ") {
		i = 2
	}
	model := voicePair(cache, root, parts[i], parts[i+1])
	// A partial Persian installation can still speak using its other verified voice.
	if model == "" && locale == "fa" {
		other := 2 - i
		model = voicePair(cache, root, parts[other], parts[other+1])
	}
	if model == "" {
		return "", "", badSpeechFile
	}
	if speechRuntimeExe != "" {
		return speechRuntimeExe, model, nil
	}
	archive := ""
	for _, dir := range voiceLocations(cache, root) {
		p := filepath.Join(dir, filepath.Base(voiceRuntime.url))
		if voiceRuntime.valid(p) {
			archive = p
			break
		}
	}
	if archive == "" {
		return "", "", badSpeechFile
	}
	dir, e := os.MkdirTemp("", "paa-runtime-*")
	if e != nil {
		return "", "", e
	}
	defer func() {
		if speechRuntimeDir != dir {
			os.RemoveAll(dir)
		}
	}()
	z, e := zip.OpenReader(archive)
	if e != nil {
		return "", "", e
	}
	defer z.Close()
	exe := ""
	for _, file := range z.File {
		if file.FileInfo().IsDir() {
			continue
		}
		path := filepath.FromSlash(file.Name)
		if !filepath.IsLocal(path) || !file.Mode().IsRegular() {
			return "", "", badSpeechFile
		}
		dst := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
			return "", "", err
		}
		if err := extractSpeechFile(file, dst); err != nil {
			return "", "", err
		}
		if filepath.Base(dst) == "piper.exe" {
			exe = dst
		}
	}
	if exe == "" {
		return "", "", badSpeechFile
	}
	speechRuntimeDir, speechRuntimeExe = dir, exe
	return exe, model, nil
}
func extractSpeechFile(file *zip.File, path string) error {
	src, e := file.Open()
	if e != nil {
		return e
	}
	defer src.Close()
	dest, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if e != nil {
		return e
	}
	_, e = io.Copy(dest, src)
	closed := dest.Close()
	if e != nil {
		return e
	}
	return closed
}

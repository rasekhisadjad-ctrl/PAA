package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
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
func (s speechFile) acquire(ctx context.Context, cache, portable string) error {
	name := filepath.Base(s.url)
	path := filepath.Join(cache, name)
	if s.valid(path) {
		return nil
	}
	var src io.ReadCloser
	if local := filepath.Join(portable, name); s.valid(local) {
		f, e := os.Open(local)
		if e != nil {
			return e
		}
		src = f
	} else {
		req, e := http.NewRequestWithContext(ctx, "GET", s.url, nil)
		if e != nil {
			return e
		}
		client := http.Client{Timeout: 4 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if r.URL.Scheme != "https" || len(via) > 8 {
				return badSpeechFile
			}
			return nil
		}}
		response, e := client.Do(req)
		if e != nil {
			return e
		}
		if response.StatusCode != 200 {
			response.Body.Close()
			return badSpeechFile
		}
		src = response.Body
	}
	defer src.Close()
	f, e := os.CreateTemp(cache, "download-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = io.Copy(f, io.LimitReader(src, s.size+1))
	closed := f.Close()
	if e != nil || closed != nil || !s.valid(f.Name()) || ctx.Err() != nil {
		return badSpeechFile
	}
	return os.Rename(f.Name(), path)
}
func installSpeech(ctx context.Context, root, cache, lang string) error {
	if len(voiceSets[lang]) == 0 {
		return badSpeechFile
	}
	if err := os.MkdirAll(cache, 0700); err != nil {
		return err
	}
	for _, part := range append([]speechFile{voiceRuntime}, voiceSets[lang]...) {
		if err := part.acquire(ctx, cache, filepath.Join(root, "voices")); err != nil {
			return err
		}
	}
	return nil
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
		Locale  string
		Install bool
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
	if e != nil || installSpeech(r.Context(), a.root, cache, in.Locale) != nil {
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
func portableSpeech(cache, locale, role string) (string, string, error) {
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
	model := filepath.Join(cache, filepath.Base(parts[i+1].url))
	archive := filepath.Join(cache, filepath.Base(voiceRuntime.url))
	if !parts[i].valid(model+".json") || !parts[i+1].valid(model) {
		return "", "", badSpeechFile
	}
	if speechRuntimeExe != "" {
		return speechRuntimeExe, model, nil
	}
	if !voiceRuntime.valid(archive) {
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

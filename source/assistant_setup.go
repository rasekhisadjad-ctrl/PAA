package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const assistantRuntimeURL = "https://github.com/openai/codex/releases/download/rust-v0.170.0/codex-package-x86_64-pc-windows-msvc.tar.gz"
const assistantRuntimeSHA = "6ff4b22c63645ffd83aed9b722cbb0b9e5b79dc6e8916f50e362b3015fb327a9"

type assistantInstallState struct {
	Total   int64  `json:"total"`
	Phase   string `json:"phase"`
	Running bool   `json:"running"`
	Bytes   int64  `json:"bytes"`
	Error   string `json:"error,omitempty"`
	Ready   bool   `json:"ready"`
}

func (a *App) assistantInstall(w http.ResponseWriter, r *http.Request, u *User) {
	if runtime.GOOS != "windows" && a.assistantInstallRun == nil {
		jsonError(w, 422, "نصب همراه برای Windows x64 است. در این سیستم مسیر Codex را تنظیم کنید")
		return
	}
	a.assistantMu.Lock()
	if a.assistantInstallState.Running {
		a.assistantMu.Unlock()
		jsonWrite(w, 202, map[string]any{"started": true})
		return
	}
	if _, e := assistantExecutable(a.root); e == nil {
		a.assistantMu.Unlock()
		jsonWrite(w, 200, map[string]any{"ready": true})
		return
	}
	a.assistantInstallState = assistantInstallState{Running: true}
	a.assistantMu.Unlock()
	go func() {
		installer := a.assistantInstallRun
		if installer == nil {
			installer = a.installAssistantRuntime
		}
		e := installer()
		a.assistantMu.Lock()
		a.assistantInstallState.Running = false
		a.assistantInstallState.Ready = e == nil
		if e != nil {
			a.assistantInstallState.Error = e.Error()
		}
		a.assistantMu.Unlock()
	}()
	jsonWrite(w, 202, map[string]any{"started": true})
}
func (a *App) installAssistantRuntime() error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	return a.installAssistantRuntimeFrom(ctx, assistantRuntimeURL, assistantRuntimeSHA, 210098091)
}
func (a *App) installAssistantRuntimeFrom(ctx context.Context, downloadURL, expectedHash string, expectedBytes int64) (resultErr error) {
	a.assistantMu.Lock()
	a.assistantInstallState = assistantInstallState{Running: true, Total: expectedBytes, Phase: "downloading"}
	a.assistantMu.Unlock()
	defer func() {
		a.assistantMu.Lock()
		defer a.assistantMu.Unlock()
		a.assistantInstallState.Running = false
		if resultErr != nil {
			a.assistantInstallState.Ready = false
			a.assistantInstallState.Phase = "failed"
			a.assistantInstallState.Error = resultErr.Error()
		} else {
			a.assistantInstallState.Ready = true
			a.assistantInstallState.Phase = "ready"
			a.assistantInstallState.Error = ""
		}
	}()

	// Download only the pinned official package and verify its published digest
	// before extracting any executable. No installer commands or shell scripts.
	target := filepath.Join(a.root, "runtime")
	if e := os.MkdirAll(a.root, 0755); e != nil {
		return e
	}
	archive, e := os.CreateTemp(a.root, "codex-download-*.tar.gz")
	if e != nil {
		return e
	}
	defer os.Remove(archive.Name())
	defer archive.Close()
	client := http.Client{Timeout: 20 * time.Minute}
	request, e := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if e != nil {
		return e
	}
	response, e := client.Do(request)
	if e != nil {
		return errors.New("دریافت Codex انجام نشد. اتصال اینترنت را بررسی کنید")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return errors.New("سرور دانلود Codex پاسخ موفق نداد")
	}
	a.assistantMu.Lock()
	if response.ContentLength > 0 {
		a.assistantInstallState.Total = response.ContentLength
	}
	a.assistantMu.Unlock()
	hash := sha256.New()
	buffer := make([]byte, 128<<10)
	limited := io.LimitReader(response.Body, 300<<20)
	for {
		n, err := limited.Read(buffer)
		if n > 0 {
			if _, e = archive.Write(buffer[:n]); e != nil {
				return e
			}
			_, _ = hash.Write(buffer[:n])
			a.assistantMu.Lock()
			a.assistantInstallState.Bytes += int64(n)
			a.assistantMu.Unlock()
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	a.assistantMu.Lock()
	a.assistantInstallState.Phase = "verifying"
	a.assistantMu.Unlock()
	if hex.EncodeToString(hash.Sum(nil)) != expectedHash {
		return errors.New("صحت فایل Codex تأیید نشد. دوباره دریافت کنید")
	}
	if _, e = archive.Seek(0, 0); e != nil {
		return e
	}
	compressed, e := gzip.NewReader(archive)
	if e != nil {
		return e
	}
	defer compressed.Close()
	a.assistantMu.Lock()
	a.assistantInstallState.Phase = "extracting"
	a.assistantMu.Unlock()
	staging, e := os.MkdirTemp(a.root, "codex-runtime-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(staging)
	reader := tar.NewReader(compressed)
	var total int64
	for {
		header, e := reader.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		name := filepath.Clean(filepath.FromSlash(header.Name))
		if strings.ContainsAny(header.Name, "\\:\x00") || filepath.IsAbs(name) || name == ".." || strings.HasPrefix(name, ".."+string(filepath.Separator)) {
			return errors.New("مسیر نامعتبر در بستهٔ Codex")
		}
		path := filepath.Join(staging, name)
		if header.Typeflag == tar.TypeDir {
			if e = os.MkdirAll(path, 0755); e != nil {
				return e
			}
			continue
		}
		if header.Typeflag != tar.TypeReg {
			return errors.New("نوع فایل نامعتبر در بستهٔ Codex")
		}
		total += header.Size
		if total > 1500<<20 {
			return errors.New("حجم بستهٔ Codex بیش از حد انتظار است")
		}
		if e = os.MkdirAll(filepath.Dir(path), 0755); e != nil {
			return e
		}
		f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
		if e != nil {
			return e
		}
		_, e = io.Copy(f, reader)
		closeErr := f.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
	}
	if _, e = os.Stat(filepath.Join(staging, "bin", "codex.exe")); e != nil {
		return errors.New("فایل اجرای Codex در بسته موجود نیست")
	}
	previous := ""
	if _, e = os.Stat(target); e == nil {
		previous = target + fmt.Sprintf(".previous-%d", time.Now().UnixNano())
		if e = os.Rename(target, previous); e != nil {
			return errors.New("جایگزینی runtime انجام نشد؛ پنجره‌های Codex را ببندید و دوباره تلاش کنید")
		}
	}
	if e = os.Rename(staging, target); e != nil {
		if previous != "" {
			_ = os.Rename(previous, target)
		}
		return e
	}
	return nil
}

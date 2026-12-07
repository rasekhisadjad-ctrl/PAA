package main

import (
	"archive/zip"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const scopeBackupMagic = "PAAWS190"

type scopedArchive struct {
	HostID    string           `json:"hostId"`
	Mode      string           `json:"mode"`
	TeamID    int              `json:"teamId"`
	UserID    int              `json:"userId"`
	CreatedAt string           `json:"createdAt"`
	Runs      []AnalysisRun    `json:"runs"`
	Reviews   []ReviewDecision `json:"reviews"`
}

// Self-service backups NEVER contain identities, credentials, AI tokens or the
// global SQLite snapshot. They contain only analyses visible in one workspace.
func (a *App) scopedArchiveData(u *User) (scopedArchive, error) {
	mode := u.WorkspaceMode
	if mode == "" {
		mode = "personal"
	}
	arc := scopedArchive{Mode: mode, TeamID: u.WorkspaceTeamID, UserID: u.ID, CreatedAt: nowISO()}
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	if mode == "team" && !a.store.hasTeamAccessLocked(u.ID, u.Role, u.WorkspaceTeamID) {
		return arc, errors.New("دسترسی تیم معتبر نیست")
	}
	arc.HostID = a.store.state.HostID
	picked := map[int]bool{}
	for _, run := range a.store.state.Runs {
		if a.workspaceRunAllowed(u, run) {
			run.DevelopmentShare = ""
			arc.Runs = append(arc.Runs, run)
			picked[run.ID] = true
		}
	}
	for _, r := range a.store.state.Reviews {
		if picked[r.RunID] {
			arc.Reviews = append(arc.Reviews, r)
		}
	}
	return arc, nil
}
func encryptScope(pass string, payload []byte) ([]byte, error) {
	if len([]rune(pass)) < 10 {
		return nil, errors.New("رمز آرشیو باید حداقل ۱۰ نویسه باشد")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	key := pbkdf2SHA256(pass, salt, 200000, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return nil, err
	}
	out := append([]byte(scopeBackupMagic), salt...)
	out = append(out, nonce...)
	return g.Seal(out, nonce, payload, []byte(scopeBackupMagic)), nil
}
func decryptScope(pass string, data []byte) ([]byte, error) {
	p := len(scopeBackupMagic)
	if len(data) < p+16+12+16 || string(data[:p]) != scopeBackupMagic {
		return nil, errors.New("قالب پشتیبان فضای کاری معتبر نیست")
	}
	key := pbkdf2SHA256(pass, data[p:p+16], 200000, 32)
	c, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(c)
	if err != nil {
		return nil, err
	}
	return g.Open(nil, data[p+16:p+16+g.NonceSize()], data[p+16+g.NonceSize():], []byte(scopeBackupMagic))
}
func (a *App) createScopedBackup(u *User, pass string) ([]byte, int, error) {
	arc, err := a.scopedArchiveData(u)
	if err != nil {
		return nil, 0, err
	}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	manifest, err := zw.Create("workspace.json")
	if err != nil {
		return nil, 0, err
	}
	if err = json.NewEncoder(manifest).Encode(arc); err != nil {
		return nil, 0, err
	}
	// Only owned analysis documentation directories are included, never arbitrary
	// paths, symlinks, configuration or encrypted AI connection blobs.
	for _, run := range arc.Runs {
		dir := filepath.Clean(run.DocumentationDir)
		base := filepath.Join(a.store.dataDir, "storage")
		rel, e := filepath.Rel(base, dir)
		if dir == "." || e != nil || rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			continue
		}
		info, e := os.Stat(dir)
		if e != nil || !info.IsDir() {
			continue
		}
		e = filepath.Walk(dir, func(path string, info os.FileInfo, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if info.IsDir() {
				return nil
			}
			if !info.Mode().IsRegular() || info.Size() > 32<<20 {
				return errors.New("فایل غیرمجاز یا بیش‌ازحد بزرگ")
			}
			local, e := filepath.Rel(dir, path)
			if e != nil {
				return e
			}
			src, e := os.Open(path)
			if e != nil {
				return e
			}
			defer src.Close()
			dst, e := zw.Create("files/" + strconv.Itoa(run.ID) + "/" + filepath.ToSlash(local))
			if e != nil {
				return e
			}
			_, e = io.Copy(dst, io.LimitReader(src, 32<<20+1))
			return e
		})
		if e != nil {
			zw.Close()
			return nil, 0, e
		}
	}
	if err = zw.Close(); err != nil {
		return nil, 0, err
	}
	if b.Len() > 128<<20 {
		return nil, 0, errors.New("حجم بسته فضای کاری بیشتر از حد مجاز است")
	}
	enc, err := encryptScope(pass, b.Bytes())
	return enc, len(arc.Runs), err
}
func (a *App) handleScopedBackupExport(w http.ResponseWriter, r *http.Request, u *User) {
	var in struct {
		Password string `json:"password"`
	}
	if decodeJSON(r, &in) != nil {
		jsonError(w, 400, "ورودی نامعتبر")
		return
	}
	b, count, err := a.createScopedBackup(u, in.Password)
	if err != nil {
		jsonError(w, 422, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-PAA-Run-Count", strconv.Itoa(count))
	w.Header().Set("Content-Disposition", `attachment; filename="PAA-workspace-`+time.Now().UTC().Format("20060102-150405")+`.paaworkspace"`)
	w.WriteHeader(200)
	_, _ = w.Write(b)
}
func (a *App) handleScopedBackupRestore(w http.ResponseWriter, r *http.Request, u *User) {
	r.Body = http.MaxBytesReader(w, r.Body, 150<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		jsonError(w, 413, "فایل بزرگ یا نامعتبر")
		return
	}
	pass := r.FormValue("password")
	file, _, err := r.FormFile("file")
	if err != nil {
		jsonError(w, 400, "فایل پشتیبان انتخاب نشده است")
		return
	}
	defer file.Close()
	encrypted, err := io.ReadAll(io.LimitReader(file, 150<<20))
	if err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	plain, err := decryptScope(pass, encrypted)
	if err != nil {
		jsonError(w, 422, "رمز یا فایل پشتیبان نادرست است")
		return
	}
	zr, err := zip.NewReader(bytes.NewReader(plain), int64(len(plain)))
	if err != nil {
		jsonError(w, 422, "ساختار آرشیو نامعتبر است")
		return
	}
	var arc scopedArchive
	docs := map[int]map[string][]byte{}
	var size uint64
	for _, f := range zr.File {
		clean := filepath.ToSlash(filepath.Clean(f.Name))
		if f.Name != clean || strings.HasPrefix(clean, "/") || strings.HasPrefix(clean, "../") || f.FileInfo().Mode()&os.ModeSymlink != 0 {
			jsonError(w, 422, "مسیر ناامن در آرشیو")
			return
		}
		size += f.UncompressedSize64
		if size > 200<<20 || f.UncompressedSize64 > 32<<20 {
			jsonError(w, 413, "حجم آرشیو بیش از حد مجاز است")
			return
		}
		content, e := f.Open()
		if e != nil {
			jsonError(w, 422, e.Error())
			return
		}
		data, e := io.ReadAll(io.LimitReader(content, 32<<20+1))
		content.Close()
		if e != nil {
			jsonError(w, 422, e.Error())
			return
		}
		if clean == "workspace.json" {
			if json.Unmarshal(data, &arc) != nil {
				jsonError(w, 422, "مانیفست نامعتبر است")
				return
			}
			continue
		}
		bits := strings.Split(clean, "/")
		if len(bits) >= 3 && bits[0] == "files" {
			id, e := strconv.Atoi(bits[1])
			if e != nil || id <= 0 {
				jsonError(w, 422, "شناسه فایل نامعتبر")
				return
			}
			rest := strings.Join(bits[2:], "/")
			if rest == "" {
				continue
			}
			if docs[id] == nil {
				docs[id] = map[string][]byte{}
			}
			docs[id][rest] = data
		} else {
			jsonError(w, 422, "بخش ناشناخته در آرشیو")
			return
		}
	}
	mode := u.WorkspaceMode
	if mode == "" {
		mode = "personal"
	}
	if arc.HostID == "" || arc.HostID != a.store.state.HostID || arc.Mode != mode || (mode == "personal" && arc.UserID != u.ID) || (mode == "team" && arc.TeamID != u.WorkspaceTeamID) {
		jsonError(w, 403, "بازیابی فقط برای همان نصب و همان فضای کاری امکان‌پذیر است")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	if mode == "team" && !a.store.hasTeamAccessLocked(u.ID, u.Role, u.WorkspaceTeamID) {
		jsonError(w, 403, "عضویت تیم معتبر نیست")
		return
	}
	for _, active := range a.store.state.Runs {
		if a.workspaceRunAllowed(u, active) && (active.Status == "RUNNING" || active.Status == "QUEUED") {
			jsonError(w, 409, "در زمان تحلیل فعال بازیابی متوقف است")
			return
		}
	}
	// Non-destructive append: existing runs remain untouched and new IDs are issued.
	prevRun, prevReview, prevID := len(a.store.state.Runs), len(a.store.state.Reviews), a.store.state.NextID
	var created []string
	remap := map[int]int{}
	rollback := func() {
		a.store.state.Runs = a.store.state.Runs[:prevRun]
		a.store.state.Reviews = a.store.state.Reviews[:prevReview]
		a.store.state.NextID = prevID
		for _, path := range created {
			_ = os.RemoveAll(path)
		}
	}
	for _, run := range arc.Runs {
		if run.ID <= 0 {
			rollback()
			jsonError(w, 422, "تحلیل نامعتبر")
			return
		}
		if arc.Mode == "personal" && run.UserID != u.ID || arc.Mode == "team" && (run.TeamID != u.WorkspaceTeamID || run.WorkspaceMode != "team") {
			rollback()
			jsonError(w, 422, "محتوای آرشیو خارج از فضای مجاز است")
			return
		}
		old := run.ID
		run.ID = a.store.nextIDLocked()
		remap[old] = run.ID
		run.UserID = u.ID
		run.DevelopmentShare = ""
		run.AIConnectionID = 0
		run.WorkspaceMode = mode
		// Restored runs are immutable historical analyses, never auto-resumed.
		if run.Status == "RUNNING" || run.Status == "QUEUED" {
			run.Status = "PAUSED"
		}
		if len(docs[old]) > 0 {
			folder := filepath.Join(a.store.dataDir, "storage", "workspace-restores", strconv.Itoa(run.ID))
			if err := os.MkdirAll(folder, 0700); err != nil {
				rollback()
				jsonError(w, 500, err.Error())
				return
			}
			created = append(created, folder)
			for relative, data := range docs[old] {
				dst := filepath.Join(folder, filepath.FromSlash(relative))
				if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
					rollback()
					jsonError(w, 500, err.Error())
					return
				}
				if err := os.WriteFile(dst, data, 0600); err != nil {
					rollback()
					jsonError(w, 500, err.Error())
					return
				}
			}
			run.DocumentationDir = folder
		}
		a.store.state.Runs = append(a.store.state.Runs, run)
	}
	for _, review := range arc.Reviews {
		newID, ok := remap[review.RunID]
		if !ok {
			continue
		}
		review.ID = a.store.nextIDLocked()
		review.RunID = newID
		a.store.state.Reviews = append(a.store.state.Reviews, review)
	}
	if err := a.store.saveLocked(); err != nil {
		rollback()
		jsonError(w, 500, "ذخیره بازیابی ناموفق بود")
		return
	}
	jsonWrite(w, 200, map[string]any{"restored": len(remap), "mode": mode, "duplicatePolicy": "append", "notice": "تحلیل‌ها با شناسه‌های جدید بازیابی شدند؛ موارد قبلی محفوظ هستند"})
}

var _ = fmt.Sprint

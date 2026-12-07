package main

import (
	"crypto/sha256"
	"encoding/hex"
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

// Team API Docs are source documents, not OpenAPI specs. The same uploaded PDF
// can be previewed for a business suggestion then assigned to a business.
// No file is persisted during preview, and no service contract is fabricated.
type teamDiscoveryDocument struct {
	name      string
	title     string
	body      []byte
	checksum  string
	endpoints int
}

func safeTeamDocumentName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "." || name == "" {
		return ""
	}
	return name
}

func readTeamDiscoveryDocuments(r *http.Request) ([]teamDiscoveryDocument, error) {
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		return nil, err
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	headers := r.MultipartForm.File["files"]
	if len(headers) == 0 || len(headers) > 12 {
		return nil, errors.New("حداقل یک و حداکثر ۱۲ سند API Doc قابل انتخاب است")
	}
	allowed := map[string]bool{".pdf": true, ".docx": true, ".rtf": true, ".txt": true, ".md": true, ".html": true, ".htm": true}
	result := make([]teamDiscoveryDocument, 0, len(headers))
	var total int64
	for _, h := range headers {
		name := safeTeamDocumentName(h.Filename)
		if name == "" || !allowed[strings.ToLower(filepath.Ext(name))] {
			return nil, fmt.Errorf("فرمت سند %q پشتیبانی نمی‌شود؛ PDF یا DOCX متن‌دار انتخاب کنید", name)
		}
		f, err := h.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(f, (16<<20)+1))
		_ = f.Close()
		if err != nil {
			return nil, err
		}
		total += int64(len(b))
		if len(b) > 16<<20 || total > 64<<20 {
			return nil, errors.New("حجم سند یا مجموع اسناد بیش از حد مجاز است")
		}
		tmp, err := os.CreateTemp("", "paa-doc-*"+strings.ToLower(filepath.Ext(name)))
		if err != nil {
			return nil, err
		}
		tempName := tmp.Name()
		if _, err = tmp.Write(b); err == nil {
			err = tmp.Close()
		} else {
			_ = tmp.Close()
		}
		if err != nil {
			_ = os.Remove(tempName)
			return nil, err
		}
		text, err := extractAPIDocText(tempName)
		heading := sourceDocumentUseCaseTitle(tempName)
		_ = os.Remove(tempName)
		if err != nil {
			return nil, fmt.Errorf("سند %s قابل پردازش نیست: %w", name, err)
		}
		if len(strings.TrimSpace(text)) < 40 {
			return nil, fmt.Errorf("سند %s متن قابل تحلیل کافی ندارد؛ برای PDF تصویری، OCR محلی با Tesseract و Poppler لازم است", name)
		}
		title := discoveryDocumentHeading(heading, text)
		if title == "" {
			title = strings.TrimSpace(strings.TrimSuffix(name, filepath.Ext(name)))
		}
		if len([]rune(title)) > 125 {
			title = string([]rune(title)[:125])
		}
		if title == "" {
			return nil, errors.New("نام فایل API Doc مشخص نیست")
		}
		sum := sha256.Sum256(b)
		result = append(result, teamDiscoveryDocument{name: name, title: title, body: b, checksum: hex.EncodeToString(sum[:]), endpoints: len(detectDocServices(text))})
	}
	return result, nil
}

func (a *App) handleTeamAPIDocPreview(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	if !a.userTeamAccess(u, id) {
		jsonError(w, 403, "دسترسی به تیم وجود ندارد")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
	docs, err := readTeamDiscoveryDocuments(r)
	if err != nil {
		jsonError(w, 400, "بارگذاری API Doc ناموفق بود: "+err.Error())
		return
	}
	nodes := make([]map[string]any, 0, len(docs))
	for _, doc := range docs {
		confidence := 0.55
		if doc.endpoints > 0 {
			confidence = 0.85
		}
		nodes = append(nodes, map[string]any{"name": doc.title, "nodeType": "BUSINESS", "sourceFiles": []string{doc.name}, "confidence": confidence, "endpointCount": doc.endpoints})
	}
	jsonWrite(w, 200, map[string]any{"nodes": nodes, "warning": "این مرحله تنها ساختار پیشنهادی را از روی اسناد ارائه می‌کند. بدون تأیید، هیچ بیزنس یا فایلی ایجاد نمی‌شود"})
}

func (a *App) handleTeamAPIDocApply(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	if !a.userTeamAccess(u, id) {
		jsonError(w, 403, "دسترسی به تیم وجود ندارد")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
	docs, err := readTeamDiscoveryDocuments(r)
	if err != nil {
		jsonError(w, 400, "ثبت API Doc ناموفق بود: "+err.Error())
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	// Preserve the in-memory state if the final database write fails.
	prevBusinesses := append([]BusinessNode(nil), a.store.state.Businesses...)
	prevSources := append([]BusinessSource(nil), a.store.state.Sources...)
	prevID := a.store.state.NextID
	created, updated, unchanged := 0, 0, 0
	written := []string{}
	rollback := func() {
		a.store.state.Businesses = prevBusinesses
		a.store.state.Sources = prevSources
		a.store.state.NextID = prevID
		for _, path := range written {
			_ = os.Remove(path)
		}
	}
	for _, doc := range docs {
		var business *BusinessNode
		for i := range a.store.state.Businesses {
			b := &a.store.state.Businesses[i]
			if b.TeamID == id && b.Status != "ARCHIVED" && strings.EqualFold(b.Name, doc.title) {
				business = b
				break
			}
		}
		bid := 0
		if business == nil {
			bid = a.store.nextIDLocked()
			a.store.state.Businesses = append(a.store.state.Businesses, BusinessNode{ID: bid, TeamID: id, Name: doc.title, NodeType: "BUSINESS", Status: "ACTIVE", Description: "ساخته‌شده از API Doc تیم؛ ساختار نیازمند بازبینی", CreatedBy: u.ID, CreatedAt: nowISO()})
			created++
		} else {
			bid = business.ID
		}
		maxVersion := 0
		same := false
		for i := range a.store.state.Sources {
			src := &a.store.state.Sources[i]
			if src.BusinessID != bid || src.SourceType != "API_DOC" {
				continue
			}
			if src.VersionNo > maxVersion {
				maxVersion = src.VersionNo
			}
			if src.Checksum == doc.checksum && src.IsCurrent {
				same = true
			}
		}
		if same {
			unchanged++
			continue
		}
		destDir := filepath.Join(a.store.DataDir(), "storage", "business", strconv.Itoa(bid))
		if err := os.MkdirAll(destDir, 0700); err != nil {
			rollback()
			jsonError(w, 500, err.Error())
			return
		}
		dest := filepath.Join(destDir, fmt.Sprintf("%d_%s", time.Now().UnixNano(), doc.name))
		if err := os.WriteFile(dest, doc.body, 0600); err != nil {
			rollback()
			jsonError(w, 500, err.Error())
			return
		}
		written = append(written, dest)
		for i := range a.store.state.Sources {
			src := &a.store.state.Sources[i]
			if src.BusinessID == bid && src.SourceType == "API_DOC" {
				src.IsCurrent = false
			}
		}
		a.store.state.Sources = append(a.store.state.Sources, BusinessSource{ID: a.store.nextIDLocked(), BusinessID: bid, SourceType: "API_DOC", VersionNo: maxVersion + 1, Filename: doc.name, Path: dest, Checksum: doc.checksum, IsCurrent: true, UploadedBy: u.ID, CreatedAt: nowISO()})
		updated++
	}
	if err := a.store.saveLocked(); err != nil {
		rollback()
		jsonError(w, 500, "ثبت در پایگاه داده ناموفق بود؛ تغییرات اعمال نشد")
		return
	}
	jsonWrite(w, 200, map[string]any{"ok": true, "created": created, "registeredDocuments": updated, "unchanged": unchanged})
}

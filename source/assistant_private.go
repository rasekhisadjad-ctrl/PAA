package main

import (
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type assistantSavedItem struct {
	ID    string   `json:"id"`
	Text  string   `json:"text"`
	At    string   `json:"at"`
	Files []string `json:"files,omitempty"`
}

func (a *App) assistantPrivate(w http.ResponseWriter, r *http.Request, u *User, h *assistantHub) {
	key := fmt.Sprintf("user/%d/saved", u.ID)
	root := filepath.Join(a.store.DataDir(), "assistant-private", strconv.Itoa(u.ID))
	if r.Method == http.MethodDelete {
		a.assistantDeleteSavedItem(w, h, key, root, r.PathValue("item"))
		return
	}
	var items []assistantSavedItem
	if e := h.load(key, &items); e != nil && !os.IsNotExist(e) {
		jsonError(w, 500, "فضای شخصی در دسترس نیست")
		return
	}
	if id := r.PathValue("item"); id != "" {
		for _, item := range items {
			if item.ID != id {
				continue
			}
			index, e := strconv.Atoi(r.PathValue("file"))
			if e != nil || index < 0 || index >= len(item.Files) {
				break
			}
			name := item.Files[index]
			path := filepath.Join(root, id, strconv.Itoa(index))
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Content-Type", "application/octet-stream")
			http.ServeFile(w, r, path)
			return
		}
		jsonError(w, 404, "فایل در دسترس نیست")
		return
	}
	if r.Method == "GET" {
		if items == nil {
			items = []assistantSavedItem{}
		}
		jsonWrite(w, 200, items)
		return
	}
	if len(items) >= 200 {
		jsonError(w, 409, "فضای شخصی به سقف ۲۰۰ مورد رسیده است")
		return
	}
	var in struct {
		Chat    string `json:"chat"`
		Message string `json:"message"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if decodeJSON(r, &in) != nil || in.Chat == "" || in.Message == "" {
		jsonError(w, 400, "پیام را از داخل گفتگو انتخاب کنید")
		return
	}
	c, err := a.assistantConversation(u, in.Chat)
	if err != nil || c.Trashed {
		jsonError(w, 404, "گفتگو در دسترس نیست")
		return
	}
	var message *assistantMessage
	for i := range c.Messages {
		m := &c.Messages[i]
		if m.ID == in.Message && (m.Role == "assistant" || m.Role == "user") {
			message = m
			break
		}
	}
	if message == nil {
		jsonError(w, 404, "پیام در دسترس نیست")
		return
	}
	item := assistantSavedItem{ID: assistantID(), At: nowISO(), Text: strings.TrimSpace(message.Text)}
	dir := filepath.Join(root, item.ID)
	saved := false
	defer func() {
		if !saved && len(item.Files) > 0 {
			_ = os.RemoveAll(dir)
		}
	}()
	if len(message.Attachments) > 0 && assistantResourceID.MatchString(message.AttachmentKey) {
		work, err := a.assistantChatWork(u, c)
		if err != nil || os.MkdirAll(dir, 0700) != nil {
			jsonError(w, 500, "پیوست‌های پیام در دسترس نیست")
			return
		}
		for index, name := range message.Attachments {
			item.Files = append(item.Files, name)
			nameOnDisk := strconv.Itoa(index)
			if err = assistantCopySavedFile(filepath.Join(work, "saved", message.AttachmentKey, nameOnDisk), filepath.Join(dir, nameOnDisk)); err != nil {
				jsonError(w, 500, "ذخیرهٔ پیوست پیام انجام نشد")
				return
			}
		}
	}
	if item.Text == "" && len(item.Files) == 0 {
		jsonError(w, 400, "این پیام متن یا فایل قابل انتقال ندارد")
		return
	}
	a.assistantApplyMu.Lock()
	defer a.assistantApplyMu.Unlock()
	items = nil
	if e := h.load(key, &items); e != nil && !os.IsNotExist(e) {
		jsonError(w, 500, "فضای شخصی در دسترس نیست")
		return
	}
	if len(items) >= 200 {
		jsonError(w, 409, "فضای شخصی به سقف ۲۰۰ مورد رسیده است")
		return
	}
	if e := h.save(key, append([]assistantSavedItem{item}, items...)); e != nil {
		jsonError(w, 500, "ذخیره انجام نشد")
		return
	}
	saved = true
	jsonWrite(w, 201, item)
}

func (a *App) assistantDeleteSavedItem(w http.ResponseWriter, h *assistantHub, key, root, id string) {
	a.assistantApplyMu.Lock()
	defer a.assistantApplyMu.Unlock()
	var items []assistantSavedItem
	if err := h.load(key, &items); err != nil && !os.IsNotExist(err) {
		jsonError(w, 500, "فضای شخصی در دسترس نیست")
		return
	}
	for index, item := range items {
		if item.ID != id || !assistantResourceID.MatchString(id) {
			continue
		}
		if err := h.save(key, append(items[:index], items[index+1:]...)); err != nil {
			jsonError(w, 500, "حذف مورد انجام نشد")
			return
		}
		if len(item.Files) > 0 {
			if err := os.RemoveAll(filepath.Join(root, id)); err != nil {
				log.Print("could not clean up deleted assistant private attachments")
			}
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	jsonError(w, 404, "مورد ذخیره‌شده در دسترس نیست")
}

func assistantCopySavedFile(from, to string) error {
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := io.Copy(dst, src)
	closeErr := dst.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

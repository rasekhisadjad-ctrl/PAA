package main

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProfilePhotoLifecycle(t *testing.T) {
	t.Setenv("PAA_DATA_HOME", t.TempDir())
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app := &App{store: store}
	owner, other := &User{ID: 1}, &User{ID: 2}
	call := func(method string, data []byte, user *User, code int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/api/profile/photo", bytes.NewReader(data))
		req.Header.Set("Content-Type", "image/png")
		app.handleProfilePhoto(w, req, user)
		if w.Code != code {
			t.Fatalf("%s: status %d, want %d", method, w.Code, code)
		}
		return w
	}
	call("GET", nil, owner, 404)
	source := image.NewRGBA(image.Rect(0, 0, 512, 360))
	source.Set(75, 75, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, source); err != nil {
		t.Fatal(err)
	}
	call("PUT", buf.Bytes(), owner, 204)
	call("GET", nil, other, 404)
	call("DELETE", nil, other, 204)
	call("PUT", []byte("<svg/>"), owner, 415)
	call("PUT", make([]byte, (8<<20)+1), owner, 413)
	w := call("GET", nil, owner, 200)
	if w.Header().Get("Content-Type") != "image/jpeg" || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("incorrect cache or content type")
	}
	img, err := jpeg.Decode(w.Body)
	if err != nil || img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
		t.Fatalf("invalid thumbnail: %v", err)
	}
	app = &App{store: store}
	call("GET", nil, owner, 200)
	call("PUT", buf.Bytes(), owner, 204)
	call("DELETE", nil, owner, 204)
	call("GET", nil, owner, 404)
	w = httptest.NewRecorder()
	app.routes().ServeHTTP(w, httptest.NewRequest("GET", "/api/profile/photo", nil))
	if w.Code != 401 {
		t.Fatalf("unauthenticated status: %d", w.Code)
	}
}

func TestProfileShellAssets(t *testing.T) {
	for name, fragments := range map[string][]string{
		"web/app.js":            {"paaProfileControl", "paa-power", "aria-label"},
		"web/index.html":        {"profile_shell.css", "profile_photo.js"},
		"web/profile_shell.css": {"data-theme", "paa-panel-inset", "margin-block-end", "prefers-reduced-motion"},
	} {
		value, err := webFS.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, fragment := range fragments {
			if !strings.Contains(string(value), fragment) {
				t.Errorf("%s missing %s", name, fragment)
			}
		}
	}
}

package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
)

const (
	maxProfilePhotoBytes  = 8 << 20
	maxProfilePhotoPixels = 16 << 20
	profilePhotoSize      = 256
)

func (a *App) handleProfilePhoto(w http.ResponseWriter, r *http.Request, u *User) {
	path := filepath.Join(a.store.DataDir(), "storage", "profile-photos", strconv.Itoa(u.ID)+".jpg")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	switch r.Method {
	case http.MethodGet:
		photo, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			jsonError(w, http.StatusNotFound, "عکس پروفایل ثبت نشده است.")
			return
		}
		if err != nil {
			jsonError(w, http.StatusInternalServerError, "عکس پروفایل قابل دسترسی نیست.")
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(photo)
	case http.MethodPut:
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxProfilePhotoBytes))
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			jsonError(w, http.StatusRequestEntityTooLarge, "حجم عکس پروفایل باید حداکثر ۸ مگابایت باشد.")
			return
		}
		if err != nil {
			jsonError(w, http.StatusBadRequest, "خواندن عکس پروفایل ناموفق بود.")
			return
		}

		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || (format != "png" && format != "jpeg") {
			jsonError(w, http.StatusUnsupportedMediaType, "یک عکس معتبر JPG یا PNG انتخاب کنید.")
			return
		}
		if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxProfilePhotoPixels/cfg.Height {
			jsonError(w, http.StatusRequestEntityTooLarge, "ابعاد عکس پروفایل بیش از حد مجاز است.")
			return
		}
		photo, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			jsonError(w, http.StatusUnprocessableEntity, "خواندن عکس پروفایل ناموفق بود.")
			return
		}
		if err := saveProfilePhoto(path, photo); err != nil {
			jsonError(w, http.StatusInternalServerError, "ذخیره عکس پروفایل ناموفق بود.")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case http.MethodDelete:
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			jsonError(w, http.StatusInternalServerError, "حذف عکس پروفایل ناموفق بود.")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// Save a center-cropped thumbnail. Re-encoding drops embedded metadata and
// keeps the image small for display in the sidebar.
func saveProfilePhoto(path string, photo image.Image) error {
	b := photo.Bounds()
	side := min(b.Dx(), b.Dy())
	left := b.Min.X + (b.Dx()-side)/2
	top := b.Min.Y + (b.Dy()-side)/2
	out := image.NewRGBA(image.Rect(0, 0, profilePhotoSize, profilePhotoSize))
	draw.Draw(out, out.Bounds(), image.NewUniform(color.RGBA{R: 27, G: 47, B: 68, A: 255}), image.Point{}, draw.Src)
	for y := 0; y < profilePhotoSize; y++ {
		for x := 0; x < profilePhotoSize; x++ {
			srcX := left + (2*x+1)*side/(2*profilePhotoSize)
			srcY := top + (2*y+1)*side/(2*profilePhotoSize)
			dst := image.Rect(x, y, x+1, y+1)
			draw.Draw(out, dst, photo, image.Pt(srcX, srcY), draw.Over)
		}
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".photo-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	writeErr := jpeg.Encode(f, out, &jpeg.Options{Quality: 88})
	closeErr := f.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

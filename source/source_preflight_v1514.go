package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"strings"
)

// Lightweight non-destructive structural preflight. Content extraction and
// semantic checks continue to run in the unchanged analysis pipeline.
func validateActiveAPIDocSource(path string) error {
	f, e := os.Open(path)
	if e != nil {
		return errors.New("فایل در مسیر ذخیره‌شده یافت نشد")
	}
	defer f.Close()
	var header [12]byte
	n, _ := f.Read(header[:])
	b := header[:n]
	if bytes.HasPrefix(b, []byte("EPFS")) {
		return errors.New("فایل با حفاظت سازمانی EPFS رمزگذاری شده است؛ خروجی مجاز و خوانای PDF یا DOCX لازم است")
	}
	if bytes.HasPrefix(b, []byte("PK")) {
		z, err := zip.OpenReader(path)
		if err != nil {
			return errors.New("ساختار DOCX/ZIP نامعتبر است؛ سند خوانای اصلی را دوباره ذخیره و بارگذاری کنید")
		}
		defer z.Close()
		for _, item := range z.File {
			if item.Name == "word/document.xml" {
				return nil
			}
		}
		return errors.New("ساختار Word ناقص است (word/document.xml پیدا نشد)")
	}
	if bytes.HasPrefix(b, []byte("%PDF-")) {
		return nil
	}
	if bytes.HasPrefix(b, []byte{0xD0, 0xCF, 0x11, 0xE0}) {
		return errors.New("فایل Word قدیمی است؛ آن را به DOCX یا PDF تبدیل کنید")
	}
	ext := strings.ToLower(path)
	if strings.HasSuffix(ext, ".docx") {
		return errors.New("پسوند DOCX است اما ساختار واقعی فایل DOCX نیست")
	}
	if strings.HasSuffix(ext, ".pdf") {
		return errors.New("پسوند PDF است اما محتوای فایل PDF معتبر نیست")
	}
	return nil
}

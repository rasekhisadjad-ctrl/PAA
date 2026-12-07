package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func localOCRBinary(name string) string {
	if path, e := exec.LookPath(name); e == nil {
		return path
	}
	exe, _ := os.Executable()
	root := filepath.Dir(exe)
	paths := []string{filepath.Join(root, "tools", "ocr", name+".exe"), filepath.Join(root, "tools", "ocr", "bin", name+".exe")}
	if name == "tesseract" {
		paths = append(paths, filepath.Join(os.Getenv("ProgramFiles"), "Tesseract-OCR", "tesseract.exe"), filepath.Join(os.Getenv("ProgramFiles(x86)"), "Tesseract-OCR", "tesseract.exe"))
	} else {
		paths = append(paths, filepath.Join(os.Getenv("ProgramFiles"), "poppler", "Library", "bin", name+".exe"), filepath.Join(os.Getenv("ProgramFiles"), "poppler", "bin", name+".exe"))
	}
	for _, path := range paths {
		if st, e := os.Stat(path); e == nil && !st.IsDir() {
			return path
		}
	}
	return ""
}

// Optional local OCR fallback for image-only PDFs. No PDF or extracted data
// is uploaded to external services. The helper binaries must be installed
// in PATH (Poppler pdftoppm + Tesseract with appropriate language data).
func extractPDFTextWithLocalOCR(path string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if _, e := exec.LookPath("pdftotext"); e == nil {
		cmd := exec.CommandContext(ctx, "pdftotext", "-layout", "-enc", "UTF-8", path, "-")
		if data, e := cmd.Output(); e == nil && len(strings.TrimSpace(string(data))) > 40 {
			return strings.TrimSpace(string(data)), nil
		}
	}
	if _, e := exec.LookPath("pdftoppm"); e != nil {
		return "", fmt.Errorf("PDF تصویری است و ابزار OCR نصب نیست: pdftoppm و Tesseract مورد نیازند")
	}
	if _, e := exec.LookPath("tesseract"); e != nil {
		return "", fmt.Errorf("PDF تصویری است و ابزار OCR نصب نیست: Tesseract مورد نیاز است")
	}
	dir, e := os.MkdirTemp("", "paa-ocr-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(dir)
	lang := "eng"
	if data, e := exec.CommandContext(ctx, "tesseract", "--list-langs").Output(); e == nil && strings.Contains(string(data), "fas") {
		lang = "fas+eng"
	}
	var parts []string
	for i := 1; i <= 18 && ctx.Err() == nil; i++ {
		base := filepath.Join(dir, fmt.Sprintf("page-%03d", i))
		cmd := exec.CommandContext(ctx, "pdftoppm", "-f", fmt.Sprint(i), "-l", fmt.Sprint(i), "-singlefile", "-r", "130", "-png", path, base)
		if err := cmd.Run(); err != nil {
			break
		}
		png := base + ".png"
		data, err := exec.CommandContext(ctx, "tesseract", png, "stdout", "-l", lang).Output()
		_ = os.Remove(png)
		if err != nil {
			continue
		}
		if txt := strings.TrimSpace(string(data)); txt != "" {
			parts = append(parts, txt)
		}
	}
	text := strings.Join(parts, "\n\n")
	if len(text) < 40 {
		return "", fmt.Errorf("OCR متن کافی برنگرداند؛ PDF ممکن است حفاظت‌شده، ناخوانا یا فاقد بسته زبان فارسی باشد")
	}
	return text, nil
}

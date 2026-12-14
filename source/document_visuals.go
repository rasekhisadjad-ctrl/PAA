package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

const visualMaxImages = 200
const visualMaxBytes = 12 << 20

func documentHasVisuals(path string) bool {
	dir, err := os.MkdirTemp("", "paa-visual-intake-")
	if err != nil {
		return false
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, x := range extractDocumentVisuals(ctx, path, dir) {
		if pstr(anyMap(x), "status") == "PENDING" {
			return true
		}
	}
	return false
}

// Every omission is a manifest entry, never a successful coverage claim.
func extractDocumentVisuals(ctx context.Context, path, docsDir string) []any {
	result := []any{}
	seen := map[[32]byte]map[string]any{}
	total := 0
	issue := func(origin, status string) {
		result = append(result, map[string]any{"id": fmt.Sprintf("VIS-%d", len(result)+1), "source": origin, "status": status})
	}
	put := func(b []byte, origin, original string) {
		if ctx.Err() != nil {
			issue(origin, "LIMITED")
			return
		}
		digest := sha256.Sum256(b)
		if prior := seen[digest]; prior != nil {
			prior["occurrences"] = append(asSlice(prior["occurrences"]), origin)
			prior["originalMediaFiles"] = append(asSlice(prior["originalMediaFiles"]), original)
			return
		}
		if len(result) >= visualMaxImages || total > 64<<20 || len(b) > visualMaxBytes {
			issue(origin, "LIMITED")
			return
		}
		v := map[string]any{"id": fmt.Sprintf("VIS-%d", len(result)+1), "source": origin, "originalMediaFile": original, "occurrences": []any{origin}, "status": "PENDING"}
		v["originalMediaFiles"] = []any{original}
		result = append(result, v)
		seen[digest] = v
		config, _, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			v["status"] = "UNSUPPORTED"
			return
		}
		if config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > 16_000_000 {
			v["status"] = "LIMITED"
			return
		}
		img, _, err := image.Decode(bytes.NewReader(b))
		if err != nil {
			v["status"] = "UNSUPPORTED"
			return
		}
		width, height := config.Width, config.Height
		if width > 2000 || height > 2000 {
			if width >= height {
				height = max(1, height*2000/width)
				width = 2000
			} else {
				width = max(1, width*2000/height)
				height = 2000
			}
		}
		canvas := image.NewRGBA(image.Rect(0, 0, width, height))
		draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
		draw.BiLinear.Scale(canvas, canvas.Bounds(), img, img.Bounds(), draw.Over, nil)
		var encoded bytes.Buffer
		err = jpeg.Encode(&encoded, canvas, &jpeg.Options{Quality: 85})
		if err != nil || encoded.Len() > 900<<10 || total+encoded.Len() > 64<<20 {
			v["status"] = "LIMITED"
			return
		}
		name := fmt.Sprintf("visual-%x.jpg", digest[:12])
		rel := "media/" + name
		if os.MkdirAll(filepath.Join(docsDir, "media"), 0700) != nil || os.WriteFile(filepath.Join(docsDir, filepath.FromSlash(rel)), encoded.Bytes(), 0600) != nil {
			v["status"] = "FAILED"
			return
		}
		total += encoded.Len()
		v["path"] = rel
		v["width"] = width
		v["height"] = height
	}
	stat, err := os.Stat(path)
	if err != nil || stat.Size() > 64<<20 {
		issue("API_DOC", "LIMITED")
		return result
	}
	f, err := os.Open(path)
	if err != nil {
		issue("API_DOC", "FAILED")
		return result
	}
	defer f.Close()
	header := make([]byte, 5)
	n, _ := f.Read(header)
	f.Seek(0, io.SeekStart)
	if n == 5 && string(header) == "%PDF-" {
		conf := model.NewStatelessConfiguration()
		conf.Offline = true
		conf.Limits.MaxInputBytes = 64 << 20
		conf.Limits.MaxStreamBytes = 16 << 20
		conf.Limits.MaxDecodeBytes = 64 << 20
		conf.Limits.MaxImagePixels = 16_000_000
		conf.Limits.MaxImageBytes = 64 << 20
		err = api.ExtractImages(ctx, f, nil, func(img model.Image, _ bool, _ int) error {
			if len(result) >= visualMaxImages {
				issue("API_DOC additional PDF images", "LIMITED")
				return errors.New("visual resource limit")
			}
			origin := fmt.Sprintf("API_DOC PDF page %d object %d", img.PageNr, img.ObjNr)
			if img.Reader == nil {
				issue(origin, "UNSUPPORTED")
				return nil
			}
			b, e := io.ReadAll(io.LimitReader(img.Reader, visualMaxBytes+1))
			if e != nil {
				issue(origin, "FAILED")
				return nil
			}
			put(b, origin, "")
			return ctx.Err()
		}, conf)
		if err != nil {
			issue("API_DOC PDF extraction", "UNSUPPORTED")
		}
		return result
	}
	z, err := zip.NewReader(f, stat.Size())
	if err != nil {
		return result
	}
	for _, entry := range z.File {
		if !strings.HasPrefix(entry.Name, "word/media/") {
			continue
		}
		if len(result) > visualMaxImages {
			issue("API_DOC additional images", "LIMITED")
			break
		}
		if entry.UncompressedSize64 > visualMaxBytes {
			issue(entry.Name, "LIMITED")
			continue
		}
		reader, e := entry.Open()
		if e != nil {
			issue(entry.Name, "FAILED")
			continue
		}
		b, e := io.ReadAll(io.LimitReader(reader, visualMaxBytes+1))
		reader.Close()
		if e != nil {
			issue(entry.Name, "FAILED")
			continue
		}
		put(b, "API_DOC "+entry.Name, filepath.Base(entry.Name))
	}
	return result
}

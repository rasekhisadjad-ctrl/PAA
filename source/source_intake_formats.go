package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"strings"
)

func codeArchiveFormat(name string) string {
	name = strings.ToLower(name)
	switch {
	case strings.HasSuffix(name, ".zip"):
		return "zip"
	case strings.HasSuffix(name, ".tar"):
		return "tar"
	case strings.HasSuffix(name, ".tar.gz"), strings.HasSuffix(name, ".tgz"):
		return "gzip"
	default:
		return ""
	}
}

func indexCodeAsset(index *codeIndexBuilder, file, name string) error {
	switch codeArchiveFormat(name) {
	case "zip":
		return index.addZIP(file)
	case "tar", "gzip":
		input, err := os.Open(file)
		if err != nil {
			return err
		}
		defer input.Close()
		var body io.Reader = input
		if codeArchiveFormat(name) == "gzip" {
			reader, err := gzip.NewReader(input)
			if err != nil {
				return err
			}
			defer reader.Close()
			body = reader
		}
		return index.addTAR(body)
	default:
		if !sourceFile(name) || !validCodePath(name) {
			return errCodeUnsupported
		}
		input, err := os.Open(file)
		if err != nil {
			return err
		}
		defer input.Close()
		return index.add(name, input)
	}
}

func (b *codeIndexBuilder) addTAR(body io.Reader) error {
	bound := &io.LimitedReader{R: body, N: maxCodeTransfer + 1}
	archive := tar.NewReader(bound)
	for total := 0; ; total++ {
		if err := b.ctx.Err(); err != nil {
			return err
		}
		header, err := archive.Next()
		if bound.N == 0 || total > maxCodeEntries {
			return errCodeIndexLimit
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		name := strings.TrimPrefix(header.Name, "./")
		if header.Typeflag != tar.TypeReg || !validCodePath(name) || !sourceFile(name) || header.Size > maxCodeFile {
			continue
		}
		if err := b.add(name, archive); err != nil {
			return err
		}
	}
}

func indexSourceAsset(ctx context.Context, file, name string) (string, error) {
	index := codeIndexBuilder{ctx: ctx}
	if err := indexCodeAsset(&index, file, name); err != nil {
		return "", err
	}
	return index.result()
}

var errCodeUnsupported = errors.New("فرمت منبع کد قابل پردازش نیست. فایل سورس، پوشهٔ پروژه یا بستهٔ فشردهٔ پشتیبانی‌شده را انتخاب کنید.")

// For source distributions hosted as a single archive inside a Git tree.
func indexSinglePackagedSource(ctx context.Context, snapshot string) (string, error) {
	zipFile, err := zip.OpenReader(snapshot)
	if err != nil {
		return "", err
	}
	defer zipFile.Close()
	var selected *zip.File
	for _, entry := range zipFile.File {
		if !entry.Mode().IsRegular() || !validCodePath(entry.Name) || codeArchiveFormat(entry.Name) == "" {
			continue
		}
		if selected != nil {
			return "", errMultiplePackagedSources
		}
		selected = entry
	}
	if selected == nil {
		return "", errCodeIndexEmpty
	}
	if selected.UncompressedSize64 > maxCodeTransfer {
		return "", errCodeIndexLimit
	}
	part, err := selected.Open()
	if err != nil {
		return "", err
	}
	defer part.Close()
	index := codeIndexBuilder{ctx: ctx}
	if err := indexUploadedCodeArchive(&index, part, selected.Name); err != nil {
		return "", err
	}
	return index.result()
}

var errMultiplePackagedSources = errors.New("در این مسیر چند بستهٔ کد پیدا شد. مسیر پوشهٔ سورس یا لینک بستهٔ موردنظر را مشخص کنید.")

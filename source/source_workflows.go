package main

import (
	"encoding/binary"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

var githubRepositoryName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9_][A-Za-z0-9._-]{0,99}$`)

func canonicalGitHubRepository(value string) (string, error) {
	value = strings.TrimSpace(value)
	if strings.Contains(value, "://") {
		parsed, err := url.Parse(value)
		if err != nil || parsed.Scheme != "https" || !strings.EqualFold(parsed.Host, "github.com") || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			return "", errors.New("invalid GitHub URL")
		}
		value = strings.Trim(parsed.Path, "/")
	}
	value = strings.TrimSuffix(value, ".git")
	if !githubRepositoryName.MatchString(value) {
		return "", errors.New("invalid repository name")
	}
	return value, nil
}

type analysisHintInputError struct{ fa, en string }

func (e analysisHintInputError) Error() string { return e.fa }
func analysisHintMessage(err error, english bool) string {
	var problem analysisHintInputError
	if errors.As(err, &problem) {
		if english {
			return problem.en
		}
		return problem.fa
	}
	if english {
		return "The hint file could not be saved."
	}
	return "ذخیرهٔ فایل سرنخ انجام نشد."
}
func normalizeAnalysisHint(path, name string) error {
	info, err := os.Stat(path)
	if err != nil || info.Size() > 8<<20 {
		return analysisHintInputError{"حجم فایل سرنخ باید حداکثر ۸ مگابایت باشد.", "Hint files can be up to 8 MB."}
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".txt", ".md", ".docx", ".pdf", ".rtf", ".html", ".htm", ".json", ".yaml", ".yml", ".xml":
	default:
		return analysisHintInputError{"فرمت فایل سرنخ قابل خواندن نیست.", "Choose a supported hint file format."}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var text string
	if len(data) >= 2 && (data[0] == 0xff && data[1] == 0xfe || data[0] == 0xfe && data[1] == 0xff) && len(data)%2 == 0 {
		var order binary.ByteOrder = binary.LittleEndian
		if data[0] == 0xfe {
			order = binary.BigEndian
		}
		words := make([]uint16, 0, (len(data)-2)/2)
		for i := 2; i < len(data); i += 2 {
			words = append(words, order.Uint16(data[i:i+2]))
		}
		text = string(utf16.Decode(words))
	} else {
		text, err = extractAPIDocText(path)
	}
	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.TrimSpace(text)
	if err != nil || text == "" || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return analysisHintInputError{"در فایل سرنخ متن قابل استخراج پیدا نشد.", "No readable text was found in the hint file."}
	}
	if len(text) > 8<<20 {
		return analysisHintInputError{"متن استخراج‌شده از فایل بیش از ۸ مگابایت است. فایل را به چند بخش تقسیم کنید یا بخش مرتبط را بارگذاری کنید.", "Extracted text exceeds 8 MB. Split the document or upload the relevant part."}
	}
	return os.WriteFile(path, []byte(text), 0600)
}

// Keep the full text as evidence and bound only the context sent to analysis.
func focusAnalysisHint(hint, scope string) string {
	const limit = 8000
	if utf8.RuneCountInString(hint) <= limit {
		return hint
	}
	_, route, found := strings.Cut(scope, " ")
	if found && strings.HasPrefix(route, "/") {
		// Preserve the introduction and then prefer the passage that names the selected route.
		if at := strings.Index(hint, route); at > 0 {
			prefix := []rune(hint[:at])
			focus := prefix[max(0, len(prefix)-500):]
			tail := []rune(hint[at:])
			return string(prefix[:min(1200, len(prefix))]) + "\n…\n" + string(focus) + string(tail[:min(len(tail), limit-1204-len(focus))])
		}
	}
	return string([]rune(hint)[:limit])
}

func scopedCodeIndexWithHint(index, scope, hint string) string {
	if hint == "" || scope != "" {
		return scopedCodeIndex(index, scope)
	}
	focused := scopedCodeIndex(index, hint)
	if focused == "" {
		return scopedCodeIndex(index, scope)
	}
	return focused
}

var discoveryTitleMarker = regexp.MustCompile(`(?i)^(?:عنوان(?:\s+(?:مستند|بیزنس|یوزکیس|مورد کاربرد))?|(?:document|business|use case)\s+title|title)\s*[:：]\s*(.+)$`)
var persianDiscoveryTitle = regexp.MustCompile(`^(?:مدیریت|نمایش|مشاهده|ثبت|ایجاد|ویرایش|جست‌وجو|جستجو|درخواست|افزودن|حذف|تمدید)\s+[^.!؟]{3,110}$`)

func discoveryDocumentHeading(styled, text string) string {
	if styled != "" {
		return styled
	}
	for i, line := range strings.Split(text, "\n") {
		if i > 30 {
			break
		}
		line = strings.TrimSpace(line)
		if match := discoveryTitleMarker.FindStringSubmatch(line); len(match) == 2 {
			return strings.TrimSpace(match[1])
		}
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
		if i < 10 && persianDiscoveryTitle.MatchString(line) {
			return line
		}
	}
	return ""
}

func (a *App) freshSwaggerAvailabilityLocked(e SwaggerMonitorEvent) bool {
	for _, source := range a.store.state.SwaggerMonitorSources {
		if source.ID != e.SourceID || source.TeamID != e.TeamID {
			continue
		}
		checked, err := time.Parse(time.RFC3339Nano, source.LastChecked)
		pending := a.swaggerLoginProbes[source.ID]
		return source.Enabled && !source.Archived && err == nil && !checked.Before(pending) &&
			(e.Kind == swaggerUnavailableEvent) == source.Unavailable
	}
	return false
}

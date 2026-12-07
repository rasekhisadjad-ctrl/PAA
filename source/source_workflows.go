package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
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
	if parts := strings.Split(hint, hintSectionBreak); len(parts) > 1 {
		each := (limit - 2*(len(parts)-1)) / len(parts)
		for i, part := range parts {
			parts[i] = focusHintPart(part, scope, each)
		}
		return strings.Join(parts, "\n\n")
	}
	return focusHintPart(hint, scope, limit)
}

const hintSectionBreak = "\n\x1e\n"

func focusHintPart(hint, scope string, limit int) string {
	if utf8.RuneCountInString(hint) <= limit {
		return hint
	}
	_, route, found := strings.Cut(scope, " ")
	if found && strings.HasPrefix(route, "/") {
		// Preserve the introduction and then prefer the passage that names the selected route.
		if at := strings.Index(hint, route); at > 0 && limit > 1800 {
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

// A GitHub page URL can select a branch, a directory or a tracked file.
func githubRepositorySelection(input, branch string) (repo, ref, subpath string, err error) {
	repo, err = canonicalGitHubRepository(input)
	if err == nil {
		return repo, branch, "", nil
	}
	link, err := url.Parse(strings.TrimSpace(input))
	invalid := errors.New("لینک مخزن، شاخه، پوشه یا فایل کد در GitHub معتبر نیست.")
	if err != nil || link.Scheme != "https" || link.User != nil {
		return "", "", "", invalid
	}
	parts := strings.Split(strings.Trim(link.EscapedPath(), "/"), "/")
	if strings.EqualFold(link.Host, "raw.githubusercontent.com") && len(parts) >= 4 {
		start := 2
		if len(parts) >= 6 && parts[2] == "refs" && (parts[3] == "heads" || parts[3] == "tags") {
			start = 4
		}
		parts = append(append(append([]string{}, parts[:2]...), "blob"), parts[start:]...)
	} else if !strings.EqualFold(link.Host, "github.com") {
		return "", "", "", invalid
	}
	if len(parts) < 4 || (parts[2] != "tree" && parts[2] != "blob") {
		return "", "", "", invalid
	}
	repo, err = canonicalGitHubRepository(parts[0] + "/" + parts[1])
	if err != nil {
		return "", "", "", invalid
	}
	for i := 3; i < len(parts); i++ {
		parts[i], err = url.PathUnescape(parts[i])
		if err != nil || !validCodePath(parts[i]) {
			return "", "", "", invalid
		}
	}
	ref = parts[3]
	subpath = strings.Join(parts[4:], "/")
	if branch != "" {
		if strings.Join(parts[3:], "/") == branch {
			return repo, branch, "", nil
		}
		var ok bool
		subpath, ok = strings.CutPrefix(strings.Join(parts[3:], "/"), branch+"/")
		if !ok {
			return "", "", "", errors.New(githubZIPRefError)
		}
		ref = branch
	}
	if strings.HasPrefix(ref, "-") || ref == "." || subpath == "." || (parts[2] == "blob" && subpath == "") {
		return "", "", "", invalid
	}
	return repo, ref, subpath, nil
}

func (a *App) uploadCombinedHint(w http.ResponseWriter, r *http.Request, u *User) {
	id, ok := a.codeImportBusiness(r, u)
	if !ok {
		jsonError(w, 403, "Access denied")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 65<<20)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		jsonError(w, 400, "دریافت سرنخ و پیوست‌ها کامل نشد.")
		return
	}
	defer r.MultipartForm.RemoveAll()
	text := strings.TrimSpace(r.FormValue("hint"))
	files := r.MultipartForm.File["file"]
	if utf8.RuneCountInString(text) > 8000 || len(files) > 8 || (text == "" && len(files) == 0) {
		jsonError(w, 422, "متن سرنخ تا ۸٬۰۰۰ نویسه و حداکثر ۸ پیوست پذیرفته می‌شود.")
		return
	}
	var sections []string
	if text != "" {
		sections = append(sections, text)
	}
	for _, file := range files {
		extracted, err := readHintAttachment(file)
		if err != nil {
			jsonError(w, 422, analysisHintMessage(err, r.FormValue("hint_language") == "en"))
			return
		}
		sections = append(sections, filepath.Base(file.Filename)+"\n"+extracted)
	}
	name := "Analysis hint"
	if len(files) > 0 {
		name = filepath.Base(files[0].Filename)
	}
	if len(files) > 1 {
		name = fmt.Sprintf("%s + %d", name, len(files)-1)
	}
	a.saveImportedEvidence(w, u, id, "ANALYSIS_HINT", name, strings.Join(sections, hintSectionBreak))
}

func readHintAttachment(part *multipart.FileHeader) (string, error) {
	file, err := part.Open()
	if err != nil {
		return "", err
	}
	defer file.Close()
	// Retain the source extension so document extractors select the correct reader.
	local, err := os.CreateTemp("", "paa-hint-*"+filepath.Ext(part.Filename))
	if err != nil {
		return "", err
	}
	defer os.Remove(local.Name())
	size, err := io.Copy(local, io.LimitReader(file, 8<<20+1))
	closeErr := local.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if size > 8<<20 {
		return "", analysisHintInputError{"حجم هر پیوست حداکثر ۸ مگابایت است.", "Each attachment can be at most 8 MB."}
	}
	if err := normalizeAnalysisHint(local.Name(), part.Filename); err != nil {
		return "", err
	}
	data, err := os.ReadFile(local.Name())
	return string(data), err
}

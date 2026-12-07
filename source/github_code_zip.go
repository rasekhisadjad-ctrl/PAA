package main

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

const githubCodeZIPLimit = 64 << 20

type githubCodeZIP struct {
	repo string
	ref  string
	file string
}

type githubZIPProblem struct {
	status  int
	message string
}

const (
	githubZIPLinkError         = "لینک فایل ZIP را از صفحهٔ همان فایل در GitHub کپی کنید."
	githubZIPRefError          = "شاخهٔ واردشده با مسیر فایل در لینک GitHub مطابقت ندارد."
	githubZIPTokenError        = "GitHub توکن را نپذیرفت. برای مخزن خصوصی، اعتبار توکن و مجوز خواندن را بررسی کنید."
	githubZIPPublicAccessError = "درخواست بدون توکن برای خواندن فایل ZIP رد شد. اگر مخزن عمومی است، دسترسی میزبان سامانه به GitHub را بررسی کنید."
	githubZIPAccessError       = "GitHub اجازهٔ خواندن فایل ZIP را نداد. دسترسی به مخزن و مجوز خواندن توکن را بررسی کنید."
	githubZIPMissing           = "فایل ZIP در شاخهٔ انتخاب‌شده پیدا نشد. مسیر فایل و دسترسی به مخزن را بررسی کنید."
	githubZIPRate              = "سقف درخواست‌های GitHub پر شده است. کمی بعد دوباره تلاش کنید."
	githubZIPConnection        = "دریافت فایل ZIP از GitHub کامل نشد. اتصال میزبان سامانه به GitHub را بررسی کنید."
	githubZIPTooLarge          = "حجم فایل ZIP در GitHub بیش از ۶۴ مگابایت است. فایل کوچک‌تری انتخاب کنید."
	githubZIPInvalid           = "فایل دریافت‌شده ZIP معتبر نیست. فایل فشردهٔ سورس را در GitHub بررسی کنید."
	githubZIPNoCode            = "در فایل ZIP کد قابل پردازش برای تحلیل پیدا نشد. بستهٔ سورس پروژه را انتخاب کنید."
	githubZIPIndexLimit        = "محتوای فایل ZIP برای تحلیل بزرگ است. بستهٔ کوچک‌تری از ماژول موردنظر انتخاب کنید."
	githubZIPStorage           = "سامانه نتوانست فایل ZIP دریافتی را در فضای موقت ذخیره کند."
)

func parseGitHubCodeZIP(input, branch string) (githubCodeZIP, bool, error) {
	link, err := url.Parse(strings.TrimSpace(input))
	if err != nil {
		return githubCodeZIP{}, false, nil
	}
	parts := strings.Split(strings.TrimPrefix(link.EscapedPath(), "/"), "/")
	if len(parts) < 3 || parts[2] != "blob" {
		return githubCodeZIP{}, false, nil
	}
	invalid := errors.New(githubZIPLinkError)
	if link.Scheme != "https" || !strings.EqualFold(link.Host, "github.com") || link.User != nil ||
		link.Fragment != "" || (link.RawQuery != "" && link.RawQuery != "raw=true" && link.RawQuery != "raw=1") || len(parts) < 5 {
		return githubCodeZIP{}, true, invalid
	}
	repo := parts[0] + "/" + parts[1]
	if !githubRepositoryName.MatchString(repo) {
		return githubCodeZIP{}, true, invalid
	}
	refAndPath := parts[3:]
	for i, part := range refAndPath {
		refAndPath[i], err = url.PathUnescape(part)
		if err != nil || strings.ContainsRune(refAndPath[i], '\\') || strings.IndexFunc(refAndPath[i], unicode.IsControl) >= 0 {
			return githubCodeZIP{}, true, invalid
		}
	}

	ref := refAndPath[0]
	file := strings.Join(refAndPath[1:], "/")
	if branch != "" {
		var found bool
		file, found = strings.CutPrefix(strings.Join(refAndPath, "/"), branch+"/")
		if !found {
			return githubCodeZIP{}, true, errors.New(githubZIPRefError)
		}
		ref = branch
	}
	if !fs.ValidPath(ref) || ref == "." || strings.HasPrefix(ref, "-") || !fs.ValidPath(file) ||
		!strings.EqualFold(path.Ext(file), ".zip") {
		return githubCodeZIP{}, true, invalid
	}
	return githubCodeZIP{repo: repo, ref: ref, file: file}, true, nil
}

func githubCodeZIPClient(transport http.RoundTripper) *http.Client {
	return &http.Client{
		Transport: transport,
		Timeout:   time.Minute,
		CheckRedirect: func(req *http.Request, previous []*http.Request) error {
			if len(previous) != 1 || req.URL.Scheme != "https" || req.URL.Host != "raw.githubusercontent.com" || req.URL.User != nil {
				return http.ErrUseLastResponse
			}
			req.Header.Del("Authorization")
			return nil
		},
	}
}

func readGitHubCodeZIP(ctx context.Context, client *http.Client, target githubCodeZIP, token, dir string) (string, githubZIPProblem) {
	if strings.IndexFunc(token, unicode.IsSpace) >= 0 || strings.IndexFunc(token, unicode.IsControl) >= 0 {
		return "", githubZIPProblem{400, githubZIPTokenError}
	}
	response, err := githubCodeZIPResponse(ctx, client, target, token)
	if err != nil {
		return "", githubZIPProblem{502, githubZIPConnection}
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == 401:
		return "", githubZIPProblem{422, githubZIPTokenError}
	case response.StatusCode == 429 || (response.StatusCode == 403 && (response.Header.Get("X-RateLimit-Remaining") == "0" || response.Header.Get("Retry-After") != "")):
		return "", githubZIPProblem{429, githubZIPRate}
	case response.StatusCode == 403 && token == "":
		return "", githubZIPProblem{422, githubZIPPublicAccessError}
	case response.StatusCode == 403:
		return "", githubZIPProblem{422, githubZIPAccessError}
	case response.StatusCode == 404:
		return "", githubZIPProblem{422, githubZIPMissing}
	case response.StatusCode == 413 || response.ContentLength > githubCodeZIPLimit:
		return "", githubZIPProblem{413, githubZIPTooLarge}
	case response.StatusCode != 200:
		return "", githubZIPProblem{502, githubZIPConnection}
	}
	archive := filepath.Join(dir, "source.zip")
	file, err := os.OpenFile(archive, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", githubZIPProblem{500, githubZIPStorage}
	}
	size, err := io.Copy(file, io.LimitReader(response.Body, githubCodeZIPLimit+1))
	closeErr := file.Close()
	if err != nil {
		var pathErr *os.PathError
		if errors.As(err, &pathErr) {
			return "", githubZIPProblem{500, githubZIPStorage}
		}
		return "", githubZIPProblem{502, githubZIPConnection}
	}
	if closeErr != nil {
		return "", githubZIPProblem{500, githubZIPStorage}
	}
	if size > githubCodeZIPLimit {
		return "", githubZIPProblem{413, githubZIPTooLarge}
	}

	index, err := collectCodeIndex(archive)
	switch {
	case errors.Is(err, errCodeIndexEmpty):
		return "", githubZIPProblem{422, githubZIPNoCode}
	case errors.Is(err, errCodeIndexLimit):
		return "", githubZIPProblem{422, githubZIPIndexLimit}
	case err != nil:
		return "", githubZIPProblem{422, githubZIPInvalid}
	default:
		return index, githubZIPProblem{}
	}
}

func githubCodeZIPResponse(ctx context.Context, client *http.Client, target githubCodeZIP, token string) (*http.Response, error) {
	if token == "" && !strings.Contains(target.ref, "/") {
		raw := url.URL{Scheme: "https", Host: "raw.githubusercontent.com", Path: "/" + target.repo + "/" + target.ref + "/" + target.file}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, raw.String(), nil)
		if err != nil {
			return nil, err
		}
		request.Header.Set("Accept", "application/octet-stream")
		// Avoid guessing how the raw endpoint would split a ref that contains a slash.
		return client.Do(request)
	}

	endpoint := url.URL{
		Scheme: "https", Host: "api.github.com",
		Path:     "/repos/" + target.repo + "/contents/" + target.file,
		RawQuery: url.Values{"ref": {target.ref}}.Encode(),
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/vnd.github.raw+json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	return client.Do(request)
}

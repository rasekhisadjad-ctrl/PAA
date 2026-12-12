package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

const githubCodeZIPLimit = 100 << 20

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
	githubZIPLinkError         = "لینک بستهٔ کد را از صفحهٔ همان فایل در GitHub کپی کنید."
	githubZIPRefError          = "شاخهٔ واردشده با مسیر فایل در لینک GitHub مطابقت ندارد."
	githubZIPTokenError        = "GitHub توکن را نپذیرفت. برای مخزن خصوصی، اعتبار توکن و مجوز خواندن را بررسی کنید."
	githubZIPPublicAccessError = "درخواست بدون توکن برای خواندن فایل منبع رد شد. اگر مخزن عمومی است، دسترسی میزبان سامانه به GitHub را بررسی کنید."
	githubZIPAccessError       = "GitHub اجازهٔ خواندن فایل منبع را نداد. دسترسی به مخزن و مجوز خواندن توکن را بررسی کنید."
	githubZIPMissing           = "فایل منبع در شاخهٔ انتخاب‌شده پیدا نشد. مسیر فایل و دسترسی به مخزن را بررسی کنید."
	githubZIPRate              = "سقف درخواست‌های GitHub پر شده است. کمی بعد دوباره تلاش کنید."
	githubZIPConnection        = "دریافت فایل منبع از GitHub کامل نشد. اتصال میزبان سامانه به GitHub را بررسی کنید."
	githubZIPTooLarge          = "حجم فایل منبع در GitHub بیش از ۱۰۰ مگابایت است. فایل کوچک‌تری انتخاب کنید."
	githubZIPInvalid           = "فایل دریافت‌شده بستهٔ فشردهٔ معتبر نیست. فایل فشردهٔ سورس را در GitHub بررسی کنید."
	githubZIPNoCode            = "در فایل منبع کد قابل پردازش برای تحلیل پیدا نشد. بستهٔ سورس پروژه را انتخاب کنید."
	githubZIPIndexLimit        = "محتوای فایل منبع برای تحلیل بزرگ است. بستهٔ کوچک‌تری از ماژول موردنظر انتخاب کنید."
	githubZIPStorage           = "سامانه نتوانست فایل منبع دریافتی را در فضای موقت ذخیره کند."
)

func parseGitHubCodeZIP(input, branch string) (githubCodeZIP, bool, error) {
	link, err := url.Parse(strings.TrimSpace(input))
	if err != nil {
		return githubCodeZIP{}, false, nil
	}
	parts := strings.Split(strings.Trim(link.Path, "/"), "/")
	if codeArchiveFormat(link.Path) == "" || !((len(parts) > 2 && parts[2] == "blob") || strings.EqualFold(link.Host, "raw.githubusercontent.com")) {
		return githubCodeZIP{}, false, nil
	}
	if link.Fragment != "" || (link.RawQuery != "" && link.RawQuery != "raw=true" && link.RawQuery != "raw=1") {
		return githubCodeZIP{}, true, errors.New(githubZIPLinkError)
	}
	repo, ref, file, err := githubRepositorySelection(input, branch)
	return githubCodeZIP{repo: repo, ref: ref, file: file}, true, err
}

func githubCodeZIPClient(transport http.RoundTripper) *http.Client {
	if transport == nil {
		if base, ok := http.DefaultTransport.(*http.Transport); ok {
			bounded := base.Clone()
			bounded.ResponseHeaderTimeout = 30 * time.Second
			bounded.DisableKeepAlives = true
			transport = bounded
		}
	}
	return &http.Client{
		Transport: transport,
		Timeout:   2 * time.Minute,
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

	name := target.file
	if name == "" {
		name = "source.zip"
	}
	index, err := indexSourceAsset(ctx, archive, name)
	if target.file == "" && errors.Is(err, errCodeIndexEmpty) {
		index, err = indexSinglePackagedSource(ctx, archive)
	}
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
	if target.file == "" {
		// This branch handles public snapshots only; tokens never reach redirects.
		if token != "" {
			return nil, errors.New(githubZIPTokenError)
		}
		public := *client
		public.CheckRedirect = func(req *http.Request, previous []*http.Request) error {
			if len(previous) != 1 || req.URL.Scheme != "https" || req.URL.Host != "codeload.github.com" || req.URL.User != nil {
				return http.ErrUseLastResponse
			}
			req.Header.Del("Authorization")
			return nil
		}
		endpoint := url.URL{Scheme: "https", Host: "api.github.com", Path: "/repos/" + target.repo + "/zipball/" + target.ref}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
		if err != nil {
			return nil, err
		}
		request.Header.Set("Accept", "application/vnd.github+json")
		response, err := public.Do(request)
		if err == nil && response.StatusCode != 403 && response.StatusCode != 404 && response.StatusCode < 500 {
			return response, nil
		}
		if response != nil {
			response.Body.Close()
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// Some managed networks deny API archives but allow direct downloads.
		endpoint = url.URL{Scheme: "https", Host: "codeload.github.com", Path: "/" + target.repo + "/zip/" + target.ref}
		request, err = http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
		if err != nil {
			return nil, err
		}
		return public.Do(request)
	}
	if token == "" && !strings.Contains(target.ref, "/") {
		raw := url.URL{Scheme: "https", Host: "raw.githubusercontent.com", Path: "/" + target.repo + "/" + target.ref + "/" + target.file}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, raw.String(), nil)
		if err != nil {
			return nil, err
		}
		request.Header.Set("Accept", "application/octet-stream")
		response, err := client.Do(request)
		if err == nil && response.StatusCode != 403 && response.StatusCode != 404 && response.StatusCode < 500 {
			return response, nil
		}
		if response != nil {
			response.Body.Close()
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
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

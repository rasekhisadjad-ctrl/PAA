package main

import (
	"regexp"
	"strings"
	"unicode"
)

// A PDF export often repeats URLs in examples and response payloads. Treat only
// explicit operation rows as the authoritative operation registry. This is a
// deliberately conservative detector: fallback parsing still handles plain
// documents without a structured API header.
var primaryOperationRow = regexp.MustCompile(`(?i)^\s*(GET|POST|PUT|PATCH|DELETE)\s+\}?\s*(/[A-Za-z0-9_{}./-]+)(.*)$`)
var sectionHeadingSuffix = regexp.MustCompile(`(?:^|\s)[0-9۰-۹]{1,3}\.[0-9۰-۹]{1,3}(?:\.[0-9۰-۹]{1,3})?\s*$`)
var sectionHeadingPrefix = regexp.MustCompile(`^[0-9۰-۹]{1,3}\.[0-9۰-۹]{1,3}(?:\.[0-9۰-۹]{1,3})?\s+`)
var lostEndParameterBrace = regexp.MustCompile(`/\{([A-Za-z][A-Za-z0-9_]*)$`)

func removePDFDirectionControls(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\u200e', '\u200f', '\u200b', '\u061c', '\ufeff', '\u202a', '\u202b', '\u202c', '\u202d', '\u202e', '\u2066', '\u2067', '\u2068', '\u2069':
			return -1
		}
		if unicode.IsControl(r) && r != '\t' {
			return -1
		}
		return r
	}, s)
}
func primaryOperationTitle(lines []string, current int) string {
	start := current - 14
	if start < 0 {
		start = 0
	}
	for j := current - 1; j >= start; j-- {
		title := strings.TrimSpace(removePDFDirectionControls(lines[j]))
		if title == "" || strings.Contains(title, "/api/") || strings.Contains(title, "/CMS/") {
			continue
		}
		if strings.Contains(title, "نمونه درخواست") || strings.Contains(title, "نمونه فراخوانی") || strings.Contains(title, "نمونه پاسخ") {
			continue
		}
		if !sectionHeadingSuffix.MatchString(title) && !sectionHeadingPrefix.MatchString(title) {
			continue
		}
		title = strings.TrimSpace(sectionHeadingSuffix.ReplaceAllString(title, ""))
		title = strings.TrimSpace(sectionHeadingPrefix.ReplaceAllString(title, ""))
		title = strings.Trim(title, " -:؛.\t")
		if title == "" {
			continue
		}
		// Avoid capturing a spurious subsection of prose as a business title.
		if len([]rune(title)) > 85 {
			continue
		}
		return title
	}
	return ""
}
func canonicalDocumentRoute(path string) string {
	path = strings.TrimSpace(path)
	path = strings.TrimPrefix(path, "}") // RTL PDF text frequently moves closing braces left
	path = strings.TrimRight(path, ".,;:)]")
	// Some PDF encoders move the *closing* brace before the route ("} /.../{id").
	if lostEndParameterBrace.MatchString(path) {
		path = lostEndParameterBrace.ReplaceAllString(path, `/{$1}`)
	}
	return path
}
func detectPrimaryAPIOperations(text string) []Endpoint {
	lines := strings.Split(text, "\n")
	out := make([]Endpoint, 0, 32)
	seen := make(map[string]bool)
	for i, raw := range lines {
		line := strings.TrimSpace(removePDFDirectionControls(raw))
		m := primaryOperationRow.FindStringSubmatch(line)
		if len(m) == 0 {
			continue
		}
		// The explicit authentication cell distinguishes an API definition
		// from a sample call (which may contain a UUID or concrete numeric ID).
		suffix := strings.ToLower(m[3])
		if !strings.Contains(suffix, "bearer token") && !strings.Contains(suffix, "bearer auth") && !strings.Contains(suffix, "authorization") {
			continue
		}
		method := strings.ToUpper(m[1])
		route := canonicalDocumentRoute(m[2])
		if route == "" || !strings.HasPrefix(route, "/") {
			continue
		}
		key := serviceKey(method, route)
		if seen[key] {
			continue
		}
		seen[key] = true
		title := primaryOperationTitle(lines, i)
		if title == "" {
			title = method + " " + route
		}
		out = append(out, Endpoint{Method: method, Path: route, BusinessName: title})
	}
	return out
}

package main

import (
	"regexp"
	"strings"
)

var numberedWordOperationTitle = regexp.MustCompile(`^\s*[0-9۰-۹]+(?:\.[0-9۰-۹]+)+\s+`)

// Only a header containing HTTP method, relative route AND the actual
// authentication cell defines an operation. Example invocations lack that cell.
// Heading2 is the Persian operation name; Heading1 is merely its group.
func detectDOCXPrimaryOperations(path string) ([]Endpoint, error) {
	blocks, err := readDOCXBlocks(path)
	if err != nil {
		return nil, err
	}
	out := []Endpoint{}
	seen := map[string]bool{}
	title := ""
	isSample := false
	for _, b := range blocks {
		if b.Cells == nil {
			style := strings.ToLower(b.ParagraphStyle)
			if strings.Contains(style, "heading2") || strings.Contains(style, "heading 2") || strings.Contains(style, "dtheading2") || strings.Contains(style, "heading3") || strings.Contains(style, "heading 3") || strings.Contains(style, "dtheading3") {
				title = sourceClean(numberedWordOperationTitle.ReplaceAllString(sourceClean(b.Text), ""))
				isSample = strings.Contains(title, "نمونه درخواست") || strings.Contains(title, "نمونه فراخوانی") || strings.Contains(title, "نمونه پاسخ")
			}
			continue
		}
		if isSample || len(b.Cells) < 3 {
			continue
		}
		method := strings.ToUpper(strings.TrimSpace(b.Cells[0]))
		switch method {
		case "GET", "POST", "PUT", "PATCH", "DELETE":
		default:
			continue
		}
		auth := strings.ToLower(strings.Join(b.Cells[2:], " "))
		if !strings.Contains(auth, "bearer") && !strings.Contains(auth, "authorization") {
			continue
		}
		route := canonicalDocumentRoute(sourceClean(b.Cells[1]))
		if !strings.HasPrefix(route, "/") {
			continue
		}
		key := serviceKey(method, route)
		if seen[key] {
			continue
		}
		seen[key] = true
		name := strings.TrimSpace(title)
		if strings.Contains(name, "نمونه") {
			name = ""
		}
		out = append(out, Endpoint{Method: method, Path: route, BusinessName: name})
	}
	return out, nil
}

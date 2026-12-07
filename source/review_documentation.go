package main

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var inputOutputVisibility = regexp.MustCompile(`نمایش\s+در\s+خروجی`)
var numberedServiceLink = regexp.MustCompile(`(["(])([0-9]+)-service\.(html|md)(["\)])`)

func documentedInputFields(svc map[string]any) []any {
	fields := publishedRequestFields(svc)
	index := map[string]int{}
	var out []any
	for _, row := range fields {
		f := anyMap(row)
		name, rank := paginationDisplayField(svc, f)
		if name == "" {
			out = append(out, row)
			continue
		}
		copy := make(map[string]any, len(f)+1)
		for k, v := range f {
			copy[k] = v
		}
		copy["analysisFieldName"] = name
		if prior, ok := index[name]; ok {
			_, oldRank := paginationDisplayField(svc, anyMap(out[prior]))
			if rank > oldRank {
				out[prior] = copy
			}
			continue
		}
		index[name] = len(out)
		out = append(out, copy)
	}
	return out
}

func paginationDisplayField(svc, field map[string]any) (string, int) {
	name := strings.ToLower(pstr(field, "technicalName"))
	if strings.Contains(name, ".") || strings.Contains(name, "[]") {
		return "", 0
	}
	switch name {
	case "pagenumber":
		return "pageNumber", 5
	case "pagesize":
		return "pageSize", 5
	}
	paired := false
	dedicatedSize := false
	for _, raw := range asSlice(svc["requestFields"]) {
		n := strings.ToLower(pstr(anyMap(raw), "technicalName"))
		if n == "maxrow" || n == "pagesize" || n == "size" {
			dedicatedSize = true
		}
		switch name {
		case "page", "pageno":
			if n == "size" || n == "pagesize" || n == "maxrow" || n == "maxresult" {
				paired = true
			}
		case "size", "maxrow", "maxresult":
			if n == "page" || n == "pagenumber" || n == "pageno" {
				paired = true
			}
		}
	}
	if !paired {
		if existing := strings.ToLower(pstr(field, "analysisFieldName")); existing == "pagenumber" {
			return "pageNumber", 1
		} else if existing == "pagesize" {
			return "pageSize", 1
		}
		return "", 0
	}
	switch name {
	case "page", "pageno":
		return "pageNumber", 3
	case "size", "maxrow":
		return "pageSize", 3
	case "maxresult":
		if !dedicatedSize {
			return "pageSize", 2
		}
	}
	return "", 0
}

type branchDocumentReference struct {
	title string
	index int
}

func inputBranchDocument(a, svc, field map[string]any) branchDocumentReference {
	n := strings.ToLower(pstr(field, "technicalName"))
	if p := strings.LastIndexByte(n, '.'); p >= 0 {
		n = n[p+1:]
	}
	label := strings.TrimSpace(pstr(field, "businessLabel"))
	if n != "branch" && n != "branchid" && n != "branchcode" && n != "branchname" && label != "شعبه" {
		return branchDocumentReference{}
	}
	ref := pstr(svc, "serviceId")
	if ref == "" {
		return branchDocumentReference{}
	}
	services := asSlice(a["services"])
	var explicit branchDocumentReference
	for _, raw := range asSlice(a["dependencies"]) {
		d := anyMap(raw)
		to := anyMap(d["to"])
		from := anyMap(d["from"])
		if pstr(d, "type") != "LOOKUP_VALUES" || pstr(to, "serviceRef") != ref {
			continue
		}
		f := pstr(to, "fieldRef")
		if !strings.EqualFold(f, pstr(field, "technicalName")) && !strings.EqualFold(f, n) {
			continue
		}
		for i, raw := range services {
			candidate := anyMap(raw)
			id := pstr(candidate, "serviceId")
			if id != ref && id != "" && id == pstr(from, "serviceRef") {
				if explicit.index != 0 && explicit.index != i+1 {
					return branchDocumentReference{}
				}
				explicit = branchDocumentReference{pstr(candidate, "businessName", "technicalName"), i + 1}
			}
		}
	}
	if explicit.index > 0 {
		return explicit
	}
	var found branchDocumentReference
	for i, raw := range services {
		s := anyMap(raw)
		if id := pstr(s, "serviceId"); id == "" || id == ref {
			continue
		}
		c := anyMap(s["effectiveContract"])
		if !strings.EqualFold(pstr(c, "method"), "GET") {
			continue
		}
		title := pstr(s, "businessName", "technicalName")
		compact := strings.NewReplacer(" ", "", "‌", "").Replace(title)
		path := strings.ToLower(strings.TrimRight(pstr(c, "endpoint"), "/"))
		lookupTitle := strings.Contains(compact, "فهرستشعبه") || strings.Contains(compact, "لیستشعبه") || strings.Contains(compact, "جستجویشعبه") || strings.Contains(compact, "جستوجویشعبه")
		if !lookupTitle && !strings.HasSuffix(path, "/branches") && !strings.HasSuffix(path, "/branches/search") {
			continue
		}
		if found.index != 0 {
			return branchDocumentReference{}
		}
		found = branchDocumentReference{title, i + 1}
	}
	return found
}

func inputFieldExplanation(a, svc, f map[string]any) string {
	text := inputOutputVisibility.ReplaceAllString(reportFieldExplanation(a, f, svc), "نمایش در رابط کاربری")
	for _, raw := range asSlice(a["uiFields"]) {
		ui := anyMap(raw)
		if pstr(ui, "serviceRef", "serviceId") == pstr(svc, "serviceId") && strings.EqualFold(pstr(ui, "technicalName"), pstr(f, "technicalName")) && asBool(ui["visible"]) && !strings.Contains(text, "نمایش در رابط کاربری") {
			text = joinInputExplanation(text, "نمایش در رابط کاربری")
			break
		}
	}
	for _, line := range fieldConfigDescription(f) {
		text = joinInputExplanation(text, line)
	}
	return text
}

func joinInputExplanation(first, second string) string {
	if first == "" {
		return second
	}
	return first + "\n" + second
}

func linkedBranchDescription(description, service string) string {
	return joinInputExplanation(description, "مقادیر این فیلد از "+service+" خوانده می‌شود.")
}

func numberedServiceFilename(i int, ext string) string { return fmt.Sprintf("%02d-service.%s", i, ext) }

func rewriteServiceDocumentLinks(text string, services []any, query string) string {
	return numberedServiceLink.ReplaceAllStringFunc(text, func(raw string) string {
		m := numberedServiceLink.FindStringSubmatch(raw)
		var i int
		if n, _ := fmt.Sscanf(m[2], "%d", &i); n != 1 || i < 1 || i > len(services) {
			return raw
		}
		if query != "" {
			return m[1] + numberedServiceFilename(i, m[3]) + "?" + htmlEscape(query) + m[4]
		}
		name := url.PathEscape(analysisServiceFilename(services, i) + "." + m[3])
		name = strings.NewReplacer("(", "%28", ")", "%29").Replace(name)
		return m[1] + name + m[4]
	})
}

var documentationInputHeaders = []string{"ردیف", "نام فارسی", "معادل لاتین", "اجباری / اختیاری", "مقادیر", "نوع", "توضیحات"}

func confInputTableHTML(a, svc map[string]any) string {
	fields := documentedInputFields(svc)
	return confTableCellsHTML(documentationInputHeaders, docInputRows(a, svc), func(i, j int, value string) string {
		if j != 6 {
			return confCell(value)
		}
		escaped := htmlFieldRules(value)
		link := inputBranchDocument(a, svc, anyMap(fields[i]))
		if link.index == 0 || link.title == "" {
			return escaped
		}
		anchor := `<a class="service-document-link" href="` + numberedServiceFilename(link.index, "html") + `">` + confCell(link.title) + `</a>`
		return escaped + htmlFieldNote(linkedBranchDescription("", anchor))
	})
}

func confInputTableDOCX(a, svc map[string]any) string {
	rows := docInputRows(a, svc)
	fields := documentedInputFields(svc)
	services := asSlice(a["services"])
	html := docxTable(documentationInputHeaders, rows)
	// Word's HYPERLINK field points to the separate named service document.
	// In an extracted document bundle the relative target is in the same folder.
	from := 0
	for i := range rows {
		row := docxTR(rows[i], false)
		pos := strings.Index(html[from:], row)
		if pos < 0 {
			continue
		}
		start := from + pos
		link := inputBranchDocument(a, svc, anyMap(fields[i]))
		if link.index == 0 || link.title == "" {
			from = start + len(row)
			continue
		}
		marker := strings.LastIndex(row, `</w:p></w:tc>`)
		target := analysisServiceFilename(services, link.index) + ".html"
		label := xmlEsc(link.title)
		run := func(text string) string {
			return `<w:r><w:rPr><w:rtl/></w:rPr><w:t xml:space="preserve">` + text + `</w:t></w:r>`
		}
		lineBreak := ""
		if rows[i][6] != "" {
			lineBreak = "<w:r><w:br/></w:r>"
		}
		add := lineBreak + run("مقادیر این فیلد از ") + `<w:fldSimple w:instr="` + xmlEsc(`HYPERLINK "`+target+`"`) + `"><w:r><w:rPr><w:rStyle w:val="Hyperlink"/><w:rtl/><w:u w:val="single"/></w:rPr><w:t>` + label + `</w:t></w:r></w:fldSimple>` + run(" خوانده می‌شود.")
		html = html[:start+marker] + add + html[start+marker:]
		from = start + len(row) + len(add)
	}
	return html
}

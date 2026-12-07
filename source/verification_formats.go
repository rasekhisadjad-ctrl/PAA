package main

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
)

func (d verificationDocument) html(style string, preview bool, from, to int) string {
	loc := d.en.pick
	var b strings.Builder
	fg, accent, panel, line, bg := "#122541", "#1c55a0", "#edf4fe", "#cad8e7", "#f7fbff"
	if style == "dotin" {
		fg, accent, panel, line, bg = "#0d2f22", "#006839", "#edf7f1", "#bcd7c8", "#f7fcf8"
	}
	fmt.Fprintf(&b, `<!doctype html><html lang="%s" dir="%s"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title><style>%s:root{--ink:%s;--accent:%s;--panel:%s;--line:%s;--paper:%s}`, loc("fa", "en"), loc("rtl", "ltr"), html.EscapeString(d.title), embeddedReportFont(), fg, accent, panel, line, bg)
	b.WriteString(`*{box-sizing:border-box}body{margin:0;background:var(--paper);color:var(--ink);font:14px/1.65 Vazirmatn,Tahoma,sans-serif;scrollbar-color:var(--accent) var(--panel)}main{max-width:1450px;margin:auto;padding:28px}h1,h2{color:var(--accent);line-height:1.45;text-align:start}header{border-block-end:3px solid var(--accent);margin-bottom:20px}p{white-space:pre-line;overflow-wrap:anywhere}section{margin-block:14px}a{color:var(--accent);text-underline-offset:.2em}a:focus-visible{outline:2px solid currentColor}.table-wrap{overflow:auto}table{width:100%;border-collapse:collapse;table-layout:fixed}td,th{padding:.68rem;border:1px solid var(--line);text-align:center;vertical-align:middle;overflow-wrap:anywhere}th{background:var(--panel)}tr:nth-child(even){background:var(--panel)}article{border:1px solid var(--line);padding:.5rem 1rem;margin-block:12px}tr:target,article:target,[data-trace-target]{outline:2px solid var(--accent);outline-offset:-2px}:target{scroll-margin-block:14px}@page{size:A4 landscape;margin:12mm}@media print{body{background:white}main{max-width:none;padding:0}.table-wrap{overflow:visible}thead{display:table-header-group}tr{break-inside:avoid}h2{break-after:avoid}}@media(max-width:680px){main{padding:12px}.table-wrap table{min-width:650px}}`)
	if preview {
		b.WriteString(`body{background:var(--panel)}`)
	}
	b.WriteString("</style></head><body><main><header><h1>" + html.EscapeString(d.title) + "</h1><p>" + html.EscapeString(d.subject) + "</p></header>")
	snapshot := to > 0
	var imageNotes map[string]verificationSection
	if snapshot {
		imageNotes = make(map[string]verificationSection, len(d.notes))
		for _, note := range d.notes {
			imageNotes[note.id] = note
		}
	}
	if !snapshot {
		for _, s := range d.sections {
			fmt.Fprintf(&b, "<section><h2>%s</h2><p>%s</p></section>", html.EscapeString(s.title), html.EscapeString(s.detail))
		}
		to = len(d.rows)
	} else {
		fmt.Fprintf(&b, "<p>%s %d–%d / %d</p>", loc("ردیف", "Rows"), from+1, to, len(d.rows))
	}
	if to == 0 {
		b.WriteString("<p>" + loc("در این دامنه مورد مستندی برای نمایش وجود ندارد.", "There are no recorded items in this scope.") + "</p>")
	} else {
		b.WriteString(`<div class="table-wrap"><table><thead><tr>`)
		for _, h := range d.head {
			b.WriteString("<th scope=\"col\">" + html.EscapeString(h) + "</th>")
		}
		b.WriteString("</tr></thead><tbody>")
		for i := from; i < to; i++ {
			id := ""
			if i < len(d.rowIDs) {
				id = d.rowIDs[i]
			}
			fmt.Fprintf(&b, `<tr id="%s">`, id)
			for _, c := range d.rows[i] {
				value := firstScopeValue(c.text, "—")
				if note, found := imageNotes[c.link]; found {
					switch {
					case strings.HasPrefix(c.link, "src_"):
						value = note.detail
					case strings.HasPrefix(c.link, "req-"):
						id, _, _ := strings.Cut(note.detail, " · ")
						value = id + " · " + c.text
					case strings.HasPrefix(c.link, "ac_"), strings.HasPrefix(c.link, "tc_"):
						var ids []string
						for _, line := range strings.Split(note.detail, "\n") {
							id, _, found := strings.Cut(line, " · ")
							if found {
								ids = append(ids, id)
							}
						}
						if len(ids) > 0 {
							value = strings.Join(ids, " · ")
						} else {
							value = firstScopeValue(note.detail, value)
						}
					}
					if chars := []rune(value); len(chars) > 150 {
						value = string(chars[:149]) + "…"
					}
				}
				text := html.EscapeString(value)
				if !snapshot && c.link != "" {
					text = `<a href="#` + c.link + `">` + text + "</a>"
				}
				b.WriteString("<td>" + text + "</td>")
			}
			b.WriteString("</tr>")
		}
		b.WriteString("</tbody></table></div>")
	}
	if !snapshot && len(d.notes) > 0 {
		b.WriteString("<section><h2>" + loc("جزئیات ردیابی", "Trace details") + "</h2>")
		for _, s := range d.notes {
			fmt.Fprintf(&b, `<article id="%s"><h3>%s</h3><p>%s</p>`, s.id, html.EscapeString(s.title), html.EscapeString(s.detail))
			if s.back != "" {
				fmt.Fprintf(&b, `<a href="#%s">%s</a>`, s.back, loc("بازگشت به ماتریس", "Return to matrix"))
			}
			b.WriteString("</article>")
		}
		b.WriteString("</section>")
	}
	b.WriteString("</main></body></html>")
	return b.String()
}

func verificationMarkdownText(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\\", "\\\\", "|", "\\|", "[", "\\[", "]", "\\]", "*", "\\*", "_", "\\_", "`", "\\`", "\r", " ", "\n", " ").Replace(s)
}

func (d verificationDocument) markdown() string {
	var b strings.Builder
	if !d.en {
		b.WriteString("<div dir=\"rtl\" lang=\"fa\">\n\n")
	}
	escape := verificationMarkdownText
	fmt.Fprintf(&b, "# %s\n\n%s\n\n", escape(d.title), escape(d.subject))
	for _, s := range d.sections {
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", escape(s.title), escape(s.detail))
	}
	if len(d.rows) == 0 {
		b.WriteString(d.en.pick("در این دامنه مورد مستندی برای نمایش وجود ندارد.", "There are no recorded items in this scope.") + "\n")
	}
	if len(d.rows) > 0 {
		for _, h := range d.head {
			fmt.Fprintf(&b, "| %s ", escape(h))
		}
		b.WriteString("|\n" + strings.Repeat("| :---: ", len(d.head)) + "|\n")
		for i, row := range d.rows {
			for j, c := range row {
				value := escape(firstScopeValue(c.text, "—"))
				if c.link != "" {
					value = "[" + value + "](#" + c.link + ")"
				}
				if j == 0 && i < len(d.rowIDs) && d.rowIDs[i] != "" {
					value = `<a id="` + d.rowIDs[i] + `"></a>` + value
				}
				fmt.Fprintf(&b, "| %s ", value)
			}
			b.WriteString("|\n")
		}
	}
	for _, s := range d.notes {
		fmt.Fprintf(&b, "\n<a id=\"%s\"></a>\n\n### %s\n\n%s\n\n", s.id, escape(s.title), escape(s.detail))
		if s.back != "" {
			fmt.Fprintf(&b, "[%s](#%s)\n\n", d.en.pick("بازگشت به ماتریس", "Return to matrix"), s.back)
		}
	}
	if !d.en {
		b.WriteString("\n</div>\n")
	}
	return b.String()
}

func verificationBookmark(id string) string { return strings.ReplaceAll(id, "-", "_") }

func (d verificationDocument) word(style string) ([]byte, error) {
	heading, shade := "1C55A0", "EDF4FE"
	if style == "dotin" {
		heading, shade = "006839", "EDF7F1"
	}
	var doc strings.Builder
	doc.WriteString(`<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	bookmark := 0
	paragraph := func(text, id, link string, level int, center bool) string {
		align, dir, runDir := "left", "", ""
		if !d.en {
			align, dir, runDir = "right", "<w:bidi/>", "<w:rtl/>"
		}
		if center {
			align = "center"
		}
		var b strings.Builder
		b.WriteString("<w:p><w:pPr>" + dir + `<w:jc w:val="` + align + `"/>`)
		if level > 0 {
			fmt.Fprintf(&b, `<w:keepNext/><w:outlineLvl w:val="%d"/>`, level-1)
		}
		b.WriteString("</w:pPr>")
		if id != "" {
			bookmark++
			fmt.Fprintf(&b, `<w:bookmarkStart w:id="%d" w:name="%s"/>`, bookmark, verificationBookmark(id))
		}
		if link != "" {
			fmt.Fprintf(&b, `<w:hyperlink w:anchor="%s">`, verificationBookmark(link))
		}
		for i, line := range strings.Split(text, "\n") {
			b.WriteString(`<w:r><w:rPr><w:rFonts w:ascii="Vazirmatn" w:hAnsi="Vazirmatn" w:cs="Vazirmatn"/>` + runDir)
			if level > 0 {
				fmt.Fprintf(&b, `<w:b/><w:color w:val="%s"/><w:sz w:val="%d"/><w:szCs w:val="%d"/>`, heading, 42-level*6, 42-level*6)
			}
			if link != "" {
				fmt.Fprintf(&b, `<w:color w:val="%s"/><w:u w:val="single"/>`, heading)
			}
			b.WriteString("</w:rPr>")
			if i > 0 {
				b.WriteString("<w:br/>")
			}
			b.WriteString(`<w:t xml:space="preserve">` + xmlEsc(line) + "</w:t></w:r>")
		}
		if link != "" {
			b.WriteString("</w:hyperlink>")
		}
		if id != "" {
			fmt.Fprintf(&b, `<w:bookmarkEnd w:id="%d"/>`, bookmark)
		}
		return b.String() + "</w:p>"
	}
	doc.WriteString(paragraph(d.title, "", "", 1, false) + paragraph(d.subject, "", "", 0, false))
	for _, s := range d.sections {
		doc.WriteString(paragraph(s.title, "", "", 2, false) + paragraph(s.detail, "", "", 0, false))
	}
	if len(d.rows) > 0 {
		doc.WriteString(`<w:tbl><w:tblPr>`)
		if !d.en {
			doc.WriteString("<w:bidiVisual/>")
		}
		doc.WriteString(`<w:tblW w:w="5000" w:type="pct"/><w:tblBorders><w:top w:val="single"/><w:left w:val="single"/><w:bottom w:val="single"/><w:right w:val="single"/><w:insideH w:val="single"/><w:insideV w:val="single"/></w:tblBorders></w:tblPr><w:tblGrid>`)
		for range d.head {
			fmt.Fprintf(&doc, `<w:gridCol w:w="%d"/>`, 14400/len(d.head))
		}
		doc.WriteString("</w:tblGrid><w:tr><w:trPr><w:tblHeader/></w:trPr>")
		for _, h := range d.head {
			doc.WriteString(`<w:tc><w:tcPr><w:shd w:fill="` + shade + `"/><w:vAlign w:val="center"/></w:tcPr>` + paragraph(h, "", "", 3, true) + "</w:tc>")
		}
		doc.WriteString("</w:tr>")
		for i, row := range d.rows {
			doc.WriteString("<w:tr>")
			for j, c := range row {
				id := ""
				if j == 0 && i < len(d.rowIDs) {
					id = d.rowIDs[i]
				}
				doc.WriteString(`<w:tc><w:tcPr><w:vAlign w:val="center"/></w:tcPr>` + paragraph(firstScopeValue(c.text, "—"), id, c.link, 0, true) + "</w:tc>")
			}
			doc.WriteString("</w:tr>")
		}
		doc.WriteString("</w:tbl>")
	} else {
		doc.WriteString(paragraph(d.en.pick("در این دامنه مورد مستندی برای نمایش وجود ندارد.", "There are no recorded items in this scope."), "", "", 0, false))
	}
	for _, s := range d.notes {
		doc.WriteString(paragraph(s.title, s.id, "", 3, false) + paragraph(s.detail, "", "", 0, false))
		if s.back != "" {
			doc.WriteString(paragraph(d.en.pick("بازگشت به ماتریس", "Return to matrix"), "", s.back, 0, false))
		}
	}
	doc.WriteString(`<w:sectPr><w:pgSz w:w="16838" w:h="11906" w:orient="landscape"/><w:pgMar w:top="720" w:right="900" w:bottom="720" w:left="900"/></w:sectPr></w:body></w:document>`)
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	files := []struct{ name, content string }{
		{"[Content_Types].xml", `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`},
		{"_rels/.rels", `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`},
		{"word/document.xml", doc.String()},
	}
	for _, f := range files {
		w, err := z.Create(f.name)
		if err != nil {
			return nil, err
		}
		if _, err = io.WriteString(w, f.content); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (d verificationDocument) screenshot(ctx context.Context, dir, style string, from, to int) (string, error) {
	chromium := findChromiumBrowser()
	if chromium == "" {
		return "", fmt.Errorf("Chromium is unavailable")
	}
	input, output := filepath.Join(dir, "matrix.html"), filepath.Join(dir, fmt.Sprintf("rtm-%04d.png", from+1))
	if err := os.WriteFile(input, []byte(d.html(style, false, from, to)), 0600); err != nil {
		return "", err
	}
	filePath := filepath.ToSlash(input)
	if !strings.HasPrefix(filePath, "/") {
		filePath = "/" + filePath
	}
	uri := url.URL{Scheme: "file", Path: filePath}
	height := 400
	for _, row := range d.rows[from:to] {
		longest := 0
		for _, c := range row {
			longest = max(longest, utf8.RuneCountInString(c.text))
		}
		height += 64 + longest*27/20
	}
	height = max(740, height)
	args := []string{"--headless", "--disable-gpu", "--hide-scrollbars", "--user-data-dir=" + filepath.Join(dir, "browser"), fmt.Sprintf("--window-size=1600,%d", height), "--screenshot=" + output, uri.String()}
	if runtime.GOOS != "windows" {
		args = append([]string{"--no-sandbox"}, args...)
	}
	if err := exec.CommandContext(ctx, chromium, args...).Run(); err != nil {
		return "", err
	}
	if info, err := os.Stat(output); err != nil || info.Size() < 100 {
		return "", fmt.Errorf("invalid PNG")
	}
	return output, nil
}

func (d verificationDocument) writeResponse(w http.ResponseWriter, r *http.Request, kind, format string) {
	if format == "png" && len(d.rows) > 5 {
		format = "image-zip"
	}
	style := requestedExportStyle(r)
	media := map[string]string{"html": "text/html; charset=utf-8", "md": "text/markdown; charset=utf-8", "docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "pdf": "application/pdf", "png": "image/png", "image-zip": "application/zip"}
	var body []byte
	var file string
	var err error
	preview := format == "html" && r.URL.Query().Get("preview") == "1"
	switch format {
	case "html":
		body = []byte(d.html(style, preview, 0, 0))
	case "md":
		body = []byte(d.markdown())
	case "docx":
		body, err = d.word(style)
	case "pdf", "png", "image-zip":
		var dir string
		dir, err = os.MkdirTemp("", "paa-verification-")
		if err != nil {
			break
		}
		defer os.RemoveAll(dir)
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
		defer cancel()
		if format == "pdf" {
			input := filepath.Join(dir, "document.html")
			file = filepath.Join(dir, "document.pdf")
			if err = os.WriteFile(input, []byte(d.html(style, false, 0, 0)), 0600); err == nil {
				err = renderPDFWithBrowserContext(ctx, input, file)
			}
		} else if format == "png" {
			file, err = d.screenshot(ctx, dir, style, 0, min(len(d.rows), 5))
		} else {
			file = filepath.Join(dir, "rtm-images.zip")
			err = d.imageArchive(ctx, dir, file, style)
		}
	}
	if err != nil {
		jsonError(w, 503, d.en.pick("ساخت فایل انجام نشد. برای PDF و تصویر، مرورگر Edge یا Chrome باید در دسترس باشد.", "Export failed. PDF and image exports require an available Chrome or Edge installation."))
		return
	}
	extension := format
	if format == "image-zip" {
		extension = "zip"
	}
	w.Header().Set("Content-Type", media[format])
	w.Header().Set("Cache-Control", "no-store")
	if !preview {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.%s"`, kind, extension))
	}
	if file != "" {
		http.ServeFile(w, r, file)
		return
	}
	_, _ = w.Write(body)
}

func (d verificationDocument) imageArchive(ctx context.Context, dir, file, style string) error {
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	defer f.Close()
	z := zip.NewWriter(f)
	for from := 0; from < len(d.rows) || from == 0; from += 5 {
		p, err := d.screenshot(ctx, dir, style, from, min(from+5, len(d.rows)))
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		w, err := z.Create(filepath.Base(p))
		if err != nil {
			return err
		}
		if _, err = w.Write(data); err != nil {
			return err
		}
	}
	return z.Close()
}

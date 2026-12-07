package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type swaggerTargets struct {
	Default    string            `json:"default,omitempty"`
	Operations map[string]string `json:"operations,omitempty"`
}

var displayedEndpoint = regexp.MustCompile(`^(?:(GET|POST|PUT|PATCH|DELETE|OPTIONS|HEAD|TRACE)\s+)?(/[^\s<>]*)$`)

func (s swaggerTargets) link(label string) string {
	match := displayedEndpoint.FindStringSubmatch(strings.TrimSpace(label))
	if match == nil || strings.HasPrefix(match[2], "//") {
		return ""
	}
	if v := s.Operations[match[1]+" "+match[2]]; v != "" {
		return webSwaggerURL(v)
	}
	if v := s.Operations[match[2]]; v != "" {
		return webSwaggerURL(v)
	}
	return webSwaggerURL(s.Default)
}
func webSwaggerURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return u.String()
}
func swaggerTeamPage(r *http.Request, id int) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return webSwaggerURL((&url.URL{Scheme: scheme, Host: r.Host, Path: fmt.Sprintf("/swagger-monitor/%d", id)}).String())
}
func (a *App) swaggerTeamTargets(r *http.Request, teamID int) swaggerTargets {
	a.store.mu.RLock()
	var sources []SwaggerMonitorSource
	for _, source := range a.store.state.SwaggerMonitorSources {
		if source.TeamID == teamID && !source.Archived && webSwaggerURL(source.URL) != "" {
			sources = append(sources, source)
		}
	}
	a.store.mu.RUnlock()
	target := swaggerTargets{Default: swaggerTeamPage(r, teamID)}
	if len(sources) == 1 {
		target.Default = webSwaggerURL(sources[0].URL)
	}
	if len(sources) < 2 {
		return target
	}
	target.Operations = map[string]string{}
	add := func(key, link string) {
		if prior, ok := target.Operations[key]; ok && prior != link {
			target.Operations[key] = target.Default
		} else {
			target.Operations[key] = link
		}
	}
	for _, src := range sources {
		file, err := os.Open(src.LastPath)
		if err != nil {
			continue
		}
		var doc struct {
			Paths map[string]map[string]json.RawMessage
		}
		err = json.NewDecoder(io.LimitReader(file, 20<<20)).Decode(&doc)
		file.Close()
		if err != nil {
			continue
		}
		for path, methods := range doc.Paths {
			for method := range methods {
				op := strings.ToUpper(method) + " " + path
				if displayedEndpoint.MatchString(op) {
					add(op, src.URL)
					add(path, src.URL)
				}
			}
		}
	}
	return target
}

func (a *App) swaggerEventTargets(r *http.Request, evt SwaggerMonitorEvent) swaggerTargets {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	for _, src := range a.store.state.SwaggerMonitorSources {
		if src.ID == evt.SourceID && src.TeamID == evt.TeamID {
			if link := webSwaggerURL(src.URL); link != "" {
				return swaggerTargets{Default: link}
			}
		}
	}
	return swaggerTargets{Default: swaggerTeamPage(r, evt.TeamID)}
}

var embeddedReportFont = sync.OnceValue(func() string {
	b, _ := webFS.ReadFile("web/Vazirmatn.ttf")
	return `@font-face{font-family:Vazirmatn;src:url(data:font/ttf;base64,` + base64.StdEncoding.EncodeToString(b) + `) format('truetype');font-weight:100 900;font-display:block}
html,body,body *,pre,code,kbd,input,select,textarea,button{font-family:Vazirmatn!important}`
})

const dotinIdentityCSS = `
:root{color-scheme:light}
html,body,main{background:#fff!important;color:#1F1F1F!important;direction:rtl}
main{border-color:#d6e4dc!important}
.cover,header,.hero,.topline,.svc-header,.report-header{background:white!important;color:#0D2F22!important;border-top:4px solid #006839;border-bottom:2px solid #F0851F}
.cover p,.cover .meta,.muted,.subtitle,.small{color:#0D2F22!important}
h1,h2,h3,h4,.metric strong{color:#006839!important;margin-block-end:.7em}
h2{border-bottom:1px solid #F0851F!important}
th,.paa-sw-readable th{color:#fff!important;background:#006839!important;text-align:center!important;font-weight:700}
td,th{vertical-align:middle;border-color:#d6e4dc!important}
tbody tr:nth-child(even){background:#F1F7F3}
.note,.info-box,.metric,.card,.badge,.ref,.intro,.section-note,.tablewrap,pre,.codebox{background:#F1F7F3!important;color:#0D2F22!important;border-color:#d6e4dc!important;border-radius:7px}
.warning,.warn{border-inline-start:3px solid #F0851F!important;color:#0D2F22!important;background:#fff5e9!important}
a{color:#006839!important;text-decoration:underline}
.toolbar input,.toolbar button{background:white!important;color:#0D2F22!important;border-color:#a5c5b5!important}
#count,#pages{color:#0D2F22!important}
`

var reportHTMLRoot = regexp.MustCompile(`(?i)<html(?:\s[^>]*)?>`)

var htmlEndpointCell = regexp.MustCompile(`<(code|bdi|span|td)(?:\s[^<>]*)?>([^<>]+)</(?:code|bdi|span|td)>`)

func linkReportEndpoints(raw string, links swaggerTargets) string {
	return htmlEndpointCell.ReplaceAllStringFunc(raw, func(cell string) string {
		parts := htmlEndpointCell.FindStringSubmatch(cell)
		link := links.link(html.UnescapeString(parts[2]))
		if link == "" {
			return cell
		}
		end := strings.IndexByte(cell, '>') + 1
		start := strings.LastIndex(cell, "</")
		return cell[:end] + `<a class="paa-swagger-endpoint" dir="ltr" rel="noopener noreferrer" target="_blank" href="` + html.EscapeString(link) + `">` + cell[end:start] + `</a>` + cell[start:]
	})
}
func styleReportHTML(raw, style string, links swaggerTargets) string {
	raw = linkReportEndpoints(raw, links)
	css := embeddedReportFont() + `.paa-swagger-endpoint{color:inherit;text-decoration:underline;text-underline-offset:.2em}`
	if style == "dotin" {
		css += dotinIdentityCSS
	}
	styleTag := "<style>" + css + "</style>"
	if end := strings.Index(strings.ToLower(raw), "</head>"); end >= 0 {
		return raw[:end] + styleTag + raw[end:]
	}
	if root := reportHTMLRoot.FindStringIndex(raw); root != nil {
		return raw[:root[1]] + styleTag + raw[root[1]:]
	}
	return styleTag + raw
}

var markdownRoute = regexp.MustCompile("`([^\n`]+)`")

func styleReportMarkdown(raw, style string, links swaggerTargets) string {
	raw = markdownRoute.ReplaceAllStringFunc(linkReportEndpoints(raw, links), func(part string) string {
		link := links.link(part[1 : len(part)-1])
		if link == "" {
			return part
		}
		target := strings.NewReplacer(" ", "%20", "(", "%28", ")", "%29", "|", "%7C").Replace(link)
		return "[" + part + "](" + target + ")"
	})
	css := embeddedReportFont()
	if style == "dotin" {
		css += dotinIdentityCSS
	}
	return "<style>" + css + "</style>\n\n<div dir=\"rtl\" lang=\"fa\" style=\"text-align:right\">\n\n" + raw + "\n</div>\n"
}
func requestedExportStyle(r *http.Request) string {
	if r.URL.Query().Get("exportStyle") == "dotin" {
		return "dotin"
	}
	return "system"
}

var wordRun = regexp.MustCompile(`(?s)<w:r>.*?</w:r>`)
var wordEndpointText = regexp.MustCompile(`<w:t(?:\s[^>]*)?>([^<]+)</w:t></w:r>$`)

func styleReportDOCX(path, style string, links swaggerTargets) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return err
	}
	files := map[string][]byte{}
	for _, entry := range reader.File {
		file, e := entry.Open()
		if e != nil {
			return e
		}
		data, e := io.ReadAll(file)
		file.Close()
		if e != nil {
			return e
		}
		files[entry.Name] = data
	}
	doc := string(files["word/document.xml"])
	styles := string(files["word/styles.xml"])
	rels := string(files["word/_rels/document.xml.rels"])
	if rels == "" {
		rels = `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"></Relationships>`
	}
	relationship := func(s string) { rels = strings.Replace(rels, "</Relationships>", s+"</Relationships>", 1) }
	if !strings.Contains(doc, `xmlns:r=`) || !strings.Contains(strings.SplitN(doc, "<w:body>", 2)[0], `xmlns:r=`) {
		doc = strings.Replace(doc, "<w:document ", "<w:document xmlns:r=\"http://schemas.openxmlformats.org/officeDocument/2006/relationships\" ", 1)
	}
	relIDs := map[string]string{}
	doc = wordRun.ReplaceAllStringFunc(doc, func(run string) string {
		match := wordEndpointText.FindStringSubmatch(run)
		if match == nil || strings.Count(run, "<w:t") != 1 {
			return run
		}
		link := links.link(html.UnescapeString(match[1]))
		if link == "" {
			return run
		}
		id := relIDs[link]
		if id == "" {
			id = "PaaSwagger" + strconv.Itoa(len(relIDs)+1)
			relIDs[link] = id
			relationship(`<Relationship Id="` + id + `" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="` + html.EscapeString(link) + `" TargetMode="External"/>`)
		}
		run = strings.Replace(run, "<w:rPr>", "<w:rPr><w:u w:val=\"single\"/>", 1)
		return `<w:hyperlink r:id="` + id + `">` + run + `</w:hyperlink>`
	})
	doc = strings.NewReplacer("Consolas", "Vazirmatn", "Courier New", "Vazirmatn").Replace(doc)
	if style == "dotin" {
		palette := strings.NewReplacer("086A50", "006839", "067252", "006839", "59D7A5", "006839", "FFFFFF", "FFFFFF", "0B3B36", "FFFFFF", "18334B", "0D2F22")
		doc = palette.Replace(doc)
		styles = palette.Replace(styles)
		// Header text remains white against Dotin green.
		doc = strings.ReplaceAll(doc, `w:val="082C26"`, `w:val="FFFFFF"`)
		styles = strings.ReplaceAll(styles, "</w:pPr><w:rPr><w:b/>", `<w:pBdr><w:bottom w:val="single" w:sz="8" w:space="4" w:color="F0851F"/></w:pBdr></w:pPr><w:rPr><w:b/>`)
	} else {
		palette := strings.NewReplacer("086A50","15466C","067252","15466C","59D7A5","D8F3FF","B9D9CA","B6D8EE","082C26","173958")
		doc, styles = palette.Replace(doc), palette.Replace(styles)
	}
	const mainRel = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
	if !strings.Contains(rels, mainRel+"styles") {
		relationship(`<Relationship Id="PaaStyles" Type="` + mainRel + `styles" Target="styles.xml"/>`)
	}
	relationship(`<Relationship Id="PaaFonts" Type="` + mainRel + `fontTable" Target="fontTable.xml"/>`)
	files["word/_rels/document.xml.rels"] = []byte(rels)
	files["word/document.xml"] = []byte(doc)
	files["word/styles.xml"] = []byte(styles)
	files["word/fontTable.xml"] = []byte(`<w:fonts xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="` + strings.TrimSuffix(mainRel, "/") + `"><w:font w:name="Vazirmatn"><w:embedRegular r:id="PaaFont" w:fontKey="{00112233-4455-6677-8899-AABBCCDDEEFF}"/></w:font></w:fonts>`)
	files["word/_rels/fontTable.xml.rels"] = []byte(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="PaaFont" Type="` + mainRel + `font" Target="fonts/vazirmatn.odttf"/></Relationships>`)
	font, _ := webFS.ReadFile("web/Vazirmatn.ttf")
	key := [16]byte{0xff, 0xee, 0xdd, 0xcc, 0xbb, 0xaa, 0x99, 0x88, 0x77, 0x66, 0x55, 0x44, 0x33, 0x22, 0x11, 0x00}
	for i := 0; i < 32; i++ {
		font[i] ^= key[i%16]
	}
	files["word/fonts/vazirmatn.odttf"] = font
	files["[Content_Types].xml"] = []byte(strings.Replace(string(files["[Content_Types].xml"]), "</Types>", `<Default Extension="odttf" ContentType="application/vnd.openxmlformats-officedocument.obfuscatedFont"/><Override PartName="/word/fontTable.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.fontTable+xml"/></Types>`, 1))
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for name, data := range files {
		w, e := z.Create(name)
		if e != nil {
			return e
		}
		if _, e = w.Write(data); e != nil {
			return e
		}
	}
	if err = z.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, out.Bytes(), 0600)
}

// Materialize a presentation copy so concurrently requested styles never share
// or rewrite the saved HTML, Word and PDF files for a run.
func copyExportMedia(tmp, dir string) error {
	source := filepath.Join(dir, "media")
	if _, err := os.Stat(source); err != nil {
		return err
	}
	dest := filepath.Join(tmp, "media")
	if _, err := os.Stat(dest); err == nil {
		return nil
	}
	return os.CopyFS(dest, os.DirFS(source))
}
func (a *App) serveStyledAnalysis(w http.ResponseWriter, r *http.Request, u *User, id, seq int, format string) {
	if !a.enforceWorkspaceRequest(w, r, u) {
		return
	}
	a.store.mu.RLock()
	run := a.store.runByIDLocked(id)
	if run == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID) {
		a.store.mu.RUnlock()
		jsonError(w, 404, "مستند پیدا نشد")
		return
	}
	dir, team := run.DocumentationDir, run.TeamID
	snapshot, snapshotErr := json.Marshal(run.Analysis)
	a.store.mu.RUnlock()
	var report map[string]any
	if snapshotErr != nil || json.Unmarshal(snapshot, &report) != nil {
		jsonError(w, 500, "آماده‌سازی دادهٔ مستند موفق نبود")
		return
	}
	groundScenarioTitles(report)
	services := asSlice(report["services"])
	if dir == "" || report == nil {
		jsonError(w, 409, "خروجی تحلیل هنوز آماده نیست")
		return
	}
	if seq < 0 || seq > len(services) {
		jsonError(w, 404, "مستند سرویس پیدا نشد")
		return
	}
	tmp, err := os.MkdirTemp("", "paa-export-*")
	if err != nil {
		jsonError(w, 500, "آماده‌سازی فایل خروجی موفق نبود")
		return
	}
	defer os.RemoveAll(tmp)
	style, targets := requestedExportStyle(r), a.swaggerTeamTargets(r, team)
	base := documentationBaseName(id)
	prepare := func(name string, index int, ext string) (string, error) {
		path := filepath.Join(tmp, name+"."+ext)
		if ext == "docx" {
			if index == 0 {
				if err := copyExportMedia(tmp, dir); err != nil && !os.IsNotExist(err) {
					return "", err
				}
				if err := writeDOCXReport(path, report); err != nil {
					return "", err
				}
			} else if err := writeDOCXService(path, report, anyMap(services[index-1]), dir); err != nil {
				return "", err
			}
			return path, styleReportDOCX(path, style, targets)
		}
		if ext == "md" {
			b, err := os.ReadFile(filepath.Join(dir, name+".md"))
			if err != nil {
				return "", err
			}
			return path, os.WriteFile(path, []byte(styleReportMarkdown(rewriteServiceDocumentLinks(string(b), services, ""), style, targets)), 0600)
		}
		b, err := os.ReadFile(filepath.Join(dir, name+".html"))
		if err != nil {
			return "", err
		}
		htmlPath := filepath.Join(tmp, name+".html")
		view := rewriteServiceDocumentLinks(string(b), services, "")
		if index > 0 {
			view = styleConfluenceService(view, targets, style)
		} else {
			view = styleReportHTML(view, style, targets)
		}
		if err = os.WriteFile(htmlPath, []byte(view), 0600); err != nil {
			return "", err
		}
		if ext == "pdf" {
			return path, renderPDFWithBrowserContext(r.Context(), htmlPath, path)
		}
		return htmlPath, nil
	}
	if format == "zip" {
		archive, e := os.Create(filepath.Join(tmp, "documents.zip"))
		if e != nil {
			jsonError(w, 500, "آماده‌سازی فایل خروجی موفق نبود")
			return
		}
		defer archive.Close()
		z := zip.NewWriter(archive)
		add := func(name string, b []byte) error {
			out, err := z.Create(name)
			if err != nil {
				return err
			}
			_, err = out.Write(b)
			return err
		}
		if data, ok := a.ambiguityReportSnapshot(id, u); ok {
			if err := add(ambiguityReportFilename, []byte(renderAmbiguityReport(data, style, targets))); err != nil {
				jsonError(w, 500, "افزودن مستند ابهامات به بسته موفق نبود")
				return
			}
		}
		for _, name := range []string{"00-overview.html", "CONFLUENCE_QUALITY_GATE.json"} {
			if b, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
				if strings.HasSuffix(name, ".html") {
					b = []byte(styleReportHTML(string(b), style, targets))
				}
				if err = add(name, b); err != nil {
					jsonError(w, 500, "ساخت بستهٔ مستندات کامل نشد")
					return
				}
			}
		}
		for index := 0; index <= len(services); index++ {
			if r.Context().Err() != nil {
				return
			}
			name := base
			if index > 0 {
				name = fmt.Sprintf("%02d-service", index)
			}
			for _, ext := range []string{"html", "docx", "md", "pdf"} {
				p, e := prepare(name, index, ext)
				if e == nil {
					exportName := name
					if index > 0 {
						exportName = analysisServiceFilename(services, index)
					}
					e = addArchiveFile(z, exportName+"."+ext, p)
					_ = os.Remove(p)
				}
				if e != nil {
					if ext == "pdf" {
						_ = add(name+"-PDF-STATUS.txt", []byte("PDF تولید نشد. موتور چاپ Chromium یا Edge را بررسی کنید.\n"))
						continue
					}
					jsonError(w, 500, "ساخت بستهٔ مستندات کامل نشد")
					return
				}
			}
		}
		if paths, _ := filepath.Glob(filepath.Join(dir, "media", "*")); len(paths) > 0 {
			for _, path := range paths {
				if r.Context().Err() != nil {
					return
				}
				if fi, e := os.Stat(path); e == nil && fi.Mode().IsRegular() {
					if e = addArchiveFile(z, "media/"+filepath.Base(path), path); e != nil {
						jsonError(w, 500, "ساخت بستهٔ مستندات کامل نشد")
						return
					}
				}
			}
		}
		if err := z.Close(); err != nil {
			jsonError(w, 500, "ساخت بستهٔ مستندات کامل نشد")
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="Product_Analysis_All_Documents.zip"`)
		if _, e := archive.Seek(0, io.SeekStart); e != nil {
			jsonError(w, 500, "ساخت بستهٔ مستندات کامل نشد")
			return
		}
		http.ServeContent(w, r, "Product_Analysis_All_Documents.zip", time.Time{}, archive)
		return
	}
	name := base
	if seq > 0 {
		name = fmt.Sprintf("%02d-service", seq)
	}
	path, err := prepare(name, seq, format)
	if err != nil {
		message := "آماده‌سازی فایل خروجی موفق نبود."
		if format == "pdf" {
			message = "تولید PDF موفق نبود. دسترسی به Chromium یا Edge را بررسی کنید."
		}
		jsonError(w, 500, message)
		return
	}
	downloadName := filepath.Base(path)
	if seq > 0 {
		downloadName = analysisServiceFilename(services, seq) + "." + format
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": downloadName}))
	http.ServeFile(w, r, path)
}

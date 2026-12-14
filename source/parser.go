package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"compress/flate"
	"compress/zlib"
	"crypto/sha256"
	"encoding/ascii85"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

func fileSHA256(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

func extractDOCXText(path string) (string, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer zr.Close()
	var doc *zip.File
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			doc = f
			break
		}
	}
	if doc == nil {
		return "", errors.New("word/document.xml not found")
	}
	r, err := doc.Open()
	if err != nil {
		return "", err
	}
	defer r.Close()
	dec := xml.NewDecoder(r)
	var b strings.Builder
	depthP := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "p" || t.Name.Local == "tr" {
				depthP++
			}
			if t.Name.Local == "tab" {
				b.WriteByte('\t')
			}
		case xml.EndElement:
			if t.Name.Local == "p" || t.Name.Local == "tr" {
				b.WriteByte('\n')
				if depthP > 0 {
					depthP--
				}
			}
		case xml.CharData:
			if depthP > 0 {
				b.Write([]byte(t))
			}
		}
	}
	text := strings.ReplaceAll(b.String(), "\u200c", "‌")
	text = regexp.MustCompile(`[ \t]+`).ReplaceAllString(text, " ")
	text = regexp.MustCompile(`\n{3,}`).ReplaceAllString(text, "\n\n")
	return strings.TrimSpace(text), nil
}

func extractAPIDocText(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if len(b) == 0 {
		return "", errors.New("API Doc is empty")
	}
	// EPFS is an enterprise rights-management encrypted container, NOT a DOCX.
	// Treat it explicitly as protected input; never interpret its ciphertext as text.
	if bytes.HasPrefix(b, []byte("EPFS")) {
		return "", errors.New("فایل توسط سامانه حفاظت اسناد (EPFS/DLP) رمزگذاری شده است و محتوای آن قابل خواندن نیست. نسخه مجاز و رمزگشایی‌شده DOCX یا خروجی PDF را از سامانه مبدأ تهیه و بارگذاری کنید؛ تغییر پسوند مشکل را برطرف نمی‌کند")
	}
	// Genuine DOCX/OOXML is a ZIP package.
	if len(b) >= 4 && b[0] == 'P' && b[1] == 'K' {
		return extractDOCXText(path)
	}
	// PDF is accepted as an API Doc source as well.
	if bytes.HasPrefix(b, []byte("%PDF-")) {
		text := strings.TrimSpace(extractPDFLineSeparatedText(b))
		if len(text) < 40 {
			text = strings.TrimSpace(extractPDFText(b))
		}
		if len(text) < 40 {
			if ocr, oerr := extractPDFTextWithLocalOCR(path); oerr == nil {
				text = ocr
			} else if text == "" && !documentHasVisuals(path) {
				return "", oerr
			}
		}
		return text, nil
	}
	// Legacy RTF can still be processed when the content is text based.
	trim := strings.TrimSpace(string(b))
	if strings.HasPrefix(trim, "{\\rtf") {
		r := regexp.MustCompile(`\\[A-Za-z]+-?\d* ?|[{}]`)
		text := strings.TrimSpace(r.ReplaceAllString(trim, " "))
		text = regexp.MustCompile(`\s+`).ReplaceAllString(text, " ")
		if text != "" {
			return text, nil
		}
	}
	// HTML/text exports are accepted to recover older or misnamed sources.
	low := strings.ToLower(trim)
	if strings.Contains(low, "<html") || strings.Contains(low, "<body") {
		r := regexp.MustCompile(`(?s)<[^>]+>`)
		text := strings.TrimSpace(r.ReplaceAllString(trim, " "))
		text = regexp.MustCompile(`\s+`).ReplaceAllString(text, " ")
		if text != "" {
			return text, nil
		}
	}
	// OLE Compound Document (.doc) cannot be parsed safely without a converter.
	if len(b) >= 8 && b[0] == 0xD0 && b[1] == 0xCF && b[2] == 0x11 && b[3] == 0xE0 {
		return "", errors.New("legacy Word .doc detected; save the document as DOCX or PDF and upload it again")
	}
	// Reject arbitrary binary and invalid UTF-8 even when bytes happen to be printable.
	if utf8.Valid(b) && looksLikePlainText(b) {
		text := strings.TrimSpace(string(b))
		if text != "" {
			return text, nil
		}
	}
	return "", errors.New("API Doc format is invalid or unsupported; upload the original DOCX or a PDF export")
}

var httpMethodRE = regexp.MustCompile(`(?i)\b(GET|POST|PUT|PATCH|DELETE)\b`)
var pathRE = regexp.MustCompile(`(?i)(?:https?://[^\s"'<>]+)?(/(?:[A-Za-z0-9_{}.-]+/?){2,})`)

// Metadata lookup paths contribute to Enum/Config evidence, not standalone business pages.
func isMetadataServicePath(path string) bool {
	parts := strings.Split(strings.Trim(strings.ToLower(normalizeEndpoint(path)), "/"), "/")
	if len(parts) == 0 {
		return false
	}
	for _, part := range parts {
		switch part {
		case "enum", "enums", "config", "configs":
			return true
		}
	}
	return false
}

// Structured DOCX service tables are more reliable than neighboring prose.
// Method + normalized endpoint is the operation identity; titles are independent.
func sourceServicesToEndpoints(items []sourceService) []Endpoint {
	out := make([]Endpoint, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		path := normalizeEndpoint(item.Path)
		if path == "" || isMetadataServicePath(path) {
			continue
		}
		method := strings.ToUpper(strings.TrimSpace(item.Method))
		key := method + " " + path
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, Endpoint{Path: item.Path, Method: method, BusinessName: strings.TrimSpace(item.Name)})
	}
	return out
}

func detectDocServices(text string) []Endpoint {
	// The principal method/route row, not a sample request, defines an API operation.
	if primary := detectPrimaryAPIOperations(text); len(primary) > 0 {
		return primary
	}
	lines := strings.Split(text, "\n")
	seen := map[string]bool{}
	var out []Endpoint
	cmsRE := regexp.MustCompile(`(?i)/CMS/rest/([A-Za-z0-9_{}.-]+(?:/[A-Za-z0-9_{}.-]+)*)`)
	normSlash := regexp.MustCompile(`\s*/\s*`)
	for i, raw := range lines {
		line := strings.ReplaceAll(raw, "\u200b", "")
		line = normSlash.ReplaceAllString(line, "/")
		matches := cmsRE.FindAllStringSubmatch(line, -1)
		for _, m := range matches {
			p := "/" + strings.Trim(m[1], "/")
			lower := strings.ToLower(p)
			// Enum/config helper URLs are metadata, not primary business services.
			if isMetadataServicePath(lower) {
				continue
			}
			ctx := line
			for j := maxInt(0, i-4); j <= minInt(len(lines)-1, i+4); j++ {
				ctx += " " + lines[j]
			}
			method := ""
			if mm := httpMethodRE.FindStringSubmatch(ctx); len(mm) > 1 {
				method = strings.ToUpper(mm[1])
			}
			key := method + " " + strings.ToLower(p)
			if seen[key] {
				continue
			}
			seen[key] = true
			parts := strings.Split(strings.Trim(p, "/"), "/")
			name := parts[len(parts)-1]
			out = append(out, Endpoint{Path: p, Method: method, OperationID: name})
		}
	}
	// Fallback for documents that contain relative endpoints but no CMS/rest base path.
	if len(out) == 0 {
		for i, line := range lines {
			matches := pathRE.FindAllStringSubmatch(strings.ReplaceAll(line, "\u200b", ""), -1)
			for _, m := range matches {
				p := cleanEndpoint(m[1])
				if p == "" {
					continue
				}
				parts := strings.Split(strings.Trim(p, "/"), "/")
				if len(parts) < 3 {
					continue
				}
				ctx := line
				for j := maxInt(0, i-2); j <= minInt(len(lines)-1, i+2); j++ {
					ctx += " " + lines[j]
				}
				method := ""
				if mm := httpMethodRE.FindStringSubmatch(ctx); len(mm) > 1 {
					method = strings.ToUpper(mm[1])
				}
				key := method + " " + strings.ToLower(p)
				if seen[key] {
					continue
				}
				seen[key] = true
				out = append(out, Endpoint{Path: p, Method: method, OperationID: parts[len(parts)-1]})
			}
		}
	}
	return out
}

func cleanEndpoint(p string) string {
	p = strings.TrimSpace(p)
	p = strings.TrimRight(p, ".,;:)]}")
	if strings.Contains(p, "?") {
		p = strings.SplitN(p, "?", 2)[0]
	}
	if !strings.HasPrefix(p, "/") {
		return ""
	}
	return p
}

func parseSwaggerFile(path string) (SwaggerSnapshot, error) {
	return parseSwaggerFileMode(path, false)
}

func parseSwaggerFileMode(path string, summary bool) (SwaggerSnapshot, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return SwaggerSnapshot{}, err
	}
	if bytes.HasPrefix(b, []byte("EPFS")) {
		return SwaggerSnapshot{}, errors.New("این فایل با EPFS/DLP محافظت و رمزگذاری شده و Swagger قابل خواندن نیست؛ نسخه مجاز و رمزگشایی‌شده را بارگذاری کنید")
	}
	if bytes.HasPrefix(b, []byte("%PDF-")) {
		return parseSwaggerPDF(path)
	}
	if bytes.HasPrefix(b, []byte("PK")) {
		text, err := extractDOCXText(path)
		if err != nil {
			return SwaggerSnapshot{}, err
		}
		return parseSwaggerTextMode(text, summary)
	}
	if !utf8.Valid(b) || !looksLikePlainText(b) {
		return SwaggerSnapshot{}, errors.New("فرمت فایل Swagger قابل خواندن نیست؛ JSON/YAML/PDF/DOCX/TXT قابل قبول است؛ فایل رمزگذاری‌شده پشتیبانی نمی‌شود")
	}
	return parseSwaggerTextMode(string(b), summary)
}

func looksLikePlainText(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	n := 0
	for _, c := range b {
		if c == 0 {
			return false
		}
		if c < 0x09 || (c > 0x0D && c < 0x20) {
			n++
		}
	}
	return float64(n)/float64(len(b)) < 0.01
}

func parseSwaggerText(text string) (SwaggerSnapshot, error) {
	return parseSwaggerTextMode(text, false)
}

func parseSwaggerTextMode(text string, summary bool) (SwaggerSnapshot, error) {
	clean := strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	if strings.HasPrefix(clean, "{") {
		return parseSwaggerBytesMode([]byte(clean), summary)
	}
	if strings.HasPrefix(clean, "openapi:") || strings.HasPrefix(clean, "swagger:") || strings.Contains(clean, "\npaths:") {
		return parseSwaggerYAMLText(clean)
	}
	// An exported HTML/TXT may contain OpenAPI JSON within a code block.
	if i := strings.Index(clean, "{\"openapi\""); i >= 0 {
		if s, err := parseSwaggerBytesMode([]byte(clean[i:]), summary); err == nil {
			return s, nil
		}
	}
	return SwaggerSnapshot{}, errors.New("ساختار OpenAPI/Swagger معتبر شناسایی نشد؛ خروجی استاندارد OpenAPI JSON یا YAML توصیه می‌شود")
}

func parseSwaggerJSON(path string) (SwaggerSnapshot, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return SwaggerSnapshot{}, err
	}
	return parseSwaggerBytes(b)
}

func parseSwaggerBytes(b []byte) (SwaggerSnapshot, error) {
	return parseSwaggerBytesMode(b, false)
}

func parseSwaggerBytesMode(b []byte, summary bool) (SwaggerSnapshot, error) {
	var root map[string]any
	if err := json.Unmarshal(b, &root); err != nil {
		return SwaggerSnapshot{}, err
	}
	s := SwaggerSnapshot{OpenAPIVersion: asString(root["openapi"])}
	if s.OpenAPIVersion == "" {
		s.OpenAPIVersion = asString(root["swagger"])
	}
	paths, _ := root["paths"].(map[string]any)
	methods := map[string]bool{"get": true, "post": true, "put": true, "patch": true, "delete": true, "head": true, "options": true, "trace": true}
	for p, v := range paths {
		pm, _ := v.(map[string]any)
		for mk, mv := range pm {
			if !methods[strings.ToLower(mk)] {
				continue
			}
			op, ok := mv.(map[string]any)
			if !ok {
				continue
			}
			ep := Endpoint{Path: p, Method: strings.ToUpper(mk), OperationID: asString(op["operationId"]), BusinessName: asString(op["summary"]), Description: asString(op["summary"]) + " " + asString(op["description"])}
			for _, tag := range asSlice(op["tags"]) {
				if t := asString(tag); t != "" {
					ep.Tags = append(ep.Tags, t)
				}
			}
			if !summary {
				merged := mergeSwaggerPathParameters(pm, op, root)
				ep.Request = parseOpenAPIRequest(merged, root)
				ep.Response = parseOpenAPIResponse(op, root)
			}
			s.Endpoints = append(s.Endpoints, ep)
		}
	}
	sort.Slice(s.Endpoints, func(i, j int) bool {
		if s.Endpoints[i].Path == s.Endpoints[j].Path {
			return s.Endpoints[i].Method < s.Endpoints[j].Method
		}
		return s.Endpoints[i].Path < s.Endpoints[j].Path
	})
	if len(s.Endpoints) == 0 {
		return s, errors.New("Swagger/OpenAPI contains no endpoints")
	}
	return s, nil
}

func parseOpenAPIRequest(op, root map[string]any) []map[string]any {
	var out []map[string]any
	if params, ok := op["parameters"].([]any); ok {
		for _, pv := range params {
			p := derefMap(anyMap(pv), root)
			name := asString(p["name"])
			if name == "" {
				continue
			}
			rawSchema := anyMap(p["schema"])
			schema := derefMap(rawSchema, root)
			field := map[string]any{"technicalName": name, "effectiveContract": map[string]any{"dataType": firstScopeValue(asString(schema["type"]), asString(p["type"])), "format": firstScopeValue(asString(schema["format"]), asString(p["format"])), "required": asBool(p["required"]) || p["in"] == "path"}, "requestBehavior": map[string]any{"send": true, "parameterLocation": strings.ToUpper(asString(p["in"]))}}
			if label := firstScopeValue(swaggerPersianLabel(p), swaggerPersianLabel(schema)); label != "" {
				field["swaggerPersianName"] = label
			}
			captureSwaggerConstraints(field, p)
			if len(schema) > 0 {
				captureSwaggerConstraints(field, schema)
			}
			sourceSwaggerEnum(field, schema, rawSchema)
			if len(asSlice(field["enumValues"])) == 0 {
				sourceSwaggerEnum(field, schema, p)
			}
			out = append(out, field)
		}
	}
	rb := derefMap(anyMap(op["requestBody"]), root)
	if len(rb) > 0 {
		content := anyMap(rb["content"])
		for _, ct := range []string{"application/json", "multipart/form-data"} {
			m := anyMap(content[ct])
			if len(m) == 0 {
				continue
			}
			schema := anyMap(m["schema"])
			out = append(out, flattenSchemaFields(schema, root, "BODY", asBool(rb["required"]))...)
			break
		}
	}
	return out
}

func parseOpenAPIResponse(op, root map[string]any) []map[string]any {
	responses := anyMap(op["responses"])
	var successCodes []string
	for code := range responses {
		valid := len(code) == 3 && code[0] == '2' && (code[1:] == "XX" || code[1] >= '0' && code[1] <= '9' && code[2] >= '0' && code[2] <= '9')
		if valid && code != "204" && code != "205" {
			successCodes = append(successCodes, code)
		}
	}
	sort.Strings(successCodes)
	for _, code := range successCodes {
		result := derefMap(anyMap(responses[code]), root)
		if schema := anyMap(result["schema"]); len(schema) > 0 {
			return flattenSchemaFields(schema, root, "", false)
		}
		content := anyMap(result["content"])
		media := []string{"application/json"}
		var specific []string
		for key := range content {
			if strings.HasSuffix(key, "+json") {
				specific = append(specific, key)
			}
		}
		sort.Strings(specific)
		media = append(append(media, specific...), "*/*")
		for _, key := range media {
			item := anyMap(content[key])
			if schema := anyMap(item["schema"]); len(schema) > 0 {
				return flattenSchemaFields(schema, root, "", false)
			}
			if sample := item["example"]; sample != nil {
				return flattenResponseExample(sample)
			}
			examples := anyMap(item["examples"])
			keys := make([]string, 0, len(examples))
			for name := range examples {
				keys = append(keys, name)
			}
			sort.Strings(keys)
			for _, name := range keys {
				entry := derefMap(anyMap(examples[name]), root)
				if sample := entry["value"]; sample != nil {
					return flattenResponseExample(sample)
				}
			}
		}
		if sample := anyMap(result["examples"])["application/json"]; sample != nil {
			return flattenResponseExample(sample)
		}
	}
	return nil
}

// Example-only response fields are tracked as evidence, not Swagger schema assertions.
func flattenResponseExample(value any) []map[string]any {
	out := []map[string]any{}
	var walk func(v any, path string, depth int)
	walk = func(v any, path string, depth int) {
		if depth > 8 || len(out) > 500 {
			return
		}
		switch val := v.(type) {
		case map[string]any:
			keys := make([]string, 0, len(val))
			for k := range val {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, key := range keys {
				p := key
				if path != "" {
					p = path + "." + key
				}
				out = append(out, map[string]any{"technicalName": p, "path": p, "evidenceSource": "SWAGGER_EXAMPLE", "effectiveContract": map[string]any{"dataType": "", "required": false}})
				walk(val[key], p, depth+1)
			}
		case []any:
			if len(val) > 0 {
				walk(val[0], path+"[]", depth+1)
			}
		}
	}
	walk(value, "", 0)
	return out
}

func derefMap(m map[string]any, root map[string]any) map[string]any {
	ref := asString(m["$ref"])
	if ref == "" {
		return m
	}
	if !strings.HasPrefix(ref, "#/") {
		return m
	}
	cur := any(root)
	for _, p := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
		mm := anyMap(cur)
		cur = mm[strings.ReplaceAll(strings.ReplaceAll(p, "~1", "/"), "~0", "~")]
	}
	res := anyMap(cur)
	if len(res) == 0 {
		return m
	}
	return res
}

// Complex OpenAPI schema expansion (nested DTOs, allOf and arrays) lives in a
// separate bounded walker. Technical JSON paths are retained for traceability.
func flattenSchemaFields(schema, root map[string]any, loc string, parentReq bool) []map[string]any {
	return flattenSchemaFieldsComplete(schema, root, loc, parentReq)
}

func parseSwaggerYAML(path string) (SwaggerSnapshot, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return SwaggerSnapshot{}, err
	}
	return parseSwaggerYAMLText(string(b))
}

func parseSwaggerYAMLText(text string) (SwaggerSnapshot, error) {
	lines := strings.Split(text, "\n")
	s := SwaggerSnapshot{OpenAPIVersion: "OpenAPI/YAML - partial contract"}
	inPaths := false
	var current string
	pathLine := regexp.MustCompile(`^\s{0,4}(/[^:]+):\s*$`)
	methodLine := regexp.MustCompile(`^\s{2,8}(get|post|put|patch|delete|head|options|trace):\s*$`)
	opLine := regexp.MustCompile(`^\s+operationId:\s*["']?([^"'#]+)`)
	for i, l := range lines {
		trim := strings.TrimSpace(l)
		if strings.HasPrefix(trim, "openapi:") {
			s.OpenAPIVersion = strings.TrimSpace(strings.TrimPrefix(trim, "openapi:")) + " YAML - partial contract"
		}
		if trim == "paths:" {
			inPaths = true
			continue
		}
		if !inPaths {
			continue
		}
		if m := pathLine.FindStringSubmatch(l); len(m) > 1 {
			current = strings.TrimSpace(m[1])
			continue
		}
		if current != "" {
			if m := methodLine.FindStringSubmatch(l); len(m) > 1 {
				ep := Endpoint{Path: current, Method: strings.ToUpper(m[1])}
				for j := i + 1; j < len(lines); j++ {
					if mm := opLine.FindStringSubmatch(lines[j]); len(mm) > 1 {
						ep.OperationID = strings.TrimSpace(mm[1])
					}
					line := strings.TrimSpace(lines[j])
					if values, ok := strings.CutPrefix(line, "tags:"); ok {
						values = strings.TrimSpace(values)
						if strings.HasPrefix(values, "[") && strings.HasSuffix(values, "]") {
							for _, tag := range strings.Split(strings.TrimSuffix(strings.TrimPrefix(values, "["), "]"), ",") {
								if t := strings.Trim(strings.TrimSpace(tag), "\"'"); t != "" {
									ep.Tags = append(ep.Tags, t)
								}
							}
						} else if values == "" {
							for k := j + 1; k < len(lines); k++ {
								t := strings.TrimSpace(lines[k])
								if !strings.HasPrefix(t, "- ") || len(lines[k])-len(strings.TrimLeft(lines[k], " ")) < len(lines[j])-len(strings.TrimLeft(lines[j], " ")) {
									break
								}
								if t = strings.Trim(strings.TrimSpace(t[2:]), "\"'"); t != "" {
									ep.Tags = append(ep.Tags, t)
								}
							}
						}
					}
					if title, ok := strings.CutPrefix(line, "summary:"); ok {
						ep.BusinessName = strings.Trim(strings.TrimSpace(title), "\"'")
					}
					if pathLine.MatchString(lines[j]) || methodLine.MatchString(lines[j]) {
						break
					}
				}
				s.Endpoints = append(s.Endpoints, ep)
			}
		}
	}
	if len(s.Endpoints) == 0 {
		return s, errors.New("Swagger YAML contains no endpoints")
	}
	return s, nil
}

func parseSwaggerPDF(path string) (SwaggerSnapshot, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return SwaggerSnapshot{}, err
	}
	text := extractPDFText(b)
	lines := extractPDFLineSeparatedText(b)
	if len(strings.TrimSpace(text)) < 10 && len(strings.TrimSpace(lines)) < 10 {
		if ocr, oerr := extractPDFTextWithLocalOCR(path); oerr == nil {
			text = ocr
			lines = ocr
		} else {
			return SwaggerSnapshot{}, oerr
		}
	}
	// This common form is a Word/PDF printout of a complete Swagger JSON.
	// Reconstruct the original JSON from ordered PDF spans without inserting page breaks.
	if snap, err := parseSwaggerText(text); err == nil {
		return snap, nil
	}
	if snap, err := parseReflowedSwaggerPDF(text); err == nil {
		return snap, nil
	}
	for _, candidate := range []string{lines, text} {
		if snap, err := parseExplicitPDFRoutes(candidate); err == nil {
			return snap, nil
		}
	}
	return SwaggerSnapshot{}, errors.New("در PDF متن قابل استخراج وجود دارد، اما جفت صریحِ متد HTTP و مسیر سرویس پیدا نشد. این فایل را در بخش API Doc بیزنس بارگذاری کنید؛ برای Swagger تیم، نسخه JSON/YAML یا PDF دارای متد و مسیر لازم است")
}

func pdfStreams(data []byte) [][]byte {
	var out [][]byte
	pos := 0
	for {
		idx := bytes.Index(data[pos:], []byte("stream"))
		if idx < 0 {
			break
		}
		idx += pos
		start := idx + len("stream")
		if start < len(data) && data[start] == '\r' {
			start++
		}
		if start < len(data) && data[start] == '\n' {
			start++
		}
		endRel := bytes.Index(data[start:], []byte("endstream"))
		if endRel < 0 {
			break
		}
		end := start + endRel
		raw := bytes.TrimRight(data[start:end], "\r\n")
		dictStart := bytes.LastIndex(data[maxInt(0, idx-500):idx], []byte("<<"))
		dict := ""
		if dictStart >= 0 {
			dict = string(data[maxInt(0, idx-500)+dictStart : idx])
		}
		decoded := raw
		// Printed PDFs (including ReportLab exports) commonly stack ASCII85
		// before FlateDecode. Decode PDF /Filter entries in declaration order.
		asciiAt, flateAt := strings.Index(dict, "/ASCII85Decode"), strings.Index(dict, "/FlateDecode")
		if asciiAt >= 0 && (flateAt < 0 || asciiAt < flateAt) {
			encoded := bytes.TrimSpace(decoded)
			encoded = bytes.TrimPrefix(encoded, []byte("<~"))
			encoded = bytes.TrimSuffix(encoded, []byte("~>"))
			buf := make([]byte, len(encoded))
			n, _, de := ascii85.Decode(buf, encoded, true)
			if de == nil && n > 0 {
				decoded = buf[:n]
			} else {
				decoded = nil
			}
		}
		if strings.Contains(dict, "/FlateDecode") && len(decoded) > 0 {
			zr, e := zlib.NewReader(bytes.NewReader(decoded))
			if e == nil {
				d, de := io.ReadAll(io.LimitReader(zr, 64<<20))
				_ = zr.Close()
				if de == nil {
					decoded = d
				}
			} else {
				fr := flate.NewReader(bytes.NewReader(decoded))
				d, de := io.ReadAll(io.LimitReader(fr, 64<<20))
				_ = fr.Close()
				if de == nil {
					decoded = d
				}
			}
		}
		out = append(out, decoded)
		pos = end + len("endstream")
		if pos >= len(data) {
			break
		}
	}
	return out
}

func extractPDFText(data []byte) string {
	return extractPDFOrderedText(data)
}

func decodePDFLiteral(s string) string {
	if len(s) >= 2 && s[0] == '(' && s[len(s)-1] == ')' {
		s = s[1 : len(s)-1]
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' {
			b.WriteByte(c)
			continue
		}
		if i+1 >= len(s) {
			break
		}
		i++
		next := s[i]
		switch next {
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case '\n': // escaped PDF line continuation
		case '\r':
			if i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
		default:
			if next >= '0' && next <= '7' {
				val := int(next - '0')
				for k := 0; k < 2 && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '7'; k++ {
					i++
					val = val*8 + int(s[i]-'0')
				}
				b.WriteByte(byte(val))
			} else {
				b.WriteByte(next)
			}
		}
	}
	return b.String()
}

func normalizeEndpoint(p string) string {
	p = strings.ToLower(strings.TrimSpace(p))
	p = regexp.MustCompile(`^https?://[^/]+`).ReplaceAllString(p, "")
	p = strings.TrimPrefix(p, "/cms/rest")
	p = strings.ReplaceAll(p, "//", "/")
	return strings.TrimRight(p, "/")
}

func lastSegment(p string) string {
	parts := strings.Split(strings.Trim(normalizeEndpoint(p), "/"), "/")
	if len(parts) == 0 {
		return ""
	}
	return parts[len(parts)-1]
}

func reconcileServices(doc []Endpoint, sw SwaggerSnapshot) ([]map[string]any, []map[string]any) {
	var services []map[string]any
	var conflicts []map[string]any
	seenOperations := map[string]bool{}
	for _, d := range doc {
		key := strings.ToUpper(strings.TrimSpace(d.Method)) + " " + normalizeEndpoint(d.Path)
		if seenOperations[key] {
			continue
		}
		seenOperations[key] = true
		var match *Endpoint
		nd := normalizeEndpoint(d.Path)
		// Never choose the first HTTP method for an ambiguous path.
		var candidates []*Endpoint
		for j := range sw.Endpoints {
			e := &sw.Endpoints[j]
			if normalizeEndpoint(e.Path) == nd {
				candidates = append(candidates, e)
			}
		}
		if len(candidates) == 0 && d.OperationID != "" {
			for j := range sw.Endpoints {
				e := &sw.Endpoints[j]
				if strings.EqualFold(e.OperationID, d.OperationID) && (d.Method == "" || strings.EqualFold(d.Method, e.Method)) {
					candidates = append(candidates, e)
				}
			}
		}
		if d.Method != "" {
			for _, c := range candidates {
				if strings.EqualFold(c.Method, d.Method) {
					match = c
					break
				}
			}
		}
		if match == nil && len(candidates) == 1 && d.Method == "" {
			match = candidates[0]
		}
		// A document may use a different HTTP Method; explicitly annotate a conflict
		// only when there is one unambiguous Swagger operation for that path.
		if match == nil && len(candidates) == 1 {
			match = candidates[0]
		}
		effective := d
		if match != nil {
			effective = *match
		}
		sid := fmt.Sprintf("SRV-%03d", len(services)+1)
		service := map[string]any{"serviceId": sid, "sourceEndpoint": d.Path, "sourceMethod": d.Method, "businessName": d.OperationID, "technicalName": effective.OperationID, "usageType": usageType(effective.Method), "effectiveContract": map[string]any{"method": effective.Method, "endpoint": effective.Path, "operationId": effective.OperationID}, "requestFields": effective.Request, "responseFields": effective.Response, "comments": []any{}}
		if d.BusinessName != "" {
			service["businessName"] = d.BusinessName
		}
		if service["businessName"] == "" {
			service["businessName"] = lastSegment(d.Path)
		}
		if service["technicalName"] == "" {
			service["technicalName"] = lastSegment(effective.Path)
		}
		if match == nil {
			comment := "Endpoint API Doc در Swagger فعال تیم پیدا نشد."
			if len(candidates) > 1 {
				comment = "چند HTTP Method برای این مسیر در Swagger وجود دارد و روش درخواست در API Doc مشخص نیست؛ انتخاب سرویس نیازمند تأیید است."
			}
			c := map[string]any{"conflictId": fmt.Sprintf("CNF-%03d", len(conflicts)+1), "category": "ENDPOINT", "targetRef": sid, "apiDocValue": d.Path, "swaggerValue": "NOT_FOUND", "effectiveValue": d.Path, "severity": "HIGH", "resolution": "NEEDS_HUMAN_DECISION", "humanReviewRequired": true, "documentationCommentRequired": true, "comment": comment}
			conflicts = append(conflicts, c)
		} else {
			if normalizeEndpoint(d.Path) != normalizeEndpoint(match.Path) {
				conflicts = append(conflicts, map[string]any{"conflictId": fmt.Sprintf("CNF-%03d", len(conflicts)+1), "category": "ENDPOINT", "targetRef": sid, "apiDocValue": d.Path, "swaggerValue": match.Path, "effectiveValue": match.Path, "severity": "LOW", "resolution": "USE_SWAGGER", "humanReviewRequired": false, "documentationCommentRequired": true, "comment": "Endpoint Swagger به‌عنوان سوئگر مؤثر استفاده شد."})
			}
			if d.Method != "" && match.Method != "" && !strings.EqualFold(d.Method, match.Method) {
				conflicts = append(conflicts, map[string]any{"conflictId": fmt.Sprintf("CNF-%03d", len(conflicts)+1), "category": "HTTP_METHOD", "targetRef": sid, "apiDocValue": d.Method, "swaggerValue": match.Method, "effectiveValue": match.Method, "severity": "LOW", "resolution": "USE_SWAGGER", "humanReviewRequired": false, "documentationCommentRequired": true, "comment": "HTTP Method Swagger مبنا قرار گرفت."})
			}
		}
		services = append(services, service)
	}
	return services, conflicts
}

func usageType(method string) string {
	switch strings.ToUpper(method) {
	case "GET":
		return "QUERY"
	case "POST", "PUT", "PATCH", "DELETE":
		return "COMMAND"
	default:
		return "SUPPORTING"
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func scanLines(s string) []string {
	sc := bufio.NewScanner(strings.NewReader(s))
	var out []string
	for sc.Scan() {
		out = append(out, sc.Text())
	}
	return out
}

// extractDOCXImageDataURLs returns a bounded set of embedded UI-like images from a DOCX.
// It uses the DOCX media package directly and does not perform OCR.
func extractDOCXImageDataURLs(path string, maxImages int) []string {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil
	}
	defer zr.Close()
	var out []string
	for _, f := range zr.File {
		if len(out) >= maxImages {
			break
		}
		name := strings.ToLower(f.Name)
		if !strings.HasPrefix(name, "word/media/") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		mime := ""
		switch ext {
		case ".png":
			mime = "image/png"
		case ".jpg", ".jpeg":
			mime = "image/jpeg"
		case ".webp":
			mime = "image/webp"
		default:
			continue
		}
		if f.UncompressedSize64 > 3<<20 || f.UncompressedSize64 < 5<<10 {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(rc, 3<<20))
		rc.Close()
		if err != nil || len(b) == 0 {
			continue
		}
		out = append(out, "data:"+mime+";base64,"+base64.StdEncoding.EncodeToString(b))
	}
	return out
}

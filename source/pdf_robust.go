package main

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Pure-Go, portable PDF text decoding for born-digital PDF exported from Word.
// It decodes both WinAnsi literals and Identity-H font glyphs through ToUnicode.
// This is NOT OCR: image-only and protected PDFs require a readable source file.
func extractPDFOrderedText(data []byte) string { return pdfTextBlocks(data, false) }

// Preserve block boundaries for operation signatures printed in PDF tables.
func extractPDFLineSeparatedText(data []byte) string { return pdfTextBlocks(data, true) }

func pdfTextBlocks(data []byte, lineSeparated bool) string {
	fonts := pdfFontMaps(data)
	btRE := regexp.MustCompile(`(?s)\bBT\b(.*?)\bET\b`)
	fontRE := regexp.MustCompile(`/([A-Za-z][A-Za-z0-9]*)\s+[0-9.]+\s+Tf`)
	tjRE := regexp.MustCompile(`(?s)\[(.*?)\]\s*TJ|\((?:\\.|[^\\)])*\)\s*Tj`)
	glyphRE := regexp.MustCompile(`\((?:\\.|[^\\)])*\)|<[0-9A-Fa-f]+>`)
	var out strings.Builder
	// Only page content streams contain BT/ET; ToUnicode and image streams do not.
	for _, stream := range pdfStreams(data) {
		if !bytes.Contains(stream, []byte("BT")) {
			continue
		}
		for _, section := range btRE.FindAllStringSubmatch(string(stream), -1) {
			before := out.Len()
			fm := fontRE.FindAllStringSubmatch(section[1], -1)
			font := "F1"
			if len(fm) > 0 {
				font = fm[len(fm)-1][1]
			}
			for _, match := range tjRE.FindAllString(section[1], -1) {
				val := match
				if strings.HasPrefix(val, "[") {
					val = val[1:strings.LastIndex(val, "]")]
				} else {
					val = val[:strings.LastIndex(val, ")")+1]
				}
				for _, token := range glyphRE.FindAllString(val, -1) {
					if strings.HasPrefix(token, "(") {
						out.WriteString(decodePDFLiteral(token))
						continue
					}
					raw, err := hex.DecodeString(strings.Trim(token, "<>"))
					if err != nil {
						continue
					}
					cm := fonts[font]
					if len(cm) > 0 {
						for i := 0; i+1 < len(raw); i += 2 {
							cid := int(raw[i])<<8 | int(raw[i+1])
							if r, ok := cm[cid]; ok {
								out.WriteString(r)
							}
						}
					} else if len(raw) > 0 {
						out.Write(raw)
					}
				}
			}
			if lineSeparated && out.Len() > before {
				out.WriteByte('\n')
			}
		}
	}
	return out.String()
}

func pdfFontMaps(data []byte) map[string]map[int]string {
	output := map[string]map[int]string{}
	fontRE := regexp.MustCompile(`/((?:F|TT)[0-9]+)\s+(\d+)\s+0\s+R`)
	uRE := regexp.MustCompile(`/ToUnicode\s+(\d+)\s+0\s+R`)
	// PDF object numbers are more reliable than order of font and CMap streams.
	for _, m := range fontRE.FindAllSubmatch(data, -1) {
		font := string(m[1])
		if _, has := output[font]; has {
			continue
		}
		id, _ := strconv.Atoi(string(m[2]))
		obj := pdfObjectBytes(data, id)
		u := uRE.FindSubmatch(obj)
		if len(u) < 2 {
			continue
		}
		uid, _ := strconv.Atoi(string(u[1]))
		cmapObj := pdfObjectBytes(data, uid)
		streams := pdfStreams(cmapObj)
		if len(streams) == 0 {
			continue
		}
		output[font] = parseUnicodeCMap(string(streams[0]))
	}
	return output
}

func pdfObjectBytes(data []byte, id int) []byte {
	mark := []byte(fmt.Sprintf("%d 0 obj", id))
	// Match object header, not a coincidental string inside another object's stream.
	at := 0
	for {
		k := bytes.Index(data[at:], mark)
		if k < 0 {
			return nil
		}
		k += at
		if k == 0 || data[k-1] == '\n' || data[k-1] == '\r' {
			end := bytes.Index(data[k:], []byte("endobj"))
			if end >= 0 {
				return data[k : k+end+6]
			}
		}
		at = k + len(mark)
		if at >= len(data) {
			return nil
		}
	}
}

func parseUnicodeCMap(s string) map[int]string {
	m := make(map[int]string)
	pairRE := regexp.MustCompile(`<(?:[a-fA-F0-9]{2})+>`)
	lines := strings.Split(s, "\n")
	mode := ""
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasSuffix(line, "beginbfchar") {
			mode = "char"
			continue
		}
		if strings.HasSuffix(line, "beginbfrange") {
			mode = "range"
			continue
		}
		if strings.HasPrefix(line, "endbf") {
			mode = ""
			continue
		}
		if mode == "" {
			continue
		}
		vv := pairRE.FindAllString(line, -1)
		if len(vv) < 2 {
			continue
		}
		a, e := strconv.ParseInt(strings.Trim(vv[0], "<>"), 16, 32)
		if e != nil {
			continue
		}
		b, e := strconv.ParseInt(strings.Trim(vv[1], "<>"), 16, 32)
		if e != nil {
			continue
		}
		if mode == "char" {
			m[int(a)] = pdfUnicodeHex(vv[1])
			continue
		}
		if int(b-a) > 2048 || b < a || len(vv) < 3 {
			continue
		}
		// CMap supports contiguous base codepoint and explicit array maps.
		base, err := strconv.ParseInt(strings.Trim(vv[2], "<>"), 16, 32)
		if err != nil {
			continue
		}
		for cid := a; cid <= b; cid++ {
			ix := int(cid - a)
			if strings.Contains(line, "[") && 2+ix < len(vv) {
				m[int(cid)] = pdfUnicodeHex(vv[2+ix])
			} else {
				hexcode := fmt.Sprintf("%04X", base+int64(ix))
				m[int(cid)] = pdfUnicodeHex("<" + hexcode + ">")
			}
		}
	}
	return m
}
func pdfUnicodeHex(s string) string {
	raw, e := hex.DecodeString(strings.Trim(s, "<>"))
	if e != nil || len(raw)%2 != 0 {
		return ""
	}
	units := make([]uint16, 0, len(raw)/2)
	for i := 0; i < len(raw); i += 2 {
		units = append(units, uint16(raw[i])<<8|uint16(raw[i+1]))
	}
	return string(utf16.Decode(units))
}

// For PDF exports whose Persian bidirectional runs prevent full JSON parsing,
// recover ONLY explicit operation signatures (never guess HTTP method or path).
func parseReflowedSwaggerPDF(text string) (SwaggerSnapshot, error) {
	if !strings.Contains(text, `"paths"`) {
		return SwaggerSnapshot{}, errors.New("no OpenAPI paths")
	}
	pathRE := regexp.MustCompile(`"(/[^"\x00-\x1f ]{1,180})"\s*:\s*\{`)
	methodRE := regexp.MustCompile(`"(get|post|put|patch|delete|options|head)"\s*:\s*\{`)
	opRE := regexp.MustCompile(`"operationId"\s*:\s*"([a-zA-Z_][A-Za-z0-9_]{1,120})"`)
	s := SwaggerSnapshot{OpenAPIVersion: "Swagger/PDF (extracted signatures)"}
	// Only the paths object, not component-schema examples or server URLs.
	start := strings.Index(text, `"paths"`)
	finish := strings.Index(text[start:], `"components"`)
	if finish > 0 {
		text = text[:start+finish]
	}
	paths := pathRE.FindAllStringSubmatchIndex(text[start:], -1)
	seen := map[string]bool{}
	for i, v := range paths {
		path := text[start+v[2] : start+v[3]]
		if !isSaneOpenAPIPath(path) {
			continue
		}
		begin := start + v[1]
		end := len(text)
		if i+1 < len(paths) {
			end = start + paths[i+1][0]
		}
		// limit very long blocks to guard against malformed PDF structural extraction
		if end-begin > 50000 {
			end = begin + 50000
		}
		block := text[begin:end]
		methods := methodRE.FindAllStringSubmatchIndex(block, -1)
		for j, m := range methods {
			method := strings.ToUpper(block[m[2]:m[3]])
			key := method + " " + path
			if seen[key] {
				continue
			}
			opEnd := len(block)
			if j+1 < len(methods) {
				opEnd = methods[j+1][0]
			}
			if opEnd > m[1]+30000 {
				opEnd = m[1] + 30000
			}
			op := ""
			if om := opRE.FindStringSubmatch(block[m[1]:opEnd]); len(om) > 1 {
				op = om[1]
			}
			seen[key] = true
			s.Endpoints = append(s.Endpoints, Endpoint{Path: path, Method: method, OperationID: op})
		}
	}
	if len(s.Endpoints) == 0 {
		return s, errors.New("no trustworthy PDF operation signatures")
	}
	return s, nil
}
func isSaneOpenAPIPath(p string) bool {
	if !strings.HasPrefix(p, "/") || strings.ContainsAny(p, " <>\\\t\r\n") {
		return false
	}
	if len(p) < 3 || len(p) > 200 {
		return false
	}
	for _, ch := range p {
		if ch < 32 || ch == 127 {
			return false
		}
	}
	return true
}

// PDF imports with explicit HTTP method + route are accepted as a PARTIAL
// contract. We never invent schemas, fields, or endpoints from descriptive prose.
var explicitPDFRouteRE = regexp.MustCompile(`(?i)\b(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)\s*(?:[:：\-–—]\s*)?(?:https?://[a-zA-Z0-9.:-]+)?(/(?:[a-zA-Z0-9_.~{}%-]+/?){2,200})`)
var reversePDFRouteRE = regexp.MustCompile(`(?i)(/(?:[a-zA-Z0-9_.~{}%-]+/?){2,200})[ \t]*(?:[:：\-–—][ \t]*)?(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)\b`)

func parseExplicitPDFRoutes(text string) (SwaggerSnapshot, error) {
	result := SwaggerSnapshot{OpenAPIVersion: "PDF explicit methods/paths - partial contract"}
	seen := map[string]bool{}
	appendRoute := func(method, path string) {
		method = strings.ToUpper(strings.TrimSpace(method))
		path = strings.TrimRight(strings.TrimSpace(path), ",.;:)]")
		if !isSaneOpenAPIPath(path) {
			return
		}
		key := method + " " + path
		if seen[key] {
			return
		}
		seen[key] = true
		result.Endpoints = append(result.Endpoints, Endpoint{Path: path, Method: method})
	}
	for _, m := range explicitPDFRouteRE.FindAllStringSubmatch(text, -1) {
		appendRoute(m[1], m[2])
		if len(result.Endpoints) >= 4000 {
			break
		}
	}
	if len(result.Endpoints) < 4000 {
		for _, m := range reversePDFRouteRE.FindAllStringSubmatch(text, -1) {
			appendRoute(m[2], m[1])
			if len(result.Endpoints) >= 4000 {
				break
			}
		}
	}
	if len(result.Endpoints) == 0 {
		return result, errors.New("no explicit method and path pairs")
	}
	return result, nil
}

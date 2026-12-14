package main

import (
	"archive/zip"
	"context"
	"encoding/xml"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Images are owned by the exact Heading-1 service section in the source DOCX.
// Neither unassigned evidence nor images from a neighboring service section
// may enter a service's output (even when only one service was selected).
func assignDOCXImageOwners(path string, images []any, analysis map[string]any) []any {
	for _, raw := range images {
		im := anyMap(raw)
		delete(im, "serviceRefs")
		delete(im, "attribution")
	}
	if len(images) == 0 || len(asSlice(analysis["services"])) == 0 {
		return images
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return images
	}
	defer z.Close()
	var docBytes, relBytes []byte
	for _, f := range z.File {
		if f.Name != "word/document.xml" && f.Name != "word/_rels/document.xml.rels" {
			continue
		}
		r, e := f.Open()
		if e != nil {
			continue
		}
		b, e := io.ReadAll(io.LimitReader(r, 64<<20))
		_ = r.Close()
		if e != nil {
			continue
		}
		if f.Name == "word/document.xml" {
			docBytes = b
		} else {
			relBytes = b
		}
	}
	if len(docBytes) == 0 || len(relBytes) == 0 {
		return images
	}
	rels := map[string]string{}
	type relationships struct {
		Items []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	var rs relationships
	if xml.Unmarshal(relBytes, &rs) != nil {
		return images
	}
	for _, r := range rs.Items {
		if strings.Contains(r.Target, "media/") {
			rels[r.ID] = filepath.Base(r.Target)
		}
	}
	type section struct {
		title    string
		paths    []string
		imageIDs []string
	}
	sections := []section{}
	var paraStyle string
	var paraText strings.Builder
	var paraImages []string
	inP, inT := false, false
	dec := xml.NewDecoder(strings.NewReader(string(docBytes)))
	flush := func() {
		text := sourceClean(paraText.String())
		style := strings.ToLower(strings.ReplaceAll(paraStyle, " ", ""))
		if strings.HasPrefix(style, "heading1") && text != "" {
			sections = append(sections, section{title: text})
		} else if len(sections) > 0 {
			sec := &sections[len(sections)-1]
			if strings.Contains(strings.ToLower(text), "/facility") || strings.Contains(strings.ToLower(text), "/cms/") || strings.Contains(strings.ToLower(text), "/card/") {
				sec.paths = append(sec.paths, text)
			}
		}
		if len(sections) > 0 {
			for _, rid := range paraImages {
				sections[len(sections)-1].imageIDs = append(sections[len(sections)-1].imageIDs, rid)
			}
		}
		paraStyle = ""
		paraText.Reset()
		paraImages = nil
	}
	for {
		token, e := dec.Token()
		if e != nil {
			break
		}
		switch t := token.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				if !inP {
					inP = true
					paraStyle = ""
					paraText.Reset()
					paraImages = nil
				}
			case "t":
				if inP {
					inT = true
				}
			case "pStyle":
				if inP {
					for _, attr := range t.Attr {
						if attr.Name.Local == "val" {
							paraStyle = attr.Value
							break
						}
					}
				}
			case "blip":
				if inP {
					for _, attr := range t.Attr {
						if attr.Name.Local == "embed" {
							paraImages = append(paraImages, attr.Value)
							break
						}
					}
				}
			}
		case xml.EndElement:
			if t.Name.Local == "t" {
				inT = false
			}
			if t.Name.Local == "p" && inP {
				flush()
				inP = false
				inT = false
			}
		case xml.CharData:
			if inP && inT {
				paraText.Write([]byte(t))
			}
		}
	}
	services := asSlice(analysis["services"])
	used := map[string]bool{}
	owners := map[string]string{}
	for _, sec := range sections {
		heading := normalizeImageEvidenceText(strings.TrimPrefix(strings.TrimSpace(sec.title), "سرویس "))
		if heading == "" || strings.Contains(heading, "enum") || strings.Contains(heading, "کانفیگ") || strings.Contains(heading, "اطلاعاتتکمیلی") {
			continue
		}
		var candidates []map[string]any
		for _, raw := range services {
			svc := anyMap(raw)
			svcTitle := normalizeImageEvidenceText(strings.TrimPrefix(strings.TrimSpace(pstr(svc, "businessName")), "سرویس "))
			if svcTitle != "" && (heading == svcTitle || (len([]rune(heading)) > 14 && strings.Contains(svcTitle, heading)) || (len([]rune(svcTitle)) > 14 && strings.Contains(heading, svcTitle))) {
				candidates = append(candidates, svc)
			}
		}
		if len(candidates) == 0 {
			continue
		}
		chosen := map[string]any(nil)
		if len(candidates) == 1 {
			chosen = candidates[0]
		} else {
			for _, svc := range candidates {
				ep := normalizedDocEndpoint(pstr(anyMap(svc["effectiveContract"]), "endpoint"))
				if ep == "" {
					continue
				}
				for _, line := range sec.paths {
					if strings.Contains(normalizedDocEndpoint(line), ep) {
						chosen = svc
						break
					}
				}
				if chosen != nil {
					break
				}
			}
			if chosen == nil {
				for _, svc := range candidates {
					if !used[pstr(svc, "serviceId")] {
						chosen = svc
						break
					}
				}
			}
		}
		if chosen == nil {
			continue
		}
		ref := pstr(chosen, "serviceId")
		if ref == "" {
			continue
		}
		used[ref] = true
		for _, rid := range sec.imageIDs {
			if filename := rels[rid]; filename != "" {
				owners[filename] = ref
			}
		}
	}
	for _, raw := range images {
		m := anyMap(raw)
		if aliases := asSlice(m["originalMediaFiles"]); len(aliases) > 0 {
			refs := []any{}
			seen := map[string]bool{}
			for _, alias := range aliases {
				if ref := owners[asString(alias)]; ref != "" && !seen[ref] {
					refs = append(refs, ref)
					seen[ref] = true
				}
			}
			if len(refs) > 0 {
				m["serviceRefs"] = refs
				m["attribution"] = "DOCX_HEADING_1_SECTION"
			}
			continue
		}
		if filename := pstr(m, "originalMediaFile"); filename != "" {
			if ref := owners[filename]; ref != "" {
				m["serviceRefs"] = []any{ref}
				m["attribution"] = "DOCX_HEADING_1_SECTION"
			}
		}
	}
	return images
}

var imageEvidenceSectionHeading = regexp.MustCompile(`^[0-9۰-۹]{1,3}سرویس`)
var imageEvidenceChars = regexp.MustCompile(`[\s\x{200c}\x{200b}\x{200e}\x{200f}\x{202a}-\x{202e}\p{P}]+`)

func normalizeImageEvidenceText(s string) string {
	return imageEvidenceChars.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "")
}

func imageEvidenceOwner(text string, services []any) string {
	text = normalizeImageEvidenceText(fieldNotePersian.Replace(text))
	ref := ""
	for _, raw := range services {
		svc := anyMap(raw)
		name := normalizeImageEvidenceText(fieldNotePersian.Replace(strings.TrimPrefix(pstr(svc, "businessName"), "سرویس ")))
		if len([]rune(name)) < 9 || !strings.Contains(text, name) {
			continue
		}
		if ref != "" {
			return ""
		}
		ref = pstr(svc, "serviceId")
	}
	return ref
}

func attachImagesByText(analysis map[string]any, dir string) {
	images := asSlice(analysis["uiEvidenceImages"])
	services := asSlice(analysis["services"])
	if len(images) == 0 || len(services) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	binary := localOCRBinary("tesseract")
	var language string
	if binary != "" {
		if raw, err := exec.CommandContext(ctx, binary, "--list-langs").Output(); err == nil {
			for _, lang := range strings.Fields(string(raw)) {
				if lang == "fas" || lang == "eng" {
					if language != "" {
						language += "+"
					}
					language += lang
				}
			}
		}
	}
	for _, raw := range images {
		im := anyMap(raw)
		if len(asSlice(im["serviceRefs"])) > 0 {
			continue
		}
		transcription := pstr(im, "ocrText")
		path := pstr(im, "path")
		name := filepath.Base(path)
		if transcription == "" && binary != "" && language != "" && path == "media/"+name && name != "." {
			if data, err := exec.CommandContext(ctx, binary, filepath.Join(dir, "media", name), "stdout", "-l", language).Output(); err == nil && len(data) <= 128<<10 {
				transcription = string(data)
			}
		}
		if ref := imageEvidenceOwner(transcription, services); ref != "" {
			im["serviceRefs"] = []any{ref}
			im["attribution"] = "SCREENSHOT_TEXT"
			im["currentUI"] = true
		}
	}
}

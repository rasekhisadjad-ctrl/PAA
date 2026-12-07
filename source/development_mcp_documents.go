package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const developmentDocumentMaxBytes = 12 << 20

var developmentDocumentMIME = map[string]string{
	"md": "text/markdown", "html": "text/html", "docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	"pdf": "application/pdf", "zip": "application/zip",
}

type developmentDocumentError struct{ code, message string }

func (e developmentDocumentError) Error() string { return e.message }

func (a *App) developmentMCPDocument(ctx context.Context, teams map[int]bool, key []byte, args developmentMCPArgs) (any, error) {
	format := strings.ToLower(strings.TrimSpace(args.Format))
	kind := strings.ToLower(strings.TrimSpace(args.DocumentType))
	style := strings.ToLower(strings.TrimSpace(args.ExportStyle))
	bundle := strings.ToLower(strings.TrimSpace(args.BundleFormat))
	mime := developmentDocumentMIME[format]
	if kind == "" {
		kind = "report"
		if format == "zip" {
			kind = "bundle"
		}
	}
	if style == "" {
		style = "system"
	}
	if args.RunID <= 0 || len(args.Revision) != 64 || mime == "" || (style != "system" && style != "dotin") ||
		(kind == "service" && args.ServiceIndex <= 0) || (kind != "service" && args.ServiceIndex != 0) ||
		(kind != "bundle" && bundle != "") {
		return nil, developmentDocumentError{"INVALID_ARGUMENT", "Check runId, revision, format, serviceIndex and exportStyle"}
	}
	if (kind == "bundle" && (format != "zip" || (bundle != "" && bundle != "all" && (bundle == "zip" || developmentDocumentMIME[bundle] == "")))) ||
		(kind == "ambiguities" && format != "html") || (kind != "bundle" && format == "zip") ||
		(kind != "report" && kind != "service" && kind != "ambiguities" && kind != "bundle") {
		return nil, developmentDocumentError{"UNSUPPORTED_FORMAT", "The format is not available for this documentType"}
	}

	a.store.mu.RLock()
	run := a.store.runByIDLocked(args.RunID)
	record, ok := a.developmentMCPRecord(run, teams, key)
	if !ok || !record.DocumentsAvailable {
		a.store.mu.RUnlock()
		return nil, developmentDocumentError{"DOCUMENTS_UNAVAILABLE", "Completed analysis is not available in the current access scope"}
	}
	raw, err := json.Marshal(run.Analysis)
	revision := developmentMCPRevision(raw)
	if err != nil || revision != args.Revision {
		a.store.mu.RUnlock()
		if err != nil {
			return nil, developmentDocumentError{"EXPORT_FAILED", "Analysis could not be serialized"}
		}
		return nil, developmentDocumentError{"REVISION_CHANGED", "Analysis revision changed; search for the analysis again"}
	}
	ambiguities := ambiguityReportData{title: displayRunTitle(*run, a.store.state.Businesses), team: run.TeamID}
	if source := a.store.swaggerByIDLocked(run.SwaggerVersionID); source != nil {
		ambiguities.swagger = filepath.Base(source.Filename)
	}
	if source := a.store.sourceByIDLocked(run.APIDocSourceID); source != nil {
		ambiguities.apiDoc = filepath.Base(source.Filename)
	}
	for _, item := range a.store.state.Reviews {
		if item.RunID == run.ID && item.Status == "OPEN" && (item.Category == "SOURCE_QUALITY" || item.Category == "SOURCE_MAPPING") {
			ambiguities.reviews = append(ambiguities.reviews, item)
		}
	}
	dir := run.DocumentationDir
	a.store.mu.RUnlock()

	var report map[string]any
	if json.Unmarshal(raw, &report) != nil {
		return nil, developmentDocumentError{"EXPORT_FAILED", "Analysis could not be deserialized"}
	}
	groundScenarioTitles(report)
	ambiguities.model = report
	services := asSlice(report["services"])
	if args.ServiceIndex > len(services) {
		return nil, developmentDocumentError{"SERVICE_NOT_FOUND", "serviceIndex is outside the current analysis"}
	}
	ctx, cancel := context.WithTimeout(ctx, 55*time.Second)
	defer cancel()
	if format != "md" && kind != "ambiguities" && !(kind == "bundle" && bundle == "md") {
		stage, err := os.MkdirTemp("", "paa-mcp-media-*")
		if err != nil {
			return nil, developmentDocumentError{"EXPORT_FAILED", "Could not prepare export workspace"}
		}
		defer os.RemoveAll(stage)
		if err := stageDevelopmentEvidence(ctx, report, dir, stage); err != nil {
			return nil, developmentDocumentError{"EXPORT_FAILED", "Could not prepare export evidence"}
		}
		dir = stage
	}
	export := developmentDocumentExport{report: report, dir: dir, style: style, runID: args.RunID}
	name, data, err := export.build(ctx, kind, format, bundle, args.ServiceIndex, ambiguities)
	if err != nil {
		if documentErr, ok := err.(developmentDocumentError); ok {
			return nil, documentErr
		}
		return nil, developmentDocumentError{"EXPORT_FAILED", "The requested document could not be generated"}
	}
	if len(data) > developmentDocumentMaxBytes {
		return nil, developmentDocumentError{"DOCUMENT_TOO_LARGE", "Document exceeds 12 MiB; select a service or a smaller bundleFormat"}
	}
	// Rendering PDF and ZIP may take time. Recheck the live grant and the exact
	// content revision before disclosing the completed response.
	a.store.mu.RLock()
	current := a.store.runByIDLocked(args.RunID)
	currentRecord, allowed := a.developmentMCPRecord(current, teams, key)
	if allowed && currentRecord.DocumentsAvailable {
		currentRaw, marshalErr := json.Marshal(current.Analysis)
		err = marshalErr
		if err == nil && developmentMCPRevision(currentRaw) != revision {
			err = developmentDocumentError{"REVISION_CHANGED", "Analysis revision changed; search for the analysis again"}
		}
	} else {
		err = developmentDocumentError{"DOCUMENTS_UNAVAILABLE", "Analysis access was removed while the document was being generated"}
	}
	a.store.mu.RUnlock()
	if err != nil {
		if documentErr, ok := err.(developmentDocumentError); ok {
			return nil, documentErr
		}
		return nil, developmentDocumentError{"EXPORT_FAILED", "Could not verify analysis revision"}
	}
	encoding := "utf-8"
	uri := fmt.Sprintf("paa://development/analyses/%d/%s/%s/%s", args.RunID, revision, style, name)
	resource := map[string]any{"uri": uri, "mimeType": mime}
	if strings.HasPrefix(mime, "text/") {
		resource["text"] = string(data)
	} else {
		encoding = "base64"
		resource["blob"] = base64.StdEncoding.EncodeToString(data)
	}
	metadata := map[string]any{"runId": args.RunID, "revision": revision, "filename": name, "format": format,
		"documentType": kind, "exportStyle": style, "mimeType": mime, "encoding": encoding, "sizeBytes": len(data)}
	if args.ServiceIndex > 0 {
		metadata["serviceIndex"] = args.ServiceIndex
	}
	if kind == "bundle" {
		if bundle == "" {
			bundle = "all"
		}
		metadata["bundleFormat"] = bundle
	}
	metaJSON, _ := json.Marshal(metadata)
	return map[string]any{"content": []map[string]any{{"type": "text", "text": string(metaJSON)}, {"type": "resource", "resource": resource}}}, nil
}

// Existing renderers expect media-relative paths. Copy only referenced regular
// image files from the run's media folder into an isolated presentation copy.
func stageDevelopmentEvidence(ctx context.Context, report map[string]any, sourceDir, targetDir string) error {
	original := asSlice(report["uiEvidenceImages"])
	evidence := make([]any, 0, len(original))
	report["uiEvidenceImages"] = evidence
	if sourceDir == "" || len(original) == 0 {
		return nil
	}
	sourceMedia := filepath.Join(sourceDir, "media")
	info, err := os.Lstat(sourceMedia)
	if err != nil || !info.IsDir() {
		return nil
	}
	targetMedia := filepath.Join(targetDir, "media")
	if err := os.Mkdir(targetMedia, 0700); err != nil {
		return err
	}
	remaining := developmentDocumentMaxBytes
	for _, entry := range original {
		if err := ctx.Err(); err != nil {
			return err
		}
		image := anyMap(entry)
		raw := pstr(image, "path")
		name, ok := strings.CutPrefix(raw, "media/")
		if !ok || name == "" || strings.ContainsAny(name, `/\:`) || name == "." || name == ".." {
			continue
		}
		switch strings.ToLower(filepath.Ext(name)) {
		case ".jpg", ".jpeg", ".png", ".webp":
		default:
			continue
		}
		path := filepath.Join(sourceMedia, name)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 4<<20 || info.Size() > int64(remaining) {
			continue
		}
		_, data, err := developmentReadExport(path, name)
		if err != nil || len(data) > 4<<20 || len(data) > remaining {
			continue
		}
		if err = os.WriteFile(filepath.Join(targetMedia, name), data, 0600); err != nil {
			return err
		}
		remaining -= len(data)
		evidence = append(evidence, entry)
	}
	report["uiEvidenceImages"] = evidence
	return nil
}

type developmentDocumentExport struct {
	report     map[string]any
	dir, style string
	runID      int
}

func (e developmentDocumentExport) build(ctx context.Context, kind, format, bundle string, index int, ambiguities ambiguityReportData) (string, []byte, error) {
	switch kind {
	case "ambiguities":
		return ambiguityReportFilename, []byte(renderAmbiguityReport(ambiguities, e.style, swaggerTargets{})), nil
	case "bundle":
		b, err := e.zip(ctx, bundle, ambiguities)
		return fmt.Sprintf("PAA_%d_Documents.zip", e.runID), b, err
	default:
		return e.file(ctx, index, format)
	}
}

func (e developmentDocumentExport) file(ctx context.Context, index int, format string) (string, []byte, error) {
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	base := documentationBaseName(e.runID)
	var service map[string]any
	if index > 0 {
		base = fmt.Sprintf("%02d-service", index)
		service = anyMap(asSlice(e.report["services"])[index-1])
	}
	name := base + "." + format
	links := swaggerTargets{}
	switch format {
	case "md":
		var content string
		if index == 0 {
			content = developerAllMarkdown(e.report, e.runID)
		} else {
			content = developerServiceMarkdown(e.report, service, e.runID, index)
		}
		if e.style == "dotin" {
			content = styleReportMarkdown(content, e.style, links)
		}
		return name, []byte(content), nil
	case "html", "pdf":
		baseDir := e.dir
		if baseDir == "" {
			baseDir = filepath.Join(os.TempDir(), "paa-no-evidence")
		}
		var htmlContent string
		if index == 0 {
			htmlContent = buildFullReportHTML(e.report, baseDir)
		} else {
			htmlContent = servicePageHTMLQuality(e.report, service, baseDir)
		}
		htmlContent = styleReportHTML(htmlContent, e.style, links)
		if format == "html" {
			return name, []byte(htmlContent), nil
		}
		return e.pdf(ctx, name, htmlContent)
	case "docx":
		tmp, err := os.MkdirTemp("", "paa-mcp-docx-*")
		if err != nil {
			return "", nil, err
		}
		defer os.RemoveAll(tmp)
		path := filepath.Join(tmp, name)
		if index == 0 {
			if e.dir != "" {
				if err := copyExportMedia(tmp, e.dir); err != nil {
					return "", nil, err
				}
			}
			err = writeDOCXReport(path, e.report)
		} else {
			evidenceDir := e.dir
			if evidenceDir == "" {
				evidenceDir = tmp
			}
			err = writeDOCXService(path, e.report, service, evidenceDir)
		}
		if err == nil {
			err = styleReportDOCX(path, e.style, links)
		}
		if err != nil {
			return "", nil, err
		}
		return developmentReadExport(path, name)
	default:
		return "", nil, developmentDocumentError{"UNSUPPORTED_FORMAT", "Unsupported file format"}
	}
}

func (e developmentDocumentExport) pdf(ctx context.Context, name, html string) (string, []byte, error) {
	tmp, err := os.MkdirTemp("", "paa-mcp-pdf-*")
	if err != nil {
		return "", nil, err
	}
	defer os.RemoveAll(tmp)
	htmlPath := filepath.Join(tmp, "document.html")
	path := filepath.Join(tmp, name)
	html = strings.Replace(html, "<head>", `<head><meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'; font-src data:">`, 1)
	if err = os.WriteFile(htmlPath, []byte(html), 0600); err != nil {
		return "", nil, err
	}
	if err = renderPDFWithBrowserContext(ctx, htmlPath, path); err != nil {
		return "", nil, developmentDocumentError{"PDF_UNAVAILABLE", "PDF rendering failed on the analysis host; check Edge or Chrome and retry"}
	}
	return developmentReadExport(path, name)
}

func developmentReadExport(path, name string) (string, []byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, developmentDocumentMaxBytes+1))
	if len(b) > developmentDocumentMaxBytes {
		return "", nil, developmentDocumentError{"DOCUMENT_TOO_LARGE", "Document exceeds 12 MiB; choose another file or format"}
	}
	return name, b, err
}

type developmentZipBuffer struct{ bytes.Buffer }

func (b *developmentZipBuffer) Write(p []byte) (int, error) {
	if len(p) > developmentDocumentMaxBytes-b.Len() {
		return 0, developmentDocumentError{"DOCUMENT_TOO_LARGE", "ZIP exceeds 12 MiB; select a smaller bundleFormat"}
	}
	return b.Buffer.Write(p)
}

func (e developmentDocumentExport) zip(ctx context.Context, bundle string, ambiguities ambiguityReportData) ([]byte, error) {
	formats := []string{bundle}
	all := bundle == "" || bundle == "all"
	if all {
		formats = []string{"md", "html", "docx", "pdf"}
	}
	var data developmentZipBuffer
	writer := zip.NewWriter(&data)
	add := func(name string, body []byte) error {
		f, err := writer.Create(name)
		if err != nil {
			return err
		}
		_, err = f.Write(body)
		return err
	}
	for index := 0; index <= len(asSlice(e.report["services"])); index++ {
		for _, format := range formats {
			name, body, err := e.file(ctx, index, format)
			if documentErr, ok := err.(developmentDocumentError); all && ok && documentErr.code == "PDF_UNAVAILABLE" {
				reportName := fmt.Sprintf("%02d-PDF-STATUS.txt", index)
				err = add(reportName, []byte(documentErr.message+"\n"))
			} else if err == nil {
				err = add(name, body)
			}
			if err != nil {
				return nil, err
			}
		}
	}
	if err := add(ambiguityReportFilename, []byte(renderAmbiguityReport(ambiguities, e.style, swaggerTargets{}))); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

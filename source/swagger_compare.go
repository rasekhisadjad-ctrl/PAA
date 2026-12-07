package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const compareSwaggerMax = 20 << 20

var compareOpenAPIVersion = regexp.MustCompile(`^3\.[0-9]+\.[0-9]+(?:[-+][\w.-]+)?$`)

type compareSwaggerInput struct {
	doc             map[string]any
	label, standard string
}

func decodeCompareSwagger(reader io.Reader) (compareSwaggerInput, error) {
	raw, err := io.ReadAll(io.LimitReader(reader, compareSwaggerMax+1))
	if err != nil || len(raw) > compareSwaggerMax {
		return compareSwaggerInput{}, errors.New("اندازهٔ هر فایل باید حداکثر ۲۰ مگابایت باشد.")
	}
	var doc map[string]any
	if json.Unmarshal(bytes.TrimPrefix(raw, []byte{239, 187, 191}), &doc) != nil {
		return compareSwaggerInput{}, errors.New("محتوای فایل JSON قابل خواندن نیست.")
	}
	version := pstr(doc, "openapi")
	isV2 := pstr(doc, "swagger") == "2.0" && version == ""
	if !isV2 && !compareOpenAPIVersion.MatchString(version) {
		return compareSwaggerInput{}, errors.New("فایل باید Swagger 2.0 یا OpenAPI 3.x باشد.")
	}
	paths, ok := doc["paths"].(map[string]any)
	if !ok {
		return compareSwaggerInput{}, errors.New("بخش paths در فایل وجود ندارد یا معتبر نیست.")
	}
	for path, entry := range paths {
		if strings.HasPrefix(path, "x-") {
			continue
		}
		item, ok := entry.(map[string]any)
		if !ok || !strings.HasPrefix(path, "/") {
			return compareSwaggerInput{}, errors.New("ساختار یکی از مسیرهای Swagger معتبر نیست.")
		}
		for method, rawOp := range item {
			if !compareHTTPMethod(method) {
				continue
			}
			if _, ok := anyMap(rawOp)["responses"].(map[string]any); !ok {
				return compareSwaggerInput{}, fmt.Errorf("بخش پاسخ‌های عملیات %s %s معتبر نیست.", strings.ToUpper(method), path)
			}
		}
	}
	if isV2 {
		normalizeCompareSwagger2(doc)
		version = "Swagger 2.0"
	} else {
		version = "OpenAPI " + version
	}
	return compareSwaggerInput{doc: doc, standard: version}, nil
}

func compareHTTPMethod(method string) bool {
	switch method {
	case "get", "put", "post", "delete", "options", "head", "patch", "trace":
		return true
	}
	return false
}

func compareSwaggerMedia(op, doc map[string]any, key, fallback string) []string {
	list := stringSlice(op[key])
	if len(list) == 0 {
		list = stringSlice(doc[key])
	}
	if len(list) == 0 {
		list = []string{fallback}
	}
	return list
}

// Adapt Swagger 2 wire schemas to the request/response representation consumed
// by the existing field comparer. References still resolve against the source.
func normalizeCompareSwagger2(doc map[string]any) {
	for _, entry := range anyMap(doc["paths"]) {
		path := anyMap(entry)
		for method, raw := range path {
			if !compareHTTPMethod(method) {
				continue
			}
			op := anyMap(raw)
			parameters := map[string]map[string]any{}
			for _, level := range []any{path["parameters"], op["parameters"]} {
				for _, item := range asSlice(level) {
					p := swaggerResolveObject(doc, item)
					location, name := pstr(p, "in"), pstr(p, "name")
					if location == "" || name == "" {
						op["compareParametersIncomplete"] = true
						continue
					}
					parameters[location+"/"+name] = p
				}
			}
			query := make([]any, 0, len(parameters))
			formFields := map[string]any{}
			var required []string
			var body map[string]any
			var bodyRequired bool
			for _, key := range slices.Sorted(maps.Keys(parameters)) {
				p := parameters[key]
				switch pstr(p, "in") {
				case "body":
					body, bodyRequired = anyMap(p["schema"]), asBool(p["required"])
				case "formData":
					schema := compareSwagger2ParamSchema(p)
					if pstr(schema, "type") == "file" {
						schema["type"], schema["format"] = "string", "binary"
					}
					name := pstr(p, "name")
					formFields[name] = schema
					if asBool(p["required"]) {
						required = append(required, name)
					}
				default:
					if p["schema"] == nil {
						p = maps.Clone(p)
						p["schema"] = compareSwagger2ParamSchema(p)
					}
					if pstr(p, "in") == "query" && pstr(anyMap(p["schema"]), "type") == "array" {
						p = maps.Clone(p)
						p["style"], p["explode"] = "form", pstr(p, "collectionFormat") == "multi"
						switch pstr(p, "collectionFormat") {
						case "ssv":
							p["style"] = "spaceDelimited"
						case "pipes":
							p["style"] = "pipeDelimited"
						}
					}
					query = append(query, p)
				}
			}
			// The operation map handles inherited parameters again. Keep the
			// normalized copies on each operation and clear the originals below.
			op["parameters"] = query
			if len(formFields) > 0 {
				body = map[string]any{"type": "object", "properties": formFields, "required": required}
				bodyRequired = len(required) > 0
			}
			if len(body) > 0 {
				fallback := "application/json"
				if len(formFields) > 0 {
					fallback = "application/x-www-form-urlencoded"
				}
				content := map[string]any{}
				for _, media := range compareSwaggerMedia(op, doc, "consumes", fallback) {
					content[media] = map[string]any{"schema": body}
				}
				op["requestBody"] = map[string]any{"required": bodyRequired, "content": content}
			}
			for status, rawResponse := range anyMap(op["responses"]) {
				resp := swaggerResolveObject(doc, rawResponse)
				if resp["schema"] == nil {
					continue
				}
				adapted := maps.Clone(resp)
				content := map[string]any{}
				for _, media := range compareSwaggerMedia(op, doc, "produces", "application/json") {
					content[media] = map[string]any{"schema": resp["schema"]}
				}
				adapted["content"] = content
				anyMap(op["responses"])[status] = adapted
			}
		}
		// Inherited declarations were included in normalized operations.
		// For unresolved parameters preserve the source coverage marker.
		delete(path, "parameters")
	}
}

func compareSwagger2ParamSchema(parameter map[string]any) map[string]any {
	schema := map[string]any{}
	for _, key := range []string{"type", "format", "items", "default", "enum", "minimum", "maximum", "minLength", "maxLength", "pattern"} {
		if v, ok := parameter[key]; ok {
			schema[key] = v
		}
	}
	return schema
}

func (a *App) readCompareSource(r *http.Request, u *User, side string) (compareSwaggerInput, error) {
	idRaw := strings.TrimSpace(r.FormValue(side + "Version"))
	files := r.MultipartForm.File[side+"File"]
	if len(files) == 1 && idRaw == "" {
		file := files[0]
		if !strings.EqualFold(filepath.Ext(file.Filename), ".json") {
			return compareSwaggerInput{}, errors.New("پسوند فایل باید JSON باشد.")
		}
		in, err := file.Open()
		if err != nil {
			return compareSwaggerInput{}, errors.New("خواندن فایل ورودی ممکن نیست.")
		}
		defer in.Close()
		value, err := decodeCompareSwagger(in)
		value.label = filepath.Base(file.Filename)
		return value, err
	}
	id, err := strconv.Atoi(idRaw)
	if err != nil || id <= 0 || len(files) > 0 {
		return compareSwaggerInput{}, errors.New("یک نسخهٔ سامانه یا یک فایل JSON انتخاب کنید.")
	}
	a.store.mu.RLock()
	v := a.store.swaggerByIDLocked(id)
	if v == nil || !a.store.workspaceTeamAllowedLocked(u, v.TeamID) || (u.WorkspaceMode == "team" && u.WorkspaceTeamID != v.TeamID) {
		a.store.mu.RUnlock()
		return compareSwaggerInput{}, errors.New("نسخه در تیم مجاز شما پیدا نشد.")
	}
	version, team := *v, a.store.teamByIDLocked(v.TeamID).Name
	a.store.mu.RUnlock()
	file, err := os.Open(version.Path)
	if err != nil {
		return compareSwaggerInput{}, errors.New("فایل این نسخه در دسترس نیست.")
	}
	defer file.Close()
	value, err := decodeCompareSwagger(file)
	value.label = fmt.Sprintf("%s · v%d · %s · %s", team, version.VersionNo, version.CreatedAt, filepath.Base(version.Filename))
	return value, err
}

type swaggerManualMapping struct {
	Base string `json:"base"`
	Next string `json:"next"`
}
type swaggerComparePair struct{ base, next string }

func swaggerComparisonPairs(base, next map[string]map[string]any, manual []swaggerManualMapping) ([]swaggerComparePair, error) {
	pairs := make([]swaggerComparePair, 0, len(base)+len(next))
	usedBase, usedNext := map[string]bool{}, map[string]bool{}
	for _, pair := range manual {
		if base[pair.Base] == nil || next[pair.Next] == nil || next[pair.Base] != nil || base[pair.Next] != nil || usedBase[pair.Base] || usedNext[pair.Next] {
			return nil, errors.New("نگاشت دستی باید بین دو عملیات بدون تطابق و بدون تکرار باشد.")
		}
		pairs = append(pairs, swaggerComparePair{pair.Base, pair.Next})
		usedBase[pair.Base], usedNext[pair.Next] = true, true
	}
	for _, key := range slices.Sorted(maps.Keys(base)) {
		if usedBase[key] {
			continue
		}
		pair := swaggerComparePair{base: key}
		if _, ok := next[key]; ok {
			pair.next = key
			usedNext[key] = true
		}
		pairs = append(pairs, pair)
	}
	for _, key := range slices.Sorted(maps.Keys(next)) {
		if !usedNext[key] {
			pairs = append(pairs, swaggerComparePair{next: key})
		}
	}
	return pairs, nil
}

func compareSwaggerRows(before, after compareSwaggerInput, pair swaggerComparePair, old, next map[string]any) ([]SwaggerMonitorFieldChange, bool) {
	if old == nil {
		return []SwaggerMonitorFieldChange{{Operation: pair.next, Kind: "OPERATION_ADDED"}}, false
	}
	if next == nil {
		return []SwaggerMonitorFieldChange{{Operation: pair.base, Kind: "OPERATION_REMOVED", Breaking: true}}, false
	}
	rows, limited := diffSwaggerOperation(before.doc, after.doc, pair.base, old, next)
	if pair.base != pair.next {
		rows = append([]SwaggerMonitorFieldChange{{Operation: pair.base, Kind: "OPERATION_MAPPED", Before: pair.base, After: pair.next}}, rows...)
	}
	beforeResponses, afterResponses := anyMap(old["responses"]), anyMap(next["responses"])
	for _, status := range slices.Sorted(maps.Keys(beforeResponses)) {
		if _, ok := afterResponses[status]; !ok {
			rows = append(rows, SwaggerMonitorFieldChange{Operation: pair.base, Kind: "FIELD_REMOVED", Location: "response", Field: "response/" + status, FieldName: status, Before: status, Breaking: true})
		}
	}
	for _, status := range slices.Sorted(maps.Keys(afterResponses)) {
		if _, ok := beforeResponses[status]; !ok {
			rows = append(rows, SwaggerMonitorFieldChange{Operation: pair.base, Kind: "FIELD_ADDED", Location: "response", Field: "response/" + status, FieldName: status, After: status})
		}
	}
	return rows, limited
}

func (a *App) handleSwaggerCompare(w http.ResponseWriter, r *http.Request, u *User) {
	r.Body = http.MaxBytesReader(w, r.Body, 2*compareSwaggerMax+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		jsonError(w, 400, "فرم مقایسه یا اندازهٔ فایل‌ها معتبر نیست.")
		return
	}
	defer r.MultipartForm.RemoveAll()
	if r.URL.Query().Get("validate") == "1" {
		input, err := a.readCompareSource(r, u, "base")
		if err != nil {
			jsonError(w, 400, err.Error())
			return
		}
		jsonWrite(w, 200, map[string]any{"standard": input.standard, "title": pstr(anyMap(input.doc["info"]), "title"), "count": len(swaggerOperationMap(input.doc))})
		return
	}
	if v := r.FormValue("baseVersion"); v != "" && v == r.FormValue("nextVersion") {
		jsonError(w, 400, "دو نسخهٔ متفاوت انتخاب کنید.")
		return
	}
	before, err := a.readCompareSource(r, u, "base")
	if err != nil {
		jsonError(w, 400, "مبنا · "+err.Error())
		return
	}
	after, err := a.readCompareSource(r, u, "next")
	if err != nil {
		jsonError(w, 400, "نسخهٔ مقایسه · "+err.Error())
		return
	}
	var manual []swaggerManualMapping
	if raw := r.FormValue("mappings"); raw != "" && (json.Unmarshal([]byte(raw), &manual) != nil || len(manual) > 200) {
		jsonError(w, 400, "نگاشت‌ها معتبر نیستند.")
		return
	}
	baseOps, nextOps := swaggerOperationMap(before.doc), swaggerOperationMap(after.doc)
	pairs, err := swaggerComparisonPairs(baseOps, nextOps, manual)
	if err != nil {
		jsonError(w, 400, err.Error())
		return
	}

	format := r.URL.Query().Get("format")
	stream := format == ""
	if !stream && format != "html" && format != "csv" && format != "json" && format != "md" {
		jsonError(w, 400, "فرمت خروجی پشتیبانی نمی‌شود.")
		return
	}
	flusher, _ := w.(http.Flusher)
	if stream {
		w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
	}
	encoder := json.NewEncoder(w)
	send := func(v any) bool {
		if err := encoder.Encode(v); err != nil {
			return false
		}
		if flusher != nil {
			flusher.Flush()
		}
		return true
	}
	event := SwaggerMonitorEvent{SourceName: before.label + " → " + after.label, CreatedAt: nowISO(), ComparisonRevision: swaggerComparisonRevision}
	changeCount := 0
	last := time.Time{}
	for i, pair := range pairs {
		if r.Context().Err() != nil {
			return
		}
		if stream && (i == 0 || i == len(pairs)-1 || time.Since(last) > 100*time.Millisecond) {
			if !send(map[string]any{"type": "progress", "done": i, "total": len(pairs), "base": pair.base, "next": pair.next, "changes": changeCount}) {
				return
			}
			last = time.Now()
		}
		rows, partial := compareSwaggerRows(before, after, pair, baseOps[pair.base], nextOps[pair.next])
		changeCount += len(rows)
		event.ComparisonLimited = event.ComparisonLimited || partial
		if !stream {
			event.Changes = append(event.Changes, rows...)
		}
	}
	if stream {
		send(map[string]any{"type": "result", "done": len(pairs), "total": len(pairs), "changeCount": changeCount, "limited": event.ComparisonLimited})
		return
	}
	w.Header().Set("Content-Disposition", "attachment; filename=swagger-comparison."+format)
	style := requestedExportStyle(r)
	switch format {
	case "html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, styleReportHTML(string(swaggerReportHTML(event)), style, swaggerTargets{}))
	case "csv":
		csv, err := swaggerReportCSV(event)
		if err != nil {
			jsonError(w, 500, "آماده‌سازی گزارش ممکن نیست.")
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		_, _ = w.Write(csv)
	case "md":
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		_, _ = io.WriteString(w, styleReportMarkdown(string(swaggerReportMarkdown(event)), style, swaggerTargets{}))
	default:
		jsonWrite(w, 200, map[string]any{"base": before.label, "next": after.label, "mappings": manual, "limited": event.ComparisonLimited, "changes": swaggerPresentedChanges(event.Changes)})
	}
}

package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

// A document title is not an internal analysis ID. The title saved at analysis
// generation is preferred to the service/business fallbacks.
func preferredRunDocumentTitle(run AnalysisRun, businesses []BusinessNode) string {
	if title := strings.TrimSpace(pstr(run.Analysis, "documentTitle")); title != "" {
		return title
	}
	if title := strings.TrimSpace(pstr(run.Analysis, "sourceUseCaseTitle")); title != "" {
		return title
	}
	return displayRunTitle(run, businesses)
}

// Event payloads can contain tens of thousands of individual field changes.
// Never return full change arrays to the page list or detail modal. A summary
// is bounded by the number of distinct operations, and detailed rows are paged.
func (a *App) swaggerReportEvent(id int, u *User) (SwaggerMonitorEvent, bool) {
	a.store.mu.RLock()
	for _, evt := range a.store.state.SwaggerMonitorEvents {
		if evt.ID != id || evt.availabilityEvent() {
			continue
		}
		if !a.store.hasTeamAccessLocked(u.ID, u.Role, evt.TeamID) || (u.WorkspaceMode == "team" && u.WorkspaceTeamID != evt.TeamID) {
			a.store.mu.RUnlock()
			return SwaggerMonitorEvent{}, false
		}
		// Slice backing arrays are immutable for completed events; operations
		// below only read them, and the record is never mutated after creation.
		a.store.mu.RUnlock()
		evt = a.revalidateSwaggerReport(evt)
		evt.indexChangeViewsIfNeeded()
		return evt, true
	}
	a.store.mu.RUnlock()
	return SwaggerMonitorEvent{}, false
}
func (a *App) swaggerReportAffected(evt SwaggerMonitorEvent, u *User) []SwaggerMonitorAffectedRun {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	out := make([]SwaggerMonitorAffectedRun, 0)
	seen := map[int]bool{}
	for _, entry := range evt.AffectedRuns {
		run := a.store.runByIDLocked(entry.RunID)
		if run == nil || !a.workspaceRunAllowed(u, *run) || seen[entry.RunID] {
			continue
		}
		seen[entry.RunID] = true
		entry.Title = preferredRunDocumentTitle(*run, a.store.state.Businesses)
		out = append(out, entry)
	}
	return out
}

type swaggerOperationSummaryV191 struct {
	Operation     string `json:"operation"`
	Total         int    `json:"total"`
	VerifiedTotal *int   `json:"verifiedTotal"`
	FieldsAdded   int    `json:"fieldsAdded"`
	FieldsRemoved int    `json:"fieldsRemoved"`
	FieldsChanged int    `json:"fieldsChanged"`
	Added         bool   `json:"added"`
	Removed       bool   `json:"removed"`
	Breaking      int    `json:"breaking"`
}

func summarizeSwaggerEventV191(evt SwaggerMonitorEvent) ([]swaggerOperationSummaryV191, map[string]int, int) {
	groups := map[string]*swaggerOperationSummaryV191{}
	byKind := map[string]int{}
	breaking := 0
	for _, ch := range evt.Changes {
		byKind[ch.Kind]++
		if ch.Breaking {
			breaking++
		}
		g := groups[ch.Operation]
		if g == nil {
			g = &swaggerOperationSummaryV191{Operation: ch.Operation}
			groups[ch.Operation] = g
		}
		g.Total++
		if ch.Breaking {
			g.Breaking++
		}
		switch ch.Kind {
		case "OPERATION_ADDED":
			g.Added = true
		case "OPERATION_REMOVED":
			g.Removed = true
		case "FIELD_ADDED":
			g.FieldsAdded++
		case "FIELD_REMOVED":
			g.FieldsRemoved++
		case "FIELD_CHANGED", "PARAMETER_LOCATION_CHANGED", "QUERY_SERIALIZATION_CHANGED", "SOURCE_DEFINITION_CHANGED":
			g.FieldsChanged++
		}
	}
	output := make([]swaggerOperationSummaryV191, 0, len(groups))
	for _, v := range groups {
		output = append(output, *v)
	}
	sort.Slice(output, func(i, j int) bool { return output[i].Operation < output[j].Operation })
	return output, byKind, breaking
}
func (a *App) swaggerMonitorEventSummary(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	evt, ok := a.swaggerReportEvent(id, u)
	if !ok {
		jsonError(w, 404, "رویداد قابل دسترس نیست")
		return
	}
	rawCount := len(evt.Changes)
	var verifiedTotal *int
	if evt.comparisonStatus() == "VERIFIED" {
		total := evt.changeCount()
		verifiedTotal = &total
	}
	compact := evt.changeView(false)
	operations, byKind, breaking := summarizeSwaggerEventV191(compact)
	if verifiedTotal != nil {
		for i := range operations {
			operations[i].VerifiedTotal = &operations[i].Total
		}
	}
	if r.URL.Query().Get("includeNested") == "1" {
		evt = evt.changeView(true)
	} else {
		evt = compact
	}
	added, removed, modified := 0, 0, 0
	for _, op := range operations {
		if op.Added {
			added++
		} else if op.Removed {
			removed++
		} else {
			modified++
		}
	}
	jsonWrite(w, 200, map[string]any{"id": evt.ID, "teamId": evt.TeamID, "sourceId": evt.SourceID, "sourceName": evt.SourceName, "createdAt": evt.CreatedAt, "fromVersionId": evt.FromVersionID, "toVersionId": evt.ToVersionID, "totalChanges": len(evt.Changes), "verifiedTotal": verifiedTotal, "comparisonStatus": evt.comparisonStatus(), "comparisonNote": evt.comparisonNote(), "rawChanges": rawCount, "comparisonLimited": evt.ComparisonLimited, "breakingChanges": breaking, "kinds": byKind, "operationCount": len(operations), "addedOperations": added, "removedOperations": removed, "modifiedOperations": modified, "operations": operations, "affectedRuns": a.swaggerReportAffected(evt, u), "swaggerTargets": a.swaggerEventTargets(r, evt), "sharedTeamIds": evt.SharedTeamIDs, "attribution": evt.Attribution})
}
func swaggerChangeMatchesV191(ch SwaggerMonitorFieldChange, op, kind, query string) bool {
	if op != "" && ch.Operation != op {
		return false
	}
	if kind != "" && ch.Kind != kind {
		return false
	}
	if query != "" && !strings.Contains(strings.ToLower(ch.Operation+" "+ch.Field+" "+ch.FieldTitleFa+" "+ch.Location+" "+swaggerKindLabels[ch.Kind]), query) {
		return false
	}
	return true
}
func (a *App) swaggerMonitorEventChanges(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	evt, ok := a.swaggerReportEvent(id, u)
	if !ok {
		jsonError(w, 404, "رویداد قابل دسترس نیست")
		return
	}
	q := r.URL.Query()
	evt = evt.changeView(q.Get("includeNested") == "1")
	offset, _ := strconv.Atoi(q.Get("offset"))
	if offset < 0 {
		offset = 0
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 {
		limit = 60
	}
	if limit > 150 {
		limit = 150
	}
	op, kind, query := strings.TrimSpace(q.Get("operation")), q.Get("kind"), strings.ToLower(strings.TrimSpace(q.Get("q")))
	if len(query) > 150 {
		jsonError(w, 400, "فیلتر بیش از حد طولانی است")
		return
	}
	rows := make([]swaggerDisplayRow, 0, limit)
	total := 0
	for _, ch := range evt.Changes {
		if !swaggerChangeMatchesV191(ch, op, kind, query) {
			continue
		}
		if total >= offset && len(rows) < limit {
			rows = append(rows, presentSwaggerChange(ch))
		}
		total++
	}
	columns := make([]map[string]string, 0, len(swaggerReportColumns))
	for _, col := range swaggerReportColumns {
		columns = append(columns, map[string]string{"label": col.title, "key": col.key})
	}
	jsonWrite(w, 200, map[string]any{"columns": columns, "rows": rows, "total": total, "offset": offset, "limit": limit, "hasMore": offset+len(rows) < total})
}
func swaggerReportCSVCell(s string) string {
	// CSV injection protection when a downloaded file is opened in Excel.
	if strings.ContainsAny(strings.TrimLeft(s, " \t\r\n")[:min(len(strings.TrimLeft(s, " \t\r\n")), 1)], "=+-@") {
		return "'" + s
	}
	return s
}
func swaggerReportCSV(evt SwaggerMonitorEvent, targets ...swaggerTargets) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("\ufeff")
	w := csv.NewWriter(&b)
	headers := make([]string, len(swaggerReportColumns))
	for i, col := range swaggerReportColumns {
		headers[i] = col.title
	}
	if len(targets) > 0 {
		headers = append(headers, "لینک Swagger")
	}
	if err := w.Write(headers); err != nil {
		return nil, err
	}
	for _, ch := range evt.Changes {
		row := presentSwaggerChange(ch)
		for i, col := range swaggerReportColumns {
			headers[i] = swaggerReportCSVCell(col.value(row))
		}
		if len(targets) > 0 {
			headers[len(headers)-1] = targets[0].link(row.Operation)
		}
		if err := w.Write(headers); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return b.Bytes(), w.Error()
}

func swaggerReportMarkdown(evt SwaggerMonitorEvent) []byte {
	var b strings.Builder
	b.WriteString("# گزارش تغییرات Swagger\n\n")
	fmt.Fprintf(&b, "منبع: %s · %s\n\n", docLine(evt.SourceName), evt.CreatedAt)
	if note := evt.comparisonNote(); note != "" {
		fmt.Fprintf(&b, "> %s\n\n", note)
	}
	for _, col := range swaggerReportColumns {
		b.WriteString("| " + col.title + " ")
	}
	b.WriteString("|\n" + strings.Repeat("| --- ", len(swaggerReportColumns)) + "|\n")
	for _, ch := range evt.Changes {
		row := presentSwaggerChange(ch)
		for _, col := range swaggerReportColumns {
			lines := strings.Split(col.value(row), "\n")
			for i, line := range lines {
				lines[i] = docLine(html.EscapeString(line))
			}
			cell := strings.Join(lines, "<br>")
			if cell != "" && (col.key == "operation" || col.key == "field" || col.key == "fieldName") {
				cell = "<code>" + cell + "</code>"
			}
			b.WriteString("| " + cell + " ")
		}
		b.WriteString("|\n")
	}
	return []byte(b.String())
}

// Offline Swagger change reports render only the current page. Large reports
// previously produced tens of thousands of HTML TR elements and froze Chrome.
// The complete diff remains available as embedded JSON in the downloaded file.
func swaggerReportHTML(evt SwaggerMonitorEvent, target ...swaggerTargets) []byte {
	var links swaggerTargets
	if len(target) > 0 {
		links = target[0]
	}
	var b strings.Builder
	records := make([][]string, 0, len(evt.Changes))
	for _, change := range evt.Changes {
		row := presentSwaggerChange(change)
		record := make([]string, len(swaggerReportColumns))
		for i, col := range swaggerReportColumns {
			record[i] = col.value(row)
		}
		records = append(records, append(record, links.link(row.Operation)))
	}
	data, err := json.Marshal(records)
	if err != nil {
		data = []byte("[]")
	}
	b.Grow(len(data) + 8000)
	b.WriteString(`<!doctype html><html lang="fa" dir="rtl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>گزارش تغییر Swagger</title><style>
:root{color-scheme:dark}*{box-sizing:border-box}body{margin:0;background:#071221;color:#e1eef9;font-family:Tahoma,Arial,sans-serif;padding:24px}main{max-width:1400px;margin:auto}h1{font-size:23px;color:#83ecf5;margin:0 0 14px}.subtitle{color:#99aec7;margin-bottom:22px}.toolbar{display:flex;gap:12px;flex-wrap:wrap;align-items:center;margin:18px 0}.toolbar input{min-width:260px;flex:1;max-width:520px;padding:12px;background:#11243e;color:#ecfbff;border:1px solid #345d79;border-radius:10px;font:inherit}.toolbar button{padding:10px 18px;background:#142b45;color:#bbf6ff;border:1px solid #328eac;border-radius:10px;cursor:pointer}#count{color:#a9c8d6}#pages{direction:ltr;color:#a9c8d6}.tablewrap{max-height:70vh;overflow:auto;border:1px solid #2b455f;border-radius:12px}button:disabled{opacity:.4;cursor:default}@media print{.toolbar{display:none}.tablewrap{max-height:none;overflow:visible}th{position:static}}
main{max-width:1840px;min-width:0}
.toolbar input{min-width:min(220px,100%)}
.paa-sw-report-scroll{max-width:100%}
`)
	layout, _ := webFS.ReadFile("web/swagger_report_layout.css")
	b.Write(layout)
	b.WriteString(`
</style></head><body><main><h1>گزارش تغییرات Swagger</h1><div class="subtitle">`)
	b.WriteString(html.EscapeString(evt.SourceName))
	b.WriteString(" · ")
	b.WriteString(html.EscapeString(evt.CreatedAt))
	if note := evt.comparisonNote(); note != "" {
		b.WriteString("<p role=\"status\">" + html.EscapeString(note) + "</p>")
	}
	b.WriteString(`</div><div class="toolbar"><input id="filter" type="search" placeholder="جست‌وجو در سرویس، متد یا فیلد" aria-label="جست‌وجوی تغییرات"><span id="count"></span><button id="prev" type="button">صفحه قبل</button><span id="pages"></span><button id="next" type="button">صفحه بعد</button></div><div class="tablewrap paa-sw-report-scroll" tabindex="0" role="region" aria-label="جدول تغییرات Swagger"><table class="paa-sw-readable"><thead><tr>`)
	for _, col := range swaggerReportColumns {
		b.WriteString("<th scope=\"col\" data-key=\"" + col.key + "\">" + col.title + "</th>")
	}
	b.WriteString(`</tr></thead><tbody id="rows"></tbody></table></div></main><script id="changes-json" type="application/json">`)
	b.Write(data) // encoding/json escapes <, >, &, preventing HTML/script injection
	b.WriteString(`</script><script>
(function(){'use strict';
 const all=JSON.parse(document.getElementById('changes-json').textContent);
 const search=document.getElementById('filter'),body=document.getElementById('rows'),count=document.getElementById('count'),pages=document.getElementById('pages');
 const prev=document.getElementById('prev'),next=document.getElementById('next');
 const keys=Array.from(document.querySelectorAll('thead th'),cell=>cell.dataset.key);
 let filtered=all,page=0,timer=null;const size=80;
 function render(){const total=Math.max(1,Math.ceil(filtered.length/size));page=Math.min(page,total-1);body.replaceChildren();
  const fragment=document.createDocumentFragment();
  for(const row of filtered.slice(page*size,(page+1)*size)){
   const tr=document.createElement('tr');for(let i=0;i<keys.length;i++){const key=keys[i];
    const td=document.createElement('td');td.dataset.key=key;td.textContent=row[i]||'—';
    if(['previousLabel','currentLabel'].includes(key)&&(td.textContent.length>145||td.textContent.split('\n').length>3)){
     const details=document.createElement('details'),caption=document.createElement('summary'),content=document.createElement('div');
     details.className='paa-sw-value';const lines=td.textContent.split('\n');
     caption.textContent=lines.length>1&&lines[0].length<=68?lines[0]:'نمایش جزئیات';content.textContent=td.textContent;
     details.append(caption,content);td.replaceChildren(details);
    }
    if(['operation','field','fieldName'].includes(key))td.className='code';
    if(key==='operation'&&row[keys.length]){
     const link=document.createElement('a');link.href=row[keys.length];link.textContent=td.textContent;
     link.className='paa-swagger-endpoint';link.target='_blank';link.rel='noopener noreferrer';td.replaceChildren(link);
    }tr.appendChild(td);
   }fragment.appendChild(tr);
  }body.appendChild(fragment);
  count.textContent=filtered.length.toLocaleString('fa-IR')+' تغییر';
  pages.textContent=(page+1).toLocaleString('fa-IR')+' / '+total.toLocaleString('fa-IR');
  prev.disabled=page===0;next.disabled=page+1>=total;
 }
 search.addEventListener('input',()=>{clearTimeout(timer);timer=setTimeout(()=>{
  const q=search.value.trim().toLowerCase();filtered=q?all.filter(row=>row.some(v=>String(v||'').toLowerCase().includes(q))):all;page=0;render();
 },250)});
 prev.addEventListener('click',()=>{if(page>0){page--;render()}});
 next.addEventListener('click',()=>{if((page+1)*size<filtered.length){page++;render()}});
 render();
})();
</script></body></html>`)
	return []byte(b.String())
}
func swaggerPresentedChanges(changes []SwaggerMonitorFieldChange) []swaggerDisplayRow {
	out := make([]swaggerDisplayRow, 0, len(changes))
	for _, ch := range changes {
		out = append(out, presentSwaggerChange(ch))
	}
	return out
}

func (a *App) swaggerMonitorDownloadReportV191(w http.ResponseWriter, r *http.Request, u *User) bool {
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "" {
		format = "json"
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	evt, ok := a.swaggerReportEvent(id, u)
	if !ok {
		jsonError(w, 404, "فایل تغییرات یافت نشد")
		return true
	}
	q := r.URL.Query()
	w.Header().Set("X-PAA-Swagger-Comparison", evt.comparisonStatus())
	evt = evt.changeView(q.Get("includeNested") == "1")
	op, kind, query := strings.TrimSpace(q.Get("operation")), q.Get("kind"), strings.ToLower(strings.TrimSpace(q.Get("q")))
	if len(query) > 150 {
		jsonError(w, 400, "فیلتر بیش از حد طولانی است")
		return true
	}
	if op != "" || kind != "" || query != "" {
		rows := make([]SwaggerMonitorFieldChange, 0)
		for _, change := range evt.Changes {
			if swaggerChangeMatchesV191(change, op, kind, query) {
				rows = append(rows, change)
			}
		}
		evt.Changes = rows
	}
	var data []byte
	var mime, ext string
	var err error
	links := a.swaggerEventTargets(r, evt)
	style := requestedExportStyle(r)
	switch format {
	case "json":
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=swagger-diff-%d.json", id))
		_ = json.NewEncoder(w).Encode(struct {
			SwaggerMonitorEvent
			Changes          []swaggerDisplayRow `json:"changes"`
			SwaggerURL       string              `json:"swaggerURL,omitempty"`
			ComparisonStatus string              `json:"comparisonStatus"`
		}{evt, swaggerPresentedChanges(evt.Changes), links.Default, evt.comparisonStatus()})
		return true
	case "csv":
		if q.Has("exportStyle") {
			data, err = swaggerReportCSV(evt, links)
		} else {
			data, err = swaggerReportCSV(evt)
		}
		mime = "text/csv; charset=utf-8"
		ext = "csv"
	case "md":
		data = []byte(styleReportMarkdown(string(swaggerReportMarkdown(evt)), style, links))
		mime = "text/markdown; charset=utf-8"
		ext = "md"
	case "html":
		data = []byte(styleReportHTML(string(swaggerReportHTML(evt, links)), style, swaggerTargets{}))
		mime = "text/html; charset=utf-8"
		ext = "html"
	default:
		jsonError(w, 400, "فرمت خروجی پشتیبانی نمی‌شود")
		return true
	}
	if err != nil {
		jsonError(w, 500, "تهیه خروجی موفق نبود")
		return true
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=swagger-change-%d.%s", id, ext))
	_, _ = w.Write(data)
	return true
}
func swaggerReportPrettyJSON(v any) []byte { data, _ := json.MarshalIndent(v, "", "  "); return data }

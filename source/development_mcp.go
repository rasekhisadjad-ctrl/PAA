package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const developmentMCPPath = "/api/integrations/development/mcp"
const developmentMCPProtocol = "2025-06-18"

type developmentMCPArgs struct {
	Format           string `json:"format"`
	DocumentType     string `json:"documentType"`
	ServiceIndex     int    `json:"serviceIndex"`
	ExportStyle      string `json:"exportStyle"`
	BundleFormat     string `json:"bundleFormat"`
	TeamName         string `json:"teamName"`
	UseCaseName      string `json:"useCaseName"`
	Status           string `json:"status"`
	Workspace        string `json:"workspace"`
	ServiceScope     string `json:"serviceScope"`
	NodeType         string `json:"nodeType"`
	SwaggerVersionID int    `json:"swaggerVersionId"`
	APIDocSourceID   int    `json:"apiDocSourceId"`
	CompletedFrom    string `json:"completedFrom"`
	CompletedTo      string `json:"completedTo"`
	Limit            int    `json:"limit"`
	TeamID           int    `json:"teamId"`
	BusinessID       int    `json:"businessId"`
	BeforeRunID      int    `json:"beforeRunId"`
	RunID            int    `json:"runId"`
	Revision         string `json:"revision"`
	Filename         string `json:"filename"`
}

type developmentMCPService struct {
	ServiceIndex int    `json:"serviceIndex"`
	Title        string `json:"title"`
	Method       string `json:"method,omitempty"`
	OperationID  string `json:"operationId,omitempty"`
}

type developmentMCPRecord struct {
	Services           []developmentMCPService `json:"services,omitempty"`
	Revision           string                  `json:"revision,omitempty"`
	AvailableFormats   []string                `json:"availableFormats,omitempty"`
	ServiceCount       int                     `json:"serviceCount,omitempty"`
	Workspace          string                  `json:"workspace"`
	DocumentsAvailable bool                    `json:"documentsAvailable"`
	RunID              int                     `json:"runId"`
	TeamID             int                     `json:"teamId"`
	Team               string                  `json:"team"`
	BusinessID         int                     `json:"businessId"`
	NodeType           string                  `json:"nodeType"`
	UseCase            string                  `json:"useCase"`
	Scope              string                  `json:"serviceScope,omitempty"`
	Status             string                  `json:"status"`
	CompletedAt        string                  `json:"completedAt"`
	SwaggerVersionID   int                     `json:"swaggerVersionId"`
	APIDocSourceID     int                     `json:"apiDocSourceId"`
}

func developmentMCPConfig() ([]byte, map[int]bool) {
	expected, err := hex.DecodeString(strings.TrimSpace(os.Getenv("PAA_DEV_MCP_TOKEN_SHA256")))
	if err != nil || len(expected) != sha256.Size {
		return nil, nil
	}
	teams := map[int]bool{}
	configuredTeams := strings.TrimSpace(os.Getenv("PAA_DEV_MCP_TEAM_IDS"))
	for _, item := range strings.Split(configuredTeams, ",") {
		if configuredTeams == "" {
			break
		}
		id, err := strconv.Atoi(strings.TrimSpace(item))
		if err != nil || id <= 0 {
			return nil, nil
		}
		teams[id] = true
	}
	return expected, teams
}

func developmentMCPAuthorization(r *http.Request) (map[int]bool, int) {
	expected, teams := developmentMCPConfig()
	if expected == nil {
		return nil, http.StatusNotFound
	}
	const prefix = "Bearer "
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), prefix)
	digest := sha256.Sum256([]byte(token))
	if !ok || len(token) < 32 || subtle.ConstantTimeCompare(expected, digest[:]) != 1 {
		return nil, http.StatusUnauthorized
	}
	return teams, 0
}

func (a *App) handleDevelopmentMCP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Header.Get("Origin") != "" {
		http.Error(w, "Forbidden origin", http.StatusForbidden)
		return
	}
	teams, status := developmentMCPAuthorization(r)
	if status != 0 {
		if status == http.StatusUnauthorized {
			w.Header().Set("WWW-Authenticate", "Bearer")
		}
		http.Error(w, http.StatusText(status), status)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		http.Error(w, "Expected application/json", http.StatusUnsupportedMediaType)
		return
	}
	var in struct {
		Version string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Method  string          `json:"method"`
		Params  struct {
			Protocol  string          `json:"protocolVersion"`
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		} `json:"params"`
	}
	fault := func(code int, message string) {
		jsonWrite(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": in.ID, "error": map[string]any{"code": code, "message": message}})
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	if err := decoder.Decode(&in); err != nil || in.Version != "2.0" || in.Method == "" || decoder.Decode(new(any)) != io.EOF {
		fault(-32600, "Invalid Request")
		return
	}
	if len(in.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if in.Method != "initialize" {
		switch r.Header.Get("MCP-Protocol-Version") {
		case "", "2025-03-26", developmentMCPProtocol:
		default:
			http.Error(w, "Unsupported MCP protocol version", http.StatusBadRequest)
			return
		}
	}
	var result any
	switch in.Method {
	case "initialize":
		protocol := developmentMCPProtocol
		if in.Params.Protocol == "2025-03-26" {
			protocol = in.Params.Protocol
		}
		result = map[string]any{"protocolVersion": protocol, "serverInfo": map[string]string{"name": "paa-development-handoff", "version": "1.2.0"}, "capabilities": map[string]any{"tools": struct{}{}}}
	case "ping":
		result = struct{}{}
	case "tools/list":
		result = map[string]any{"tools": developmentMCPTools()}
	case "tools/call":
		var args developmentMCPArgs
		if len(in.Params.Arguments) > 0 {
			d := json.NewDecoder(strings.NewReader(string(in.Params.Arguments)))
			d.DisallowUnknownFields()
			if err := d.Decode(&args); err != nil {
				fault(-32602, "Invalid tool arguments")
				return
			}
		}
		result, err = a.callDevelopmentMCPContext(r.Context(), teams, in.Params.Name, args)
		if err != nil {
			message := err.Error()
			if documentErr, ok := err.(developmentDocumentError); ok {
				data, _ := json.Marshal(map[string]string{"code": documentErr.code, "message": documentErr.message})
				message = string(data)
			}
			result = map[string]any{"isError": true, "content": []map[string]string{{"type": "text", "text": message}}}
		}
	default:
		fault(-32601, "Method not found")
		return
	}
	jsonWrite(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": in.ID, "result": result})
}

func developmentMCPTools() []map[string]any {
	integer := map[string]any{"type": "integer", "minimum": 1}
	str := map[string]string{"type": "string"}
	tool := func(name, description string, properties map[string]any, required ...string) map[string]any {
		schema := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
		if len(required) > 0 {
			schema["required"] = required
		}
		return map[string]any{"name": name, "description": description, "inputSchema": schema, "annotations": map[string]bool{"readOnlyHint": true, "openWorldHint": false}}
	}
	values := func(items ...string) map[string]any { return map[string]any{"type": "string", "enum": items} }
	date := map[string]string{"type": "string", "format": "date"}
	return []map[string]any{
		tool("paa_search_analyses", "Search accessible analyses. All filters are optional. Names and service scope are partial matches. Status defaults to COMPLETED; ALL includes metadata for other accessible team statuses. Date bounds are inclusive UTC completion dates. Use nextBeforeRunId for the next page.", map[string]any{
			"teamName": str, "useCaseName": str, "status": str, "workspace": map[string]any{"type": "string", "enum": []string{"personal", "team"}},
			"serviceScope": str, "nodeType": str, "runId": integer, "teamId": integer, "businessId": integer, "swaggerVersionId": integer,
			"apiDocSourceId": integer, "completedFrom": date, "completedTo": date, "beforeRunId": integer,
			"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 100},
		}),
		tool("paa_list_completed_analyses", "List accessible completed analyses, newest run ID first. Pass nextBeforeRunId as beforeRunId to retrieve the next page.", map[string]any{"teamId": integer, "businessId": integer, "beforeRunId": integer}),
		tool("paa_get_analysis_document", "Retrieve the selected analysis revision as HTML, Markdown, Word, PDF or a ZIP. Use the runId and revision from search. Returns file metadata and an embedded resource.", map[string]any{
			"runId": integer, "revision": str, "format": values("md", "html", "docx", "pdf", "zip"),
			"documentType": values("report", "service", "ambiguities", "bundle"), "serviceIndex": integer,
			"exportStyle": values("system", "dotin"), "bundleFormat": values("all", "md", "html", "docx", "pdf"),
		}, "runId", "revision", "format"),
		tool("paa_list_analysis_files", "List the Markdown files and current revision for a completed analysis run.", map[string]any{"runId": integer}, "runId"),
		tool("paa_read_analysis_file", "Retrieve one exact Markdown document as an embedded text resource. Use the revision and filename returned by paa_list_analysis_files.", map[string]any{"runId": integer, "revision": str, "filename": str}, "runId", "revision", "filename"),
	}
}

func developmentMCPText(v any) (any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return map[string]any{"content": []map[string]string{{"type": "text", "text": string(raw)}}}, nil
}

func developmentMCPHasDocuments(run *AnalysisRun) bool {
	return run.Status == "COMPLETED" && len(asSlice(run.Analysis["services"])) > 0
}

func developmentMCPRevision(raw []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(append([]byte("paa-md-v1\n"), raw...)))
}

// A grant is tied to the configured credential, originating run, and current
// analysis. A copied or edited analysis needs its own explicit grant.
func developmentMCPShareFingerprint(run *AnalysisRun, key []byte) string {
	raw, err := json.Marshal(run.Analysis)
	if err != nil || len(key) == 0 {
		return ""
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("paa-personal:%x:%d:%d:%s", key, run.ID, run.UserID, developmentMCPRevision(raw))))
	return fmt.Sprintf("%x", sum)
}

// Caller holds the store read lock.
func (a *App) developmentMCPRecord(run *AnalysisRun, teams map[int]bool, key []byte) (developmentMCPRecord, bool) {
	if run == nil || run.Archived || run.SupersededByRunID != 0 {
		return developmentMCPRecord{}, false
	}
	workspace := run.WorkspaceMode
	switch workspace {
	case "team":
		if !teams[run.TeamID] {
			return developmentMCPRecord{}, false
		}
	case "personal", "":
		owner := a.store.userByIDLocked(run.UserID)
		if run.DevelopmentShare == "" || !developmentMCPHasDocuments(run) ||
			owner == nil || !owner.Active || !a.store.hasTeamAccessLocked(owner.ID, owner.Role, run.TeamID) ||
			run.DevelopmentShare != developmentMCPShareFingerprint(run, key) {
			return developmentMCPRecord{}, false
		}
		workspace = "personal"
	default:
		return developmentMCPRecord{}, false
	}
	team := a.store.teamByIDLocked(run.TeamID)
	business := a.store.businessByIDLocked(run.BusinessID)
	if team == nil || team.Archived || business == nil || business.TeamID != run.TeamID || business.Status == "ARCHIVED" {
		return developmentMCPRecord{}, false
	}
	return developmentMCPRecord{RunID: run.ID, TeamID: run.TeamID, Team: assistantTeamTitle(*team),
		BusinessID: run.BusinessID, NodeType: business.NodeType, UseCase: business.Name, Scope: run.SelectedServiceTitle,
		Workspace: workspace, DocumentsAvailable: developmentMCPHasDocuments(run),
		Status: run.Status, CompletedAt: run.CompletedAt, SwaggerVersionID: run.SwaggerVersionID,
		APIDocSourceID: run.APIDocSourceID}, true
}

func developmentMCPMatchesID(filter, actual int) bool {
	return filter == 0 || filter == actual
}

func (a *App) searchDevelopmentMCP(teams map[int]bool, key []byte, args developmentMCPArgs) (any, error) {
	if args.TeamID < 0 || args.BusinessID < 0 || args.BeforeRunID < 0 || args.RunID < 0 ||
		args.SwaggerVersionID < 0 || args.APIDocSourceID < 0 || args.Limit < 0 || args.Limit > 100 {
		return nil, fmt.Errorf("IDs and cursor must be positive; limit must be between 1 and 100")
	}
	if args.Limit == 0 {
		args.Limit = 50
	}
	status := strings.ToUpper(strings.TrimSpace(args.Status))
	if status == "" {
		status = "COMPLETED"
	}
	workspace := strings.ToLower(strings.TrimSpace(args.Workspace))
	if workspace != "" && workspace != "team" && workspace != "personal" {
		return nil, fmt.Errorf("workspace must be team or personal")
	}
	from, to := strings.TrimSpace(args.CompletedFrom), strings.TrimSpace(args.CompletedTo)
	for _, bound := range []string{from, to} {
		if bound != "" {
			if _, err := time.Parse(time.DateOnly, bound); err != nil {
				return nil, fmt.Errorf("completion dates must use YYYY-MM-DD")
			}
		}
	}
	if from != "" && to != "" && from > to {
		return nil, fmt.Errorf("completedFrom must precede or equal completedTo")
	}
	teamName, useCase, scope := assistantWords(args.TeamName), assistantWords(args.UseCaseName), assistantWords(args.ServiceScope)
	nodeType := strings.ToUpper(strings.TrimSpace(args.NodeType))
	rows := []developmentMCPRecord{}
	a.store.mu.RLock()
	for i := range a.store.state.Runs {
		run := &a.store.state.Runs[i]
		if !developmentMCPMatchesID(args.TeamID, run.TeamID) || !developmentMCPMatchesID(args.BusinessID, run.BusinessID) ||
			!developmentMCPMatchesID(args.RunID, run.ID) || !developmentMCPMatchesID(args.SwaggerVersionID, run.SwaggerVersionID) ||
			!developmentMCPMatchesID(args.APIDocSourceID, run.APIDocSourceID) ||
			(args.BeforeRunID > 0 && run.ID >= args.BeforeRunID) || (status != "ALL" && run.Status != status) ||
			!strings.Contains(assistantWords(run.SelectedServiceTitle), scope) {
			continue
		}
		if from != "" || to != "" {
			completed, err := time.Parse(time.RFC3339Nano, run.CompletedAt)
			if err != nil {
				continue
			}
			day := completed.UTC().Format(time.DateOnly)
			if (from != "" && day < from) || (to != "" && day > to) {
				continue
			}
		}
		row, ok := a.developmentMCPRecord(run, teams, key)
		if !ok || (workspace != "" && row.Workspace != workspace) ||
			(nodeType != "" && !strings.EqualFold(nodeType, row.NodeType)) ||
			!strings.Contains(assistantWords(row.UseCase), useCase) {
			continue
		}
		team := a.store.teamByIDLocked(run.TeamID)
		if !strings.Contains(assistantWords(team.Name), teamName) && !strings.Contains(assistantWords(team.TitleFa), teamName) {
			continue
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].RunID > rows[j].RunID })
	var next int
	if len(rows) > args.Limit {
		next = rows[args.Limit-1].RunID
		rows = rows[:args.Limit]
	}
	for i := range rows {
		if !rows[i].DocumentsAvailable {
			continue
		}
		run := a.store.runByIDLocked(rows[i].RunID)
		raw, err := json.Marshal(run.Analysis)
		if err != nil {
			rows[i].DocumentsAvailable = false
			continue
		}
		rows[i].Revision = developmentMCPRevision(raw)
		rows[i].AvailableFormats = []string{"md", "html", "docx", "pdf", "zip"}
		services := asSlice(run.Analysis["services"])
		rows[i].ServiceCount = len(services)
		for index, item := range services {
			service := anyMap(item)
			contract := anyMap(service["effectiveContract"])
			rows[i].Services = append(rows[i].Services, developmentMCPService{
				ServiceIndex: index + 1, Title: pstr(service, "businessName", "technicalName"),
				Method: pstr(contract, "method"), OperationID: pstr(contract, "operationId"),
			})
		}
	}
	a.store.mu.RUnlock()
	return developmentMCPText(map[string]any{"analyses": rows, "nextBeforeRunId": next})
}

func (a *App) callDevelopmentMCP(teams map[int]bool, name string, args developmentMCPArgs) (any, error) {
	return a.callDevelopmentMCPContext(context.Background(), teams, name, args)
}

func (a *App) callDevelopmentMCPContext(ctx context.Context, teams map[int]bool, name string, args developmentMCPArgs) (any, error) {
	key, _ := developmentMCPConfig()
	switch name {
	case "paa_list_completed_analyses":
		return a.searchDevelopmentMCP(teams, key, developmentMCPArgs{TeamID: args.TeamID, BusinessID: args.BusinessID, BeforeRunID: args.BeforeRunID})
	case "paa_search_analyses":
		return a.searchDevelopmentMCP(teams, key, args)
	case "paa_get_analysis_document":
		return a.developmentMCPDocument(ctx, teams, key, args)
	case "paa_list_analysis_files", "paa_read_analysis_file":
	default:
		return nil, fmt.Errorf("unknown tool")
	}
	if args.RunID <= 0 || (name == "paa_read_analysis_file" && (args.Revision == "" || args.Filename == "")) {
		return nil, fmt.Errorf("runId and, for reads, revision and filename are required")
	}
	a.store.mu.RLock()
	run := a.store.runByIDLocked(args.RunID)
	record, ok := a.developmentMCPRecord(run, teams, key)
	if !ok || !record.DocumentsAvailable {
		a.store.mu.RUnlock()
		return nil, fmt.Errorf("completed analysis not available")
	}
	raw, err := json.Marshal(run.Analysis)
	a.store.mu.RUnlock()
	if err != nil {
		return nil, fmt.Errorf("analysis could not be serialized")
	}
	revision := developmentMCPRevision(raw)
	var analysis map[string]any
	if err := json.Unmarshal(raw, &analysis); err != nil {
		return nil, fmt.Errorf("analysis could not be read")
	}
	groundScenarioTitles(analysis)
	services := asSlice(analysis["services"])
	files := []string{documentationBaseName(args.RunID) + ".md"}
	for i := range services {
		files = append(files, fmt.Sprintf("%02d-service.md", i+1))
	}
	if name == "paa_list_analysis_files" {
		return developmentMCPText(map[string]any{"analysis": record, "revision": revision, "files": files})
	}
	if args.Revision != revision {
		return nil, fmt.Errorf("analysis revision changed; list the files again")
	}
	for i, filename := range files {
		if filename != args.Filename {
			continue
		}
		var markdown string
		if i == 0 {
			markdown = developerAllMarkdown(analysis, args.RunID)
		} else {
			markdown = developerServiceMarkdown(analysis, anyMap(services[i-1]), args.RunID, i)
		}
		if len(markdown) > 1<<20 {
			return nil, fmt.Errorf("Markdown exceeds 1 MiB; request a smaller per-service file")
		}
		uri := fmt.Sprintf("paa://development/analyses/%d/%s/%s", args.RunID, revision, filename)
		return map[string]any{"content": []map[string]any{{"type": "resource", "resource": map[string]string{"uri": uri, "mimeType": "text/markdown", "text": markdown}}}}, nil
	}
	return nil, fmt.Errorf("Markdown file not found")
}

// The human session owns publication. The remote integration only reads it.
func (a *App) handleDevelopmentShare(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	var input struct {
		Shared *bool `json:"shared"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	if err := decodeJSON(r, &input); err != nil || input.Shared == nil {
		jsonError(w, 400, "وضعیت اشتراک را مشخص کنید")
		return
	}
	key, _ := developmentMCPConfig()
	a.store.mu.Lock()
	run := a.store.runByIDLocked(id)
	if run == nil || !a.canManageDevelopmentShare(u, run) {
		a.store.mu.Unlock()
		jsonError(w, 404, "تحلیل در فضای شخصی شما موجود نیست")
		return
	}
	previous := run.DevelopmentShare
	run.DevelopmentShare = ""
	if *input.Shared {
		if len(key) == 0 || u.Role == "VIEWER" || run.Archived || run.SupersededByRunID != 0 || !developmentMCPHasDocuments(run) {
			run.DevelopmentShare = previous
			a.store.mu.Unlock()
			jsonError(w, 409, "برای اشتراک، تحلیل باید تکمیل و اتصال MCP فعال باشد")
			return
		}
		run.DevelopmentShare = developmentMCPShareFingerprint(run, key)
		if run.DevelopmentShare == "" {
			run.DevelopmentShare = previous
			a.store.mu.Unlock()
			jsonError(w, 500, "آماده‌سازی نسخه تحلیل انجام نشد")
			return
		}
	}
	if err := a.store.saveLocked(); err != nil {
		run.DevelopmentShare = previous
		a.store.mu.Unlock()
		jsonError(w, 500, "ذخیره وضعیت اشتراک انجام نشد")
		return
	}
	a.store.mu.Unlock()
	jsonWrite(w, 200, map[string]bool{"shared": *input.Shared})
}

func (a *App) canManageDevelopmentShare(u *User, run *AnalysisRun) bool {
	return u.WorkspaceMode == "personal" && run.UserID == u.ID &&
		(run.WorkspaceMode == "" || run.WorkspaceMode == "personal") &&
		a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID)
}

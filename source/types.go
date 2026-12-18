package main

import "time"

type State struct {
	FormatVersion         int                    `json:"formatVersion"`
	NextID                int                    `json:"nextId"`
	Users                 []User                 `json:"users"`
	Sessions              []Session              `json:"sessions"`
	Teams                 []Team                 `json:"teams"`
	Members               []TeamMember           `json:"members"`
	Businesses            []BusinessNode         `json:"businesses"`
	Swagger               []SwaggerVersion       `json:"swaggerVersions"`
	Sources               []BusinessSource       `json:"sources"`
	AIConnections         []AIConnection         `json:"aiConnections"`
	Runs                  []AnalysisRun          `json:"runs"`
	Reviews               []ReviewDecision       `json:"reviews"`
	OAuth                 []OAuthSession         `json:"oauthSessions"`
	SwaggerMonitorSources []SwaggerMonitorSource `json:"swaggerMonitorSources,omitempty"`
	SwaggerMonitorEvents  []SwaggerMonitorEvent  `json:"swaggerMonitorEvents,omitempty"`
	SwaggerMonitorReads   []SwaggerMonitorRead   `json:"swaggerMonitorReads,omitempty"`
	SwaggerBellDismissals []SwaggerBellDismissal `json:"swaggerBellDismissals,omitempty"`
	HostID                string                 `json:"hostId"`
}

type User struct {
	RecoveryCodeDigest string `json:"recoveryCodeDigest,omitempty"`
	WorkspaceMode      string `json:"-"`
	WorkspaceTeamID    int    `json:"-"`
	ID                 int    `json:"id"`
	Email              string `json:"email"`
	FullName           string `json:"fullName"`
	FirstNameFa        string `json:"firstNameFa,omitempty"`
	LastNameFa         string `json:"lastNameFa,omitempty"`
	Role               string `json:"role"`
	PasswordScheme     string `json:"passwordScheme,omitempty"`
	PasswordHash       string `json:"passwordHash"`
	Salt               string `json:"salt,omitempty"`
	NeedsPasswordReset bool   `json:"needsPasswordReset,omitempty"`
	Active             bool   `json:"active"`
	CreatedAt          string `json:"createdAt"`
}

type Session struct {
	// Process-local. Never serialize a model request or its cancellation handle.
	meeting             *meetingWorker
	FirstSwaggerEventID int    `json:"firstSwaggerEventId,omitempty"`
	LastActivityAt      string `json:"lastActivityAt,omitempty"`
	WorkspaceMode       string `json:"workspaceMode,omitempty"`
	WorkspaceTeamID     int    `json:"workspaceTeamId,omitempty"`
	Token               string `json:"token"`
	UserID              int    `json:"userId"`
	ExpiresAt           string `json:"expiresAt"`
	CreatedAt           string `json:"createdAt"`
}

type Team struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	TitleFa     string `json:"titleFa,omitempty"`
	Description string `json:"description,omitempty"`
	CreatedBy   int    `json:"createdBy,omitempty"`
	CreatedAt   string `json:"createdAt"`
	Archived    bool   `json:"archived,omitempty"`
}

type TeamMember struct {
	ID     int    `json:"id"`
	TeamID int    `json:"teamId"`
	UserID int    `json:"userId"`
	Role   string `json:"role"`
}

type BusinessNode struct {
	ID          int    `json:"id"`
	TeamID      int    `json:"teamId"`
	ParentID    *int   `json:"parentId,omitempty"`
	Name        string `json:"name"`
	NodeType    string `json:"nodeType"`
	Description string `json:"description,omitempty"`
	Status      string `json:"status"`
	CreatedBy   int    `json:"createdBy,omitempty"`
	CreatedAt   string `json:"createdAt"`
}

type SwaggerVersion struct {
	ID             int    `json:"id"`
	TeamID         int    `json:"teamId"`
	VersionNo      int    `json:"versionNo"`
	Filename       string `json:"filename"`
	Path           string `json:"path"`
	Checksum       string `json:"checksum"`
	OpenAPIVersion string `json:"openapiVersion,omitempty"`
	EndpointCount  int    `json:"endpointCount"`
	IsCurrent      bool   `json:"isCurrent"`
	UploadedBy     int    `json:"uploadedBy,omitempty"`
	CreatedAt      string `json:"createdAt"`
}

type BusinessSource struct {
	ID         int    `json:"id"`
	BusinessID int    `json:"businessId"`
	SourceType string `json:"sourceType"`
	VersionNo  int    `json:"versionNo"`
	Filename   string `json:"filename"`
	Path       string `json:"path"`
	Checksum   string `json:"checksum"`
	IsCurrent  bool   `json:"isCurrent"`
	UploadedBy int    `json:"uploadedBy,omitempty"`
	CreatedAt  string `json:"createdAt"`
}

type AIConnection struct {
	ExplicitDefault              bool     `json:"explicitDefault,omitempty"`
	Disabled                     bool     `json:"disabled,omitempty"`
	ID                           int      `json:"id"`
	UserID                       int      `json:"userId"`
	Provider                     string   `json:"provider"`
	Mode                         string   `json:"mode"`
	Label                        string   `json:"label"`
	Model                        string   `json:"model,omitempty"`
	AccountEmail                 string   `json:"accountEmail,omitempty"`
	ClientID                     string   `json:"clientId,omitempty"`
	EncAccess                    string   `json:"encAccess,omitempty"`
	EncRefresh                   string   `json:"encRefresh,omitempty"`
	EncIDToken                   string   `json:"encIdToken,omitempty"`
	Scopes                       string   `json:"scopes,omitempty"`
	AccessExpiresAt              string   `json:"accessExpiresAt,omitempty"`
	EnterpriseThinking           bool     `json:"enterpriseThinking,omitempty"`
	EnterpriseReasoning          string   `json:"enterpriseReasoning,omitempty"`
	EnterpriseDevModel           string   `json:"enterpriseDevModel,omitempty"`
	EnterpriseTimeout            int      `json:"enterpriseTimeout,omitempty"`
	EnterpriseMaxTokens          int      `json:"enterpriseMaxTokens,omitempty"`
	EnterpriseTemperature        *float64 `json:"enterpriseTemperature,omitempty"`
	EnterpriseProfile            string   `json:"enterpriseProfile,omitempty"`
	EnterpriseUseJSON            bool     `json:"enterpriseUseJSON,omitempty"`
	EnterpriseStreaming          bool     `json:"enterpriseStreaming,omitempty"`
	EnterpriseDevVerifiedAt      string   `json:"enterpriseDevVerifiedAt,omitempty"`
	EnterpriseAnalysisVerifiedAt string   `json:"enterpriseAnalysisVerifiedAt,omitempty"`
	Status                       string   `json:"status"`
	IsDefault                    bool     `json:"isDefault"`
	CreatedAt                    string   `json:"createdAt"`
	UpdatedAt                    string   `json:"updatedAt"`
}

type OAuthSession struct {
	ID                  int    `json:"id"`
	UserID              int    `json:"userId"`
	State               string `json:"state"`
	Nonce               string `json:"nonce"`
	Verifier            string `json:"verifier"`
	RedirectURI         string `json:"redirectUri"`
	HostID              string `json:"hostId"`
	RequestedClientID   string `json:"requestedClientId"`
	ReplaceConnectionID int    `json:"replaceConnectionId,omitempty"`
	CreatedAt           string `json:"createdAt"`
}

// AIModelTrace is an immutable attribution snapshot for each AI used by one
// analysis. Credentials, user email and raw prompts are deliberately excluded.
type AIModelTrace struct {
	ConnectionID int    `json:"connectionId"`
	Provider     string `json:"provider"`
	Mode         string `json:"mode"`
	Label        string `json:"label"`
	Model        string `json:"model"`
	At           string `json:"at"`
	Reason       string `json:"reason"`
}

type AnalysisRun struct {
	HintSourceID          int                   `json:"hintSourceId,omitempty"`
	CodeSourceID          int                   `json:"codeSourceId,omitempty"`
	DocumentLanguage      string                `json:"documentLanguage,omitempty"`
	DocumentGoal          string                `json:"documentGoal,omitempty"`
	PreferredSource       string                `json:"preferredSource,omitempty"`
	DevelopmentShare      string                `json:"developmentShare,omitempty"`
	AnalysisRevisionAt    string                `json:"analysisRevisionAt,omitempty"`
	AnalysisRevisionCause string                `json:"analysisRevisionCause,omitempty"`
	SDDStatus             string                `json:"sddStatus,omitempty"`
	WorkspaceMode         string                `json:"workspaceMode,omitempty"`
	SelectedServiceKey    string                `json:"selectedServiceKey,omitempty"`
	SelectedServiceTitle  string                `json:"selectedServiceTitle,omitempty"`
	AIUsageOperations     []TokenUsageOperation `json:"aiUsageOperations,omitempty"`
	Archived              bool                  `json:"archived,omitempty"`
	ID                    int                   `json:"id"`
	TeamID                int                   `json:"teamId"`
	BusinessID            int                   `json:"businessId"`
	UserID                int                   `json:"userId"`
	SwaggerVersionID      int                   `json:"swaggerVersionId"`
	APIDocSourceID        int                   `json:"apiDocSourceId"`
	AIConnectionID        int                   `json:"aiConnectionId,omitempty"`
	AIProvider            string                `json:"aiProvider,omitempty"`
	AIMode                string                `json:"aiMode,omitempty"`
	AIModel               string                `json:"aiModel,omitempty"`
	AILabel               string                `json:"aiLabel,omitempty"`
	AIModelHistory        []AIModelTrace        `json:"aiModelHistory,omitempty"`
	SupersededByRunID     int                   `json:"supersededByRunId,omitempty"`
	AIUsage               AIUsage               `json:"aiUsage"`
	StageHistory          []AnalysisStage       `json:"stageHistory,omitempty"`
	Status                string                `json:"status"`
	Progress              int                   `json:"progress"`
	Stage                 string                `json:"stage"`
	Error                 string                `json:"error,omitempty"`
	Analysis              map[string]any        `json:"analysis,omitempty"`
	Review                map[string]any        `json:"review,omitempty"`
	DocumentationDir      string                `json:"documentationDir,omitempty"`
	CreatedAt             string                `json:"createdAt"`
	ProcessingSeconds     int64                 `json:"processingSeconds,omitempty"`
	StartedAt             string                `json:"startedAt,omitempty"`
	CompletedAt           string                `json:"completedAt,omitempty"`
}

type AnalysisStage struct {
	Stage    string `json:"stage"`
	Progress int    `json:"progress"`
	At       string `json:"at"`
}

type ReviewDecision struct {
	ID                int            `json:"id"`
	RunID             int            `json:"runId"`
	DecisionKey       string         `json:"decisionKey"`
	Category          string         `json:"category"`
	Title             string         `json:"title"`
	Question          string         `json:"question"`
	Context           map[string]any `json:"context,omitempty"`
	Options           []string       `json:"options"`
	SelectedOption    string         `json:"selectedOption,omitempty"`
	ResolutionComment string         `json:"resolutionComment,omitempty"`
	Status            string         `json:"status"`
	ResolvedBy        int            `json:"resolvedBy,omitempty"`
	ResolvedAt        string         `json:"resolvedAt,omitempty"`
}

type Endpoint struct {
	Path         string           `json:"path"`
	Method       string           `json:"method"`
	OperationID  string           `json:"operationId,omitempty"`
	BusinessName string           `json:"businessName,omitempty"`
	Tags         []string         `json:"tags,omitempty"`
	Description  string           `json:"description,omitempty"`
	Request      []map[string]any `json:"requestFields,omitempty"`
	Response     []map[string]any `json:"responseFields,omitempty"`
}

type SwaggerSnapshot struct {
	OpenAPIVersion string     `json:"openapiVersion"`
	Endpoints      []Endpoint `json:"endpoints"`
}

func nowISO() string { return time.Now().UTC().Format(time.RFC3339) }

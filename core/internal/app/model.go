package app

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

// RawJSON is a SQLite TEXT-backed JSON value. It implements sql.Scanner and
// driver.Valuer so sqlx can map JSON columns directly onto domain structs.
type RawJSON json.RawMessage

func (r RawJSON) MarshalJSON() ([]byte, error) {
	if len(r) == 0 {
		return []byte("null"), nil
	}
	return []byte(r), nil
}

func (r *RawJSON) UnmarshalJSON(data []byte) error {
	*r = append((*r)[0:0], data...)
	return nil
}

func (r *RawJSON) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*r = RawJSON("null")
	case []byte:
		*r = append((*r)[0:0], v...)
	case string:
		*r = RawJSON(v)
	default:
		return fmt.Errorf("cannot scan %T into RawJSON", src)
	}
	if len(*r) == 0 {
		*r = RawJSON("null")
	}
	return nil
}

func (r RawJSON) Value() (driver.Value, error) {
	if len(r) == 0 {
		return "null", nil
	}
	return string(r), nil
}

// JSON returns r as a generic map, or nil when the payload is not an object.
func (r RawJSON) JSON() map[string]any {
	var m map[string]any
	if len(r) > 0 {
		_ = json.Unmarshal(r, &m)
	}
	return m
}

// Raw converts r into a json.RawMessage suitable for embedding in an API response.
func (r RawJSON) Raw() json.RawMessage { return json.RawMessage(r) }

func JSONOf(v any) RawJSON {
	b, err := json.Marshal(v)
	if err != nil {
		return RawJSON("null")
	}
	return RawJSON(b)
}

// RawJSONUnmarshal decodes a RawJSON column into a typed value.
func RawJSONUnmarshal(r RawJSON, v any) error {
	if len(r) == 0 {
		return fmt.Errorf("empty JSON")
	}
	return json.Unmarshal(r, v)
}

func EmptyObject() RawJSON { return RawJSON("{}") }
func EmptyArray() RawJSON  { return RawJSON("[]") }

// Timestamp returns the canonical wire format used across AIMemory storage.
func Timestamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func Now() string { return Timestamp(time.Now()) }

// ---------------------------------------------------------------------------
// Registry
// ---------------------------------------------------------------------------

type Protocol struct {
	ID                 string  `db:"id" json:"id"`
	Name               string  `db:"name" json:"name"`
	DisplayName        string  `db:"display_name" json:"display_name"`
	APIVersion         *string `db:"api_version" json:"api_version"`
	Endpoint           *string `db:"endpoint" json:"endpoint"`
	AuthenticationType *string `db:"authentication_type" json:"authentication_type"`
	Description        string  `db:"description" json:"description"`
	RequestSchema      RawJSON `db:"request_schema" json:"request_schema"`
	ResponseSchema     RawJSON `db:"response_schema" json:"response_schema"`
	Features           RawJSON `db:"features" json:"features"`
	Enabled            bool    `db:"enabled" json:"enabled"`
	Metadata           RawJSON `db:"metadata" json:"metadata"`
	CreatedAt          string  `db:"created_at" json:"created_at"`
	UpdatedAt          string  `db:"updated_at" json:"updated_at"`
}

type Provider struct {
	ID                 string  `db:"id" json:"id"`
	Name               string  `db:"name" json:"name"`
	BaseURL            string  `db:"base_url" json:"base_url"`
	AuthenticationType string  `db:"authentication_type" json:"authentication_type"`
	Enabled            bool    `db:"enabled" json:"enabled"`
	SupportedProtocols RawJSON `db:"supported_protocols" json:"supported_protocols"`
	CredentialRef      *string `db:"credential_ref" json:"credential_ref"`
	Metadata           RawJSON `db:"metadata" json:"metadata"`
	CreatedAt          string  `db:"created_at" json:"created_at"`
	UpdatedAt          string  `db:"updated_at" json:"updated_at"`
	DeletedAt          *string `db:"deleted_at" json:"deleted_at"`
	HasCredential      bool    `db:"-" json:"has_credential"`
	ModelCount         int     `db:"-" json:"model_count,omitempty"`
}

type Model struct {
	ID              string  `db:"id" json:"id"`
	ProviderID      string  `db:"provider_id" json:"provider_id"`
	ModelName       string  `db:"model_name" json:"model_name"`
	DisplayName     string  `db:"display_name" json:"display_name"`
	Protocols       RawJSON `db:"protocols" json:"protocols"`
	Capabilities    RawJSON `db:"capabilities" json:"capabilities"`
	ContextLength   *int    `db:"context_length" json:"context_length"`
	MaxOutputTokens *int    `db:"max_output_tokens" json:"max_output_tokens"`
	Pricing         RawJSON `db:"pricing" json:"pricing"`
	Status          string  `db:"status" json:"status"`
	Metadata        RawJSON `db:"metadata" json:"metadata"`
	CreatedAt       string  `db:"created_at" json:"created_at"`
	UpdatedAt       string  `db:"updated_at" json:"updated_at"`
	DeletedAt       *string `db:"deleted_at" json:"deleted_at"`
	ProviderName    string  `db:"provider_name" json:"provider_name,omitempty"`
}

type ModelCapability struct {
	ID                  string  `db:"id" json:"id"`
	ModelID             string  `db:"model_id" json:"model_id"`
	Protocol            string  `db:"protocol" json:"protocol"`
	Capability          string  `db:"capability" json:"capability"`
	Status              string  `db:"status" json:"status"`
	APIVersion          *string `db:"api_version" json:"api_version"`
	SupportedParameters RawJSON `db:"supported_parameters" json:"supported_parameters"`
	SupportedValues     RawJSON `db:"supported_values" json:"supported_values"`
	DocumentationURL    *string `db:"documentation_url" json:"documentation_url"`
	VerifiedAt          *string `db:"verified_at" json:"verified_at"`
	TestStatus          string  `db:"test_status" json:"test_status"`
	Metadata            RawJSON `db:"metadata" json:"metadata"`
	CreatedAt           string  `db:"created_at" json:"created_at"`
	UpdatedAt           string  `db:"updated_at" json:"updated_at"`
}

type Profile struct {
	ID          string  `db:"id" json:"id"`
	Name        string  `db:"name" json:"name"`
	Description string  `db:"description" json:"description"`
	Protocol    *string `db:"protocol" json:"protocol"`
	Config      RawJSON `db:"config" json:"config"`
	IsSystem    bool    `db:"is_system" json:"is_system"`
	Metadata    RawJSON `db:"metadata" json:"metadata"`
	CreatedAt   string  `db:"created_at" json:"created_at"`
	UpdatedAt   string  `db:"updated_at" json:"updated_at"`
	DeletedAt   *string `db:"deleted_at" json:"deleted_at"`
}

type Role struct {
	ID          string  `db:"id" json:"id"`
	Name        string  `db:"name" json:"name"`
	Description string  `db:"description" json:"description"`
	BuiltIn     bool    `db:"built_in" json:"built_in"`
	Metadata    RawJSON `db:"metadata" json:"metadata"`
}

type Channel struct {
	ID                  string  `db:"id" json:"id"`
	Name                string  `db:"name" json:"name"`
	DisplayName         string  `db:"display_name" json:"display_name"`
	Description         string  `db:"description" json:"description"`
	Visibility          string  `db:"visibility" json:"visibility"`
	SortOrder           int     `db:"sort_order" json:"sort_order"`
	RawProviderChannels RawJSON `db:"raw_provider_channels" json:"raw_provider_channels"`
	IsCustom            bool    `db:"is_custom" json:"is_custom"`
	BuiltIn             bool    `db:"built_in" json:"built_in"`
	Metadata            RawJSON `db:"metadata" json:"metadata"`
	CreatedAt           string  `db:"created_at" json:"created_at"`
	UpdatedAt           string  `db:"updated_at" json:"updated_at"`
}

// ---------------------------------------------------------------------------
// Projects / documents / decisions / tasks
// ---------------------------------------------------------------------------

type Project struct {
	ID                string  `db:"id" json:"id"`
	Name              string  `db:"name" json:"name"`
	Description       string  `db:"description" json:"description"`
	Status            string  `db:"status" json:"status"`
	TechStack         RawJSON `db:"tech_stack" json:"tech_stack"`
	Tags              RawJSON `db:"tags" json:"tags"`
	Metadata          RawJSON `db:"metadata" json:"metadata"`
	CreatedAt         string  `db:"created_at" json:"created_at"`
	UpdatedAt         string  `db:"updated_at" json:"updated_at"`
	DeletedAt         *string `db:"deleted_at" json:"deleted_at"`
	ConversationCount int     `db:"conversation_count" json:"conversation_count,omitempty"`
	KnowledgeCount    int     `db:"knowledge_count" json:"knowledge_count,omitempty"`
}

type ProjectDocument struct {
	ID           string  `db:"id" json:"id"`
	ProjectID    string  `db:"project_id" json:"project_id"`
	Title        string  `db:"title" json:"title"`
	Content      string  `db:"content" json:"content"`
	MimeType     string  `db:"mime_type" json:"mime_type"`
	SourceURL    *string `db:"source_url" json:"source_url"`
	AttachmentID *string `db:"attachment_id" json:"attachment_id"`
	Metadata     RawJSON `db:"metadata" json:"metadata"`
	CreatedAt    string  `db:"created_at" json:"created_at"`
	UpdatedAt    string  `db:"updated_at" json:"updated_at"`
	DeletedAt    *string `db:"deleted_at" json:"deleted_at"`
}

type ProjectDecision struct {
	ID                string  `db:"id" json:"id"`
	ProjectID         string  `db:"project_id" json:"project_id"`
	Title             string  `db:"title" json:"title"`
	Content           string  `db:"content" json:"content"`
	Status            string  `db:"status" json:"status"`
	SourceKnowledgeID *string `db:"source_knowledge_id" json:"source_knowledge_id"`
	DecidedAt         *string `db:"decided_at" json:"decided_at"`
	Metadata          RawJSON `db:"metadata" json:"metadata"`
	CreatedAt         string  `db:"created_at" json:"created_at"`
	UpdatedAt         string  `db:"updated_at" json:"updated_at"`
	DeletedAt         *string `db:"deleted_at" json:"deleted_at"`
}

type ProjectTask struct {
	ID                string  `db:"id" json:"id"`
	ProjectID         string  `db:"project_id" json:"project_id"`
	Title             string  `db:"title" json:"title"`
	Description       string  `db:"description" json:"description"`
	Status            string  `db:"status" json:"status"`
	Priority          string  `db:"priority" json:"priority"`
	SourceKnowledgeID *string `db:"source_knowledge_id" json:"source_knowledge_id"`
	Metadata          RawJSON `db:"metadata" json:"metadata"`
	CreatedAt         string  `db:"created_at" json:"created_at"`
	UpdatedAt         string  `db:"updated_at" json:"updated_at"`
	CompletedAt       *string `db:"completed_at" json:"completed_at"`
	DeletedAt         *string `db:"deleted_at" json:"deleted_at"`
}

// ---------------------------------------------------------------------------
// Conversations
// ---------------------------------------------------------------------------

type Conversation struct {
	ID             string  `db:"id" json:"id"`
	ProjectID      *string `db:"project_id" json:"project_id"`
	Title          string  `db:"title" json:"title"`
	SourceProvider *string `db:"source_provider" json:"source_provider"`
	SourceProtocol *string `db:"source_protocol" json:"source_protocol"`
	SourceModel    *string `db:"source_model" json:"source_model"`
	Status         string  `db:"status" json:"status"`
	Tags           RawJSON `db:"tags" json:"tags"`
	Metadata       RawJSON `db:"metadata" json:"metadata"`
	CreatedAt      string  `db:"created_at" json:"created_at"`
	UpdatedAt      string  `db:"updated_at" json:"updated_at"`
	DeletedAt      *string `db:"deleted_at" json:"deleted_at"`
	MessageCount   int     `db:"message_count" json:"message_count,omitempty"`
	RunCount       int     `db:"run_count" json:"run_count,omitempty"`
	ProjectName    string  `db:"project_name" json:"project_name,omitempty"`
}

type Message struct {
	ID              string        `db:"id" json:"id"`
	ConversationID  string        `db:"conversation_id" json:"conversation_id"`
	RunID           *string       `db:"run_id" json:"run_id"`
	ParentMessageID *string       `db:"parent_message_id" json:"parent_message_id"`
	Sequence        int           `db:"sequence" json:"sequence"`
	Role            string        `db:"role" json:"role"`
	Channel         string        `db:"channel" json:"channel"`
	ToolCallIDs     RawJSON       `db:"tool_call_ids" json:"tool_call_ids"`
	Source          RawJSON       `db:"source" json:"source"`
	Visibility      string        `db:"visibility" json:"visibility"`
	RawPayload      RawJSON       `db:"raw_payload" json:"raw_payload"`
	Metadata        RawJSON       `db:"metadata" json:"metadata"`
	CreatedAt       string        `db:"created_at" json:"created_at"`
	DeletedAt       *string       `db:"deleted_at" json:"deleted_at"`
	Content         []MessagePart `db:"-" json:"content,omitempty"`
}

type MessagePart struct {
	ID           string  `db:"id" json:"id"`
	MessageID    string  `db:"message_id" json:"message_id"`
	Sequence     int     `db:"sequence" json:"sequence"`
	Type         string  `db:"type" json:"type"`
	Text         string  `db:"text" json:"text"`
	MimeType     *string `db:"mime_type" json:"mime_type"`
	AttachmentID *string `db:"attachment_id" json:"attachment_id"`
	ProviderType *string `db:"provider_type" json:"provider_type"`
	RawPayload   RawJSON `db:"raw_payload" json:"raw_payload"`
	Metadata     RawJSON `db:"metadata" json:"metadata"`
	CreatedAt    string  `db:"created_at" json:"created_at"`
}

type CanonicalItem struct {
	ID             string  `db:"id" json:"id"`
	ConversationID *string `db:"conversation_id" json:"conversation_id"`
	RunID          *string `db:"run_id" json:"run_id"`
	Sequence       int     `db:"sequence" json:"sequence"`
	ItemType       string  `db:"item_type" json:"item_type"`
	Payload        RawJSON `db:"payload" json:"payload"`
	ProviderType   *string `db:"provider_type" json:"provider_type"`
	RawPayload     RawJSON `db:"raw_payload" json:"raw_payload"`
	Metadata       RawJSON `db:"metadata" json:"metadata"`
	CreatedAt      string  `db:"created_at" json:"created_at"`
}

type Attachment struct {
	ID             string  `db:"id" json:"id"`
	ProjectID      *string `db:"project_id" json:"project_id"`
	ConversationID *string `db:"conversation_id" json:"conversation_id"`
	MessageID      *string `db:"message_id" json:"message_id"`
	Filename       string  `db:"filename" json:"filename"`
	MimeType       string  `db:"mime_type" json:"mime_type"`
	Kind           string  `db:"kind" json:"kind"`
	SizeBytes      int64   `db:"size_bytes" json:"size_bytes"`
	SHA256         string  `db:"sha256" json:"sha256"`
	StoragePath    string  `db:"storage_path" json:"storage_path"`
	Metadata       RawJSON `db:"metadata" json:"metadata"`
	CreatedAt      string  `db:"created_at" json:"created_at"`
	DeletedAt      *string `db:"deleted_at" json:"deleted_at"`
}

// ---------------------------------------------------------------------------
// Model runs
// ---------------------------------------------------------------------------

type ModelRun struct {
	ID                     string  `db:"id" json:"id"`
	ConversationID         *string `db:"conversation_id" json:"conversation_id"`
	ProjectID              *string `db:"project_id" json:"project_id"`
	ProviderID             *string `db:"provider_id" json:"provider_id"`
	ModelID                *string `db:"model_id" json:"model_id"`
	Protocol               *string `db:"protocol" json:"protocol"`
	ProfileID              *string `db:"profile_id" json:"profile_id"`
	RequestPayload         RawJSON `db:"request_payload" json:"request_payload"`
	ResponsePayload        RawJSON `db:"response_payload" json:"response_payload"`
	NormalizedRequest      RawJSON `db:"normalized_request" json:"normalized_request"`
	NormalizedResponse     RawJSON `db:"normalized_response" json:"normalized_response"`
	ReasoningConfiguration RawJSON `db:"reasoning_configuration" json:"reasoning_configuration"`
	Status                 string  `db:"status" json:"status"`
	InputTokens            *int    `db:"input_tokens" json:"input_tokens"`
	OutputTokens           *int    `db:"output_tokens" json:"output_tokens"`
	ReasoningTokens        *int    `db:"reasoning_tokens" json:"reasoning_tokens"`
	CachedTokens           *int    `db:"cached_tokens" json:"cached_tokens"`
	TotalTokens            *int    `db:"total_tokens" json:"total_tokens"`
	LatencyMS              *int    `db:"latency_ms" json:"latency_ms"`
	FinishReason           *string `db:"finish_reason" json:"finish_reason"`
	Error                  *string `db:"error" json:"error"`
	Metadata               RawJSON `db:"metadata" json:"metadata"`
	CreatedAt              string  `db:"created_at" json:"created_at"`
	CompletedAt            *string `db:"completed_at" json:"completed_at"`
	DeletedAt              *string `db:"deleted_at" json:"deleted_at"`
	ProviderName           string  `db:"-" json:"provider_name,omitempty"`
	ModelName              string  `db:"-" json:"model_name,omitempty"`
	ConversationTitle      string  `db:"-" json:"conversation_title,omitempty"`
}

type ModelRequest struct {
	ID                 string  `db:"id" json:"id"`
	RunID              string  `db:"run_id" json:"run_id"`
	RawPayload         RawJSON `db:"raw_payload" json:"raw_payload"`
	NormalizedPayload  RawJSON `db:"normalized_payload" json:"normalized_payload"`
	TransformedPayload RawJSON `db:"transformed_payload" json:"transformed_payload"`
	Warnings           RawJSON `db:"warnings" json:"warnings"`
	CreatedAt          string  `db:"created_at" json:"created_at"`
}

type ModelResponse struct {
	ID                 string  `db:"id" json:"id"`
	RunID              string  `db:"run_id" json:"run_id"`
	RawPayload         RawJSON `db:"raw_payload" json:"raw_payload"`
	NormalizedPayload  RawJSON `db:"normalized_payload" json:"normalized_payload"`
	TransformedPayload RawJSON `db:"transformed_payload" json:"transformed_payload"`
	Warnings           RawJSON `db:"warnings" json:"warnings"`
	CreatedAt          string  `db:"created_at" json:"created_at"`
}

type StreamEvent struct {
	ID                 string  `db:"id" json:"id"`
	RunID              string  `db:"run_id" json:"run_id"`
	Sequence           int     `db:"sequence" json:"sequence"`
	ProviderEventType  *string `db:"provider_event_type" json:"provider_event_type"`
	CanonicalEventType *string `db:"canonical_event_type" json:"canonical_event_type"`
	Payload            RawJSON `db:"payload" json:"payload"`
	CreatedAt          string  `db:"created_at" json:"created_at"`
}

type ReasoningRecord struct {
	ID         string  `db:"id" json:"id"`
	RunID      string  `db:"run_id" json:"run_id"`
	MessageID  *string `db:"message_id" json:"message_id"`
	Kind       string  `db:"kind" json:"kind"`
	Content    string  `db:"content" json:"content"`
	RawPayload RawJSON `db:"raw_payload" json:"raw_payload"`
	Metadata   RawJSON `db:"metadata" json:"metadata"`
	CreatedAt  string  `db:"created_at" json:"created_at"`
}

type UsageRecord struct {
	ID              string  `db:"id" json:"id"`
	RunID           string  `db:"run_id" json:"run_id"`
	InputTokens     *int    `db:"input_tokens" json:"input_tokens"`
	OutputTokens    *int    `db:"output_tokens" json:"output_tokens"`
	ReasoningTokens *int    `db:"reasoning_tokens" json:"reasoning_tokens"`
	CachedTokens    *int    `db:"cached_tokens" json:"cached_tokens"`
	TotalTokens     *int    `db:"total_tokens" json:"total_tokens"`
	RawPayload      RawJSON `db:"raw_payload" json:"raw_payload"`
	CreatedAt       string  `db:"created_at" json:"created_at"`
}

// ReasoningConfig is the canonical reasoning configuration. It intentionally is
// never collapsed into a single boolean.
type ReasoningConfig struct {
	Enabled       bool   `json:"enabled"`
	Mode          string `json:"mode"`
	Effort        string `json:"effort"`
	BudgetTokens  *int   `json:"budget_tokens"`
	Summary       string `json:"summary"`
	Visibility    string `json:"visibility"`
	Configured    bool   `json:"configured"`
	ProviderState string `json:"provider_state,omitempty"`
}

// DefaultReasoningConfig is used when the provider request contains no
// reasoning-related fields. It does not claim that reasoning is enabled or
// disabled; mode=provider_default plus configured=false records the unknown
// state explicitly.
func DefaultReasoningConfig() ReasoningConfig {
	return ReasoningConfig{Enabled: true, Mode: "provider_default", Effort: "provider_default", Summary: "none", Visibility: "provider_dependent", Configured: false}
}

func (r ReasoningConfig) ToJSON() RawJSON { return JSONOf(r) }

// ---------------------------------------------------------------------------
// Tools
// ---------------------------------------------------------------------------

type ToolDefinition struct {
	ID          string  `db:"id" json:"id"`
	ProjectID   *string `db:"project_id" json:"project_id"`
	Name        string  `db:"name" json:"name"`
	Description string  `db:"description" json:"description"`
	InputSchema RawJSON `db:"input_schema" json:"input_schema"`
	Version     int     `db:"version" json:"version"`
	Enabled     bool    `db:"enabled" json:"enabled"`
	Metadata    RawJSON `db:"metadata" json:"metadata"`
	CreatedAt   string  `db:"created_at" json:"created_at"`
	UpdatedAt   string  `db:"updated_at" json:"updated_at"`
	DeletedAt   *string `db:"deleted_at" json:"deleted_at"`
	Source      string  `db:"-" json:"source,omitempty"`
}

type ToolCall struct {
	ID             string             `db:"id" json:"id"`
	ConversationID *string            `db:"conversation_id" json:"conversation_id"`
	RunID          *string            `db:"run_id" json:"run_id"`
	MessageID      *string            `db:"message_id" json:"message_id"`
	CallID         string             `db:"call_id" json:"call_id"`
	ToolName       string             `db:"tool_name" json:"tool_name"`
	Arguments      RawJSON            `db:"arguments" json:"arguments"`
	Status         string             `db:"status" json:"status"`
	StartedAt      *string            `db:"started_at" json:"started_at"`
	CompletedAt    *string            `db:"completed_at" json:"completed_at"`
	Metadata       RawJSON            `db:"metadata" json:"metadata"`
	CreatedAt      string             `db:"created_at" json:"created_at"`
	UpdatedAt      string             `db:"updated_at" json:"updated_at"`
	Result         *ToolResult        `db:"-" json:"result,omitempty"`
	Logs           []ToolExecutionLog `db:"-" json:"logs,omitempty"`
}

type ToolResult struct {
	ID         string  `db:"id" json:"id"`
	ToolCallID string  `db:"tool_call_id" json:"tool_call_id"`
	CallID     string  `db:"call_id" json:"call_id"`
	Status     string  `db:"status" json:"status"`
	Output     RawJSON `db:"output" json:"output"`
	Error      *string `db:"error" json:"error"`
	Metadata   RawJSON `db:"metadata" json:"metadata"`
	CreatedAt  string  `db:"created_at" json:"created_at"`
}

type ToolExecutionLog struct {
	ID         string  `db:"id" json:"id"`
	ToolCallID string  `db:"tool_call_id" json:"tool_call_id"`
	Event      string  `db:"event" json:"event"`
	Detail     RawJSON `db:"detail" json:"detail"`
	CreatedAt  string  `db:"created_at" json:"created_at"`
}

// ---------------------------------------------------------------------------
// Knowledge
// ---------------------------------------------------------------------------

type KnowledgeNode struct {
	ID                   string   `db:"id" json:"id"`
	ProjectID            *string  `db:"project_id" json:"project_id"`
	Title                string   `db:"title" json:"title"`
	Content              string   `db:"content" json:"content"`
	Category             string   `db:"category" json:"category"`
	Status               string   `db:"status" json:"status"`
	Confidence           *float64 `db:"confidence" json:"confidence"`
	SourceConversationID *string  `db:"source_conversation_id" json:"source_conversation_id"`
	SourceMessageIDs     RawJSON  `db:"source_message_ids" json:"source_message_ids"`
	Version              int      `db:"version" json:"version"`
	Tags                 RawJSON  `db:"tags" json:"tags"`
	Metadata             RawJSON  `db:"metadata" json:"metadata"`
	CreatedAt            string   `db:"created_at" json:"created_at"`
	UpdatedAt            string   `db:"updated_at" json:"updated_at"`
	DeletedAt            *string  `db:"deleted_at" json:"deleted_at"`
	ProjectName          string   `db:"project_name" json:"project_name,omitempty"`
}

type KnowledgeVersion struct {
	ID          string  `db:"id" json:"id"`
	KnowledgeID string  `db:"knowledge_id" json:"knowledge_id"`
	Version     int     `db:"version" json:"version"`
	Snapshot    RawJSON `db:"snapshot" json:"snapshot"`
	CreatedAt   string  `db:"created_at" json:"created_at"`
}

type KnowledgeRelation struct {
	ID              string  `db:"id" json:"id"`
	ProjectID       *string `db:"project_id" json:"project_id"`
	FromKnowledgeID string  `db:"from_knowledge_id" json:"from_knowledge_id"`
	ToKnowledgeID   string  `db:"to_knowledge_id" json:"to_knowledge_id"`
	RelationType    string  `db:"relation_type" json:"relation_type"`
	Metadata        RawJSON `db:"metadata" json:"metadata"`
	CreatedAt       string  `db:"created_at" json:"created_at"`
	ToTitle         string  `db:"to_title" json:"to_title,omitempty"`
}

// ---------------------------------------------------------------------------
// Context
// ---------------------------------------------------------------------------

type ContextSnapshot struct {
	ID              string  `db:"id" json:"id"`
	ProjectID       string  `db:"project_id" json:"project_id"`
	Title           string  `db:"title" json:"title"`
	Task            string  `db:"task" json:"task"`
	Include         RawJSON `db:"include" json:"include"`
	Exclude         RawJSON `db:"exclude" json:"exclude"`
	MaxTokens       int     `db:"max_tokens" json:"max_tokens"`
	Context         RawJSON `db:"context" json:"context"`
	Sources         RawJSON `db:"sources" json:"sources"`
	TokenEstimate   int     `db:"token_estimate" json:"token_estimate"`
	ContentMarkdown string  `db:"content_markdown" json:"content_markdown"`
	Version         int     `db:"version" json:"version"`
	CreatedAt       string  `db:"created_at" json:"created_at"`
	UpdatedAt       string  `db:"updated_at" json:"updated_at"`
	DeletedAt       *string `db:"deleted_at" json:"deleted_at"`
}

type ContextSource struct {
	ID         string  `db:"id" json:"id"`
	SnapshotID string  `db:"snapshot_id" json:"snapshot_id"`
	SourceType string  `db:"source_type" json:"source_type"`
	SourceID   string  `db:"source_id" json:"source_id"`
	Metadata   RawJSON `db:"metadata" json:"metadata"`
	CreatedAt  string  `db:"created_at" json:"created_at"`
}

// ---------------------------------------------------------------------------
// API keys & audit
// ---------------------------------------------------------------------------

type APIKey struct {
	ID         string            `db:"id" json:"id"`
	Name       string            `db:"name" json:"name"`
	KeyPrefix  string            `db:"key_prefix" json:"key_prefix"`
	KeyHash    string            `db:"key_hash" json:"-"`
	Scopes     RawJSON           `db:"scopes" json:"scopes"`
	ProjectIDs RawJSON           `db:"project_ids" json:"project_ids"`
	Enabled    bool              `db:"enabled" json:"enabled"`
	Metadata   RawJSON           `db:"metadata" json:"metadata"`
	CreatedAt  string            `db:"created_at" json:"created_at"`
	LastUsedAt *string           `db:"last_used_at" json:"last_used_at"`
	ExpiresAt  *string           `db:"expires_at" json:"expires_at"`
	RevokedAt  *string           `db:"revoked_at" json:"revoked_at"`
	Usage      *APIKeyTokenUsage `db:"-" json:"usage,omitempty"`
}

type APIKeyTokenUsage struct {
	APIKeyID          string   `db:"api_key_id" json:"api_key_id"`
	APIKeyName        string   `db:"api_key_name" json:"api_key_name"`
	APIKeyKind        string   `db:"api_key_kind" json:"api_key_kind"`
	ConversationCount int64    `db:"conversation_count" json:"conversation_count"`
	RunCount          int64    `db:"run_count" json:"run_count"`
	InputTokens       int64    `db:"input_tokens" json:"input_tokens"`
	OutputTokens      int64    `db:"output_tokens" json:"output_tokens"`
	ReasoningTokens   int64    `db:"reasoning_tokens" json:"reasoning_tokens"`
	CachedTokens      int64    `db:"cached_tokens" json:"cached_tokens"`
	TotalTokens       int64    `db:"total_tokens" json:"total_tokens"`
	TotalInputTokens  int64    `db:"total_input_tokens" json:"total_input_tokens"`
	CacheHitRate      *float64 `db:"-" json:"cache_hit_rate"`
}

type APIPermission struct {
	ID        string  `db:"id" json:"id"`
	APIKeyID  string  `db:"api_key_id" json:"api_key_id"`
	Resource  string  `db:"resource" json:"resource"`
	Action    string  `db:"action" json:"action"`
	ProjectID *string `db:"project_id" json:"project_id"`
	CreatedAt string  `db:"created_at" json:"created_at"`
}

type APIAccessLog struct {
	ID         string  `db:"id" json:"id"`
	Method     string  `db:"method" json:"method"`
	Path       string  `db:"path" json:"path"`
	StatusCode int     `db:"status_code" json:"status_code"`
	LatencyMS  int     `db:"latency_ms" json:"latency_ms"`
	Actor      string  `db:"actor" json:"actor"`
	APIKeyID   *string `db:"api_key_id" json:"api_key_id"`
	IP         *string `db:"ip" json:"ip"`
	Error      *string `db:"error" json:"error"`
	CreatedAt  string  `db:"created_at" json:"created_at"`
}

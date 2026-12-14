// Package planner validates untrusted, advisory legal plans. It does not
// dispatch tools, produce answers, read a database, or accept executable code.
package planner

import "context"

const (
	SchemaVersion = 1
	MaxJSONBytes = 8*1024
	MaxInputQuestionRunes = 2000
	MaxRecentTurns = 4

	StatusReady = "ready"
	StatusNeedsClarification = "needs_clarification"
	StatusUnsupported = "unsupported"

	IntentLegal = "legal_lookup"
	IntentUnsupported = "unsupported"

	PolicyDirect = "direct"
	PolicyCompose = "compose"
	PolicyNone = "none"

	OperationResolveDocument = "resolve_document"
	OperationDocumentOverview = "document_overview"
	OperationReadExactProvision = "read_exact_provision"
	OperationSearchWithinDocument = "search_within_document"
	OperationLegalMetadata = "legal_metadata"
	OperationLegalApplicability = "legal_applicability"
	OperationLegalComparison = "legal_comparison"
	OperationLegalTopicSearch = "legal_topic_search"

	RefCurrentDocument = "current_document"
	ToolResolveLegalDocument = "resolve_legal_document"
	ToolSearchLegalEvidence = "search_legal_evidence"
)

// Input contains user language and server-selected conversational slots only.
// Application/database IDs and previous assistant answers are never exposed.
type Input struct {
	Question string `json:"question"`
	DocumentNumber string `json:"document_number,omitempty"`
	DocumentTitle string `json:"document_title,omitempty"`
	ArticleNumber string `json:"article_number,omitempty"`
	ClauseNumber string `json:"clause_number,omitempty"`
	LegalAsOf string `json:"legal_as_of,omitempty"`
	RecentUserTurns []string `json:"recent_user_turns,omitempty"`
	RequireApplicability bool `json:"require_applicability,omitempty"`
	NamedDocument bool `json:"named_document,omitempty"`
}

type Client interface {
	Plan(context.Context, Input) (Output, error)
}

type ContextRefs struct {
	Document string `json:"document,omitempty"`
}

type Entities struct {
	DocumentNumber string `json:"document_number,omitempty"`
	DocumentTitle string `json:"document_title,omitempty"`
	LegalTopic string `json:"legal_topic,omitempty"`
	ArticleNumber string `json:"article_number,omitempty"`
	ClauseNumber string `json:"clause_number,omitempty"`
}

type TemporalScope struct {
	LegalAsOf string `json:"legal_as_of,omitempty"`
}

type ToolArguments struct {
	DocumentRef string `json:"document_ref,omitempty"`
	Query string `json:"query,omitempty"`
}

type ToolCall struct {
	// ID is only an opaque label within this one plan, never a database ID.
	ID string `json:"id"`
	Tool string `json:"tool"`
	Arguments ToolArguments `json:"arguments"`
	DependsOn []string `json:"depends_on"`
}

type Clarification struct {
	Message string `json:"message"`
	Options []string `json:"options,omitempty"`
}

type Output struct {
	SchemaVersion int `json:"schema_version"`
	Status string `json:"status"`
	Intent string `json:"intent"`
	Operation string `json:"operation,omitempty"`
	AnswerPolicy string `json:"answer_policy"`
	ContextRefs ContextRefs `json:"context_refs,omitempty"`
	Entities Entities `json:"entities,omitempty"`
	TemporalScope TemporalScope `json:"temporal_scope,omitempty"`
	ToolCalls []ToolCall `json:"tool_calls"`
	Clarification *Clarification `json:"clarification,omitempty"`
}

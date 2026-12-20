package assistant

import (
	"app/internal/assistant/advisory"
	"app/internal/assistant/tools"
)

// TemporalScope separates the legal geography vintage from the date of
// mapped observations. Indicator year and legal effective date are independent.
type TemporalScope struct {
	BoundaryCode string `json:"boundary_code,omitempty"`
	BoundaryAsOf string `json:"boundary_as_of,omitempty"`
	DataAsOf     string `json:"data_as_of,omitempty"`
	SnapshotID   int64  `json:"snapshot_id,omitempty"`
}

type LegalContext struct {
	DocumentID string `json:"document_id,omitempty"`
	DocumentNumber string `json:"document_number,omitempty"`
	DocumentTitle string `json:"document_title,omitempty"`
	ArticleNumber string `json:"article_number,omitempty"`
	ClauseNumber string `json:"clause_number,omitempty"`
	AsOf string `json:"as_of,omitempty"`
	AsOfExplicit bool `json:"as_of_explicit,omitempty"`
}

type AreaContext struct {
	ID int64 `json:"id,omitempty"`
	AdminType string `json:"admin_type,omitempty"`
	ParentID int64 `json:"parent_id,omitempty"`
	ParentName string `json:"parent_name,omitempty"`
	Code string `json:"code,omitempty"`
	FullName string `json:"full_name,omitempty"`
	AdminLevel int16 `json:"admin_level,omitempty"`
	Name string `json:"name"`
	BoundaryCode string `json:"boundary_code,omitempty"`
}

type MarketContext struct {
	BoundaryCode string `json:"boundary_code,omitempty"`
	LastFeatureID int64 `json:"last_feature_id,omitempty"`
	OSMAnchorFeatureID int64 `json:"osm_anchor_feature_id,omitempty"`
	OSMAnchorLabel string `json:"osm_anchor_label,omitempty"`
	FeatureIDs []int64 `json:"feature_ids,omitempty"`
	RankOrder string `json:"rank_order,omitempty"`
	RankLimit int32 `json:"rank_limit,omitempty"`
	RankLevel int16 `json:"rank_level,omitempty"`
	Areas []AreaContext `json:"areas,omitempty"`
	IndicatorCodes []string `json:"indicator_codes,omitempty"`
	FromYear int16 `json:"from_year,omitempty"`
	ToYear int16 `json:"to_year,omitempty"`
	OSMFeatureTypes []string `json:"osm_feature_types,omitempty"`
	ProfileSections []ProfileSection `json:"profile_sections,omitempty"`
	IndicatorCode string `json:"indicator_code"`
	Year int16 `json:"year"`
}

type PendingClarification struct {
	TemporalScope *TemporalScope `json:"temporal_scope,omitempty"`
	AreaChoices []AreaContext `json:"area_choices,omitempty"`
	IndicatorQuery string `json:"indicator_query,omitempty"`
	AreaNames []string `json:"area_names,omitempty"`
	FromYear int16 `json:"from_year,omitempty"`
	ToYear int16 `json:"to_year,omitempty"`
	MarketIntent Intent `json:"market_intent,omitempty"`
	Kind string `json:"kind"`
	OriginalQuestion string `json:"original_question"`
	Legal *LegalContext `json:"legal,omitempty"`
	Choices []tools.DocumentCandidate `json:"choices,omitempty"`
	AreaName string `json:"area_name,omitempty"`
	BoundaryCode string `json:"boundary_code,omitempty"`
	IndicatorCode string `json:"indicator_code,omitempty"`
	Year int16 `json:"year,omitempty"`
}

type MCPScope struct {
	Areas []string `json:"areas,omitempty"`
	Indicators []string `json:"indicators,omitempty"`
	BoundaryCode string `json:"boundary_code,omitempty"`
	Year int16 `json:"year,omitempty"`
	DocumentNumber string `json:"document_number,omitempty"`
	// Sector/profile and run references come only from the advisory engine.
	Sector string `json:"sector,omitempty"`
	ProfileCode string `json:"profile_code,omitempty"`
	LegalAsOf string `json:"legal_as_of,omitempty"`
	ProjectArea string `json:"project_area,omitempty"`
	Budget string `json:"budget,omitempty"`
	Workers string `json:"workers,omitempty"`
	LastRunID string `json:"last_run_id,omitempty"`
}

type MCPContext struct {
	Domain string `json:"domain,omitempty"`
	Scope *MCPScope `json:"scope,omitempty"`
	PriorQuestions []string `json:"prior_questions,omitempty"`
	Pending string `json:"pending_clarification,omitempty"`
}

type ConversationState struct {
	GuestSignature string `json:"guest_signature,omitempty"`
	MCP *MCPContext `json:"mcp,omitempty"`
	Investment *advisory.Context `json:"investment,omitempty"`
	ProvinceView string `json:"province_view,omitempty"`
	TemporalScope *TemporalScope `json:"temporal_scope,omitempty"`
	SchemaVersion int `json:"schema_version,omitempty"`
	LastOperation Intent `json:"last_operation,omitempty"`
	LastIntent Intent `json:"last_intent,omitempty"`
	Legal *LegalContext `json:"legal,omitempty"`
	Area *AreaContext `json:"area,omitempty"`
	Market *MarketContext `json:"market,omitempty"`
	Pending *PendingClarification `json:"pending,omitempty"`
}

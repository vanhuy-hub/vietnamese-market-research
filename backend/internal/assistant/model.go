package assistant

import (
	"app/internal/assistant/advisory"
	"app/internal/assistant/tools"
	"app/internal/rag/search"
)

type Intent string

const (
	IntentLegalLookup  Intent = "legal_lookup"
	IntentInvestmentAdvisory Intent = "investment_advisory"
	IntentGeographyLookup Intent = "geography_lookup"
	IntentAreaSnapshot Intent = "area_snapshot"
	IntentAreaProfile Intent = "area_profile"
	IntentIndicatorSeries Intent = "indicator_series"
	IntentIndicatorComparison Intent = "indicator_comparison"
	IntentOSMFact Intent = "osm_fact"
	IntentOSMFeatureList Intent = "osm_feature_list"
	IntentOSMFeatureDetail Intent = "osm_feature_detail"
	IntentOSMNearby Intent = "osm_nearby"
	IntentOSMDistance Intent = "osm_distance"
	IntentOSMRanking Intent = "osm_ranking"
	IntentAdminAreaChildren Intent = "admin_area_children"
	IntentIndicatorRanking Intent = "indicator_ranking"
	IntentIndicatorCoverage Intent = "indicator_coverage"
	IntentIndicatorAvailableYears Intent = "indicator_available_years"
	IntentIndicatorCatalog Intent = "indicator_catalog"
	IntentLocalityNeighbors Intent = "locality_neighbors"
	IntentLocalityOverview Intent = "locality_overview"
	IntentAreaVersionsComparison Intent = "area_versions_comparison"
	IntentBoundaryCoverage Intent = "boundary_coverage"
	IntentIndicatorDefinition Intent = "indicator_definition"
	IntentAreaScreening Intent = "area_screening"
	IntentAreaHighlights Intent = "area_highlights"
)

type Request struct {
	turnPlannerRouted bool
	turnPlannerFailed bool
	forceLegalPlanner bool
	plannedMarketIntent Intent
	investmentPlan *investmentDirective
	DocumentKey string `json:"document_key,omitempty" binding:"omitempty,max=320"`
	DocumentMode string `json:"mode,omitempty" binding:"omitempty,oneof=ask_document summarize"`
	FeatureID int64 `json:"-"`
	FeatureSearch string `json:"-"`
	OSMRadiusKM float64 `json:"-"`
	OSMAnchorFeatureID int64 `json:"-"`
	OSMAnchorLabel string `json:"-"`
	RankOrder string `json:"-"`
	RankLimit int32 `json:"-"`
	RankLevel int16 `json:"-"`
	RankTarget bool `json:"-"`
	RecentQuestions []string `json:"-"`
	AreaNames []string `json:"-"`
	IndicatorCodes []string `json:"-"`
	FromYear int16 `json:"-"`
	ToYear int16 `json:"-"`
	OSMFeatureTypes []string `json:"-"`
	ProfileSections []ProfileSection `json:"-"`
	MarketHint Intent `json:"-"`
	Legal *LegalContext `json:"-"`
	Keywords string `json:"-"`
	IndicatorQuery string `json:"-"`
	Question      string `json:"question" binding:"required,max=2000"`
	Intent        Intent `json:"intent"`
	AreaName      string `json:"area_name" binding:"omitempty,max=100"`
	BoundaryCode  string `json:"boundary_code" binding:"omitempty,max=100"`
	TemporalScope *TemporalScope `json:"temporal_scope,omitempty"`
	boundaryDateFromContext bool
	legalDateDefaulted bool
	resolvedLegalAreaID int64
	LegalReadMode string `json:"-"`
	legalPlannedOperation string
	legalSearchQuery string
	legalComparisonDocuments []search.ComparisonDocument
	IndicatorCode string `json:"indicator_code" binding:"omitempty,max=100"`
	Year          int16  `json:"year"`
	AsOf          string `json:"as_of" binding:"omitempty,max=10"`
	KeywordOnly   bool   `json:"keyword_only"`
}

type Route struct {
	Request
	Auto bool
}

type Evidence struct {
	SourceURL string `json:"source_url,omitempty"`
	AdvisoryAsOf string `json:"advisory_as_of,omitempty"`
	AdvisoryReport *advisory.Report `json:"advisory_report,omitempty"`
	DisplayValue string `json:"display_value,omitempty"`
	CatalogText string `json:"catalog_text,omitempty"`
	ID          string                          `json:"id"`
	Kind        string                          `json:"kind"`
	Legal       *tools.LegalEvidenceOutput      `json:"legal,omitempty"`
	Area        *tools.MarketAreaReference      `json:"area,omitempty"`
	Observation *tools.AreaIndicatorObservation `json:"observation,omitempty"`
	OSM *OSMEvidence `json:"osm,omitempty"`
}

type Claim struct {
	Section string `json:"section,omitempty"`
	Label   string `json:"label,omitempty"`
	Value   string `json:"value,omitempty"`
	Text        string   `json:"text"`
	EvidenceIDs []string `json:"evidence_ids"`
}

type AnswerLink struct {
	Label string `json:"label"`
	URL string `json:"url"`
}

type Result struct {
	MCPRunID string `json:"mcp_run_id,omitempty"`
	Investment *advisory.Report `json:"investment,omitempty"`
	Links []AnswerLink `json:"links,omitempty"`
	PlanningOptions []string `json:"planning_options,omitempty"`
	TemporalScope *TemporalScope `json:"temporal_scope,omitempty"`
	Market *MarketContext `json:"-"`
	Pending *PendingClarification `json:"-"`
	Choices []tools.DocumentCandidate `json:"choices,omitempty"`
	ConversationState *ConversationState `json:"conversation_state,omitempty"`
	Intent Intent `json:"intent,omitempty"`
	Status   string                     `json:"status"`
	Message  string                     `json:"message,omitempty"`
	AsOf     string                     `json:"as_of,omitempty"`
	Years    []int16                    `json:"available_years,omitempty"`
	Areas    []tools.AdminAreaCandidate `json:"areas,omitempty"`
	Claims   []Claim                    `json:"claims,omitempty"`
	Evidence []Evidence                 `json:"evidence,omitempty"`
}

func clarification(message string) Result {
	return Result{Status: "needs_clarification", Message: message}
}

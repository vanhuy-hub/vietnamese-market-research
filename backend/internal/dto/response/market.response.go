package response

import "encoding/json"

type MarketAreaSummary struct {
	ID         int64  `json:"id"`
	Code       string `json:"code"`
	Name       string `json:"name"`
	FullName   string `json:"full_name"`
	AdminLevel int16  `json:"admin_level"`
	AdminType  string `json:"admin_type"`

	BoundarySetID int64  `json:"boundary_set_id"`
	BoundaryCode  string `json:"boundary_code"`
	BoundaryName  string `json:"boundary_name"`
}

type IndicatorSource struct {
	DatasetID *int64 `json:"dataset_id,omitempty"`
	Name      string `json:"name"`
	Database  string `json:"database"`
	Table     string `json:"table"`

	DataOrigin              string `json:"data_origin"`
	CrosswalkCode           string `json:"crosswalk_code,omitempty"`
	AggregationMethod       string `json:"aggregation_method,omitempty"`
	RuleVersion             *int32 `json:"rule_version,omitempty"`
	SourceAreaCount         *int32 `json:"source_area_count,omitempty"`
	ExpectedSourceAreaCount *int32 `json:"expected_source_area_count,omitempty"`
}

type AreaIndicatorItem struct {
	ID          int64  `json:"id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Domain      string `json:"domain"`
	Description string `json:"description,omitempty"`

	Year int16 `json:"year"`

	Value          float64  `json:"value"`
	PreviousValue  *float64 `json:"previous_value"`
	AbsoluteChange *float64 `json:"absolute_change"`
	PercentChange  *float64 `json:"percent_change"`

	Unit       string          `json:"unit"`
	Dimensions json.RawMessage `json:"dimensions"`

	Source         IndicatorSource  `json:"source"`
	PreviousSource *IndicatorSource `json:"previous_source,omitempty"`
}

type AreaIndicatorOverview struct {
	Area         MarketAreaSummary   `json:"area"`
	Year         int16               `json:"year"`
	PreviousYear int16               `json:"previous_year"`
	Indicators   []AreaIndicatorItem `json:"indicators"`
}

type AvailableMarketYears struct {
	Area  MarketAreaSummary `json:"area"`
	Years []int16           `json:"years"`
}

type MarketIndicatorSummary struct {
	ID          int64  `json:"id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Domain      string `json:"domain"`
	Description string `json:"description,omitempty"`
	DefaultUnit string `json:"default_unit,omitempty"`
}

type IndicatorSeriesPoint struct {
	Year   int16           `json:"year"`
	Value  float64         `json:"value"`
	Source IndicatorSource `json:"source"`
}

type IndicatorSeries struct {
	Unit       string                 `json:"unit"`
	Dimensions json.RawMessage        `json:"dimensions"`
	Points     []IndicatorSeriesPoint `json:"points"`
}

type IndicatorSeriesResult struct {
	Area      MarketAreaSummary      `json:"area"`
	Indicator MarketIndicatorSummary `json:"indicator"`
	FromYear  int16                  `json:"from_year"`
	ToYear    int16                  `json:"to_year"`
	Series    []IndicatorSeries      `json:"series"`
}

type AvailableMarketIndicators struct {
	Area       MarketAreaSummary        `json:"area"`
	Domain     string                   `json:"domain,omitempty"`
	Indicators []MarketIndicatorSummary `json:"indicators"`
}

type IndicatorSourceDefinition struct {
	Code           string `json:"code"`
	Name           string `json:"name"`
	Publisher      string `json:"publisher"`
	BaseURL        string `json:"base_url,omitempty"`
	DatasetID      int64  `json:"dataset_id"`
	DatasetTitle   string `json:"dataset_title"`
	SourceDatabase string `json:"source_database"`
	SourceTable    string `json:"source_table"`
}

type IndicatorDefinition struct {
	MarketIndicatorSummary
	HigherIsBetter *bool                       `json:"higher_is_better"`
	Metadata       json.RawMessage             `json:"metadata"`
	Sources        []IndicatorSourceDefinition `json:"sources"`
	Aggregation    *IndicatorAggregationRule   `json:"aggregation,omitempty"`
}

type IndicatorAggregationRule struct {
	Method                   string  `json:"method"`
	NumeratorIndicatorCode   string  `json:"numerator_indicator_code,omitempty"`
	DenominatorIndicatorCode string  `json:"denominator_indicator_code,omitempty"`
	Multiplier               float64 `json:"multiplier"`
	RuleVersion              int32   `json:"rule_version"`
	MethodologyURL           string  `json:"methodology_url,omitempty"`
	UnsupportedReason        string  `json:"unsupported_reason,omitempty"`
}

type MarketBoundarySet struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type MarketMapStatistics struct {
	AreaCount   int64    `json:"area_count"`
	DataCount   int64    `json:"data_count"`
	NoDataCount int64    `json:"no_data_count"`
	Minimum     *float64 `json:"min"`
	Maximum     *float64 `json:"max"`
}

type MarketMapFeatureProperties struct {
	AreaID   int64            `json:"area_id"`
	Code     string           `json:"code"`
	Name     string           `json:"name"`
	FullName string           `json:"full_name"`
	Value    *float64         `json:"value"`
	Unit     string           `json:"unit"`
	HasData  bool             `json:"has_data"`
	Source   *IndicatorSource `json:"source,omitempty"`
}

type MarketMapFeature struct {
	Type       string                     `json:"type"`
	ID         int64                      `json:"id"`
	Geometry   json.RawMessage            `json:"geometry"`
	Properties MarketMapFeatureProperties `json:"properties"`
}

type MarketFeatureCollection struct {
	Type     string             `json:"type"`
	Features []MarketMapFeature `json:"features"`
}

type MarketMapLayerResult struct {
	Indicator  MarketIndicatorSummary  `json:"indicator"`
	Year       int16                   `json:"year"`
	Boundary   MarketBoundarySet       `json:"boundary_set"`
	Statistics MarketMapStatistics     `json:"statistics"`
	Layer      MarketFeatureCollection `json:"layer"`
}

type MarketRankingArea struct {
	ID       int64  `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	FullName string `json:"full_name"`
}

type MarketRankingItem struct {
	Rank   int64             `json:"rank"`
	Area   MarketRankingArea `json:"area"`
	Value  float64           `json:"value"`
	Unit   string            `json:"unit"`
	Source IndicatorSource   `json:"source"`
}

type MarketPagination struct {
	Limit   int32 `json:"limit"`
	Offset  int32 `json:"offset"`
	Total   int64 `json:"total"`
	HasMore bool  `json:"has_more"`
}

type MarketRankingResult struct {
	Indicator  MarketIndicatorSummary `json:"indicator"`
	Year       int16                  `json:"year"`
	Boundary   MarketBoundarySet      `json:"boundary_set"`
	Order      string                 `json:"order"`
	Pagination MarketPagination       `json:"pagination"`
	Items      []MarketRankingItem    `json:"items"`
}

type ScreeningCriterion struct {
	Indicator MarketIndicatorSummary `json:"indicator"`
	Operator  string                 `json:"operator"`
	Threshold float64                `json:"threshold"`
}

type ScreeningSort struct {
	Indicator MarketIndicatorSummary `json:"indicator"`
	Direction string                 `json:"direction"`
}

type ScreeningValue struct {
	Indicator MarketIndicatorSummary `json:"indicator"`
	Value     float64                `json:"value"`
	Unit      string                 `json:"unit"`
	Operator  string                 `json:"operator"`
	Threshold float64                `json:"threshold"`
	Source    IndicatorSource        `json:"source"`
}

type ScreeningItem struct {
	Area       MarketRankingArea `json:"area"`
	Values     []ScreeningValue  `json:"values"`
	SortValue  float64           `json:"sort_value"`
	SortUnit   string            `json:"sort_unit"`
	SortSource IndicatorSource   `json:"sort_source"`
}

type ScreeningResult struct {
	Boundary   MarketBoundarySet    `json:"boundary_set"`
	Year       int16                `json:"year"`
	Criteria   []ScreeningCriterion `json:"criteria"`
	Sort       ScreeningSort        `json:"sort"`
	Pagination MarketPagination     `json:"pagination"`
	Items      []ScreeningItem      `json:"items"`
}

type RelativePosition struct {
	Direction         string  `json:"direction"`
	Rank              int64   `json:"rank"`
	ComparedAreaCount int64   `json:"compared_area_count"`
	Percentile        float64 `json:"percentile"`
}

type MarketHighlight struct {
	Indicator        MarketIndicatorSummary `json:"indicator"`
	Value            float64                `json:"value"`
	Unit             string                 `json:"unit"`
	RelativePosition RelativePosition       `json:"relative_position"`
	Assessment       string                 `json:"assessment"`
	Summary          string                 `json:"summary"`
	Source           IndicatorSource        `json:"source"`
}

type MarketHighlightsResult struct {
	Area       MarketAreaSummary `json:"area"`
	Boundary   MarketBoundarySet `json:"boundary_set"`
	Year       int16             `json:"year"`
	Highlights []MarketHighlight `json:"highlights"`
}

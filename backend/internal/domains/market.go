package domains

import (
	"encoding/json"
	"errors"
)

var ErrMarketAreaNotFound = errors.New(
	"market area not found",
)

var ErrMarketIndicatorNotFound = errors.New(
	"market indicator not found",
)

var ErrMarketBoundarySetNotFound = errors.New(
	"market boundary set not found",
)

type MarketArea struct {
	ID         int64
	Code       string
	Name       string
	FullName   string
	AdminLevel int16
	AdminType  string

	BoundarySetID int64
	BoundaryCode  string
	BoundaryName  string
}

type AreaIndicatorFilter struct {
	AreaID int64
	Year   int16
}

type AreaIndicator struct {
	IndicatorID   int64
	IndicatorCode string
	IndicatorName string
	Domain        string
	Description   string

	PeriodYear int16

	Value          float64
	PreviousValue  *float64
	AbsoluteChange *float64
	PercentChange  *float64

	Unit            string
	ExtraDimensions json.RawMessage

	Source         IndicatorSource
	PreviousSource *IndicatorSource
}

type AreaIndicatorOverview struct {
	Area       MarketArea
	Year       int16
	Indicators []AreaIndicator
}

type MarketIndicator struct {
	ID             int64
	Code           string
	Name           string
	Domain         string
	Description    string
	DefaultUnit    string
	HigherIsBetter *bool
	Metadata       json.RawMessage
}

type AvailableIndicatorFilter struct {
	AreaID int64
	Domain string
}

type AvailableYearsResult struct {
	Area  MarketArea
	Years []int16
}

type AvailableIndicatorsResult struct {
	Area       MarketArea
	Domain     string
	Indicators []MarketIndicator
}

type IndicatorSeriesFilter struct {
	AreaID        int64
	IndicatorCode string
	FromYear      int16
	ToYear        int16
}

type IndicatorSource struct {
	DatasetID *int64
	Name      string
	Database  string
	Table     string

	DataOrigin              string
	CrosswalkCode           string
	AggregationMethod       string
	RuleVersion             *int32
	SourceAreaCount         *int32
	ExpectedSourceAreaCount *int32
}

type IndicatorSeriesFact struct {
	Year            int16
	Value           float64
	Unit            string
	ExtraDimensions json.RawMessage
	Source          IndicatorSource
}

type IndicatorSeriesPoint struct {
	Year   int16
	Value  float64
	Source IndicatorSource
}

type IndicatorSeries struct {
	Unit       string
	Dimensions json.RawMessage
	Points     []IndicatorSeriesPoint
}

type IndicatorSeriesResult struct {
	Area      MarketArea
	Indicator MarketIndicator
	FromYear  int16
	ToYear    int16
	Series    []IndicatorSeries
}

type IndicatorSourceDefinition struct {
	Code           string
	Name           string
	Publisher      string
	BaseURL        string
	DatasetID      int64
	DatasetTitle   string
	SourceDatabase string
	SourceTable    string
}

type IndicatorDefinition struct {
	Indicator   MarketIndicator
	Sources     []IndicatorSourceDefinition
	Aggregation *IndicatorAggregationRule
}

type IndicatorAggregationRule struct {
	Method                   string
	NumeratorIndicatorCode   string
	DenominatorIndicatorCode string
	Multiplier               float64
	RuleVersion              int32
	MethodologyURL           string
	UnsupportedReason        string
}

type MarketBoundarySet struct {
	ID   int64
	Code string
	Name string
}

type MarketMapFilter struct {
	BoundarySetID int64
	IndicatorID   int64
	Year          int16
}

type MarketMapArea struct {
	AreaID   int64
	Code     string
	Name     string
	FullName string
	Geometry json.RawMessage
	Value    *float64
	Unit     string
	Source   *IndicatorSource
}

type MarketMapStatistics struct {
	AreaCount   int64
	DataCount   int64
	NoDataCount int64
	Minimum     *float64
	Maximum     *float64
}

type MarketMapLayerResult struct {
	Indicator  MarketIndicator
	Year       int16
	Boundary   MarketBoundarySet
	Statistics MarketMapStatistics
	Areas      []MarketMapArea
}

type MarketRankingFilter struct {
	AdminLevel int16
	ParentAreaID int64
	TargetAreaID int64
	BoundarySetID int64
	IndicatorID   int64
	Year          int16
	Descending    bool
	Limit         int32
	Offset        int32
}

type MarketRankingItem struct {
	Rank     int64
	AreaID   int64
	Code     string
	Name     string
	FullName string
	Value    float64
	Unit     string
	Source   IndicatorSource
}

type MarketRankingResult struct {
	Indicator MarketIndicator
	Year      int16
	Boundary  MarketBoundarySet
	Order     string
	Limit     int32
	Offset    int32
	Total     int64
	Items     []MarketRankingItem
}

type ScreeningCriterion struct {
	Indicator MarketIndicator
	Operator  string
	Threshold float64
}

type ScreeningCriterionInput struct {
	IndicatorCode string
	Operator      string
	Threshold     float64
}

type ScreeningSort struct {
	Indicator MarketIndicator
	Direction string
}

type ScreeningFilter struct {
	AdminLevel int16
	ParentAreaID int64
	BoundarySetID int64
	Year          int16
	Criteria      []ScreeningCriterion
	Sort          ScreeningSort
	Limit         int32
	Offset        int32
}

type ScreeningValue struct {
	IndicatorCode string
	Value         float64
	Unit          string
	Source        IndicatorSource
}

type ScreeningItem struct {
	AreaID     int64
	Code       string
	Name       string
	FullName   string
	Values     []ScreeningValue
	SortValue  float64
	SortUnit   string
	SortSource IndicatorSource
}

type ScreeningResult struct {
	Boundary MarketBoundarySet
	Year     int16
	Criteria []ScreeningCriterion
	Sort     ScreeningSort
	Limit    int32
	Offset   int32
	Total    int64
	Items    []ScreeningItem
}

type MarketHighlight struct {
	Indicator         MarketIndicator
	Value             float64
	Unit              string
	Direction         string
	Rank              int64
	ComparedAreaCount int64
	Percentile        float64
	Assessment        string
	Summary           string
	Source            IndicatorSource
}

type MarketHighlightsResult struct {
	Area       MarketArea
	Year       int16
	Highlights []MarketHighlight
}

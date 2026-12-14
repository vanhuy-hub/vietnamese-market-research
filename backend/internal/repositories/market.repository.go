package repositories

import (
	"app/internal/domains"
	dbgen "app/internal/platform/database/sqlc"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type MarketRepository struct {
	querier dbgen.Querier
}

func NewSQLCMarketRepository(
	databasePool *pgxpool.Pool,
) *MarketRepository {
	return &MarketRepository{
		querier: dbgen.New(databasePool),
	}
}

func (repository *MarketRepository) GetAreaByID(
	ctx context.Context,
	areaID int64,
) (domains.MarketArea, error) {
	row, err := repository.querier.GetMarketAreaByID(
		ctx,
		areaID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domains.MarketArea{},
			domains.ErrMarketAreaNotFound
	}
	if err != nil {
		return domains.MarketArea{}, fmt.Errorf(
			"query market area by ID: %w",
			err,
		)
	}

	return domains.MarketArea{
		ID:         row.ID,
		Code:       row.Code,
		Name:       row.Name,
		FullName:   row.FullName,
		AdminLevel: row.AdminLevel,
		AdminType:  row.AdminType,

		BoundarySetID: row.BoundarySetID,
		BoundaryCode:  row.BoundaryCode,
		BoundaryName:  row.BoundaryName,
	}, nil
}

func (repository *MarketRepository) ListAreaIndicators(
	ctx context.Context,
	filter domains.AreaIndicatorFilter,
) ([]domains.AreaIndicator, error) {
	rows, err := repository.querier.ListAreaIndicatorValues(
		ctx,
		dbgen.ListAreaIndicatorValuesParams{
			AreaID:     filter.AreaID,
			TargetYear: filter.Year,
		},
	)
	if err != nil {
		return nil, fmt.Errorf(
			"query area indicator values: %w",
			err,
		)
	}

	results := make(
		[]domains.AreaIndicator,
		0,
		len(rows),
	)

	for _, row := range rows {
		extraDimensions := json.RawMessage(
			append(
				[]byte(nil),
				row.ExtraDimensions...,
			),
		)

		if !json.Valid(extraDimensions) {
			return nil, fmt.Errorf(
				"indicator %d contains invalid extra dimensions",
				row.IndicatorID,
			)
		}

		results = append(
			results,
			domains.AreaIndicator{
				IndicatorID:   row.IndicatorID,
				IndicatorCode: row.IndicatorCode,
				IndicatorName: row.IndicatorName,
				Domain:        row.Domain,
				Description:   row.Description,

				PeriodYear: row.PeriodYear,
				Value:      row.Value,

				PreviousValue: optionalFloat64(
					row.HasPreviousValue,
					row.PreviousValue,
				),

				AbsoluteChange: optionalFloat64(
					row.HasPreviousValue,
					row.AbsoluteChange,
				),

				PercentChange: optionalFloat64(
					row.HasPercentChange,
					row.PercentChange,
				),

				Unit:            row.Unit,
				ExtraDimensions: extraDimensions,

				Source: marketIndicatorSource(
					optionalInt64(row.HasDatasetID, row.DatasetID),
					row.SourceName,
					row.SourceDatabase,
					row.SourceTable,
					row.DataOrigin,
					row.CrosswalkCode,
					row.AggregationMethod,
					row.RuleVersion,
					row.SourceAreaCount,
					row.ExpectedSourceAreaCount,
				),

				PreviousSource: optionalMarketIndicatorSource(
					row.HasPreviousValue,
					row.PreviousDatasetID,
					row.PreviousSourceName,
					row.PreviousSourceDatabase,
					row.PreviousSourceTable,
					row.PreviousDataOrigin,
					row.PreviousCrosswalkCode,
					row.PreviousAggregationMethod,
					row.PreviousRuleVersion,
					row.PreviousSourceAreaCount,
					row.PreviousExpectedSourceAreaCount,
				),
			},
		)
	}

	return results, nil
}

func (repository *MarketRepository) ListAvailableYears(
	ctx context.Context,
	areaID int64,
) ([]int16, error) {
	years, err := repository.querier.ListAvailableMarketYears(
		ctx,
		areaID,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"query available market years: %w",
			err,
		)
	}

	return years, nil
}

func (repository *MarketRepository) GetIndicatorByCode(
	ctx context.Context,
	indicatorCode string,
) (domains.MarketIndicator, error) {
	row, err := repository.querier.GetMarketIndicatorByCode(
		ctx,
		indicatorCode,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domains.MarketIndicator{},
			domains.ErrMarketIndicatorNotFound
	}
	if err != nil {
		return domains.MarketIndicator{}, fmt.Errorf(
			"query market indicator by code: %w",
			err,
		)
	}

	metadata, err := copyJSON(
		row.Metadata,
		fmt.Sprintf("indicator %q metadata", row.Code),
	)
	if err != nil {
		return domains.MarketIndicator{}, err
	}

	return domains.MarketIndicator{
		ID:             row.ID,
		Code:           row.Code,
		Name:           row.Name,
		Domain:         row.Domain,
		Description:    row.Description,
		DefaultUnit:    row.DefaultUnit,
		HigherIsBetter: row.HigherIsBetter,
		Metadata:       metadata,
	}, nil
}

func (repository *MarketRepository) ListIndicatorSeries(
	ctx context.Context,
	filter domains.IndicatorSeriesFilter,
) ([]domains.IndicatorSeriesFact, error) {
	rows, err := repository.querier.ListMarketIndicatorSeries(
		ctx,
		dbgen.ListMarketIndicatorSeriesParams{
			AreaID:        filter.AreaID,
			IndicatorCode: filter.IndicatorCode,
			FromYear:      filter.FromYear,
			ToYear:        filter.ToYear,
		},
	)
	if err != nil {
		return nil, fmt.Errorf(
			"query market indicator series: %w",
			err,
		)
	}

	results := make(
		[]domains.IndicatorSeriesFact,
		0,
		len(rows),
	)
	for _, row := range rows {
		dimensions, err := copyJSON(
			row.ExtraDimensions,
			fmt.Sprintf(
				"indicator %q dimensions for year %d",
				filter.IndicatorCode,
				row.PeriodYear,
			),
		)
		if err != nil {
			return nil, err
		}

		results = append(results, domains.IndicatorSeriesFact{
			Year:            row.PeriodYear,
			Value:           row.Value,
			Unit:            row.Unit,
			ExtraDimensions: dimensions,
			Source: marketIndicatorSource(
				optionalInt64(row.HasDatasetID, row.DatasetID),
				row.SourceName,
				row.SourceDatabase,
				row.SourceTable,
				row.DataOrigin,
				row.CrosswalkCode,
				row.AggregationMethod,
				row.RuleVersion,
				row.SourceAreaCount,
				row.ExpectedSourceAreaCount,
			),
		})
	}

	return results, nil
}

func (repository *MarketRepository) GetIndicatorAggregationRule(
	ctx context.Context,
	indicatorCode string,
) (*domains.IndicatorAggregationRule, error) {
	row, err := repository.querier.GetMarketIndicatorAggregationRule(
		ctx,
		indicatorCode,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf(
			"query market indicator aggregation rule: %w",
			err,
		)
	}

	return &domains.IndicatorAggregationRule{
		Method:                   row.Method,
		NumeratorIndicatorCode:   row.NumeratorIndicatorCode,
		DenominatorIndicatorCode: row.DenominatorIndicatorCode,
		Multiplier:               row.Multiplier,
		RuleVersion:              row.RuleVersion,
		MethodologyURL:           row.MethodologyUrl,
		UnsupportedReason:        row.UnsupportedReason,
	}, nil
}

func (repository *MarketRepository) ListAvailableIndicators(
	ctx context.Context,
	filter domains.AvailableIndicatorFilter,
) ([]domains.MarketIndicator, error) {
	rows, err := repository.querier.ListAvailableMarketIndicators(
		ctx,
		dbgen.ListAvailableMarketIndicatorsParams{
			Domain: filter.Domain,
			AreaID: filter.AreaID,
		},
	)
	if err != nil {
		return nil, fmt.Errorf(
			"query available market indicators: %w",
			err,
		)
	}

	results := make([]domains.MarketIndicator, 0, len(rows))
	for _, row := range rows {
		results = append(results, domains.MarketIndicator{
			ID:          row.ID,
			Code:        row.Code,
			Name:        row.Name,
			Domain:      row.Domain,
			Description: row.Description,
			DefaultUnit: row.DefaultUnit,
		})
	}

	return results, nil
}

func (repository *MarketRepository) ListIndicatorSources(
	ctx context.Context,
	indicatorCode string,
) ([]domains.IndicatorSourceDefinition, error) {
	rows, err := repository.querier.ListMarketIndicatorSources(
		ctx,
		indicatorCode,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"query market indicator sources: %w",
			err,
		)
	}

	results := make(
		[]domains.IndicatorSourceDefinition,
		0,
		len(rows),
	)
	for _, row := range rows {
		results = append(results, domains.IndicatorSourceDefinition{
			Code:           row.SourceCode,
			Name:           row.SourceName,
			Publisher:      row.Publisher,
			BaseURL:        row.BaseUrl,
			DatasetID:      row.DatasetID,
			DatasetTitle:   row.DatasetTitle,
			SourceDatabase: row.SourceDatabase,
			SourceTable:    row.SourceTable,
		})
	}

	return results, nil
}

func (repository *MarketRepository) GetBoundarySetByCode(
	ctx context.Context,
	boundaryCode string,
) (domains.MarketBoundarySet, error) {
	row, err := repository.querier.GetMarketBoundarySetByCode(
		ctx,
		boundaryCode,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domains.MarketBoundarySet{},
			domains.ErrMarketBoundarySetNotFound
	}
	if err != nil {
		return domains.MarketBoundarySet{}, fmt.Errorf(
			"query market boundary set by code: %w",
			err,
		)
	}

	return domains.MarketBoundarySet{
		ID:   row.ID,
		Code: row.Code,
		Name: row.Name,
	}, nil
}

func (repository *MarketRepository) ListMapLayerAreas(
	ctx context.Context,
	filter domains.MarketMapFilter,
) ([]domains.MarketMapArea, error) {
	rows, err := repository.querier.ListMarketMapLayerAreas(
		ctx,
		dbgen.ListMarketMapLayerAreasParams{
			BoundarySetID: filter.BoundarySetID,
			IndicatorID:   filter.IndicatorID,
			PeriodYear:    filter.Year,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("query market map layer: %w", err)
	}

	results := make([]domains.MarketMapArea, 0, len(rows))
	for _, row := range rows {
		geometry, err := copyJSON(
			row.Geometry,
			fmt.Sprintf("market map geometry for area %d", row.AreaID),
		)
		if err != nil {
			return nil, err
		}

		var source *domains.IndicatorSource
		if row.HasData {
			value := row.Value
			mappedSource := marketIndicatorSource(
				optionalInt64(row.HasDatasetID, row.DatasetID),
				row.SourceName,
				row.SourceDatabase,
				row.SourceTable,
				row.DataOrigin,
				row.CrosswalkCode,
				row.AggregationMethod,
				row.RuleVersion,
				row.SourceAreaCount,
				row.ExpectedSourceAreaCount,
			)

			results = append(results, domains.MarketMapArea{
				AreaID:   row.AreaID,
				Code:     row.AreaCode,
				Name:     row.AreaName,
				FullName: row.AreaFullName,
				Geometry: geometry,
				Value:    &value,
				Unit:     row.Unit,
				Source:   &mappedSource,
			})
			continue
		}

		results = append(results, domains.MarketMapArea{
			AreaID:   row.AreaID,
			Code:     row.AreaCode,
			Name:     row.AreaName,
			FullName: row.AreaFullName,
			Geometry: geometry,
			Value:    nil,
			Unit:     row.Unit,
			Source:   source,
		})
	}

	return results, nil
}

func (repository *MarketRepository) ListRankings(
	ctx context.Context,
	filter domains.MarketRankingFilter,
) ([]domains.MarketRankingItem, int64, error) {
	total, err := repository.querier.CountMarketRankings(
		ctx,
		dbgen.CountMarketRankingsParams{
			TargetAdminLevel: filter.AdminLevel,
			ParentAreaID: filter.ParentAreaID,
			BoundarySetID: filter.BoundarySetID,
			IndicatorID:   filter.IndicatorID,
			PeriodYear:    filter.Year,
		},
	)
	if err != nil {
		return nil, 0, fmt.Errorf("count market rankings: %w", err)
	}

	if total == 0 || int64(filter.Offset) >= total {
		return make([]domains.MarketRankingItem, 0), total, nil
	}

	rows, err := repository.querier.ListMarketRankings(
		ctx,
		dbgen.ListMarketRankingsParams{
			TargetAdminLevel: filter.AdminLevel,
			ParentAreaID: filter.ParentAreaID,
			TargetAreaID: filter.TargetAreaID,
			SortDesc:      filter.Descending,
			ResultOffset:  filter.Offset,
			ResultLimit:   filter.Limit,
			BoundarySetID: filter.BoundarySetID,
			IndicatorID:   filter.IndicatorID,
			PeriodYear:    filter.Year,
		},
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query market rankings: %w", err)
	}

	results := make([]domains.MarketRankingItem, 0, len(rows))
	for _, row := range rows {
		results = append(results, domains.MarketRankingItem{
			Rank:     row.Rank,
			AreaID:   row.AreaID,
			Code:     row.AreaCode,
			Name:     row.AreaName,
			FullName: row.AreaFullName,
			Value:    row.Value,
			Unit:     row.Unit,
			Source: marketIndicatorSource(
				optionalInt64(row.HasDatasetID, row.DatasetID),
				row.SourceName,
				row.SourceDatabase,
				row.SourceTable,
				row.DataOrigin,
				row.CrosswalkCode,
				row.AggregationMethod,
				row.RuleVersion,
				row.SourceAreaCount,
				row.ExpectedSourceAreaCount,
			),
		})
	}

	return results, total, nil
}

func (repository *MarketRepository) ListIndicatorsByCodes(
	ctx context.Context,
	indicatorCodes []string,
) ([]domains.MarketIndicator, error) {
	rows, err := repository.querier.ListMarketIndicatorsByCodes(
		ctx,
		indicatorCodes,
	)
	if err != nil {
		return nil, fmt.Errorf("query market indicators by codes: %w", err)
	}

	results := make([]domains.MarketIndicator, 0, len(rows))
	for _, row := range rows {
		metadata, err := copyJSON(
			row.Metadata,
			fmt.Sprintf("indicator %q metadata", row.Code),
		)
		if err != nil {
			return nil, err
		}

		results = append(results, domains.MarketIndicator{
			ID:             row.ID,
			Code:           row.Code,
			Name:           row.Name,
			Domain:         row.Domain,
			Description:    row.Description,
			DefaultUnit:    row.DefaultUnit,
			HigherIsBetter: row.HigherIsBetter,
			Metadata:       metadata,
		})
	}

	return results, nil
}

type screeningCriterionJSON struct {
	IndicatorCode string  `json:"indicator_code"`
	Operator      string  `json:"operator"`
	Threshold     float64 `json:"threshold"`
}

type screeningValueJSON struct {
	IndicatorCode           string  `json:"indicator_code"`
	Value                   float64 `json:"value"`
	Unit                    string  `json:"unit"`
	DatasetID               *int64  `json:"dataset_id"`
	SourceName              string  `json:"source_name"`
	SourceDatabase          string  `json:"source_database"`
	SourceTable             string  `json:"source_table"`
	DataOrigin              string  `json:"data_origin"`
	CrosswalkCode           *string `json:"crosswalk_code"`
	AggregationMethod       *string `json:"aggregation_method"`
	RuleVersion             *int32  `json:"rule_version"`
	SourceAreaCount         *int32  `json:"source_area_count"`
	ExpectedSourceAreaCount *int32  `json:"expected_source_area_count"`
}

func (repository *MarketRepository) ScreenAreas(
	ctx context.Context,
	filter domains.ScreeningFilter,
) ([]domains.ScreeningItem, int64, error) {
	criteriaPayload := make(
		[]screeningCriterionJSON,
		0,
		len(filter.Criteria),
	)
	for _, criterion := range filter.Criteria {
		criteriaPayload = append(criteriaPayload, screeningCriterionJSON{
			IndicatorCode: criterion.Indicator.Code,
			Operator:      criterion.Operator,
			Threshold:     criterion.Threshold,
		})
	}

	criteriaJSON, err := json.Marshal(criteriaPayload)
	if err != nil {
		return nil, 0, fmt.Errorf("encode screening criteria: %w", err)
	}

	rows, err := repository.querier.ScreenMarketAreas(
		ctx,
		dbgen.ScreenMarketAreasParams{
			TargetAdminLevel: filter.AdminLevel,
			ParentAreaID: filter.ParentAreaID,
			Criteria:          criteriaJSON,
			SortIndicatorCode: filter.Sort.Indicator.Code,
			BoundarySetID:     filter.BoundarySetID,
			PeriodYear:        filter.Year,
			SortDesc:          filter.Sort.Direction == "desc",
			ResultOffset:      filter.Offset,
			ResultLimit:       filter.Limit,
		},
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query market screening: %w", err)
	}

	results := make([]domains.ScreeningItem, 0, len(rows))
	var total int64
	for _, row := range rows {
		total = row.TotalCount
		if !row.HasItem {
			continue
		}

		var encodedValues []screeningValueJSON
		if err := json.Unmarshal(row.CriterionValues, &encodedValues); err != nil {
			return nil, 0, fmt.Errorf(
				"decode screening values for area %d: %w",
				row.AreaID,
				err,
			)
		}

		values := make([]domains.ScreeningValue, 0, len(encodedValues))
		for _, value := range encodedValues {
			values = append(values, domains.ScreeningValue{
				IndicatorCode: value.IndicatorCode,
				Value:         value.Value,
				Unit:          value.Unit,
				Source: marketIndicatorSource(
					value.DatasetID,
					value.SourceName,
					value.SourceDatabase,
					value.SourceTable,
					value.DataOrigin,
					value.CrosswalkCode,
					value.AggregationMethod,
					value.RuleVersion,
					value.SourceAreaCount,
					value.ExpectedSourceAreaCount,
				),
			})
		}

		results = append(results, domains.ScreeningItem{
			AreaID:    row.AreaID,
			Code:      row.AreaCode,
			Name:      row.AreaName,
			FullName:  row.AreaFullName,
			Values:    values,
			SortValue: row.SortValue,
			SortUnit:  row.SortUnit,
			SortSource: marketIndicatorSource(
				optionalInt64(row.SortHasDatasetID, row.SortDatasetID),
				row.SortSourceName,
				row.SortSourceDatabase,
				row.SortSourceTable,
				row.SortDataOrigin,
				row.SortCrosswalkCode,
				row.SortAggregationMethod,
				row.SortRuleVersion,
				row.SortSourceAreaCount,
				row.SortExpectedSourceAreaCount,
			),
		})
	}

	return results, total, nil
}

func (repository *MarketRepository) ListAreaHighlights(
	ctx context.Context,
	areaID int64,
	boundarySetID int64,
	year int16,
	limit int32,
	minimumPeerCount int64,
	extremeFraction float64,
) ([]domains.MarketHighlight, error) {
	rows, err := repository.querier.ListMarketAreaHighlights(
		ctx,
		dbgen.ListMarketAreaHighlightsParams{
			ResultLimit:     limit,
			BoundarySetID:   boundarySetID,
			PeriodYear:      year,
			AreaID:          areaID,
			MinPeerCount:    minimumPeerCount,
			ExtremeFraction: extremeFraction,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("query market area highlights: %w", err)
	}

	results := make([]domains.MarketHighlight, 0, len(rows))
	for _, row := range rows {
		results = append(results, domains.MarketHighlight{
			Indicator: domains.MarketIndicator{
				ID:             row.IndicatorID,
				Code:           row.IndicatorCode,
				Name:           row.IndicatorName,
				Domain:         row.Domain,
				Description:    row.Description,
				DefaultUnit:    row.DefaultUnit,
				HigherIsBetter: row.HigherIsBetter,
			},
			Value:             row.Value,
			Unit:              row.Unit,
			Direction:         row.Direction,
			Rank:              row.RelativeRank,
			ComparedAreaCount: row.ComparedAreaCount,
			Percentile:        row.Percentile,
			Source: marketIndicatorSource(
				optionalInt64(row.HasDatasetID, row.DatasetID),
				row.SourceName,
				row.SourceDatabase,
				row.SourceTable,
				row.DataOrigin,
				row.CrosswalkCode,
				row.AggregationMethod,
				row.RuleVersion,
				row.SourceAreaCount,
				row.ExpectedSourceAreaCount,
			),
		})
	}

	return results, nil
}

func copyJSON(
	value []byte,
	fieldDescription string,
) (json.RawMessage, error) {
	result := json.RawMessage(append([]byte(nil), value...))
	if !json.Valid(result) {
		return nil, fmt.Errorf("%s contains invalid JSON", fieldDescription)
	}

	return result, nil
}

func optionalFloat64(
	valid bool,
	value float64,
) *float64 {
	if !valid {
		return nil
	}

	result := value
	return &result
}

func optionalInt64(
	valid bool,
	value int64,
) *int64 {
	if !valid {
		return nil
	}

	result := value
	return &result
}

func marketIndicatorSource(
	datasetID *int64,
	name string,
	database string,
	table string,
	dataOrigin string,
	crosswalkCode *string,
	aggregationMethod *string,
	ruleVersion *int32,
	sourceAreaCount *int32,
	expectedSourceAreaCount *int32,
) domains.IndicatorSource {
	return domains.IndicatorSource{
		DatasetID:               datasetID,
		Name:                    name,
		Database:                database,
		Table:                   table,
		DataOrigin:              dataOrigin,
		CrosswalkCode:           optionalString(crosswalkCode),
		AggregationMethod:       optionalString(aggregationMethod),
		RuleVersion:             ruleVersion,
		SourceAreaCount:         sourceAreaCount,
		ExpectedSourceAreaCount: expectedSourceAreaCount,
	}
}

func optionalMarketIndicatorSource(
	valid bool,
	datasetID *int64,
	name *string,
	database *string,
	table *string,
	dataOrigin *string,
	crosswalkCode *string,
	aggregationMethod *string,
	ruleVersion *int32,
	sourceAreaCount *int32,
	expectedSourceAreaCount *int32,
) *domains.IndicatorSource {
	if !valid || name == nil || dataOrigin == nil {
		return nil
	}

	source := marketIndicatorSource(
		datasetID,
		*name,
		optionalString(database),
		optionalString(table),
		*dataOrigin,
		crosswalkCode,
		aggregationMethod,
		ruleVersion,
		sourceAreaCount,
		expectedSourceAreaCount,
	)

	return &source
}

func optionalString(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

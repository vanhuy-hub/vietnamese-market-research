package services

import (
	"app/internal/domains"
	"app/internal/utils"
	"context"
	"encoding/json"
	"errors"
	"testing"
)

type fakeMarketRepository struct {
	getAreaByID             func(context.Context, int64) (domains.MarketArea, error)
	listAreaIndicators      func(context.Context, domains.AreaIndicatorFilter) ([]domains.AreaIndicator, error)
	listAvailableYears      func(context.Context, int64) ([]int16, error)
	getIndicatorByCode      func(context.Context, string) (domains.MarketIndicator, error)
	listIndicatorSeries     func(context.Context, domains.IndicatorSeriesFilter) ([]domains.IndicatorSeriesFact, error)
	listAvailableIndicators func(context.Context, domains.AvailableIndicatorFilter) ([]domains.MarketIndicator, error)
	listIndicatorSources    func(context.Context, string) ([]domains.IndicatorSourceDefinition, error)
	getAggregationRule      func(context.Context, string) (*domains.IndicatorAggregationRule, error)
	getBoundarySetByCode    func(context.Context, string) (domains.MarketBoundarySet, error)
	listMapLayerAreas       func(context.Context, domains.MarketMapFilter) ([]domains.MarketMapArea, error)
	listRankings            func(context.Context, domains.MarketRankingFilter) ([]domains.MarketRankingItem, int64, error)
	listIndicatorsByCodes   func(context.Context, []string) ([]domains.MarketIndicator, error)
	screenAreas             func(context.Context, domains.ScreeningFilter) ([]domains.ScreeningItem, int64, error)
	listAreaHighlights      func(context.Context, int64, int64, int16, int32, int64, float64) ([]domains.MarketHighlight, error)
}

func (repository *fakeMarketRepository) GetAreaByID(
	ctx context.Context,
	areaID int64,
) (domains.MarketArea, error) {
	if repository.getAreaByID == nil {
		panic("unexpected GetAreaByID call")
	}
	return repository.getAreaByID(ctx, areaID)
}

func (repository *fakeMarketRepository) ListAreaIndicators(
	ctx context.Context,
	filter domains.AreaIndicatorFilter,
) ([]domains.AreaIndicator, error) {
	if repository.listAreaIndicators == nil {
		panic("unexpected ListAreaIndicators call")
	}
	return repository.listAreaIndicators(ctx, filter)
}

func (repository *fakeMarketRepository) ListAvailableYears(
	ctx context.Context,
	areaID int64,
) ([]int16, error) {
	if repository.listAvailableYears == nil {
		panic("unexpected ListAvailableYears call")
	}
	return repository.listAvailableYears(ctx, areaID)
}

func (repository *fakeMarketRepository) GetIndicatorByCode(
	ctx context.Context,
	indicatorCode string,
) (domains.MarketIndicator, error) {
	if repository.getIndicatorByCode == nil {
		panic("unexpected GetIndicatorByCode call")
	}
	return repository.getIndicatorByCode(ctx, indicatorCode)
}

func (repository *fakeMarketRepository) ListIndicatorSeries(
	ctx context.Context,
	filter domains.IndicatorSeriesFilter,
) ([]domains.IndicatorSeriesFact, error) {
	if repository.listIndicatorSeries == nil {
		panic("unexpected ListIndicatorSeries call")
	}
	return repository.listIndicatorSeries(ctx, filter)
}

func (repository *fakeMarketRepository) ListAvailableIndicators(
	ctx context.Context,
	filter domains.AvailableIndicatorFilter,
) ([]domains.MarketIndicator, error) {
	if repository.listAvailableIndicators == nil {
		panic("unexpected ListAvailableIndicators call")
	}
	return repository.listAvailableIndicators(ctx, filter)
}

func (repository *fakeMarketRepository) ListIndicatorSources(
	ctx context.Context,
	indicatorCode string,
) ([]domains.IndicatorSourceDefinition, error) {
	if repository.listIndicatorSources == nil {
		panic("unexpected ListIndicatorSources call")
	}
	return repository.listIndicatorSources(ctx, indicatorCode)
}

func (repository *fakeMarketRepository) GetIndicatorAggregationRule(
	ctx context.Context,
	indicatorCode string,
) (*domains.IndicatorAggregationRule, error) {
	if repository.getAggregationRule == nil {
		panic("unexpected GetIndicatorAggregationRule call")
	}
	return repository.getAggregationRule(ctx, indicatorCode)
}

func (repository *fakeMarketRepository) GetBoundarySetByCode(
	ctx context.Context,
	boundaryCode string,
) (domains.MarketBoundarySet, error) {
	if repository.getBoundarySetByCode == nil {
		panic("unexpected GetBoundarySetByCode call")
	}
	return repository.getBoundarySetByCode(ctx, boundaryCode)
}

func (repository *fakeMarketRepository) ListMapLayerAreas(
	ctx context.Context,
	filter domains.MarketMapFilter,
) ([]domains.MarketMapArea, error) {
	if repository.listMapLayerAreas == nil {
		panic("unexpected ListMapLayerAreas call")
	}
	return repository.listMapLayerAreas(ctx, filter)
}

func (repository *fakeMarketRepository) ListRankings(
	ctx context.Context,
	filter domains.MarketRankingFilter,
) ([]domains.MarketRankingItem, int64, error) {
	if repository.listRankings == nil {
		panic("unexpected ListRankings call")
	}
	return repository.listRankings(ctx, filter)
}

func (repository *fakeMarketRepository) ListIndicatorsByCodes(
	ctx context.Context,
	indicatorCodes []string,
) ([]domains.MarketIndicator, error) {
	if repository.listIndicatorsByCodes == nil {
		panic("unexpected ListIndicatorsByCodes call")
	}
	return repository.listIndicatorsByCodes(ctx, indicatorCodes)
}

func (repository *fakeMarketRepository) ScreenAreas(
	ctx context.Context,
	filter domains.ScreeningFilter,
) ([]domains.ScreeningItem, int64, error) {
	if repository.screenAreas == nil {
		panic("unexpected ScreenAreas call")
	}
	return repository.screenAreas(ctx, filter)
}

func (repository *fakeMarketRepository) ListAreaHighlights(
	ctx context.Context,
	areaID int64,
	boundarySetID int64,
	year int16,
	limit int32,
	minimumPeerCount int64,
	extremeFraction float64,
) ([]domains.MarketHighlight, error) {
	if repository.listAreaHighlights == nil {
		panic("unexpected ListAreaHighlights call")
	}
	return repository.listAreaHighlights(
		ctx,
		areaID,
		boundarySetID,
		year,
		limit,
		minimumPeerCount,
		extremeFraction,
	)
}

func TestGetIndicatorSeriesGroupsDimensionsAndKeepsPointSource(
	t *testing.T,
) {
	t.Parallel()

	area := domains.MarketArea{
		ID:         4054,
		Name:       "Đà Nẵng",
		AdminLevel: 1,
	}
	indicator := domains.MarketIndicator{
		ID:          17,
		Code:        "population",
		Name:        "Dân số",
		DefaultUnit: "người",
	}

	repository := &fakeMarketRepository{
		getAreaByID: func(
			_ context.Context,
			areaID int64,
		) (domains.MarketArea, error) {
			if areaID != area.ID {
				t.Fatalf("area ID = %d, want %d", areaID, area.ID)
			}
			return area, nil
		},
		getIndicatorByCode: func(
			_ context.Context,
			indicatorCode string,
		) (domains.MarketIndicator, error) {
			if indicatorCode != indicator.Code {
				t.Fatalf(
					"indicator code = %q, want %q",
					indicatorCode,
					indicator.Code,
				)
			}
			return indicator, nil
		},
		listIndicatorSeries: func(
			_ context.Context,
			filter domains.IndicatorSeriesFilter,
		) ([]domains.IndicatorSeriesFact, error) {
			if filter.FromYear != 2022 || filter.ToYear != 2024 {
				t.Fatalf("unexpected year range: %+v", filter)
			}

			return []domains.IndicatorSeriesFact{
				{
					Year:            2022,
					Value:           100,
					Unit:            "người",
					ExtraDimensions: json.RawMessage(`{"sex":"male"}`),
					Source: domains.IndicatorSource{
						DatasetID:  int64Pointer(8),
						Name:       "Snapshot cũ",
						DataOrigin: "direct",
					},
				},
				{
					Year:            2024,
					Value:           120,
					Unit:            "người",
					ExtraDimensions: json.RawMessage(`{"sex":"male"}`),
					Source: domains.IndicatorSource{
						DatasetID:  int64Pointer(9),
						Name:       "Snapshot mới",
						DataOrigin: "direct",
					},
				},
				{
					Year:            2024,
					Value:           130,
					Unit:            "người",
					ExtraDimensions: json.RawMessage(`{"sex":"female"}`),
				},
			}, nil
		},
	}

	service := NewMarketService(repository)
	result, err := service.GetIndicatorSeries(
		context.Background(),
		area.ID,
		" population ",
		2022,
		2024,
	)
	if err != nil {
		t.Fatalf("GetIndicatorSeries() error = %v", err)
	}

	if len(result.Series) != 2 {
		t.Fatalf("series count = %d, want 2", len(result.Series))
	}
	if len(result.Series[0].Points) != 2 {
		t.Fatalf(
			"first series point count = %d, want 2",
			len(result.Series[0].Points),
		)
	}
	if result.Series[0].Points[1].Source.DatasetID == nil ||
		*result.Series[0].Points[1].Source.DatasetID != 9 {
		t.Fatalf(
			"latest point dataset = %v, want 9",
			result.Series[0].Points[1].Source.DatasetID,
		)
	}
}

func int64Pointer(value int64) *int64 {
	return &value
}

func TestGetIndicatorSeriesRejectsReversedYearRange(t *testing.T) {
	t.Parallel()

	service := NewMarketService(&fakeMarketRepository{})
	_, err := service.GetIndicatorSeries(
		context.Background(),
		4054,
		"population",
		2024,
		2015,
	)
	if err == nil {
		t.Fatal("GetIndicatorSeries() error = nil, want validation error")
	}

	var appError *utils.AppError
	if !errors.As(err, &appError) {
		t.Fatalf("error type = %T, want *utils.AppError", err)
	}
	if appError.Code != "VALIDATION_ERROR" {
		t.Fatalf("error code = %q, want VALIDATION_ERROR", appError.Code)
	}
}

func TestListAvailableYearsReturnsEmptyArrayForNoData(t *testing.T) {
	t.Parallel()

	repository := &fakeMarketRepository{
		getAreaByID: func(
			_ context.Context,
			areaID int64,
		) (domains.MarketArea, error) {
			return domains.MarketArea{
				ID:         areaID,
				AdminLevel: 1,
			}, nil
		},
		listAvailableYears: func(
			_ context.Context,
			_ int64,
		) ([]int16, error) {
			return nil, nil
		},
	}

	service := NewMarketService(repository)
	result, err := service.ListAvailableYears(
		context.Background(),
		4054,
	)
	if err != nil {
		t.Fatalf("ListAvailableYears() error = %v", err)
	}
	if result.Years == nil {
		t.Fatal("years = nil, want an empty non-nil slice")
	}
	if len(result.Years) != 0 {
		t.Fatalf("years count = %d, want 0", len(result.Years))
	}
}

func TestListAvailableYearsRejectsNonProvinceArea(t *testing.T) {
	t.Parallel()

	repository := &fakeMarketRepository{
		getAreaByID: func(
			_ context.Context,
			areaID int64,
		) (domains.MarketArea, error) {
			return domains.MarketArea{
				ID:         areaID,
				AdminLevel: 2,
			}, nil
		},
	}

	service := NewMarketService(repository)
	_, err := service.ListAvailableYears(context.Background(), 4054)
	if err == nil {
		t.Fatal("ListAvailableYears() error = nil, want unsupported level error")
	}

	var appError *utils.AppError
	if !errors.As(err, &appError) {
		t.Fatalf("error type = %T, want *utils.AppError", err)
	}
	if appError.Code != "UNSUPPORTED_ADMIN_LEVEL" {
		t.Fatalf(
			"error code = %q, want UNSUPPORTED_ADMIN_LEVEL",
			appError.Code,
		)
	}
}

func TestGetIndicatorDefinitionMapsMissingIndicatorToNotFound(
	t *testing.T,
) {
	t.Parallel()

	repository := &fakeMarketRepository{
		getIndicatorByCode: func(
			_ context.Context,
			_ string,
		) (domains.MarketIndicator, error) {
			return domains.MarketIndicator{},
				domains.ErrMarketIndicatorNotFound
		},
	}

	service := NewMarketService(repository)
	_, err := service.GetIndicatorDefinition(
		context.Background(),
		"missing",
	)
	if err == nil {
		t.Fatal("GetIndicatorDefinition() error = nil, want not found")
	}

	var appError *utils.AppError
	if !errors.As(err, &appError) {
		t.Fatalf("error type = %T, want *utils.AppError", err)
	}
	if appError.Code != "MARKET_INDICATOR_NOT_FOUND" {
		t.Fatalf(
			"error code = %q, want MARKET_INDICATOR_NOT_FOUND",
			appError.Code,
		)
	}
}

func TestGetMapLayerKeepsMissingAreasAndCalculatesStatistics(t *testing.T) {
	t.Parallel()

	boundary := domains.MarketBoundarySet{
		ID:   2,
		Code: "vn_admin_pre_2025_63",
		Name: "Việt Nam 63 tỉnh trước 2025",
	}
	indicator := domains.MarketIndicator{
		ID:   17,
		Code: "population",
		Name: "Dân số",
	}
	firstValue := 350000.0
	lastValue := 8500000.0

	repository := &fakeMarketRepository{
		getBoundarySetByCode: func(
			_ context.Context,
			boundaryCode string,
		) (domains.MarketBoundarySet, error) {
			if boundaryCode != boundary.Code {
				t.Fatalf("boundary code = %q, want %q", boundaryCode, boundary.Code)
			}
			return boundary, nil
		},
		getIndicatorByCode: func(
			_ context.Context,
			indicatorCode string,
		) (domains.MarketIndicator, error) {
			if indicatorCode != indicator.Code {
				t.Fatalf("indicator code = %q, want %q", indicatorCode, indicator.Code)
			}
			return indicator, nil
		},
		listMapLayerAreas: func(
			_ context.Context,
			filter domains.MarketMapFilter,
		) ([]domains.MarketMapArea, error) {
			if filter.BoundarySetID != boundary.ID ||
				filter.IndicatorID != indicator.ID ||
				filter.Year != 2024 {
				t.Fatalf("unexpected map filter: %+v", filter)
			}
			return []domains.MarketMapArea{
				{AreaID: 1, Value: &firstValue},
				{AreaID: 2, Value: nil},
				{AreaID: 3, Value: &lastValue},
			}, nil
		},
	}

	service := NewMarketService(repository)
	result, err := service.GetMapLayer(
		context.Background(),
		" population ",
		2024,
		" vn_admin_pre_2025_63 ",
	)
	if err != nil {
		t.Fatalf("GetMapLayer() error = %v", err)
	}

	if len(result.Areas) != 3 {
		t.Fatalf("area count = %d, want 3", len(result.Areas))
	}
	if result.Areas[1].Value != nil {
		t.Fatalf("missing area value = %v, want nil", result.Areas[1].Value)
	}
	if result.Statistics.AreaCount != 3 ||
		result.Statistics.DataCount != 2 ||
		result.Statistics.NoDataCount != 1 {
		t.Fatalf("unexpected statistics: %+v", result.Statistics)
	}
	if result.Statistics.Minimum == nil ||
		*result.Statistics.Minimum != firstValue ||
		result.Statistics.Maximum == nil ||
		*result.Statistics.Maximum != lastValue {
		t.Fatalf("unexpected min/max: %+v", result.Statistics)
	}
}

func TestListRankingsDefaultsToDescendingAndKeepsRepositoryTotal(
	t *testing.T,
) {
	t.Parallel()

	boundary := domains.MarketBoundarySet{
		ID:   3,
		Code: "vn_admin_2025_34",
	}
	indicator := domains.MarketIndicator{
		ID:   17,
		Code: "population",
	}

	repository := &fakeMarketRepository{
		getBoundarySetByCode: func(
			_ context.Context,
			_ string,
		) (domains.MarketBoundarySet, error) {
			return boundary, nil
		},
		getIndicatorByCode: func(
			_ context.Context,
			_ string,
		) (domains.MarketIndicator, error) {
			return indicator, nil
		},
		listRankings: func(
			_ context.Context,
			filter domains.MarketRankingFilter,
		) ([]domains.MarketRankingItem, int64, error) {
			if !filter.Descending || filter.Limit != 20 || filter.Offset != 40 {
				t.Fatalf("unexpected ranking filter: %+v", filter)
			}
			return []domains.MarketRankingItem{}, 34, nil
		},
	}

	service := NewMarketService(repository)
	result, err := service.ListRankings(
		context.Background(),
		indicator.Code,
		2024,
		boundary.Code,
		"",
		20,
		40,
	)
	if err != nil {
		t.Fatalf("ListRankings() error = %v", err)
	}

	if result.Order != "desc" {
		t.Fatalf("order = %q, want desc", result.Order)
	}
	if result.Total != 34 {
		t.Fatalf("total = %d, want 34", result.Total)
	}
	if result.Items == nil || len(result.Items) != 0 {
		t.Fatalf("items = %#v, want empty non-nil slice", result.Items)
	}
}

func TestGetMapLayerMapsMissingBoundaryToNotFound(t *testing.T) {
	t.Parallel()

	repository := &fakeMarketRepository{
		getBoundarySetByCode: func(
			_ context.Context,
			_ string,
		) (domains.MarketBoundarySet, error) {
			return domains.MarketBoundarySet{},
				domains.ErrMarketBoundarySetNotFound
		},
	}

	service := NewMarketService(repository)
	_, err := service.GetMapLayer(
		context.Background(),
		"population",
		2024,
		"missing_boundary",
	)
	if err == nil {
		t.Fatal("GetMapLayer() error = nil, want boundary not found")
	}

	var appError *utils.AppError
	if !errors.As(err, &appError) {
		t.Fatalf("error type = %T, want *utils.AppError", err)
	}
	if appError.Code != "BOUNDARY_SET_NOT_FOUND" {
		t.Fatalf(
			"error code = %q, want BOUNDARY_SET_NOT_FOUND",
			appError.Code,
		)
	}
}

func TestScreenAreasNormalizesRequestAndKeepsRepositoryTotal(t *testing.T) {
	t.Parallel()

	boundary := domains.MarketBoundarySet{
		ID:   3,
		Code: "vn_admin_2025_34",
	}
	population := domains.MarketIndicator{
		ID:   17,
		Code: "population",
		Name: "Dân số",
	}
	enterprises := domains.MarketIndicator{
		ID:   22,
		Code: "active_enterprises",
		Name: "Doanh nghiệp đang hoạt động",
	}

	repository := &fakeMarketRepository{
		getBoundarySetByCode: func(
			_ context.Context,
			boundaryCode string,
		) (domains.MarketBoundarySet, error) {
			if boundaryCode != boundary.Code {
				t.Fatalf("boundary code = %q, want %q", boundaryCode, boundary.Code)
			}
			return boundary, nil
		},
		listIndicatorsByCodes: func(
			_ context.Context,
			indicatorCodes []string,
		) ([]domains.MarketIndicator, error) {
			if len(indicatorCodes) != 2 ||
				indicatorCodes[0] != population.Code ||
				indicatorCodes[1] != enterprises.Code {
				t.Fatalf("indicator codes = %#v", indicatorCodes)
			}
			return []domains.MarketIndicator{enterprises, population}, nil
		},
		screenAreas: func(
			_ context.Context,
			filter domains.ScreeningFilter,
		) ([]domains.ScreeningItem, int64, error) {
			if filter.BoundarySetID != boundary.ID || filter.Year != 2024 ||
				filter.Limit != defaultScreeningLimit || filter.Offset != 40 {
				t.Fatalf("unexpected screening filter: %+v", filter)
			}
			if len(filter.Criteria) != 1 ||
				filter.Criteria[0].Indicator.Code != population.Code ||
				filter.Criteria[0].Operator != "gte" ||
				filter.Criteria[0].Threshold != 500 {
				t.Fatalf("unexpected criteria: %+v", filter.Criteria)
			}
			if filter.Sort.Indicator.Code != enterprises.Code ||
				filter.Sort.Direction != "desc" {
				t.Fatalf("unexpected sort: %+v", filter.Sort)
			}
			return nil, 34, nil
		},
	}

	service := NewMarketService(repository)
	result, err := service.ScreenAreas(
		context.Background(),
		" vn_admin_2025_34 ",
		2024,
		[]domains.ScreeningCriterionInput{
			{
				IndicatorCode: " population ",
				Operator:      " GTE ",
				Threshold:     500,
			},
		},
		" active_enterprises ",
		"",
		0,
		40,
	)
	if err != nil {
		t.Fatalf("ScreenAreas() error = %v", err)
	}
	if result.Total != 34 || result.Limit != defaultScreeningLimit {
		t.Fatalf("unexpected result pagination: %+v", result)
	}
	if result.Items == nil || len(result.Items) != 0 {
		t.Fatalf("items = %#v, want empty non-nil slice", result.Items)
	}
}

func TestScreenAreasRejectsDuplicateCriteriaBeforeRepositoryLookup(
	t *testing.T,
) {
	t.Parallel()

	service := NewMarketService(&fakeMarketRepository{})
	_, err := service.ScreenAreas(
		context.Background(),
		"vn_admin_2025_34",
		2024,
		[]domains.ScreeningCriterionInput{
			{IndicatorCode: "population", Operator: "gte", Threshold: 1},
			{IndicatorCode: "population", Operator: "lte", Threshold: 2},
		},
		"population",
		"desc",
		20,
		0,
	)
	if err == nil {
		t.Fatal("ScreenAreas() error = nil, want validation error")
	}
	var appError *utils.AppError
	if !errors.As(err, &appError) || appError.Code != "VALIDATION_ERROR" {
		t.Fatalf("error = %v, want VALIDATION_ERROR", err)
	}
}

func TestScreenAreasRejectsUnknownIndicatorCodes(t *testing.T) {
	t.Parallel()

	repository := &fakeMarketRepository{
		getBoundarySetByCode: func(
			_ context.Context,
			_ string,
		) (domains.MarketBoundarySet, error) {
			return domains.MarketBoundarySet{ID: 3}, nil
		},
		listIndicatorsByCodes: func(
			_ context.Context,
			_ []string,
		) ([]domains.MarketIndicator, error) {
			return []domains.MarketIndicator{}, nil
		},
	}

	service := NewMarketService(repository)
	_, err := service.ScreenAreas(
		context.Background(),
		"vn_admin_2025_34",
		2024,
		[]domains.ScreeningCriterionInput{
			{IndicatorCode: "missing", Operator: "gte", Threshold: 1},
		},
		"missing",
		"desc",
		20,
		0,
	)
	if err == nil {
		t.Fatal("ScreenAreas() error = nil, want validation error")
	}
	var appError *utils.AppError
	if !errors.As(err, &appError) || appError.Code != "VALIDATION_ERROR" {
		t.Fatalf("error = %v, want VALIDATION_ERROR", err)
	}
}

func TestGetAreaHighlightsUsesAreaBoundaryAndBuildsAssessment(
	t *testing.T,
) {
	t.Parallel()

	area := domains.MarketArea{
		ID:            4071,
		Name:          "Hà Nội",
		AdminLevel:    1,
		BoundarySetID: 2,
		BoundaryCode:  "vn_admin_pre_2025_63",
	}
	higherIsBetter := true
	lowerIsBetter := false
	repository := &fakeMarketRepository{
		getAreaByID: func(
			_ context.Context,
			areaID int64,
		) (domains.MarketArea, error) {
			if areaID != area.ID {
				t.Fatalf("area ID = %d, want %d", areaID, area.ID)
			}
			return area, nil
		},
		listAreaHighlights: func(
			_ context.Context,
			areaID int64,
			boundarySetID int64,
			year int16,
			limit int32,
			minimumPeerCount int64,
			extremeFraction float64,
		) ([]domains.MarketHighlight, error) {
			if areaID != area.ID || boundarySetID != area.BoundarySetID ||
				year != 2024 || limit != marketHighlightLimit ||
				minimumPeerCount != marketHighlightMinimumPeers ||
				extremeFraction != marketHighlightExtremeFraction {
				t.Fatalf("unexpected highlight query arguments")
			}
			return []domains.MarketHighlight{
				{
					Indicator: domains.MarketIndicator{
						Code: "trained_labor_rate", HigherIsBetter: &higherIsBetter,
					},
					Direction: "high", Rank: 2, ComparedAreaCount: 63,
				},
				{
					Indicator: domains.MarketIndicator{
						Code: "unemployment_rate", HigherIsBetter: &lowerIsBetter,
					},
					Direction: "high", Rank: 3, ComparedAreaCount: 63,
				},
			}, nil
		},
	}

	service := NewMarketService(repository)
	result, err := service.GetAreaHighlights(
		context.Background(),
		area.ID,
		2024,
	)
	if err != nil {
		t.Fatalf("GetAreaHighlights() error = %v", err)
	}
	if result.Highlights[0].Assessment != "positive" ||
		result.Highlights[1].Assessment != "negative" {
		t.Fatalf("unexpected assessments: %+v", result.Highlights)
	}
	if result.Highlights[0].Summary == "" {
		t.Fatal("highlight summary is empty")
	}
}

func TestGetAreaHighlightsReturnsEmptyNonNilSlice(t *testing.T) {
	t.Parallel()

	repository := &fakeMarketRepository{
		getAreaByID: func(
			_ context.Context,
			_ int64,
		) (domains.MarketArea, error) {
			return domains.MarketArea{
				ID: 1, AdminLevel: 1, BoundarySetID: 3,
			}, nil
		},
		listAreaHighlights: func(
			_ context.Context,
			_ int64,
			_ int64,
			_ int16,
			_ int32,
			_ int64,
			_ float64,
		) ([]domains.MarketHighlight, error) {
			return nil, nil
		},
	}

	service := NewMarketService(repository)
	result, err := service.GetAreaHighlights(context.Background(), 1, 2024)
	if err != nil {
		t.Fatalf("GetAreaHighlights() error = %v", err)
	}
	if result.Highlights == nil || len(result.Highlights) != 0 {
		t.Fatalf("highlights = %#v, want empty non-nil slice", result.Highlights)
	}
}

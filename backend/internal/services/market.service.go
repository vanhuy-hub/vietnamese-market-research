package services

import (
	"app/internal/domains"
	"app/internal/utils"
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"unicode/utf8"
)

const (
	maxMarketCatalogValueLength          = 100
	maxScreeningCriteria                 = 10
	defaultScreeningLimit          int32 = 20
	maxScreeningLimit              int32 = 100
	marketHighlightLimit           int32 = 5
	marketHighlightMinimumPeers          = 5
	marketHighlightExtremeFraction       = 0.20
)

type MarketRepository interface {
	GetAreaByID(
		ctx context.Context,
		areaID int64,
	) (domains.MarketArea, error)

	ListAreaIndicators(
		ctx context.Context,
		filter domains.AreaIndicatorFilter,
	) ([]domains.AreaIndicator, error)

	ListAvailableYears(
		ctx context.Context,
		areaID int64,
	) ([]int16, error)

	GetIndicatorByCode(
		ctx context.Context,
		indicatorCode string,
	) (domains.MarketIndicator, error)

	ListIndicatorSeries(
		ctx context.Context,
		filter domains.IndicatorSeriesFilter,
	) ([]domains.IndicatorSeriesFact, error)

	ListAvailableIndicators(
		ctx context.Context,
		filter domains.AvailableIndicatorFilter,
	) ([]domains.MarketIndicator, error)

	ListIndicatorSources(
		ctx context.Context,
		indicatorCode string,
	) ([]domains.IndicatorSourceDefinition, error)

	GetIndicatorAggregationRule(
		ctx context.Context,
		indicatorCode string,
	) (*domains.IndicatorAggregationRule, error)

	GetBoundarySetByCode(
		ctx context.Context,
		boundaryCode string,
	) (domains.MarketBoundarySet, error)

	ListMapLayerAreas(
		ctx context.Context,
		filter domains.MarketMapFilter,
	) ([]domains.MarketMapArea, error)

	ListRankings(
		ctx context.Context,
		filter domains.MarketRankingFilter,
	) ([]domains.MarketRankingItem, int64, error)

	ListIndicatorsByCodes(
		ctx context.Context,
		indicatorCodes []string,
	) ([]domains.MarketIndicator, error)

	ScreenAreas(
		ctx context.Context,
		filter domains.ScreeningFilter,
	) ([]domains.ScreeningItem, int64, error)

	ListAreaHighlights(
		ctx context.Context,
		areaID int64,
		boundarySetID int64,
		year int16,
		limit int32,
		minimumPeerCount int64,
		extremeFraction float64,
	) ([]domains.MarketHighlight, error)
}

type MarketService struct {
	repository MarketRepository
}

func NewMarketService(
	repository MarketRepository,
) *MarketService {
	return &MarketService{
		repository: repository,
	}
}

func (service *MarketService) GetAreaIndicators(
	ctx context.Context,
	areaID int64,
	year int16,
) (domains.AreaIndicatorOverview, error) {
	if year < 1800 || year > 2200 {
		return domains.AreaIndicatorOverview{},
			utils.NewAppError(
				"VALIDATION_ERROR",
				"Invalid indicator year",
				http.StatusUnprocessableEntity,
				map[string][]string{
					"year": {
						"Năm phải nằm trong khoảng 1800 đến 2200",
					},
				},
			)
	}

	area, err := service.getMarketArea(ctx, areaID, 1, 3)
	if err != nil {
		return domains.AreaIndicatorOverview{}, err
	}

	indicators, err := service.repository.ListAreaIndicators(
		ctx,
		domains.AreaIndicatorFilter{
			AreaID: areaID,
			Year:   year,
		},
	)
	if err != nil {
		return domains.AreaIndicatorOverview{},
			fmt.Errorf(
				"list area indicators: %w",
				err,
			)
	}

	if indicators == nil {
		indicators = make([]domains.AreaIndicator, 0)
	}

	return domains.AreaIndicatorOverview{
		Area:       area,
		Year:       year,
		Indicators: indicators,
	}, nil
}

func (service *MarketService) ListAvailableYears(
	ctx context.Context,
	areaID int64,
) (domains.AvailableYearsResult, error) {
	area, err := service.getMarketArea(ctx, areaID, 1, 3)
	if err != nil {
		return domains.AvailableYearsResult{}, err
	}

	years, err := service.repository.ListAvailableYears(ctx, areaID)
	if err != nil {
		return domains.AvailableYearsResult{}, fmt.Errorf(
			"list available market years: %w",
			err,
		)
	}
	if years == nil {
		years = make([]int16, 0)
	}

	return domains.AvailableYearsResult{
		Area:  area,
		Years: years,
	}, nil
}

func (service *MarketService) GetIndicatorSeries(
	ctx context.Context,
	areaID int64,
	indicatorCode string,
	fromYear int16,
	toYear int16,
) (domains.IndicatorSeriesResult, error) {
	if err := validateYearRange(fromYear, toYear); err != nil {
		return domains.IndicatorSeriesResult{}, err
	}

	indicatorCode, err := validateCatalogValue(
		indicatorCode,
		"indicator_code",
		"Mã chỉ tiêu là bắt buộc",
		"Mã chỉ tiêu không được vượt quá 100 ký tự",
	)
	if err != nil {
		return domains.IndicatorSeriesResult{}, err
	}

	area, err := service.getMarketArea(ctx, areaID, 1, 3)
	if err != nil {
		return domains.IndicatorSeriesResult{}, err
	}

	indicator, err := service.getIndicator(ctx, indicatorCode)
	if err != nil {
		return domains.IndicatorSeriesResult{}, err
	}

	facts, err := service.repository.ListIndicatorSeries(
		ctx,
		domains.IndicatorSeriesFilter{
			AreaID:        areaID,
			IndicatorCode: indicatorCode,
			FromYear:      fromYear,
			ToYear:        toYear,
		},
	)
	if err != nil {
		return domains.IndicatorSeriesResult{}, fmt.Errorf(
			"list market indicator series: %w",
			err,
		)
	}

	series := groupIndicatorSeries(facts)

	return domains.IndicatorSeriesResult{
		Area:      area,
		Indicator: indicator,
		FromYear:  fromYear,
		ToYear:    toYear,
		Series:    series,
	}, nil
}

func (service *MarketService) ListAvailableIndicators(
	ctx context.Context,
	areaID int64,
	domain string,
) (domains.AvailableIndicatorsResult, error) {
	domain = strings.TrimSpace(domain)
	if utf8.RuneCountInString(domain) > maxMarketCatalogValueLength {
		return domains.AvailableIndicatorsResult{},
			utils.NewAppError(
				"VALIDATION_ERROR",
				"Invalid indicator domain",
				http.StatusUnprocessableEntity,
				map[string][]string{
					"domain": {
						"Domain không được vượt quá 100 ký tự",
					},
				},
			)
	}

	area, err := service.getMarketArea(ctx, areaID, 1, 3)
	if err != nil {
		return domains.AvailableIndicatorsResult{}, err
	}

	indicators, err := service.repository.ListAvailableIndicators(
		ctx,
		domains.AvailableIndicatorFilter{
			AreaID: areaID,
			Domain: domain,
		},
	)
	if err != nil {
		return domains.AvailableIndicatorsResult{}, fmt.Errorf(
			"list available market indicators: %w",
			err,
		)
	}
	if indicators == nil {
		indicators = make([]domains.MarketIndicator, 0)
	}

	return domains.AvailableIndicatorsResult{
		Area:       area,
		Domain:     domain,
		Indicators: indicators,
	}, nil
}

func (service *MarketService) GetIndicatorDefinition(
	ctx context.Context,
	indicatorCode string,
) (domains.IndicatorDefinition, error) {
	indicatorCode, err := validateCatalogValue(
		indicatorCode,
		"indicator_code",
		"Mã chỉ tiêu là bắt buộc",
		"Mã chỉ tiêu không được vượt quá 100 ký tự",
	)
	if err != nil {
		return domains.IndicatorDefinition{}, err
	}

	indicator, err := service.getIndicator(ctx, indicatorCode)
	if err != nil {
		return domains.IndicatorDefinition{}, err
	}

	sources, err := service.repository.ListIndicatorSources(
		ctx,
		indicatorCode,
	)
	if err != nil {
		return domains.IndicatorDefinition{}, fmt.Errorf(
			"list market indicator sources: %w",
			err,
		)
	}
	if sources == nil {
		sources = make([]domains.IndicatorSourceDefinition, 0)
	}

	aggregation, err := service.repository.GetIndicatorAggregationRule(
		ctx,
		indicatorCode,
	)
	if err != nil {
		return domains.IndicatorDefinition{}, fmt.Errorf(
			"get market indicator aggregation rule: %w",
			err,
		)
	}

	return domains.IndicatorDefinition{
		Indicator:   indicator,
		Sources:     sources,
		Aggregation: aggregation,
	}, nil
}

func (service *MarketService) GetMapLayer(
	ctx context.Context,
	indicatorCode string,
	year int16,
	boundaryCode string,
) (domains.MarketMapLayerResult, error) {
	if err := validateMarketYear(year); err != nil {
		return domains.MarketMapLayerResult{}, err
	}

	indicatorCode, err := validateCatalogValue(
		indicatorCode,
		"indicator_code",
		"Mã chỉ tiêu là bắt buộc",
		"Mã chỉ tiêu không được vượt quá 100 ký tự",
	)
	if err != nil {
		return domains.MarketMapLayerResult{}, err
	}

	boundary, err := service.getBoundarySet(ctx, boundaryCode)
	if err != nil {
		return domains.MarketMapLayerResult{}, err
	}

	indicator, err := service.getIndicator(ctx, indicatorCode)
	if err != nil {
		return domains.MarketMapLayerResult{}, err
	}

	areas, err := service.repository.ListMapLayerAreas(
		ctx,
		domains.MarketMapFilter{
			BoundarySetID: boundary.ID,
			IndicatorID:   indicator.ID,
			Year:          year,
		},
	)
	if err != nil {
		return domains.MarketMapLayerResult{}, fmt.Errorf(
			"list market map layer areas: %w",
			err,
		)
	}
	if areas == nil {
		areas = make([]domains.MarketMapArea, 0)
	}

	return domains.MarketMapLayerResult{
		Indicator:  indicator,
		Year:       year,
		Boundary:   boundary,
		Statistics: calculateMapStatistics(areas),
		Areas:      areas,
	}, nil
}

func (service *MarketService) ListRankings(ctx context.Context, code string, year int16, boundary, order string, limit, offset int32) (domains.MarketRankingResult,error) {
	return service.ListRankingsScoped(ctx,code,year,boundary,order,limit,offset,1,0,0)
}

func (service *MarketService) ListRankingsScoped(
	ctx context.Context,
	indicatorCode string,
	year int16,
	boundaryCode string,
	order string,
	limit int32,
	offset int32,
	adminLevel int16, parentID, targetID int64,
) (domains.MarketRankingResult, error) {
	if adminLevel!=1 && adminLevel!=3 || (adminLevel==3 && parentID<=0) || (adminLevel==1 && parentID!=0) {return domains.MarketRankingResult{},screeningValidationError("admin_level","Chọn cấp tỉnh hoặc xã/phường thuộc một tỉnh.")}
	if err := validateMarketYear(year); err != nil {
		return domains.MarketRankingResult{}, err
	}

	indicatorCode, err := validateCatalogValue(
		indicatorCode,
		"indicator_code",
		"Mã chỉ tiêu là bắt buộc",
		"Mã chỉ tiêu không được vượt quá 100 ký tự",
	)
	if err != nil {
		return domains.MarketRankingResult{}, err
	}

	order = strings.ToLower(strings.TrimSpace(order))
	if order == "" {
		order = "desc"
	}
	if order != "asc" && order != "desc" {
		return domains.MarketRankingResult{}, utils.NewAppError(
			"VALIDATION_ERROR",
			"Invalid ranking order",
			http.StatusUnprocessableEntity,
			map[string][]string{
				"order": {"order chỉ nhận asc hoặc desc"},
			},
		)
	}
	if limit < 1 || limit > 100 || offset < 0 {
		return domains.MarketRankingResult{}, utils.NewAppError(
			"VALIDATION_ERROR",
			"Invalid ranking pagination",
			http.StatusUnprocessableEntity,
			map[string][]string{
				"limit":  {"limit phải nằm trong khoảng 1 đến 100"},
				"offset": {"offset không được âm"},
			},
		)
	}

	boundary, err := service.getBoundarySet(ctx, boundaryCode)
	if err != nil {
		return domains.MarketRankingResult{}, err
	}

	indicator, err := service.getIndicator(ctx, indicatorCode)
	if err != nil {
		return domains.MarketRankingResult{}, err
	}

	items, total, err := service.repository.ListRankings(
		ctx,
		domains.MarketRankingFilter{
			AdminLevel: adminLevel, ParentAreaID: parentID, TargetAreaID: targetID,
			BoundarySetID: boundary.ID,
			IndicatorID:   indicator.ID,
			Year:          year,
			Descending:    order == "desc",
			Limit:         limit,
			Offset:        offset,
		},
	)
	if err != nil {
		return domains.MarketRankingResult{}, fmt.Errorf(
			"list market rankings: %w",
			err,
		)
	}
	if items == nil {
		items = make([]domains.MarketRankingItem, 0)
	}

	return domains.MarketRankingResult{
		Indicator: indicator,
		Year:      year,
		Boundary:  boundary,
		Order:     order,
		Limit:     limit,
		Offset:    offset,
		Total:     total,
		Items:     items,
	}, nil
}

func (service *MarketService) ScreenAreas(ctx context.Context, boundary string, year int16, criteria []domains.ScreeningCriterionInput, sortCode, sortDirection string, limit, offset int32) (domains.ScreeningResult,error) {
	return service.ScreenAreasScoped(ctx,boundary,year,criteria,sortCode,sortDirection,limit,offset,1,0)
}

func (service *MarketService) ScreenAreasScoped(
	ctx context.Context,
	boundaryCode string,
	year int16,
	criteriaInput []domains.ScreeningCriterionInput,
	sortIndicatorCode string,
	sortDirection string,
	limit int32,
	offset int32,
	adminLevel int16, parentID int64,
) (domains.ScreeningResult, error) {
	if adminLevel!=1 && adminLevel!=3 || (adminLevel==3 && parentID<=0) || (adminLevel==1 && parentID!=0) {return domains.ScreeningResult{},screeningValidationError("admin_level","Chọn cấp tỉnh hoặc xã/phường thuộc một tỉnh.")}
	if err := validateMarketYear(year); err != nil {
		return domains.ScreeningResult{}, err
	}
	if len(criteriaInput) < 1 || len(criteriaInput) > maxScreeningCriteria {
		return domains.ScreeningResult{}, screeningValidationError(
			"criteria",
			"criteria phải có từ 1 đến 10 điều kiện",
		)
	}

	normalizedInputs := make(
		[]domains.ScreeningCriterionInput,
		0,
		len(criteriaInput),
	)
	requestedCodes := make([]string, 0, len(criteriaInput)+1)
	seenCodes := make(map[string]struct{}, len(criteriaInput))
	for _, criterion := range criteriaInput {
		indicatorCode, err := validateCatalogValue(
			criterion.IndicatorCode,
			"indicator_code",
			"Mã chỉ tiêu là bắt buộc",
			"Mã chỉ tiêu không được vượt quá 100 ký tự",
		)
		if err != nil {
			return domains.ScreeningResult{}, err
		}
		if _, duplicate := seenCodes[indicatorCode]; duplicate {
			return domains.ScreeningResult{}, screeningValidationError(
				"criteria",
				"Mỗi chỉ tiêu chỉ được xuất hiện một lần trong criteria",
			)
		}
		seenCodes[indicatorCode] = struct{}{}

		operator := strings.ToLower(strings.TrimSpace(criterion.Operator))
		if !isSupportedScreeningOperator(operator) {
			return domains.ScreeningResult{}, screeningValidationError(
				"operator",
				"operator chỉ nhận gte, lte, gt, lt hoặc eq",
			)
		}
		if math.IsNaN(criterion.Threshold) || math.IsInf(criterion.Threshold, 0) {
			return domains.ScreeningResult{}, screeningValidationError(
				"value",
				"Ngưỡng lọc phải là một số hữu hạn",
			)
		}

		normalizedInputs = append(
			normalizedInputs,
			domains.ScreeningCriterionInput{
				IndicatorCode: indicatorCode,
				Operator:      operator,
				Threshold:     criterion.Threshold,
			},
		)
		requestedCodes = append(requestedCodes, indicatorCode)
	}

	sortIndicatorCode, err := validateCatalogValue(
		sortIndicatorCode,
		"sort.indicator_code",
		"Mã chỉ tiêu sắp xếp là bắt buộc",
		"Mã chỉ tiêu sắp xếp không được vượt quá 100 ký tự",
	)
	if err != nil {
		return domains.ScreeningResult{}, err
	}
	sortDirection = strings.ToLower(strings.TrimSpace(sortDirection))
	if sortDirection == "" {
		sortDirection = "desc"
	}
	if sortDirection != "asc" && sortDirection != "desc" {
		return domains.ScreeningResult{}, screeningValidationError(
			"sort.direction",
			"direction chỉ nhận asc hoặc desc",
		)
	}
	if limit == 0 {
		limit = defaultScreeningLimit
	}
	if limit < 1 || limit > maxScreeningLimit || offset < 0 {
		return domains.ScreeningResult{}, utils.NewAppError(
			"VALIDATION_ERROR",
			"Invalid screening pagination",
			http.StatusUnprocessableEntity,
			map[string][]string{
				"limit":  {"limit phải nằm trong khoảng 1 đến 100"},
				"offset": {"offset không được âm"},
			},
		)
	}
	if _, alreadyRequested := seenCodes[sortIndicatorCode]; !alreadyRequested {
		requestedCodes = append(requestedCodes, sortIndicatorCode)
	}

	boundary, err := service.getBoundarySet(ctx, boundaryCode)
	if err != nil {
		return domains.ScreeningResult{}, err
	}
	indicators, err := service.repository.ListIndicatorsByCodes(
		ctx,
		requestedCodes,
	)
	if err != nil {
		return domains.ScreeningResult{}, fmt.Errorf(
			"list market screening indicators: %w",
			err,
		)
	}
	indicatorByCode := make(map[string]domains.MarketIndicator, len(indicators))
	for _, indicator := range indicators {
		indicatorByCode[indicator.Code] = indicator
	}
	missingCodes := make([]string, 0)
	for _, code := range requestedCodes {
		if _, exists := indicatorByCode[code]; !exists {
			missingCodes = append(missingCodes, code)
		}
	}
	if len(missingCodes) > 0 {
		return domains.ScreeningResult{}, screeningValidationError(
			"indicator_code",
			"Chỉ tiêu không tồn tại hoặc chưa được kích hoạt: "+
				strings.Join(missingCodes, ", "),
		)
	}

	criteria := make([]domains.ScreeningCriterion, 0, len(normalizedInputs))
	for _, input := range normalizedInputs {
		criteria = append(criteria, domains.ScreeningCriterion{
			Indicator: indicatorByCode[input.IndicatorCode],
			Operator:  input.Operator,
			Threshold: input.Threshold,
		})
	}
	sortDefinition := domains.ScreeningSort{
		Indicator: indicatorByCode[sortIndicatorCode],
		Direction: sortDirection,
	}
	items, total, err := service.repository.ScreenAreas(
		ctx,
		domains.ScreeningFilter{
			AdminLevel: adminLevel, ParentAreaID: parentID,
			BoundarySetID: boundary.ID,
			Year:          year,
			Criteria:      criteria,
			Sort:          sortDefinition,
			Limit:         limit,
			Offset:        offset,
		},
	)
	if err != nil {
		return domains.ScreeningResult{}, fmt.Errorf(
			"screen market areas: %w",
			err,
		)
	}
	if items == nil {
		items = make([]domains.ScreeningItem, 0)
	}

	return domains.ScreeningResult{
		Boundary: boundary,
		Year:     year,
		Criteria: criteria,
		Sort:     sortDefinition,
		Limit:    limit,
		Offset:   offset,
		Total:    total,
		Items:    items,
	}, nil
}

func (service *MarketService) GetAreaHighlights(
	ctx context.Context,
	areaID int64,
	year int16,
) (domains.MarketHighlightsResult, error) {
	if err := validateMarketYear(year); err != nil {
		return domains.MarketHighlightsResult{}, err
	}
	area, err := service.getProvinceArea(ctx, areaID)
	if err != nil {
		return domains.MarketHighlightsResult{}, err
	}

	highlights, err := service.repository.ListAreaHighlights(
		ctx,
		area.ID,
		area.BoundarySetID,
		year,
		marketHighlightLimit,
		marketHighlightMinimumPeers,
		marketHighlightExtremeFraction,
	)
	if err != nil {
		return domains.MarketHighlightsResult{}, fmt.Errorf(
			"list market area highlights: %w",
			err,
		)
	}
	if highlights == nil {
		highlights = make([]domains.MarketHighlight, 0)
	}
	for index := range highlights {
		highlights[index].Assessment = highlightAssessment(highlights[index])
		highlights[index].Summary = highlightSummary(highlights[index])
	}

	return domains.MarketHighlightsResult{
		Area:       area,
		Year:       year,
		Highlights: highlights,
	}, nil
}

func isSupportedScreeningOperator(operator string) bool {
	switch operator {
	case "gte", "lte", "gt", "lt", "eq":
		return true
	default:
		return false
	}
}

func screeningValidationError(field string, message string) error {
	return utils.NewAppError(
		"VALIDATION_ERROR",
		"Invalid market screening request",
		http.StatusUnprocessableEntity,
		map[string][]string{field: {message}},
	)
}

func highlightAssessment(highlight domains.MarketHighlight) string {
	if highlight.Indicator.HigherIsBetter == nil {
		return "neutral"
	}

	isFavorable := highlight.Direction == "high" &&
		*highlight.Indicator.HigherIsBetter ||
		highlight.Direction == "low" &&
			!*highlight.Indicator.HigherIsBetter
	if isFavorable {
		return "positive"
	}

	return "negative"
}

func highlightSummary(highlight domains.MarketHighlight) string {
	if highlight.Direction == "high" {
		return fmt.Sprintf(
			"Thuộc nhóm giá trị cao, xếp thứ %d/%d theo chiều giảm dần.",
			highlight.Rank,
			highlight.ComparedAreaCount,
		)
	}

	return fmt.Sprintf(
		"Thuộc nhóm giá trị thấp, xếp thứ %d/%d theo chiều tăng dần.",
		highlight.Rank,
		highlight.ComparedAreaCount,
	)
}

func (service *MarketService) getBoundarySet(
	ctx context.Context,
	boundaryCode string,
) (domains.MarketBoundarySet, error) {
	boundaryCode, err := validateCatalogValue(
		boundaryCode,
		"boundary_code",
		"Boundary code là bắt buộc",
		"Boundary code không được vượt quá 100 ký tự",
	)
	if err != nil {
		return domains.MarketBoundarySet{}, err
	}

	boundary, err := service.repository.GetBoundarySetByCode(
		ctx,
		boundaryCode,
	)
	if errors.Is(err, domains.ErrMarketBoundarySetNotFound) {
		return domains.MarketBoundarySet{}, utils.NewAppError(
			"BOUNDARY_SET_NOT_FOUND",
			"Boundary set not found",
			http.StatusNotFound,
			map[string][]string{
				"boundary_code": {"Phiên bản địa giới không tồn tại"},
			},
		)
	}
	if err != nil {
		return domains.MarketBoundarySet{}, fmt.Errorf(
			"get market boundary set: %w",
			err,
		)
	}

	return boundary, nil
}

func (service *MarketService) getProvinceArea(ctx context.Context, areaID int64) (domains.MarketArea, error) {
	return service.getMarketArea(ctx, areaID, 1)
}

func (service *MarketService) getMarketArea(ctx context.Context, areaID int64, allowed ...int16) (domains.MarketArea, error) {
	area, err := service.getArea(ctx, areaID)
	if err != nil {
		return domains.MarketArea{}, err
	}

	for _, level := range allowed {
		if area.AdminLevel == level { return area, nil }
	}
	return domains.MarketArea{}, utils.NewAppError(
		"UNSUPPORTED_ADMIN_LEVEL",
		"This market operation does not support the administrative level",
		http.StatusUnprocessableEntity,
		map[string][]string{"area_id": {"Cấp địa bàn không được hỗ trợ cho thao tác này"}},
	)
}

func (service *MarketService) getArea(
	ctx context.Context,
	areaID int64,
) (domains.MarketArea, error) {
	if areaID <= 0 {
		return domains.MarketArea{}, utils.NewAppError(
			"VALIDATION_ERROR",
			"Invalid market area ID",
			http.StatusUnprocessableEntity,
			map[string][]string{
				"area_id": {
					"ID địa phương phải là số nguyên dương",
				},
			},
		)
	}

	area, err := service.repository.GetAreaByID(ctx, areaID)
	if errors.Is(err, domains.ErrMarketAreaNotFound) {
		return domains.MarketArea{}, utils.NewAppError(
			"MARKET_AREA_NOT_FOUND",
			"Market area not found",
			http.StatusNotFound,
			nil,
		)
	}
	if err != nil {
		return domains.MarketArea{}, fmt.Errorf(
			"get market area: %w",
			err,
		)
	}

	return area, nil
}

func (service *MarketService) getIndicator(
	ctx context.Context,
	indicatorCode string,
) (domains.MarketIndicator, error) {
	indicator, err := service.repository.GetIndicatorByCode(
		ctx,
		indicatorCode,
	)
	if errors.Is(err, domains.ErrMarketIndicatorNotFound) {
		return domains.MarketIndicator{}, utils.NewAppError(
			"MARKET_INDICATOR_NOT_FOUND",
			"Market indicator not found",
			http.StatusNotFound,
			nil,
		)
	}
	if err != nil {
		return domains.MarketIndicator{}, fmt.Errorf(
			"get market indicator: %w",
			err,
		)
	}

	return indicator, nil
}

func validateYearRange(fromYear int16, toYear int16) error {
	if fromYear < 1800 || fromYear > 2200 ||
		toYear < 1800 || toYear > 2200 {
		return utils.NewAppError(
			"VALIDATION_ERROR",
			"Invalid indicator year range",
			http.StatusUnprocessableEntity,
			map[string][]string{
				"year_range": {
					"Năm phải nằm trong khoảng 1800 đến 2200",
				},
			},
		)
	}

	if fromYear > toYear {
		return utils.NewAppError(
			"VALIDATION_ERROR",
			"Invalid indicator year range",
			http.StatusUnprocessableEntity,
			map[string][]string{
				"from_year": {
					"from_year phải nhỏ hơn hoặc bằng to_year",
				},
			},
		)
	}

	return nil
}

func validateMarketYear(year int16) error {
	if year >= 1800 && year <= 2200 {
		return nil
	}

	return utils.NewAppError(
		"VALIDATION_ERROR",
		"Invalid indicator year",
		http.StatusUnprocessableEntity,
		map[string][]string{
			"year": {"Năm phải nằm trong khoảng 1800 đến 2200"},
		},
	)
}

func calculateMapStatistics(
	areas []domains.MarketMapArea,
) domains.MarketMapStatistics {
	statistics := domains.MarketMapStatistics{
		AreaCount: int64(len(areas)),
	}

	for _, area := range areas {
		if area.Value == nil {
			continue
		}

		statistics.DataCount++
		if statistics.Minimum == nil || *area.Value < *statistics.Minimum {
			minimum := *area.Value
			statistics.Minimum = &minimum
		}
		if statistics.Maximum == nil || *area.Value > *statistics.Maximum {
			maximum := *area.Value
			statistics.Maximum = &maximum
		}
	}

	statistics.NoDataCount = statistics.AreaCount - statistics.DataCount
	return statistics
}

func validateCatalogValue(
	value string,
	field string,
	emptyMessage string,
	tooLongMessage string,
) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", utils.NewAppError(
			"VALIDATION_ERROR",
			"Invalid market catalog value",
			http.StatusUnprocessableEntity,
			map[string][]string{field: {emptyMessage}},
		)
	}
	if utf8.RuneCountInString(value) > maxMarketCatalogValueLength {
		return "", utils.NewAppError(
			"VALIDATION_ERROR",
			"Invalid market catalog value",
			http.StatusUnprocessableEntity,
			map[string][]string{field: {tooLongMessage}},
		)
	}

	return value, nil
}

func groupIndicatorSeries(
	facts []domains.IndicatorSeriesFact,
) []domains.IndicatorSeries {
	series := make([]domains.IndicatorSeries, 0)
	seriesIndexes := make(map[string]int)

	for _, fact := range facts {
		key := string(fact.ExtraDimensions) + "\x00" + fact.Unit
		index, exists := seriesIndexes[key]
		if !exists {
			index = len(series)
			seriesIndexes[key] = index
			series = append(series, domains.IndicatorSeries{
				Unit:       fact.Unit,
				Dimensions: fact.ExtraDimensions,
				Points:     make([]domains.IndicatorSeriesPoint, 0),
			})
		}

		series[index].Points = append(
			series[index].Points,
			domains.IndicatorSeriesPoint{
				Year:   fact.Year,
				Value:  fact.Value,
				Source: fact.Source,
			},
		)
	}

	return series
}

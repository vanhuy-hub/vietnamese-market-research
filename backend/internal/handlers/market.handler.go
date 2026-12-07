package handlers

import (
	"app/internal/domains"
	"app/internal/dto/request"
	"app/internal/dto/response"
	"app/internal/services"
	"app/internal/utils"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

type MarketHandler struct {
	service *services.MarketService
}

func NewMarketHandler(
	service *services.MarketService,
) *MarketHandler {
	return &MarketHandler{
		service: service,
	}
}

func (handler *MarketHandler) GetAreaIndicators(
	ctx *gin.Context,
) {
	areaID, err := strconv.ParseInt(
		ctx.Param("areaID"),
		10,
		64,
	)
	if err != nil {
		handler.abortWithError(
			ctx,
			utils.NewAppError(
				"VALIDATION_ERROR",
				"Invalid market area ID",
				http.StatusUnprocessableEntity,
				map[string][]string{
					"area_id": {
						"ID địa phương phải là số nguyên",
					},
				},
			),
		)
		return
	}

	var indicatorRequest request.GetAreaIndicatorsRequest

	if err := ctx.ShouldBindQuery(&indicatorRequest); err != nil {
		handler.abortWithError(
			ctx,
			utils.NewAppError(
				"VALIDATION_ERROR",
				"Invalid indicator query",
				http.StatusUnprocessableEntity,
				map[string][]string{
					"year": {
						"Năm là bắt buộc và phải nằm trong khoảng 1800 đến 2200",
					},
				},
			),
		)
		return
	}

	result, err := handler.service.GetAreaIndicators(
		ctx.Request.Context(),
		areaID,
		indicatorRequest.Year,
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	items := make(
		[]response.AreaIndicatorItem,
		0,
		len(result.Indicators),
	)

	for _, indicator := range result.Indicators {
		items = append(
			items,
			response.AreaIndicatorItem{
				ID:          indicator.IndicatorID,
				Code:        indicator.IndicatorCode,
				Name:        indicator.IndicatorName,
				Domain:      indicator.Domain,
				Description: indicator.Description,

				Year: indicator.PeriodYear,

				Value:          indicator.Value,
				PreviousValue:  indicator.PreviousValue,
				AbsoluteChange: indicator.AbsoluteChange,
				PercentChange:  indicator.PercentChange,

				Unit:       indicator.Unit,
				Dimensions: indicator.ExtraDimensions,

				Source: marketIndicatorSourceResponse(
					indicator.Source,
				),
				PreviousSource: optionalMarketIndicatorSourceResponse(
					indicator.PreviousSource,
				),
			},
		)
	}

	ctx.JSON(
		http.StatusOK,
		response.Success(
			response.AreaIndicatorOverview{
				Area: response.MarketAreaSummary{
					ID:         result.Area.ID,
					Code:       result.Area.Code,
					Name:       result.Area.Name,
					FullName:   result.Area.FullName,
					AdminLevel: result.Area.AdminLevel,
					AdminType:  result.Area.AdminType,

					BoundarySetID: result.Area.BoundarySetID,
					BoundaryCode:  result.Area.BoundaryCode,
					BoundaryName:  result.Area.BoundaryName,
				},
				Year:         result.Year,
				PreviousYear: result.Year - 1,
				Indicators:   items,
			},
		),
	)
}

func (handler *MarketHandler) ListAvailableYears(
	ctx *gin.Context,
) {
	areaID, err := parseMarketAreaID(ctx.Param("areaID"))
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	result, err := handler.service.ListAvailableYears(
		ctx.Request.Context(),
		areaID,
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	ctx.JSON(
		http.StatusOK,
		response.Success(response.AvailableMarketYears{
			Area:  marketAreaSummaryResponse(result.Area),
			Years: result.Years,
		}),
	)
}

func (handler *MarketHandler) GetIndicatorSeries(
	ctx *gin.Context,
) {
	areaID, err := parseMarketAreaID(ctx.Param("areaID"))
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	var seriesRequest request.GetIndicatorSeriesRequest
	if err := ctx.ShouldBindQuery(&seriesRequest); err != nil {
		handler.abortWithError(
			ctx,
			utils.NewAppError(
				"VALIDATION_ERROR",
				"Invalid indicator series query",
				http.StatusUnprocessableEntity,
				map[string][]string{
					"year_range": {
						"from_year và to_year là bắt buộc, trong khoảng 1800 đến 2200",
					},
				},
			),
		)
		return
	}

	result, err := handler.service.GetIndicatorSeries(
		ctx.Request.Context(),
		areaID,
		ctx.Param("indicatorCode"),
		seriesRequest.FromYear,
		seriesRequest.ToYear,
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	series := make(
		[]response.IndicatorSeries,
		0,
		len(result.Series),
	)
	for _, resultSeries := range result.Series {
		points := make(
			[]response.IndicatorSeriesPoint,
			0,
			len(resultSeries.Points),
		)
		for _, point := range resultSeries.Points {
			points = append(points, response.IndicatorSeriesPoint{
				Year:   point.Year,
				Value:  point.Value,
				Source: marketIndicatorSourceResponse(point.Source),
			})
		}

		series = append(series, response.IndicatorSeries{
			Unit:       resultSeries.Unit,
			Dimensions: resultSeries.Dimensions,
			Points:     points,
		})
	}

	ctx.JSON(
		http.StatusOK,
		response.Success(response.IndicatorSeriesResult{
			Area: marketAreaSummaryResponse(result.Area),
			Indicator: marketIndicatorSummaryResponse(
				result.Indicator,
			),
			FromYear: result.FromYear,
			ToYear:   result.ToYear,
			Series:   series,
		}),
	)
}

func (handler *MarketHandler) ListAvailableIndicators(
	ctx *gin.Context,
) {
	var indicatorRequest request.ListAvailableIndicatorsRequest
	if err := ctx.ShouldBindQuery(&indicatorRequest); err != nil {
		handler.abortWithError(
			ctx,
			utils.NewAppError(
				"VALIDATION_ERROR",
				"Invalid available indicator query",
				http.StatusUnprocessableEntity,
				map[string][]string{
					"area_id": {
						"area_id là bắt buộc và phải là số nguyên dương",
					},
					"domain": {
						"Domain không được vượt quá 100 ký tự",
					},
				},
			),
		)
		return
	}

	result, err := handler.service.ListAvailableIndicators(
		ctx.Request.Context(),
		indicatorRequest.AreaID,
		indicatorRequest.Domain,
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	items := make(
		[]response.MarketIndicatorSummary,
		0,
		len(result.Indicators),
	)
	for _, indicator := range result.Indicators {
		items = append(
			items,
			marketIndicatorSummaryResponse(indicator),
		)
	}

	ctx.JSON(
		http.StatusOK,
		response.Success(response.AvailableMarketIndicators{
			Area:       marketAreaSummaryResponse(result.Area),
			Domain:     result.Domain,
			Indicators: items,
		}),
	)
}

func (handler *MarketHandler) GetIndicatorDefinition(
	ctx *gin.Context,
) {
	result, err := handler.service.GetIndicatorDefinition(
		ctx.Request.Context(),
		ctx.Param("indicatorCode"),
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	sources := make(
		[]response.IndicatorSourceDefinition,
		0,
		len(result.Sources),
	)
	for _, source := range result.Sources {
		sources = append(sources, response.IndicatorSourceDefinition{
			Code:           source.Code,
			Name:           source.Name,
			Publisher:      source.Publisher,
			BaseURL:        source.BaseURL,
			DatasetID:      source.DatasetID,
			DatasetTitle:   source.DatasetTitle,
			SourceDatabase: source.SourceDatabase,
			SourceTable:    source.SourceTable,
		})
	}

	ctx.JSON(
		http.StatusOK,
		response.Success(response.IndicatorDefinition{
			MarketIndicatorSummary: marketIndicatorSummaryResponse(
				result.Indicator,
			),
			HigherIsBetter: result.Indicator.HigherIsBetter,
			Metadata:       result.Indicator.Metadata,
			Sources:        sources,
			Aggregation:    marketAggregationRuleResponse(result.Aggregation),
		}),
	)
}

func (handler *MarketHandler) GetMapLayer(
	ctx *gin.Context,
) {
	var mapRequest request.GetMarketMapLayerRequest
	if err := ctx.ShouldBindQuery(&mapRequest); err != nil {
		handler.abortWithError(
			ctx,
			utils.NewAppError(
				"VALIDATION_ERROR",
				"Invalid market map query",
				http.StatusUnprocessableEntity,
				map[string][]string{
					"year": {
						"year là bắt buộc và phải nằm trong khoảng 1800 đến 2200",
					},
					"boundary_code": {
						"boundary_code là bắt buộc và không được vượt quá 100 ký tự",
					},
				},
			),
		)
		return
	}

	result, err := handler.service.GetMapLayer(
		ctx.Request.Context(),
		ctx.Param("indicatorCode"),
		mapRequest.Year,
		mapRequest.BoundaryCode,
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	features := make(
		[]response.MarketMapFeature,
		0,
		len(result.Areas),
	)
	for _, area := range result.Areas {
		unit := area.Unit
		if unit == "" {
			unit = result.Indicator.DefaultUnit
		}

		features = append(features, response.MarketMapFeature{
			Type:     "Feature",
			ID:       area.AreaID,
			Geometry: area.Geometry,
			Properties: response.MarketMapFeatureProperties{
				AreaID:   area.AreaID,
				Code:     area.Code,
				Name:     area.Name,
				FullName: area.FullName,
				Value:    area.Value,
				Unit:     unit,
				HasData:  area.Value != nil,
				Source: optionalMarketIndicatorSourceResponse(
					area.Source,
				),
			},
		})
	}

	ctx.JSON(
		http.StatusOK,
		response.Success(response.MarketMapLayerResult{
			Indicator: marketIndicatorSummaryResponse(result.Indicator),
			Year:      result.Year,
			Boundary:  marketBoundarySetResponse(result.Boundary),
			Statistics: response.MarketMapStatistics{
				AreaCount:   result.Statistics.AreaCount,
				DataCount:   result.Statistics.DataCount,
				NoDataCount: result.Statistics.NoDataCount,
				Minimum:     result.Statistics.Minimum,
				Maximum:     result.Statistics.Maximum,
			},
			Layer: response.MarketFeatureCollection{
				Type:     "FeatureCollection",
				Features: features,
			},
		}),
	)
}

func (handler *MarketHandler) ListRankings(
	ctx *gin.Context,
) {
	var rankingRequest request.ListMarketRankingsRequest
	if err := ctx.ShouldBindQuery(&rankingRequest); err != nil {
		handler.abortWithError(
			ctx,
			utils.NewAppError(
				"VALIDATION_ERROR",
				"Invalid market ranking query",
				http.StatusUnprocessableEntity,
				map[string][]string{
					"year": {
						"year là bắt buộc và phải nằm trong khoảng 1800 đến 2200",
					},
					"boundary_code": {
						"boundary_code là bắt buộc",
					},
					"order":  {"order chỉ nhận asc hoặc desc"},
					"limit":  {"limit phải nằm trong khoảng 1 đến 100"},
					"offset": {"offset không được âm"},
				},
			),
		)
		return
	}

	result, err := handler.service.ListRankings(
		ctx.Request.Context(),
		ctx.Param("indicatorCode"),
		rankingRequest.Year,
		rankingRequest.BoundaryCode,
		rankingRequest.Order,
		rankingRequest.Limit,
		rankingRequest.Offset,
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	items := make(
		[]response.MarketRankingItem,
		0,
		len(result.Items),
	)
	for _, item := range result.Items {
		items = append(items, response.MarketRankingItem{
			Rank: item.Rank,
			Area: response.MarketRankingArea{
				ID:       item.AreaID,
				Code:     item.Code,
				Name:     item.Name,
				FullName: item.FullName,
			},
			Value:  item.Value,
			Unit:   item.Unit,
			Source: marketIndicatorSourceResponse(item.Source),
		})
	}

	ctx.JSON(
		http.StatusOK,
		response.Success(response.MarketRankingResult{
			Indicator: marketIndicatorSummaryResponse(result.Indicator),
			Year:      result.Year,
			Boundary:  marketBoundarySetResponse(result.Boundary),
			Order:     result.Order,
			Pagination: response.MarketPagination{
				Limit:   result.Limit,
				Offset:  result.Offset,
				Total:   result.Total,
				HasMore: int64(result.Offset)+int64(result.Limit) < result.Total,
			},
			Items: items,
		}),
	)
}

func (handler *MarketHandler) ScreenAreas(
	ctx *gin.Context,
) {
	var screeningRequest request.ScreenMarketAreasRequest
	if err := ctx.ShouldBindJSON(&screeningRequest); err != nil {
		handler.abortWithError(
			ctx,
			utils.NewAppError(
				"VALIDATION_ERROR",
				"Invalid market screening request",
				http.StatusUnprocessableEntity,
				map[string][]string{
					"body": {
						"Body phải có boundary_code, year, từ 1 đến 10 criteria và sort hợp lệ",
					},
				},
			),
		)
		return
	}

	criteriaInput := make(
		[]domains.ScreeningCriterionInput,
		0,
		len(screeningRequest.Criteria),
	)
	for _, criterion := range screeningRequest.Criteria {
		criteriaInput = append(
			criteriaInput,
			domains.ScreeningCriterionInput{
				IndicatorCode: criterion.IndicatorCode,
				Operator:      criterion.Operator,
				Threshold:     criterion.Value,
			},
		)
	}

	result, err := handler.service.ScreenAreas(
		ctx.Request.Context(),
		screeningRequest.BoundaryCode,
		screeningRequest.Year,
		criteriaInput,
		screeningRequest.Sort.IndicatorCode,
		screeningRequest.Sort.Direction,
		screeningRequest.Limit,
		screeningRequest.Offset,
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	criteria := make(
		[]response.ScreeningCriterion,
		0,
		len(result.Criteria),
	)
	criterionByCode := make(
		map[string]domains.ScreeningCriterion,
		len(result.Criteria),
	)
	for _, criterion := range result.Criteria {
		criterionByCode[criterion.Indicator.Code] = criterion
		criteria = append(criteria, response.ScreeningCriterion{
			Indicator: marketIndicatorSummaryResponse(criterion.Indicator),
			Operator:  criterion.Operator,
			Threshold: criterion.Threshold,
		})
	}

	items := make([]response.ScreeningItem, 0, len(result.Items))
	for _, item := range result.Items {
		values := make([]response.ScreeningValue, 0, len(item.Values))
		for _, value := range item.Values {
			criterion := criterionByCode[value.IndicatorCode]
			values = append(values, response.ScreeningValue{
				Indicator: marketIndicatorSummaryResponse(criterion.Indicator),
				Value:     value.Value,
				Unit:      value.Unit,
				Operator:  criterion.Operator,
				Threshold: criterion.Threshold,
				Source:    marketIndicatorSourceResponse(value.Source),
			})
		}
		items = append(items, response.ScreeningItem{
			Area: response.MarketRankingArea{
				ID:       item.AreaID,
				Code:     item.Code,
				Name:     item.Name,
				FullName: item.FullName,
			},
			Values:     values,
			SortValue:  item.SortValue,
			SortUnit:   item.SortUnit,
			SortSource: marketIndicatorSourceResponse(item.SortSource),
		})
	}

	ctx.JSON(
		http.StatusOK,
		response.Success(response.ScreeningResult{
			Boundary: marketBoundarySetResponse(result.Boundary),
			Year:     result.Year,
			Criteria: criteria,
			Sort: response.ScreeningSort{
				Indicator: marketIndicatorSummaryResponse(result.Sort.Indicator),
				Direction: result.Sort.Direction,
			},
			Pagination: response.MarketPagination{
				Limit:   result.Limit,
				Offset:  result.Offset,
				Total:   result.Total,
				HasMore: int64(result.Offset)+int64(result.Limit) < result.Total,
			},
			Items: items,
		}),
	)
}

func (handler *MarketHandler) GetAreaHighlights(
	ctx *gin.Context,
) {
	areaID, err := parseMarketAreaID(ctx.Param("areaID"))
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	var highlightsRequest request.GetMarketHighlightsRequest
	if err := ctx.ShouldBindQuery(&highlightsRequest); err != nil {
		handler.abortWithError(
			ctx,
			utils.NewAppError(
				"VALIDATION_ERROR",
				"Invalid market highlights query",
				http.StatusUnprocessableEntity,
				map[string][]string{
					"year": {
						"year là bắt buộc và phải nằm trong khoảng 1800 đến 2200",
					},
				},
			),
		)
		return
	}

	result, err := handler.service.GetAreaHighlights(
		ctx.Request.Context(),
		areaID,
		highlightsRequest.Year,
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	highlights := make(
		[]response.MarketHighlight,
		0,
		len(result.Highlights),
	)
	for _, highlight := range result.Highlights {
		highlights = append(highlights, response.MarketHighlight{
			Indicator: marketIndicatorSummaryResponse(highlight.Indicator),
			Value:     highlight.Value,
			Unit:      highlight.Unit,
			RelativePosition: response.RelativePosition{
				Direction:         highlight.Direction,
				Rank:              highlight.Rank,
				ComparedAreaCount: highlight.ComparedAreaCount,
				Percentile:        highlight.Percentile,
			},
			Assessment: highlight.Assessment,
			Summary:    highlight.Summary,
			Source:     marketIndicatorSourceResponse(highlight.Source),
		})
	}

	ctx.JSON(
		http.StatusOK,
		response.Success(response.MarketHighlightsResult{
			Area: marketAreaSummaryResponse(result.Area),
			Boundary: marketBoundarySetResponse(domains.MarketBoundarySet{
				ID:   result.Area.BoundarySetID,
				Code: result.Area.BoundaryCode,
				Name: result.Area.BoundaryName,
			}),
			Year:       result.Year,
			Highlights: highlights,
		}),
	)
}

func parseMarketAreaID(value string) (int64, error) {
	areaID, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, utils.NewAppError(
			"VALIDATION_ERROR",
			"Invalid market area ID",
			http.StatusUnprocessableEntity,
			map[string][]string{
				"area_id": {
					"ID địa phương phải là số nguyên",
				},
			},
		)
	}

	return areaID, nil
}

func marketAreaSummaryResponse(
	area domains.MarketArea,
) response.MarketAreaSummary {
	return response.MarketAreaSummary{
		ID:            area.ID,
		Code:          area.Code,
		Name:          area.Name,
		FullName:      area.FullName,
		AdminLevel:    area.AdminLevel,
		AdminType:     area.AdminType,
		BoundarySetID: area.BoundarySetID,
		BoundaryCode:  area.BoundaryCode,
		BoundaryName:  area.BoundaryName,
	}
}

func marketIndicatorSummaryResponse(
	indicator domains.MarketIndicator,
) response.MarketIndicatorSummary {
	return response.MarketIndicatorSummary{
		ID:          indicator.ID,
		Code:        indicator.Code,
		Name:        indicator.Name,
		Domain:      indicator.Domain,
		Description: indicator.Description,
		DefaultUnit: indicator.DefaultUnit,
	}
}

func marketBoundarySetResponse(
	boundary domains.MarketBoundarySet,
) response.MarketBoundarySet {
	return response.MarketBoundarySet{
		ID:   boundary.ID,
		Code: boundary.Code,
		Name: boundary.Name,
	}
}

func marketIndicatorSourceResponse(
	source domains.IndicatorSource,
) response.IndicatorSource {
	return response.IndicatorSource{
		DatasetID:               source.DatasetID,
		Name:                    source.Name,
		Database:                source.Database,
		Table:                   source.Table,
		DataOrigin:              source.DataOrigin,
		CrosswalkCode:           source.CrosswalkCode,
		AggregationMethod:       source.AggregationMethod,
		RuleVersion:             source.RuleVersion,
		SourceAreaCount:         source.SourceAreaCount,
		ExpectedSourceAreaCount: source.ExpectedSourceAreaCount,
	}
}

func optionalMarketIndicatorSourceResponse(
	source *domains.IndicatorSource,
) *response.IndicatorSource {
	if source == nil {
		return nil
	}

	result := marketIndicatorSourceResponse(*source)
	return &result
}

func marketAggregationRuleResponse(
	rule *domains.IndicatorAggregationRule,
) *response.IndicatorAggregationRule {
	if rule == nil {
		return nil
	}

	return &response.IndicatorAggregationRule{
		Method:                   rule.Method,
		NumeratorIndicatorCode:   rule.NumeratorIndicatorCode,
		DenominatorIndicatorCode: rule.DenominatorIndicatorCode,
		Multiplier:               rule.Multiplier,
		RuleVersion:              rule.RuleVersion,
		MethodologyURL:           rule.MethodologyURL,
		UnsupportedReason:        rule.UnsupportedReason,
	}
}

func (handler *MarketHandler) abortWithError(
	ctx *gin.Context,
	err error,
) {
	_ = ctx.Error(err)
	ctx.Abort()
}

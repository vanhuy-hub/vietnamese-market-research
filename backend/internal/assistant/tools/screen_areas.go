package tools

import (
	"app/internal/domains"
	"context"
	"errors"
	"fmt"
	"strings"
)

type AreaScreener interface {
	ScreenAreas(
		ctx context.Context,
		boundaryCode string,
		year int16,
		criteria []domains.ScreeningCriterionInput,
		sortIndicatorCode string,
		sortDirection string,
		limit int32,
		offset int32,
	) (domains.ScreeningResult, error)
}

type ScreenAreasTool struct {
	market    AreaScreener
	ListWards func(
		context.Context,
		string,
		string,
	) ([]domains.WardSummary, error)
}

func NewScreenAreasTool(
	market AreaScreener,
) (*ScreenAreasTool, error) {
	if market == nil {
		return nil, errors.New("area screening service is required")
	}

	return &ScreenAreasTool{market: market}, nil
}

type ScreenAreaCriterionInput struct {
	IndicatorCode string  `json:"indicator_code"`
	Operator      string  `json:"operator" jsonschema:"gte, lte, gt, lt hoặc eq"`
	Threshold     float64 `json:"threshold"`
}

type ScreenAreasInput struct {
	AdminLevel   int16  `json:"admin_level,omitempty"`
	ParentAreaID int64  `json:"parent_area_id,omitempty"`
	BoundaryCode string `json:"boundary_code,omitempty"`
	Year         int16  `json:"year,omitempty" jsonschema:"Năm của chỉ tiêu annual; không gán năm cho bản chụp"`
	WardType string `json:"ward_type,omitempty" jsonschema:"all, ward (phường), commune (xã), township, special_zone; phạm vi cấp xã Đà Nẵng"`
	AllowMixedPeriods bool `json:"allow_mixed_periods,omitempty" jsonschema:"true khi người dùng chấp nhận lọc đồng thời bản chụp chưa rõ kỳ thống kê và thu nhập năm riêng; không làm chúng cùng kỳ"`

	Criteria []ScreenAreaCriterionInput `json:"criteria"`

	SortIndicatorCode string `json:"sort_indicator_code,omitempty"`
	SortDirection     string `json:"sort_direction,omitempty" jsonschema:"asc hoặc desc"`

	Limit  int32 `json:"limit,omitempty"`
	Offset int32 `json:"offset,omitempty"`
}

type ScreenCriterionOutput struct {
	Indicator IndicatorDefinitionOutput `json:"indicator"`
	Operator  string                    `json:"operator"`
	Threshold float64                   `json:"threshold"`
}

type ScreenValueOutput struct {
	IndicatorCode string  `json:"indicator_code"`
	Value         float64 `json:"value"`
	Unit          string  `json:"unit"`

	Source IndicatorSourceReference `json:"source"`
}

type ScreenAreaItemOutput struct {
	AreaID   int64  `json:"area_id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	FullName string `json:"full_name"`

	Values []ScreenValueOutput `json:"values"`

	SortValue float64 `json:"sort_value"`
	SortUnit  string  `json:"sort_unit"`

	SortSource IndicatorSourceReference `json:"sort_source"`
}

type ScreenAreasOutput struct {
	Boundary MarketBoundaryOutput `json:"boundary"`
	Year     int16                `json:"year,omitempty"`

	Criteria []ScreenCriterionOutput `json:"criteria"`

	SortIndicator IndicatorDefinitionOutput `json:"sort_indicator"`
	SortDirection string                    `json:"sort_direction"`

	Total    int64                  `json:"total"`
	Items    []ScreenAreaItemOutput `json:"items"`
	Snapshot *WardSnapshotScreen    `json:"snapshot,omitempty"`
	WardScreen *WardMetricScreen `json:"ward_screen,omitempty"`
}

func (tool *ScreenAreasTool) Execute(
	ctx context.Context,
	input ScreenAreasInput,
) (ScreenAreasOutput, error) {
	if len(input.Criteria) == 0 {
		return ScreenAreasOutput{},
			errors.New("at least one criterion is required")
	}

	criteria := make(
		[]domains.ScreeningCriterionInput,
		0,
		len(input.Criteria),
	)

	for _, criterion := range input.Criteria {
		criteria = append(criteria, domains.ScreeningCriterionInput{
			IndicatorCode: strings.ToLower(
				strings.TrimSpace(criterion.IndicatorCode),
			),
			Operator: strings.ToLower(
				strings.TrimSpace(criterion.Operator),
			),
			Threshold: criterion.Threshold,
		})
	}

	sortCode := strings.ToLower(
		strings.TrimSpace(input.SortIndicatorCode),
	)
	if sortCode == "" {
		sortCode = criteria[0].IndicatorCode
	}
	input.WardType = strings.ToLower(strings.TrimSpace(input.WardType))
	hasBoundaryArea := sortCode=="area"
	for _, c := range criteria { if c.IndicatorCode=="area" { hasBoundaryArea=true } }
	if input.AllowMixedPeriods || (input.WardType!="" && input.WardType!="all") || (input.AdminLevel==3 && input.ParentAreaID>0 && input.Year==0 && hasBoundaryArea) {
		return tool.screenWardMetrics(ctx,input,sortCode)
	}
	if usesWardSnapshot(criteria, sortCode) {
		return tool.screenWardSnapshot(ctx, input, criteria, sortCode)
	}

	if input.Year == 0 {
		return ScreenAreasOutput{}, errors.New(
			"year is required for annual screening",
		)
	}
	if input.AdminLevel != 0 && input.AdminLevel != 1 &&
		input.AdminLevel != 3 {
		return ScreenAreasOutput{}, errors.New("unsupported admin_level")
	}

	run := tool.market.ScreenAreas
	if input.AdminLevel == 3 || input.ParentAreaID != 0 {
		scoped, ok := tool.market.(interface {
			ScreenAreasScoped(context.Context, string, int16, []domains.ScreeningCriterionInput, string, string, int32, int32, int16, int64) (domains.ScreeningResult, error)
		})
		if !ok {
			return ScreenAreasOutput{}, errors.New("scoped screening unavailable")
		}
		run = func(ctx context.Context, b string, y int16, c []domains.ScreeningCriterionInput, s, d string, l, o int32) (domains.ScreeningResult, error) {
			return scoped.ScreenAreasScoped(ctx, b, y, c, s, d, l, o, input.AdminLevel, input.ParentAreaID)
		}
	}
	result, err := run(
		ctx,
		strings.TrimSpace(input.BoundaryCode),
		input.Year,
		criteria,
		sortCode,
		strings.ToLower(strings.TrimSpace(input.SortDirection)),
		input.Limit,
		input.Offset,
	)
	if err != nil {
		return ScreenAreasOutput{}, fmt.Errorf(
			"screen areas: %w",
			err,
		)
	}

	criteriaOutput := make(
		[]ScreenCriterionOutput,
		0,
		len(result.Criteria),
	)

	for _, criterion := range result.Criteria {
		criteriaOutput = append(criteriaOutput, ScreenCriterionOutput{
			Indicator: toIndicatorDefinitionOutput(
				criterion.Indicator,
			),
			Operator:  criterion.Operator,
			Threshold: criterion.Threshold,
		})
	}

	items := make(
		[]ScreenAreaItemOutput,
		0,
		len(result.Items),
	)

	for _, item := range result.Items {
		values := make(
			[]ScreenValueOutput,
			0,
			len(item.Values),
		)

		for _, value := range item.Values {
			values = append(values, ScreenValueOutput{
				IndicatorCode: value.IndicatorCode,
				Value:         value.Value,
				Unit:          value.Unit,
				Source: toIndicatorSourceReference(
					value.Source,
				),
			})
		}

		items = append(items, ScreenAreaItemOutput{
			AreaID:    item.AreaID,
			Code:      item.Code,
			Name:      item.Name,
			FullName:  item.FullName,
			Values:    values,
			SortValue: item.SortValue,
			SortUnit:  item.SortUnit,
			SortSource: toIndicatorSourceReference(
				item.SortSource,
			),
		})
	}

	return ScreenAreasOutput{
		Boundary: MarketBoundaryOutput{
			ID:   result.Boundary.ID,
			Code: result.Boundary.Code,
			Name: result.Boundary.Name,
		},
		Year:          result.Year,
		Criteria:      criteriaOutput,
		SortIndicator: toIndicatorDefinitionOutput(result.Sort.Indicator),
		SortDirection: result.Sort.Direction,
		Total:         result.Total,
		Items:         items,
	}, nil
}

func toIndicatorDefinitionOutput(
	indicator domains.MarketIndicator,
) IndicatorDefinitionOutput {
	return IndicatorDefinitionOutput{
		ID:             indicator.ID,
		Code:           indicator.Code,
		Name:           indicator.Name,
		Domain:         indicator.Domain,
		Description:    indicator.Description,
		DefaultUnit:    indicator.DefaultUnit,
		HigherIsBetter: indicator.HigherIsBetter,
	}
}

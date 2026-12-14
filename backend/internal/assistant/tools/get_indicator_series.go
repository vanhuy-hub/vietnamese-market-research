package tools

import (
	"app/internal/domains"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const maxIndicatorSeriesYearSpan = 50

// IndicatorSeriesReader là capability nhỏ nhất tool cần.
//
// MarketService hiện tại tự động implement interface này.
type IndicatorSeriesReader interface {
	GetIndicatorSeries(
		ctx context.Context,
		areaID int64,
		indicatorCode string,
		fromYear int16,
		toYear int16,
	) (domains.IndicatorSeriesResult, error)
}

type GetIndicatorSeriesTool struct {
	market IndicatorSeriesReader
}

func NewGetIndicatorSeriesTool(
	market IndicatorSeriesReader,
) (*GetIndicatorSeriesTool, error) {
	if market == nil {
		return nil, errors.New(
			"market indicator series service is required",
		)
	}

	return &GetIndicatorSeriesTool{
		market: market,
	}, nil
}

type GetIndicatorSeriesInput struct {
	AreaID int64 `json:"area_id" jsonschema:"gis.admin_areas.id của tỉnh cần tra cứu"`

	IndicatorCode string `json:"indicator_code" jsonschema:"Mã chỉ tiêu kinh tế cần lấy chuỗi thời gian"`

	FromYear int16 `json:"from_year" jsonschema:"Năm bắt đầu của chuỗi thời gian"`

	ToYear int16 `json:"to_year" jsonschema:"Năm kết thúc của chuỗi thời gian"`
}

type IndicatorSeriesPointOutput struct {
	Year  int16   `json:"year"`
	Value float64 `json:"value"`

	Source IndicatorSourceReference `json:"source"`
}

// Một chỉ tiêu có thể có nhiều series do extra_dimensions.
//
// Ví dụ:
//
//   - population, gender=total
//   - population, gender=male
//   - population, gender=female
//
// Không được tự gộp các series này vì chúng có ý nghĩa khác nhau.
type IndicatorSeriesGroupOutput struct {
	Unit string `json:"unit"`

	Dimensions json.RawMessage `json:"dimensions,omitempty"`

	Points []IndicatorSeriesPointOutput `json:"points"`
}

type IndicatorDefinitionOutput struct {
	ID          int64  `json:"id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Domain      string `json:"domain"`
	Description string `json:"description"`
	DefaultUnit string `json:"default_unit"`

	HigherIsBetter *bool `json:"higher_is_better,omitempty"`
}

type GetIndicatorSeriesOutput struct {
	Area MarketAreaReference `json:"area"`

	Indicator IndicatorDefinitionOutput `json:"indicator"`

	FromYear int16 `json:"from_year"`
	ToYear   int16 `json:"to_year"`

	HasData bool `json:"has_data"`

	Series []IndicatorSeriesGroupOutput `json:"series"`
}

func (tool *GetIndicatorSeriesTool) Execute(
	ctx context.Context,
	input GetIndicatorSeriesInput,
) (GetIndicatorSeriesOutput, error) {
	indicatorCode := strings.ToLower(
		strings.TrimSpace(input.IndicatorCode),
	)

	if indicatorCode == "" {
		return GetIndicatorSeriesOutput{},
			errors.New("indicator_code is required")
	}

	if input.FromYear > input.ToYear {
		return GetIndicatorSeriesOutput{},
			errors.New(
				"from_year must be less than or equal to to_year",
			)
	}

	yearSpan :=
		int(input.ToYear) -
			int(input.FromYear) +
			1

	if yearSpan > maxIndicatorSeriesYearSpan {
		return GetIndicatorSeriesOutput{},
			fmt.Errorf(
				"year range cannot exceed %d years",
				maxIndicatorSeriesYearSpan,
			)
	}

	result, err := tool.market.GetIndicatorSeries(
		ctx,
		input.AreaID,
		indicatorCode,
		input.FromYear,
		input.ToYear,
	)
	if err != nil {
		return GetIndicatorSeriesOutput{},
			fmt.Errorf(
				"get indicator %q series for area %d: %w",
				indicatorCode,
				input.AreaID,
				err,
			)
	}

	series := make(
		[]IndicatorSeriesGroupOutput,
		0,
		len(result.Series),
	)

	for _, group := range result.Series {
		points := make(
			[]IndicatorSeriesPointOutput,
			0,
			len(group.Points),
		)

		for _, point := range group.Points {
			points = append(
				points,
				IndicatorSeriesPointOutput{
					Year:  point.Year,
					Value: point.Value,
					Source: toIndicatorSourceReference(
						point.Source,
					),
				},
			)
		}

		series = append(
			series,
			IndicatorSeriesGroupOutput{
				Unit:       group.Unit,
				Dimensions: group.Dimensions,
				Points:     points,
			},
		)
	}

	if series == nil {
		series = make(
			[]IndicatorSeriesGroupOutput,
			0,
		)
	}

	return GetIndicatorSeriesOutput{
		Area: toMarketAreaReference(
			result.Area,
		),

		Indicator: IndicatorDefinitionOutput{
			ID:          result.Indicator.ID,
			Code:        result.Indicator.Code,
			Name:        result.Indicator.Name,
			Domain:      result.Indicator.Domain,
			Description: result.Indicator.Description,
			DefaultUnit: result.Indicator.DefaultUnit,

			HigherIsBetter: result.Indicator.HigherIsBetter,
		},

		FromYear: result.FromYear,
		ToYear:   result.ToYear,

		HasData: len(series) > 0,
		Series:  series,
	}, nil
}

package tools

import (
	"app/internal/domains"
	"context"
	"errors"
	"fmt"
	"strings"
)

type AvailableIndicatorsReader interface {
	ListAvailableIndicators(
		ctx context.Context,
		areaID int64,
		domain string,
	) (domains.AvailableIndicatorsResult, error)
}

type ListAvailableIndicatorsTool struct {
	market AvailableIndicatorsReader
}

func NewListAvailableIndicatorsTool(
	market AvailableIndicatorsReader,
) (*ListAvailableIndicatorsTool, error) {
	if market == nil {
		return nil, errors.New(
			"available indicators service is required",
		)
	}

	return &ListAvailableIndicatorsTool{
		market: market,
	}, nil
}

type ListAvailableIndicatorsInput struct {
	AreaID int64 `json:"area_id" jsonschema:"gis.admin_areas.id của tỉnh cần tra cứu"`

	Domain string `json:"domain,omitempty" jsonschema:"Nhóm chỉ tiêu như population, economy, tourism; bỏ trống để lấy tất cả"`
}

type ListAvailableIndicatorsOutput struct {
	Area       MarketAreaReference        `json:"area"`
	Domain     string                     `json:"domain,omitempty"`
	Indicators []IndicatorDefinitionOutput `json:"indicators"`
}

func (tool *ListAvailableIndicatorsTool) Execute(
	ctx context.Context,
	input ListAvailableIndicatorsInput,
) (ListAvailableIndicatorsOutput, error) {
	domain := strings.TrimSpace(input.Domain)

	result, err := tool.market.ListAvailableIndicators(
		ctx,
		input.AreaID,
		domain,
	)
	if err != nil {
		return ListAvailableIndicatorsOutput{}, fmt.Errorf(
			"list available indicators for area %d: %w",
			input.AreaID,
			err,
		)
	}

	indicators := make(
		[]IndicatorDefinitionOutput,
		0,
		len(result.Indicators),
	)

	for _, indicator := range result.Indicators {
		indicators = append(
			indicators,
			IndicatorDefinitionOutput{
				ID:             indicator.ID,
				Code:           indicator.Code,
				Name:           indicator.Name,
				Domain:         indicator.Domain,
				Description:    indicator.Description,
				DefaultUnit:    indicator.DefaultUnit,
				HigherIsBetter: indicator.HigherIsBetter,
			},
		)
	}

	return ListAvailableIndicatorsOutput{
		Area:       toMarketAreaReference(result.Area),
		Domain:     result.Domain,
		Indicators: indicators,
	}, nil
}
package tools

import (
	"app/internal/domains"
	"context"
	"errors"
	"fmt"
)

type AvailableYearsReader interface {
	ListAvailableYears(
		ctx context.Context,
		areaID int64,
	) (domains.AvailableYearsResult, error)
}

type ListAvailableYearsTool struct {
	market AvailableYearsReader
}

func NewListAvailableYearsTool(
	market AvailableYearsReader,
) (*ListAvailableYearsTool, error) {
	if market == nil {
		return nil, errors.New(
			"available years service is required",
		)
	}

	return &ListAvailableYearsTool{
		market: market,
	}, nil
}

type ListAvailableYearsInput struct {
	AreaID int64 `json:"area_id" jsonschema:"gis.admin_areas.id của tỉnh cần tra cứu"`
}

type ListAvailableYearsOutput struct {
	Area       MarketAreaReference `json:"area"`
	Years      []int16             `json:"years"`
	LatestYear *int16              `json:"latest_year,omitempty"`
}

func (tool *ListAvailableYearsTool) Execute(
	ctx context.Context,
	input ListAvailableYearsInput,
) (ListAvailableYearsOutput, error) {
	result, err := tool.market.ListAvailableYears(
		ctx,
		input.AreaID,
	)
	if err != nil {
		return ListAvailableYearsOutput{}, fmt.Errorf(
			"list available years for area %d: %w",
			input.AreaID,
			err,
		)
	}

	years := result.Years
	if years == nil {
		years = make([]int16, 0)
	}

	var latestYear *int16

	for _, year := range years {
		if latestYear == nil || year > *latestYear {
			value := year
			latestYear = &value
		}
	}

	return ListAvailableYearsOutput{
		Area:       toMarketAreaReference(result.Area),
		Years:      years,
		LatestYear: latestYear,
	}, nil
}

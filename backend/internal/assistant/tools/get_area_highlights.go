package tools

import (
	"app/internal/domains"
	"context"
	"errors"
	"fmt"
)

type AreaHighlightsReader interface {
	GetAreaHighlights(
		ctx context.Context,
		areaID int64,
		year int16,
	) (domains.MarketHighlightsResult, error)
}

type GetAreaHighlightsTool struct {
	market AreaHighlightsReader
}

func NewGetAreaHighlightsTool(
	market AreaHighlightsReader,
) (*GetAreaHighlightsTool, error) {
	if market == nil {
		return nil, errors.New(
			"area highlights service is required",
		)
	}

	return &GetAreaHighlightsTool{market: market}, nil
}

type GetAreaHighlightsInput struct {
	AreaID int64 `json:"area_id"`
	Year   int16 `json:"year"`
}

type AreaHighlightOutput struct {
	Indicator IndicatorDefinitionOutput `json:"indicator"`

	Value float64 `json:"value"`
	Unit  string  `json:"unit"`

	Direction         string  `json:"direction"`
	Rank              int64   `json:"rank"`
	ComparedAreaCount int64   `json:"compared_area_count"`
	Percentile        float64 `json:"percentile"`

	Assessment string `json:"assessment"`
	Summary    string `json:"summary"`

	Source IndicatorSourceReference `json:"source"`
}

type GetAreaHighlightsOutput struct {
	Area       MarketAreaReference   `json:"area"`
	Year       int16                 `json:"year"`
	Highlights []AreaHighlightOutput `json:"highlights"`
}

func (tool *GetAreaHighlightsTool) Execute(
	ctx context.Context,
	input GetAreaHighlightsInput,
) (GetAreaHighlightsOutput, error) {
	result, err := tool.market.GetAreaHighlights(
		ctx,
		input.AreaID,
		input.Year,
	)
	if err != nil {
		return GetAreaHighlightsOutput{}, fmt.Errorf(
			"get highlights for area %d: %w",
			input.AreaID,
			err,
		)
	}

	highlights := make(
		[]AreaHighlightOutput,
		0,
		len(result.Highlights),
	)

	for _, highlight := range result.Highlights {
		highlights = append(highlights, AreaHighlightOutput{
			Indicator: toIndicatorDefinitionOutput(
				highlight.Indicator,
			),
			Value:             highlight.Value,
			Unit:              highlight.Unit,
			Direction:         highlight.Direction,
			Rank:              highlight.Rank,
			ComparedAreaCount: highlight.ComparedAreaCount,
			Percentile:        highlight.Percentile,
			Assessment:        highlight.Assessment,
			Summary:           highlight.Summary,
			Source: toIndicatorSourceReference(
				highlight.Source,
			),
		})
	}

	return GetAreaHighlightsOutput{
		Area:       toMarketAreaReference(result.Area),
		Year:       result.Year,
		Highlights: highlights,
	}, nil
}

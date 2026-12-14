package tools

import (
	"app/internal/domains"
	"context"
	"errors"
	"fmt"
	"strings"
)

type IndicatorDefinitionReader interface {
	GetIndicatorDefinition(
		ctx context.Context,
		indicatorCode string,
	) (domains.IndicatorDefinition, error)
}

type GetIndicatorDefinitionTool struct {
	market IndicatorDefinitionReader
}

func NewGetIndicatorDefinitionTool(
	market IndicatorDefinitionReader,
) (*GetIndicatorDefinitionTool, error) {
	if market == nil {
		return nil, errors.New(
			"indicator definition service is required",
		)
	}

	return &GetIndicatorDefinitionTool{
		market: market,
	}, nil
}

type GetIndicatorDefinitionInput struct {
	IndicatorCode string `json:"indicator_code" jsonschema:"Mã chỉ tiêu cần tra cứu"`
}

type IndicatorSourceDefinitionOutput struct {
	Code           string `json:"code"`
	Name           string `json:"name"`
	Publisher      string `json:"publisher"`
	BaseURL        string `json:"base_url,omitempty"`
	DatasetID      int64  `json:"dataset_id"`
	DatasetTitle   string `json:"dataset_title"`
	SourceDatabase string `json:"source_database"`
	SourceTable    string `json:"source_table"`
}

type IndicatorAggregationOutput struct {
	Method                   string  `json:"method"`
	NumeratorIndicatorCode   string  `json:"numerator_indicator_code,omitempty"`
	DenominatorIndicatorCode string  `json:"denominator_indicator_code,omitempty"`
	Multiplier               float64 `json:"multiplier"`
	RuleVersion              int32   `json:"rule_version"`
	MethodologyURL           string  `json:"methodology_url,omitempty"`
	UnsupportedReason        string  `json:"unsupported_reason,omitempty"`
}

type GetIndicatorDefinitionOutput struct {
	Indicator   IndicatorDefinitionOutput         `json:"indicator"`
	Sources     []IndicatorSourceDefinitionOutput `json:"sources"`
	Aggregation *IndicatorAggregationOutput       `json:"aggregation,omitempty"`
}

func (tool *GetIndicatorDefinitionTool) Execute(
	ctx context.Context,
	input GetIndicatorDefinitionInput,
) (GetIndicatorDefinitionOutput, error) {
	code := strings.ToLower(
		strings.TrimSpace(input.IndicatorCode),
	)

	if code == "" {
		return GetIndicatorDefinitionOutput{},
			errors.New("indicator_code is required")
	}

	result, err := tool.market.GetIndicatorDefinition(
		ctx,
		code,
	)
	if err != nil {
		return GetIndicatorDefinitionOutput{}, fmt.Errorf(
			"get indicator definition %q: %w",
			code,
			err,
		)
	}

	sources := make(
		[]IndicatorSourceDefinitionOutput,
		0,
		len(result.Sources),
	)

	for _, source := range result.Sources {
		sources = append(
			sources,
			IndicatorSourceDefinitionOutput{
				Code:           source.Code,
				Name:           source.Name,
				Publisher:      source.Publisher,
				BaseURL:        source.BaseURL,
				DatasetID:      source.DatasetID,
				DatasetTitle:   source.DatasetTitle,
				SourceDatabase: source.SourceDatabase,
				SourceTable:    source.SourceTable,
			},
		)
	}

	var aggregation *IndicatorAggregationOutput

	if result.Aggregation != nil {
		aggregation = &IndicatorAggregationOutput{
			Method: result.Aggregation.Method,

			NumeratorIndicatorCode: result.Aggregation.NumeratorIndicatorCode,

			DenominatorIndicatorCode: result.Aggregation.DenominatorIndicatorCode,

			Multiplier:        result.Aggregation.Multiplier,
			RuleVersion:       result.Aggregation.RuleVersion,
			MethodologyURL:    result.Aggregation.MethodologyURL,
			UnsupportedReason: result.Aggregation.UnsupportedReason,
		}
	}

	return GetIndicatorDefinitionOutput{
		Indicator: IndicatorDefinitionOutput{
			ID:             result.Indicator.ID,
			Code:           result.Indicator.Code,
			Name:           result.Indicator.Name,
			Domain:         result.Indicator.Domain,
			Description:    result.Indicator.Description,
			DefaultUnit:    result.Indicator.DefaultUnit,
			HigherIsBetter: result.Indicator.HigherIsBetter,
		},
		Sources:     sources,
		Aggregation: aggregation,
	}, nil
}

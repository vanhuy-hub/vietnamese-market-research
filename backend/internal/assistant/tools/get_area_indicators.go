package tools

import (
	"app/internal/domains"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const maxRequestedIndicatorCodes = 50

// AreaIndicatorReader là capability nhỏ nhất tool cần.
//
// MarketService hiện tại đã có method cùng chữ ký nên tự động
// implement interface này.
type AreaIndicatorReader interface {
	GetAreaIndicators(
		ctx context.Context,
		areaID int64,
		year int16,
	) (domains.AreaIndicatorOverview, error)
}

type GetAreaIndicatorsTool struct {
	market AreaIndicatorReader
}

func NewGetAreaIndicatorsTool(
	market AreaIndicatorReader,
) (*GetAreaIndicatorsTool, error) {
	if market == nil {
		return nil, errors.New(
			"market indicator service is required",
		)
	}

	return &GetAreaIndicatorsTool{
		market: market,
	}, nil
}

// GetAreaIndicatorsInput là tham số chatbot hoặc MCP truyền vào.
//
// IndicatorCodes là tùy chọn:
//
//   - bỏ trống: trả tất cả chỉ tiêu hiện có;
//   - có giá trị: chỉ trả các mã được yêu cầu.
type GetAreaIndicatorsInput struct {
	AreaID int64 `json:"area_id" jsonschema:"gis.admin_areas.id của tỉnh cần tra cứu"`

	Year int16 `json:"year" jsonschema:"Năm dữ liệu cần tra cứu"`

	IndicatorCodes []string `json:"indicator_codes,omitempty" jsonschema:"Danh sách mã chỉ tiêu cần lấy; bỏ trống để lấy tất cả"`
}

type MarketAreaReference struct {
	ParentName string `json:"parent_name,omitempty"`
	ID         int64  `json:"id"`
	Code       string `json:"code"`
	Name       string `json:"name"`
	FullName   string `json:"full_name"`
	AdminLevel int16  `json:"admin_level"`
	AdminType  string `json:"admin_type"`

	BoundarySetID int64  `json:"boundary_set_id"`
	BoundaryCode  string `json:"boundary_code"`
	BoundaryName  string `json:"boundary_name"`
}

// IndicatorSourceReference mô tả nguồn gốc của một giá trị.
//
// Đây là phần quan trọng để chatbot có thể nói:
//
// “Theo nguồn X, dữ liệu Y...”
//
// thay vì chỉ trả một con số không có nguồn.
type IndicatorSourceReference struct {
	DatasetID *int64 `json:"dataset_id,omitempty"`

	Name     string `json:"name"`
	Database string `json:"database"`
	Table    string `json:"table"`

	DataOrigin        string `json:"data_origin"`
	CrosswalkCode     string `json:"crosswalk_code"`
	AggregationMethod string `json:"aggregation_method"`

	RuleVersion *int32 `json:"rule_version,omitempty"`

	SourceAreaCount *int32 `json:"source_area_count,omitempty"`

	ExpectedSourceAreaCount *int32 `json:"expected_source_area_count,omitempty"`
}

type AreaIndicatorObservation struct {
	IndicatorID   int64  `json:"indicator_id"`
	IndicatorCode string `json:"indicator_code"`
	IndicatorName string `json:"indicator_name"`

	Domain      string `json:"domain"`
	Description string `json:"description"`

	Year  int16   `json:"year"`
	Value float64 `json:"value"`
	Unit  string  `json:"unit"`

	// Dimensions phân biệt các lát dữ liệu như giới tính,
	// khu vực thành thị/nông thôn hoặc nhóm tuổi.
	Dimensions json.RawMessage `json:"dimensions,omitempty"`

	PreviousValue  *float64 `json:"previous_value,omitempty"`
	AbsoluteChange *float64 `json:"absolute_change,omitempty"`
	PercentChange  *float64 `json:"percent_change,omitempty"`

	Source IndicatorSourceReference `json:"source"`

	PreviousSource *IndicatorSourceReference `json:"previous_source,omitempty"`
}

type GetAreaIndicatorsOutput struct {
	Area MarketAreaReference `json:"area"`
	Year int16               `json:"year"`

	Observations []AreaIndicatorObservation `json:"observations"`

	// Tool không coi thiếu một chỉ tiêu là lỗi toàn request.
	// Nó trả lại danh sách mã không có dữ liệu để chatbot
	// không tự suy đoán giá trị.
	MissingIndicatorCodes []string `json:"missing_indicator_codes,omitempty"`
}

func (tool *GetAreaIndicatorsTool) Execute(
	ctx context.Context,
	input GetAreaIndicatorsInput,
) (GetAreaIndicatorsOutput, error) {
	requestedCodes, requestOrder, err :=
		normalizeIndicatorCodes(input.IndicatorCodes)

	if err != nil {
		return GetAreaIndicatorsOutput{}, err
	}

	result, err := tool.market.GetAreaIndicators(
		ctx,
		input.AreaID,
		input.Year,
	)
	if err != nil {
		return GetAreaIndicatorsOutput{},
			fmt.Errorf(
				"get indicators for area %d in year %d: %w",
				input.AreaID,
				input.Year,
				err,
			)
	}

	observations := make(
		[]AreaIndicatorObservation,
		0,
		len(result.Indicators),
	)

	foundCodes := make(
		map[string]struct{},
		len(result.Indicators),
	)

	for _, indicator := range result.Indicators {
		normalizedCode := strings.ToLower(
			strings.TrimSpace(
				indicator.IndicatorCode,
			),
		)

		// Nếu người dùng chỉ định indicator_codes,
		// bỏ qua các chỉ tiêu không nằm trong yêu cầu.
		if len(requestedCodes) > 0 {
			if _, wanted := requestedCodes[normalizedCode]; !wanted {
				continue
			}
		}

		foundCodes[normalizedCode] = struct{}{}

		var previousSource *IndicatorSourceReference

		if indicator.PreviousSource != nil {
			value := toIndicatorSourceReference(
				*indicator.PreviousSource,
			)

			previousSource = &value
		}

		observations = append(
			observations,
			AreaIndicatorObservation{
				IndicatorID:   indicator.IndicatorID,
				IndicatorCode: indicator.IndicatorCode,
				IndicatorName: indicator.IndicatorName,
				Domain:        indicator.Domain,
				Description:   indicator.Description,
				Year:          indicator.PeriodYear,
				Value:         indicator.Value,
				Unit:          indicator.Unit,
				Dimensions:    indicator.ExtraDimensions,

				PreviousValue:  indicator.PreviousValue,
				AbsoluteChange: indicator.AbsoluteChange,
				PercentChange:  indicator.PercentChange,

				Source: toIndicatorSourceReference(
					indicator.Source,
				),

				PreviousSource: previousSource,
			},
		)
	}

	missingCodes := make([]string, 0)

	for _, code := range requestOrder {
		if _, found := foundCodes[code]; !found {
			missingCodes = append(
				missingCodes,
				code,
			)
		}
	}

	if observations == nil {
		observations = make(
			[]AreaIndicatorObservation,
			0,
		)
	}

	return GetAreaIndicatorsOutput{
		Area: toMarketAreaReference(result.Area),
		Year: result.Year,

		Observations: observations,

		MissingIndicatorCodes: missingCodes,
	}, nil
}

func normalizeIndicatorCodes(
	values []string,
) (
	map[string]struct{},
	[]string,
	error,
) {
	if len(values) > maxRequestedIndicatorCodes {
		return nil, nil, fmt.Errorf(
			"indicator_codes cannot contain more than %d values",
			maxRequestedIndicatorCodes,
		)
	}

	unique := make(
		map[string]struct{},
		len(values),
	)

	order := make(
		[]string,
		0,
		len(values),
	)

	for _, value := range values {
		code := strings.ToLower(
			strings.TrimSpace(value),
		)

		if code == "" {
			continue
		}

		if _, exists := unique[code]; exists {
			continue
		}

		unique[code] = struct{}{}
		order = append(order, code)
	}

	return unique, order, nil
}

func toMarketAreaReference(
	area domains.MarketArea,
) MarketAreaReference {
	return MarketAreaReference{
		ID:         area.ID,
		Code:       area.Code,
		Name:       area.Name,
		FullName:   area.FullName,
		AdminLevel: area.AdminLevel,
		AdminType:  area.AdminType,

		BoundarySetID: area.BoundarySetID,
		BoundaryCode:  area.BoundaryCode,
		BoundaryName:  area.BoundaryName,
	}
}

func toIndicatorSourceReference(
	source domains.IndicatorSource,
) IndicatorSourceReference {
	return IndicatorSourceReference{
		DatasetID: source.DatasetID,

		Name:     source.Name,
		Database: source.Database,
		Table:    source.Table,

		DataOrigin:        source.DataOrigin,
		CrosswalkCode:     source.CrosswalkCode,
		AggregationMethod: source.AggregationMethod,

		RuleVersion: source.RuleVersion,

		SourceAreaCount: source.SourceAreaCount,

		ExpectedSourceAreaCount: source.ExpectedSourceAreaCount,
	}
}

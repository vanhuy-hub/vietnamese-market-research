package tools

import (
	"app/internal/domains"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
)

const screenSnapshotBoundary = "vn_admin_2025_34"

type ScreenSnapshotMetric struct {
	Name string `json:"name"`
	Unit string `json:"unit"`
}

type ScreenSnapshotRow struct {
	AreaID int64              `json:"area_id"`
	Code   string             `json:"code"`
	Name   string             `json:"name"`
	Values map[string]float64 `json:"values"`
}

type WardSnapshotScreen struct {
	PeriodKey      string                          `json:"period_key"`
	PeriodLabel    string                          `json:"period_label"`
	Source         string                          `json:"source"`
	ParentAreaID   int64                           `json:"parent_area_id"`
	TotalWards     int                             `json:"total_wards"`
	EvaluatedWards int                             `json:"evaluated_wards"`
	MissingWards   int                             `json:"missing_wards"`
	MatchedWards   int                             `json:"matched_wards"`
	Criteria       []ScreenAreaCriterionInput      `json:"criteria"`
	Metrics        map[string]ScreenSnapshotMetric `json:"metrics"`
	SortCode       string                          `json:"sort_code"`
	SortDirection  string                          `json:"sort_direction"`
	Rows           []ScreenSnapshotRow             `json:"rows"`
}

type wardScreenMetric struct {
	Key         string   `json:"metric_key"`
	Name        string   `json:"metric_name"`
	Unit        string   `json:"unit"`
	PeriodKey   string   `json:"period_key"`
	PeriodLabel string   `json:"period_label"`
	Source      string   `json:"source_name"`
	Value       *float64 `json:"value"`
}

func isWardScreenMetric(code string) bool {
	switch code {
	case "danang_map_ward_population",
		"danang_map_ward_population_density":
		return true
	default:
		return false
	}
}

func usesWardSnapshot(
	criteria []domains.ScreeningCriterionInput,
	sortCode string,
) bool {
	if isWardScreenMetric(sortCode) {
		return true
	}
	for _, c := range criteria {
		if isWardScreenMetric(c.IndicatorCode) {
			return true
		}
	}
	return false
}

func matchesScreenThreshold(value float64, operator string, threshold float64) bool {
	switch operator {
	case "gt":
		return value > threshold
	case "gte":
		return value >= threshold
	case "lt":
		return value < threshold
	case "lte":
		return value <= threshold
	case "eq":
		return value == threshold
	default:
		return false
	}
}

func (tool *ScreenAreasTool) screenWardSnapshot(
	ctx context.Context,
	in ScreenAreasInput,
	criteria []domains.ScreeningCriterionInput,
	sortCode string,
) (ScreenAreasOutput, error) {
	fail := func(message string) (ScreenAreasOutput, error) {
		return ScreenAreasOutput{}, errors.New(message)
	}

	// 1. Kiểm soát phạm vi và thời gian.
	if in.Year != 0 {
		return fail("snapshot has no statistical year")
	}
	if in.AdminLevel != 3 || in.ParentAreaID <= 0 {
		return fail("admin_level=3 and parent_area_id are required")
	}
	if b := strings.TrimSpace(in.BoundaryCode); b != "" &&
		b != screenSnapshotBoundary {
		return fail("unsupported snapshot boundary")
	}
	if tool.ListWards == nil {
		return fail("ward snapshot reader is not configured")
	}
	if len(criteria) < 1 || len(criteria) > 10 {
		return fail("criteria must have 1 to 10 entries")
	}

	direction := strings.ToLower(strings.TrimSpace(in.SortDirection))
	if direction == "" {
		direction = "desc"
	}
	if direction != "asc" && direction != "desc" {
		return fail("sort_direction must be asc or desc")
	}

	limit, offset := int(in.Limit), int(in.Offset)
	if limit == 0 {
		limit = 10
	}
	if limit < 1 || limit > 30 || offset < 0 {
		return fail("invalid pagination: limit 1-30, offset >= 0")
	}

	result := WardSnapshotScreen{
		ParentAreaID:  in.ParentAreaID,
		Metrics:       make(map[string]ScreenSnapshotMetric),
		Criteria:      make([]ScreenAreaCriterionInput, 0, len(criteria)),
		SortCode:      sortCode,
		SortDirection: direction,
		Rows:          []ScreenSnapshotRow{},
	}

	// 2. Tạo tập chỉ tiêu cần lấy.
	// Bao gồm cả chỉ tiêu sort dù nó không nằm trong criteria.
	required := make(map[string]bool)
	for _, c := range criteria {
		if !isWardScreenMetric(c.IndicatorCode) {
			return fail("cannot mix annual and snapshot indicators")
		}

		switch c.Operator {
		case "gt", "gte", "lt", "lte", "eq":
		default:
			return fail("unsupported screening operator")
		}

		if math.IsNaN(c.Threshold) || math.IsInf(c.Threshold, 0) {
			return fail("threshold must be finite")
		}

		required[c.IndicatorCode] = true
		result.Criteria = append(result.Criteria, ScreenAreaCriterionInput{
			IndicatorCode: c.IndicatorCode,
			Operator:      c.Operator,
			Threshold:     c.Threshold,
		})
	}

	if !isWardScreenMetric(sortCode) {
		return fail("sort indicator must be a snapshot indicator")
	}
	required[sortCode] = true

	// 3. Đọc toàn bộ xã/phường Đà Nẵng.
	wards, err := tool.ListWards(ctx, screenSnapshotBoundary, "48")
	if err != nil {
		return ScreenAreasOutput{}, fmt.Errorf("list wards: %w", err)
	}
	if len(wards) == 0 {
		return fail("ward scope unavailable")
	}

	result.TotalWards = len(wards)

	for _, ward := range wards {
		if err := ctx.Err(); err != nil {
			return ScreenAreasOutput{}, err
		}

		// Kiểm tra ID tỉnh thật, không tin ID Gemini tự sinh.
		if ward.ParentID != in.ParentAreaID ||
			ward.ParentCode != "48" || ward.AdminLevel != 3 {
			return fail("parent_area_id must resolve to current Da Nang")
		}

		var metrics []wardScreenMetric
		if len(ward.ComparisonMetrics) != 0 {
			if err := json.Unmarshal(ward.ComparisonMetrics, &metrics); err != nil {
				return ScreenAreasOutput{}, fmt.Errorf("decode ward metrics: %w", err)
			}
		}

		values := make(map[string]float64)
		seen := make(map[string]bool)

		for _, m := range metrics {
			if !strings.HasPrefix(m.Key, "snapshot:") {
				continue
			}
			code := strings.TrimPrefix(m.Key, "snapshot:")
			if !required[code] {
				continue
			}
			if seen[code] {
				return fail("duplicate snapshot metric")
			}
			seen[code] = true

			if m.Value == nil {
				continue
			}
			if math.IsNaN(*m.Value) || math.IsInf(*m.Value, 0) {
				return fail("invalid snapshot value")
			}

			if !strings.HasPrefix(m.PeriodKey, "snapshot:") ||
				m.PeriodLabel == "" || m.Source == "" ||
				m.Unit == "" || m.Name == "" {
				return fail("incomplete snapshot metadata")
			}

			// Tất cả số liệu phải thuộc cùng lần import.
			if result.PeriodKey == "" {
				result.PeriodKey = m.PeriodKey
				result.PeriodLabel = m.PeriodLabel
				result.Source = m.Source
			} else if result.PeriodKey != m.PeriodKey ||
				result.PeriodLabel != m.PeriodLabel ||
				result.Source != m.Source {
				return fail("incompatible snapshot periods or sources")
			}

			meta := ScreenSnapshotMetric{Name: m.Name, Unit: m.Unit}
			if old, ok := result.Metrics[code]; ok && old != meta {
				return fail("incompatible indicator metadata")
			}
			result.Metrics[code] = meta
			values[code] = *m.Value
		}

		// Thiếu một chỉ tiêu thì không thể đánh giá đầy đủ.
		// Tuyệt đối không thay NULL bằng 0.
		if len(values) != len(required) {
			result.MissingWards++
			continue
		}

		result.EvaluatedWards++

		// 4. Mỗi xã/phường phải thỏa TẤT CẢ các điều kiện.
		matched := true
		for _, c := range criteria {
			if !matchesScreenThreshold(
				values[c.IndicatorCode], c.Operator, c.Threshold,
			) {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}

		name := ward.FullName
		if name == "" {
			name = ward.Name
		}
		result.Rows = append(result.Rows, ScreenSnapshotRow{
			AreaID: ward.ID,
			Code:   ward.Code,
			Name:   name,
			Values: values,
		})
	}

	// 5. Sắp xếp tập đã lọc.
	sort.Slice(result.Rows, func(i, j int) bool {
		a, b := result.Rows[i], result.Rows[j]
		av, bv := a.Values[sortCode], b.Values[sortCode]
		if av == bv {
			return a.Code < b.Code
		}
		if direction == "asc" {
			return av < bv
		}
		return av > bv
	})

	// 6. Ghi tổng trước khi phân trang.
	result.MatchedWards = len(result.Rows)
	if offset >= len(result.Rows) {
		result.Rows = result.Rows[:0]
	} else {
		end := offset + limit
		if end > len(result.Rows) {
			end = len(result.Rows)
		}
		result.Rows = result.Rows[offset:end]
	}

	return ScreenAreasOutput{
		Boundary: MarketBoundaryOutput{
			Code: screenSnapshotBoundary,
			Name: "Địa giới 34 tỉnh/thành",
		},
		SortDirection: direction,
		Total:         int64(result.MatchedWards),
		Items:         []ScreenAreaItemOutput{},
		Snapshot:      &result,
	}, nil
}

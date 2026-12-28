package mcpquery

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	"app/internal/assistant/tools"
	dbgen "app/internal/platform/database/sqlc"
)

type IndicatorQuery struct {
	Operation    string   `json:"operation" jsonschema:"lookup, compare, series hoặc rank"`
	Indicators   []string `json:"indicators" jsonschema:"Mã chỉ tiêu thật từ catalog; tối đa 6; rank nhận 1 mã"`
	Areas        []string `json:"areas,omitempty" jsonschema:"Tên địa bàn chính xác; lookup nhận 1, compare nhận 2 đến 4, series nhận tối đa 4, rank toàn bộ tỉnh bỏ trống"`
	WardType string `json:"ward_type,omitempty" jsonschema:"Chỉ dùng rank: all, ward (phường), commune (xã), township, special_zone; cần rank_parent Đà Nẵng"`
	RankTarget string `json:"rank_target,omitempty" jsonschema:"Chỉ dùng rank: tên chính xác xã/phường để lấy hạng trong toàn phạm vi đã chọn, không phải top N"`
	AllowMixedPeriods bool `json:"allow_mixed_periods,omitempty" jsonschema:"lookup/compare: true nếu yêu cầu nhiều chỉ tiêu bản chụp và annual, giữ riêng kỳ từng chỉ tiêu"`
	RankParent   string   `json:"rank_parent,omitempty" jsonschema:"Chỉ dùng cho rank. Tên đầy đủ của tỉnh/thành có các xã/phường cần xếp hạng, ví dụ Thành phố Đà Nẵng. Bỏ trống để xếp hạng cấp tỉnh toàn quốc."`
	BoundaryCode string   `json:"boundary_code,omitempty" jsonschema:"Bộ địa giới khác với năm thống kê; nếu bỏ trống dùng bộ active"`
	Year         int16    `json:"year,omitempty" jsonschema:"Năm quan sát. Bỏ trống thì dùng năm chung mới nhất cho lookup/compare hoặc năm mới nhất có dữ liệu cấp tỉnh cho rank"`
	FromYear     int16    `json:"from_year,omitempty" jsonschema:"Chỉ dùng cho series"`
	ToYear       int16    `json:"to_year,omitempty" jsonschema:"Chỉ dùng cho series; tối đa 20 năm"`
	Order        string   `json:"order,omitempty" jsonschema:"Chỉ dùng cho rank: asc hoặc desc"`
	Limit        int32    `json:"limit,omitempty" jsonschema:"Chỉ dùng cho rank: 1–20, mặc định 10"`
}

type SeriesItem struct {
	tools.GetIndicatorSeriesOutput
	MissingYears []int16 `json:"missing_years,omitempty"`
}

type QueryResult struct {
	Status          string                          `json:"status"`
	Operation       string                          `json:"operation"`
	BoundaryCode    string                          `json:"boundary_code,omitempty"`
	Year            int16                           `json:"year,omitempty"`
	YearSelection   string                          `json:"year_selection,omitempty"`
	Areas           []tools.MarketAreaReference     `json:"areas,omitempty"`
	Indicators      []string                        `json:"indicators,omitempty"`
	Snapshots       []tools.GetAreaIndicatorsOutput `json:"snapshots,omitempty"`
	Series          []SeriesItem                    `json:"series,omitempty"`
	Ranking         *tools.ListAreaRankingsOutput   `json:"ranking,omitempty"`
	Coverage        []Coverage                      `json:"coverage,omitempty"`
	Issues          []Issue                         `json:"issues,omitempty"`
	SnapshotRanking *WardSnapshotRanking            `json:"snapshot_ranking,omitempty"`
	WardFacts []tools.WardMetricFact `json:"ward_facts,omitempty"`
	WardRankCoverage *tools.WardMetricCoverage `json:"ward_rank_coverage,omitempty"`
}

func (s Service) Query(ctx context.Context, in IndicatorQuery) (QueryResult, error) {
	op := strings.ToLower(strings.TrimSpace(in.Operation))
	boundary := strings.TrimSpace(in.BoundaryCode)
	out := QueryResult{Status: "invalid_request", Operation: op, BoundaryCode: boundary, Year: in.Year}
	in.Order = strings.ToLower(strings.TrimSpace(in.Order))
	in.RankParent = strings.TrimSpace(in.RankParent)
	in.WardType=strings.ToLower(strings.TrimSpace(in.WardType))
	in.RankTarget=strings.TrimSpace(in.RankTarget)
	codes, ok := indicatorCodes(in.Indicators)
	if !ok || len(boundary) > 100 || !validOperation(in, op, len(codes)) {
		out.Issues = []Issue{{Code: "invalid_input", Message: "Dùng lookup (1 địa bàn), compare (2–4 địa bàn), series (khoảng năm tối đa 20 và tối đa 4 cặp địa bàn/chỉ tiêu), hoặc rank (1 mã, xếp hạng cấp tỉnh). Chỉ truyền tham số phù hợp với thao tác."}}
		return out, nil
	}

	defs, err := s.DB.ListMarketIndicatorsByCodes(ctx, codes)
	if err != nil {
		return out, err
	}
	known := map[string]bool{}
	for _, item := range defs {
		known[item.Code] = true
	}
	for _, code := range codes {
		if !known[code] {
			out.Issues = append(out.Issues, Issue{Code: "unknown_indicator", Indicator: code, Message: "Mã không có trong catalog hoạt động. Tìm lại bằng search_data_catalog."})
			continue
		}
		out.Indicators = append(out.Indicators, code)
	}
	out.Status = "no_data"
	if len(out.Indicators) == 0 {
		return out, nil
	}

	if op == "rank" {
		return s.rank(ctx, in, out)
	}
	out.Areas, out.Issues = s.resolveAreas(ctx, in.Areas, boundary, out.Issues)
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if len(out.Areas) == 0 {
		return out, nil
	}
	out.BoundaryCode = out.Areas[0].BoundaryCode
	for _, a := range out.Areas[1:] {
		if a.BoundaryCode != out.BoundaryCode || (op == "compare" && a.AdminLevel != out.Areas[0].AdminLevel) {
			out.Status = "invalid_request"
			out.Issues = append(out.Issues, Issue{Code: "incompatible_areas", Message: "So sánh cần cùng cấp địa bàn và cùng bộ địa giới."})
			return out, nil
		}
	}

	if op == "series" {
		return s.series(ctx, in, out)
	}
	if hasWardSnapshot(out.Indicators) || (wardAreas(out.Areas) && in.Year==0 && len(out.Indicators)==1 && out.Indicators[0]=="area") || (wardAreas(out.Areas) && in.AllowMixedPeriods) {
		return s.queryWardFacts(ctx,in,out)
	}
	if in.Year == 0 {
		if len(out.Areas) != len(in.Areas) || len(out.Indicators) != len(codes) {
			out.Issues = append(out.Issues, Issue{Code: "year_not_selected", Message: "Chưa đủ các vế để tự chọn năm chung; xác minh địa bàn/chỉ tiêu hoặc chỉ định năm."})
			return out, nil
		}
		out.Coverage, err = s.coverage(ctx, out.Areas, out.Indicators)
		if err != nil {
			return out, err
		}
		out.Year = latestCommonYear(out.Coverage)
		if out.Year == 0 {
			out.Issues = append(out.Issues, Issue{Code: "no_common_year", Message: "Không có năm chung cho tất cả các cặp địa bàn–chỉ tiêu. Không trộn năm để so sánh."})
			return out, nil
		}
		out.YearSelection = "latest_common_year"
	} else {
		out.YearSelection = "explicit_year"
	}
	return s.snapshot(ctx, out)
}

func indicatorCodes(values []string) ([]string, bool) {
	if len(values) < 1 || len(values) > 6 {
		return nil, false
	}
	seen := map[string]bool{}
	codes := make([]string, 0, len(values))
	for _, v := range values {
		code := strings.ToLower(strings.TrimSpace(v))
		if len(code) == 0 || len(code) > 100 || strings.ContainsFunc(code, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.')
		}) {
			return nil, false
		}
		if !seen[code] {
			seen[code] = true
			codes = append(codes, code)
		}
	}
	return codes, true
}

func validOperation(in IndicatorQuery, op string, count int) bool {
	validYear := func(y int16) bool { return y >= 1800 && y <= 2200 }
	if in.Year != 0 && !validYear(in.Year) {
		return false
	}
	if op != "series" && (in.FromYear != 0 || in.ToYear != 0) {
		return false
	}
	if !tools.ValidWardType(in.WardType) || len(in.RankTarget)>120 || len(in.RankParent)>120 || (op!="lookup" && op!="compare" && in.AllowMixedPeriods) {return false}
	if op != "rank" && (in.Limit != 0 || in.Order != "" || in.RankParent != "" || in.WardType!="" || in.RankTarget!="") {
		return false
	}
	n := len(in.Areas)
	switch op {
	case "lookup":
		return n == 1
	case "compare":
		return n >= 2 && n <= 4
	case "series":
		return n >= 1 && n*count <= 4 && in.Year == 0 && validYear(in.FromYear) && validYear(in.ToYear) &&
			in.ToYear >= in.FromYear && int(in.ToYear)-int(in.FromYear) < 20
	case "rank":
		return n == 0 && count == 1 && in.Limit >= 0 && in.Limit <= 20 &&
			((in.WardType=="" && in.RankTarget=="") || in.RankParent!="") &&
			(in.Order == "" || in.Order == "asc" || in.Order == "desc")
	default:
		return false
	}
}

func latestCommonYear(rows []Coverage) int16 {
	if len(rows) == 0 {
		return 0
	}
	counts := map[int16]int{}
	for _, r := range rows {
		seen := map[int16]bool{}
		for _, y := range r.Years {
			if !seen[y] {
				counts[y]++
				seen[y] = true
			}
		}
	}
	var latest int16
	for y, n := range counts {
		if n == len(rows) && y > latest {
			latest = y
		}
	}
	return latest
}

func (s Service) snapshot(ctx context.Context, out QueryResult) (QueryResult, error) {
	total := 0
	for _, a := range out.Areas {
		row, err := s.Snapshot(ctx, tools.GetAreaIndicatorsInput{AreaID: a.ID, Year: out.Year, IndicatorCodes: out.Indicators})
		if err != nil {
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			out.Issues = append(out.Issues, Issue{Code: "lookup_failed", Area: a.FullName, Year: out.Year, Message: "Truy vấn lỗi, chưa thể kết luận không có dữ liệu."})
			continue
		}
		// Keep each breakdown separate; avoid sending unrelated prior-year fields from the source tool.
		found := map[string]bool{}
		for i := range row.Observations {
			v := &row.Observations[i]
			found[v.IndicatorCode] = true
			v.Description = ""
			v.PreviousValue, v.AbsoluteChange, v.PercentChange = nil, nil, nil
			v.PreviousSource = nil
		}
		for _, code := range out.Indicators {
			if !found[code] {
				out.Issues = append(out.Issues, Issue{Code: "missing_observation", Area: a.FullName, Indicator: code, Year: out.Year, Message: "Không có quan sát cho đúng địa bàn, chỉ tiêu và năm này."})
			}
		}
		if len(row.Observations) > 16 {
			// Preserve at least one row for each requested indicator before retaining extra dimensions.
			sort.SliceStable(row.Observations, func(i, j int) bool {
				return isTotal(row.Observations[i].Dimensions) && !isTotal(row.Observations[j].Dimensions)
			})
			seen := map[string]bool{}
			keep := make([]tools.AreaIndicatorObservation, 0, 16)
			for _, v := range row.Observations {
				if !seen[v.IndicatorCode] {
					keep = append(keep, v)
					seen[v.IndicatorCode] = true
				}
			}
			n := 16 - len(keep)
			for _, v := range row.Observations {
				if !seen[v.IndicatorCode] {
					if n > 0 {
						keep = append(keep, v)
						n--
					}
				} else {
					delete(seen, v.IndicatorCode)
				}
			}
			row.Observations = keep
			out.Issues = append(out.Issues, Issue{Code: "dimensions_truncated", Area: a.FullName, Message: "Có nhiều lát dữ liệu; gọi lại với ít mã hơn nếu cần xem hết."})
		}
		total += len(row.Observations)
		out.Snapshots = append(out.Snapshots, row)
	}
	out.Status = resultStatus(total, len(out.Issues))
	return out, nil
}

func isTotal(raw json.RawMessage) bool {
	if len(raw) == 0 || string(raw) == "null" {
		return true
	}
	var dimensions map[string]json.RawMessage
	return json.Unmarshal(raw, &dimensions) == nil && len(dimensions) == 0
}

func (s Service) series(ctx context.Context, in IndicatorQuery, out QueryResult) (QueryResult, error) {
	total := 0
	for _, a := range out.Areas {
		for _, code := range out.Indicators {
			data, err := s.Series(ctx, tools.GetIndicatorSeriesInput{AreaID: a.ID, IndicatorCode: code, FromYear: in.FromYear, ToYear: in.ToYear})
			if err != nil {
				if ctx.Err() != nil {
					return out, ctx.Err()
				}
				out.Issues = append(out.Issues, Issue{Code: "lookup_failed", Area: a.FullName, Indicator: code, Message: "Chưa đọc được chuỗi. Không xem lỗi truy vấn là thiếu số liệu."})
				continue
			}
			item := SeriesItem{GetIndicatorSeriesOutput: data}
			item.Indicator.Description = ""
			// Report a missing year only if no dimension has a recorded point.
			seen := map[int16]bool{}
			for _, group := range data.Series {
				for _, p := range group.Points {
					seen[p.Year] = true
					total++
				}
			}
			for y := in.FromYear; y <= in.ToYear; y++ {
				if !seen[y] {
					item.MissingYears = append(item.MissingYears, y)
				}
			}
			if len(item.MissingYears) > 0 {
				out.Issues = append(out.Issues, Issue{Code: "series_years_missing", Area: a.FullName, Indicator: code, Message: "Chuỗi thiếu quan sát ở các năm liệt kê trong missing_years."})
			}
			if len(item.Series) > 3 {
				sort.SliceStable(item.Series, func(i, j int) bool { return isTotal(item.Series[i].Dimensions) && !isTotal(item.Series[j].Dimensions) })
				item.Series = item.Series[:3]
				out.Issues = append(out.Issues, Issue{Code: "dimensions_truncated", Area: a.FullName, Indicator: code, Message: "Chỉ gửi 3 lát đầu tiên; không được coi đây là tất cả các lát."})
			}
			out.Series = append(out.Series, item)
		}
	}
	out.Status = resultStatus(total, len(out.Issues))
	return out, nil
}
func (s Service) rank(ctx context.Context, in IndicatorQuery, out QueryResult) (QueryResult, error) {
	code := out.Indicators[0]
	if (in.WardType!="" && in.WardType!="all") || in.RankTarget!="" || (code=="area" && in.RankParent!="" && in.Year==0) {return s.rankWardMetrics(ctx,in,out,code)}
	switch code {
	case "danang_map_ward_population", "danang_map_ward_population_density":
		return s.rankWardSnapshot(ctx, in, out, code)
	}
	level, parentID := int16(1), int64(0)

	if in.RankParent != "" {
		parents, issues := s.resolveAreas(ctx, []string{in.RankParent}, out.BoundaryCode, out.Issues)
		out.Issues = issues
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if len(parents) != 1 {
			out.Status = "invalid_request"
			return out, nil
		}

		parent := parents[0]
		if parent.AdminLevel != 1 || parent.BoundaryCode != "vn_admin_2025_34" {
			out.Status = "invalid_request"
			out.Issues = append(out.Issues, Issue{
				Code:    "unsupported_rank_parent",
				Message: "Chọn một tỉnh/thành thuộc bộ địa giới vn_admin_2025_34 để xếp hạng xã/phường.",
			})
			return out, nil
		}
		level, parentID = 3, parent.ID
		out.BoundaryCode = parent.BoundaryCode
		out.Areas = parents
	}

	if out.Year == 0 {
		rows, err := s.DB.ListAssistantIndicatorCoverage(ctx, dbgen.ListAssistantIndicatorCoverageParams{
			IndicatorCode: code,
			BoundaryCode:  out.BoundaryCode,
			ParentAreaID:  parentID,
			TotalOnly:     true,
		})
		if err != nil {
			return out, err
		}
		for _, row := range rows {
			if row.AdminLevel == level && row.AreaCount > 0 && row.PeriodYear > out.Year {
				out.Year = row.PeriodYear
			}
		}
		if out.Year == 0 {
			out.Issues = append(out.Issues, Issue{
				Code: "no_ranking_year", Indicator: code,
				Message: "Không có năm thống kê phù hợp trong phạm vi này. Dữ liệu bản chụp không được tính là dữ liệu theo năm.",
			})
			return out, nil
		}
		out.YearSelection = "latest_province_year"
		if level == 3 {
			out.YearSelection = "latest_ward_year_in_parent"
		}
	} else {
		out.YearSelection = "explicit_year"
	}

	order, limit := in.Order, in.Limit
	if order == "" {
		order = "desc"
	}
	if limit == 0 {
		limit = 10
	}

	result, err := s.Rank(ctx, tools.ListAreaRankingsInput{
		AdminLevel: level, ParentAreaID: parentID,
		IndicatorCode: code, Year: out.Year, BoundaryCode: out.BoundaryCode,
		Order: order, Limit: limit,
	})
	if err != nil {
		return out, err
	}
	out.BoundaryCode = result.Boundary.Code
	result.Indicator.Description = ""
	out.Ranking = &result
	if len(result.Items) == 0 {
		out.Issues = append(out.Issues, Issue{
			Code: "missing_ranking", Indicator: code, Year: out.Year,
			Message: "Không có dòng xếp hạng ở phạm vi và năm đã chọn.",
		})
	}
	out.Status = resultStatus(len(result.Items), len(out.Issues))
	return out, nil
}

func resultStatus(total, issues int) string {
	if total == 0 {
		return "no_data"
	}
	if issues > 0 {
		return "partial"
	}
	return "ok"
}

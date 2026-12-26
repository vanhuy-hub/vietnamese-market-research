package mcpquery

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
)

const wardSnapshotBoundary = "vn_admin_2025_34"

type WardSnapshotRankItem struct {
	Code  string  `json:"code"`
	Name  string  `json:"name"`
	Rank  int     `json:"rank"`
	Value float64 `json:"value"`
}

type WardSnapshotRanking struct {
	PeriodKey   string                 `json:"period_key"`
	PeriodLabel string                 `json:"period_label"`
	Metric      string                 `json:"metric"`
	Unit        string                 `json:"unit"`
	Source      string                 `json:"source"`
	Order       string                 `json:"order"`
	TotalWards  int                    `json:"total_wards"`
	RankedWards int                    `json:"ranked_wards"`
	Items       []WardSnapshotRankItem `json:"items"`
}

func (s Service) rankWardSnapshot(
	ctx context.Context, in IndicatorQuery, out QueryResult, code string,
) (QueryResult, error) {
	invalid := func(key, message string) (QueryResult, error) {
		out.Status = "invalid_request"
		out.Year = 0
		out.Issues = append(out.Issues, Issue{Code: key, Indicator: code, Message: message})
		return out, nil
	}
	if in.Year != 0 {
		return invalid("snapshot_has_no_statistical_year",
			"Đây là số liệu bản chụp chưa rõ kỳ thống kê. Gọi lại không truyền year.")
	}
	if in.RankParent == "" {
		return invalid("snapshot_parent_required",
			"Cần rank_parent là Thành phố Đà Nẵng.")
	}
	if out.BoundaryCode != "" && out.BoundaryCode != wardSnapshotBoundary {
		return invalid("unsupported_snapshot_boundary",
			"Bản chụp này chỉ có cho bộ địa giới vn_admin_2025_34.")
	}

	// Bản chụp gắn với một bộ địa giới cụ thể, không dùng bộ active của DB.
	out.BoundaryCode = wardSnapshotBoundary
	parents, issues := s.resolveAreas(ctx, []string{in.RankParent}, out.BoundaryCode, out.Issues)
	out.Issues = issues
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if len(parents) != 1 || parents[0].AdminLevel != 1 ||
		parents[0].Code != "48" || parents[0].BoundaryCode != wardSnapshotBoundary {
		return invalid("unsupported_snapshot_parent",
			"Bản chụp này chỉ có cho xã/phường thuộc Thành phố Đà Nẵng.")
	}
	out.Areas = parents
	if s.ListWards == nil {
		return out, errors.New("ward snapshot reader is not configured")
	}
	wards, err := s.ListWards(ctx, out.BoundaryCode, parents[0].Code)
	if err != nil {
		return out, err
	}

	result := WardSnapshotRanking{
		Order: in.Order, TotalWards: len(wards), Items: []WardSnapshotRankItem{},
	}
	if result.Order == "" {
		result.Order = "desc"
	}
	for _, ward := range wards {
		if len(ward.ComparisonMetrics) == 0 {
			continue
		}
		var metrics []struct {
			Key         string   `json:"metric_key"`
			Name        string   `json:"metric_name"`
			PeriodKey   string   `json:"period_key"`
			PeriodLabel string   `json:"period_label"`
			Unit        string   `json:"unit"`
			Source      string   `json:"source_name"`
			Value       *float64 `json:"value"`
		}
		if err := json.Unmarshal(ward.ComparisonMetrics, &metrics); err != nil {
			return out, err
		}

		found := false
		for _, m := range metrics {
			if m.Key != "snapshot:"+code {
				continue
			}
			if found {
				return out, errors.New("duplicate ward snapshot metric")
			}
			found = true
			if m.Value == nil {
				continue
			}
			if !strings.HasPrefix(m.PeriodKey, "snapshot:") ||
				m.PeriodLabel == "" || m.Name == "" || m.Unit == "" || m.Source == "" {
				return out, errors.New("incomplete ward snapshot metadata")
			}
			if result.PeriodKey == "" {
				result.PeriodKey, result.PeriodLabel = m.PeriodKey, m.PeriodLabel
				result.Metric, result.Unit, result.Source = m.Name, m.Unit, m.Source
			} else if m.PeriodKey != result.PeriodKey || m.Unit != result.Unit || m.Source != result.Source {
				return out, errors.New("incompatible ward snapshot rows")
			}
			name := ward.FullName
			if name == "" {
				name = ward.Name
			}
			result.Items = append(result.Items, WardSnapshotRankItem{
				Code: ward.Code, Name: name, Value: *m.Value,
			})
		}
	}

	sort.Slice(result.Items, func(i, j int) bool {
		a, b := result.Items[i], result.Items[j]
		if a.Value == b.Value {
			return a.Code < b.Code
		}
		if result.Order == "asc" {
			return a.Value < b.Value
		}
		return a.Value > b.Value
	})
	rank := 0
	for i := range result.Items {
		if i == 0 || result.Items[i].Value != result.Items[i-1].Value {
			rank = i + 1
		}
		result.Items[i].Rank = rank
	}

	result.RankedWards = len(result.Items)
	limit := int(in.Limit)
	if limit == 0 {
		limit = 10
	}
	if len(result.Items) > limit {
		result.Items = result.Items[:limit]
	}

	out.YearSelection = "latest_ward_snapshot"
	out.SnapshotRanking = &result
	if result.RankedWards == 0 {
		out.Issues = append(out.Issues, Issue{
			Code: "missing_ward_snapshot", Indicator: code,
			Message: "Chưa có giá trị bản chụp đủ điều kiện để xếp hạng.",
		})
	}
	out.Status = resultStatus(result.RankedWards, len(out.Issues))
	return out, nil
}

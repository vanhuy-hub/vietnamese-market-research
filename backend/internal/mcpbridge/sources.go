package mcpbridge

import (
	"encoding/json"
	"fmt"
	"strings"

	"app/internal/assistant"
	"app/internal/assistant/mcpquery"
	"app/internal/assistant/tools"
	"app/internal/mcpagent"
)

func projectSources(raw []mcpagent.Evidence) ([]mcpagent.Evidence, []string) {
	// Keep bounded candidates per tool response before applying the shared
	// budget. Otherwise a long first planning/legal response can exhaust
	// the budget before demographics, competitors, or the second area.
	const maxRows, maxBytes = 80, 120 << 10
	var groups [][]mcpagent.Evidence
	var notes []string
	groupBytes, truncated := 0, false
	note := func(s string) {
		if s = strings.TrimSpace(s); s == "" || len(notes) >= 16 {
			return
		}
		r := []rune(s)
		if len(r) > 300 {
			s = string(r[:300])
		}
		notes = append(notes, s)
	}
	add := func(tool string, view assistant.Evidence) {
		view.ID = "E80" // Conservative final ID width; assigned after selection.
		data, err := json.Marshal(view)
		if err != nil {
			return
		}
		group := &groups[len(groups)-1]
		if len(*group) >= maxRows || groupBytes+len(data) > maxBytes {
			truncated = true
			return
		}
		groupBytes += len(data)
		*group = append(*group, mcpagent.Evidence{Tool: tool, Data: data})
	}
	for _, item := range raw {
		groups = append(groups, nil)
		groupBytes = 0
		switch item.Tool {
		case "get_area_overview":
			projectOverview(item,add,note)
		case "list_planning_layers", "get_planning_coverage", "search_planning_projects":
			projectPlanningArea(item, add, note)
		case "search_planning_location", "resolve_planning_location", "get_planning_at_point":
			projectPlanning(item, add, note)
		case "get_legal_document", "get_legal_document_section", "list_local_legal_documents":
			projectLegalReader(item, add, note)
		case "evaluate_investment_candidates", "get_area_investment_profile", "get_infrastructure_access", "get_investment_incentives", "get_data_coverage":
			projectAdvisory(item, add, note)
		case "get_planning_constraints", "get_environmental_constraints", "get_land_policy", "search_land_prices", "list_land_recovery_projects":
			var gap struct{ Message string }
			if json.Unmarshal(item.Data, &gap) == nil {
				note(gap.Message)
			}
		case "search_legal_documents_by_topic", "search_investment_policies":
            var hit struct {
                Status, Message string
                Evidence []tools.LegalEvidenceOutput `json:"evidence"`
            }
            if json.Unmarshal(item.Data,&hit)!=nil {continue}
            note(hit.Message)
            if hit.Status!="ok" && hit.Status!="partial" {continue}
            for _, legal:=range hit.Evidence {
                if legal.DocumentNumber=="" || strings.TrimSpace(legal.Content)=="" || legal.DateRank!=-1 || legal.AreaRank!=-1 {continue}
                add(item.Tool,assistant.Evidence{Kind:"legal",Legal:&legal})
            }
        case "search_legal_evidence":
			var hit tools.SearchLegalEvidenceOutput
			if json.Unmarshal(item.Data, &hit) != nil {
				continue
			}
			if hit.Status != "ok" {
				note(hit.Clarification)
				note("Tra cứu pháp lý: " + hit.Status)
				if hit.RejectedEvidenceCount>0 { note(fmt.Sprintf("%d đoạn tìm thấy nhưng chưa đủ điều kiện hiệu lực/phạm vi để kết luận áp dụng; có thể tra đọc nội dung nguồn.",hit.RejectedEvidenceCount)) }
				continue
			}
			for _, legal := range hit.Evidence {
				if legal.DocumentNumber == "" || strings.TrimSpace(legal.Content) == "" {
					continue
				}
				if legal.DateRank < 0 { note("Ngày hiệu lực trong metadata chỉ là thông tin nguồn, không xác nhận đang áp dụng.") }
				add(item.Tool, assistant.Evidence{Kind: "legal", Legal: &legal})
			}

		case "list_enterprise_catalogs":
            var catalogs []struct {Source string `json:"source"`; Label string `json:"label"`; Description string `json:"description"`}
            if json.Unmarshal(item.Data,&catalogs)==nil {
                for _, c:=range catalogs {
                    if c.Source!="" && c.Label!="" {
                        add(item.Tool,assistant.Evidence{Kind:"catalog",CatalogText:fmt.Sprintf("Danh mục đã đăng ký: %s (source=%s). %s. Đăng ký danh mục không xác nhận đã có hồ sơ.",c.Label,c.Source,boundText(c.Description,300))})
                    }
                }
            }
        case "compare_enterprise_areas":
            projectEnterpriseComparison(item,add,note)
        case "search_enterprises", "get_enterprise_detail", "get_enterprise_statistics", "find_enterprises_nearby":
			projectEnterprise(item, add, note)
		case "query_indicators":
			var result mcpquery.QueryResult
			if json.Unmarshal(item.Data, &result) != nil {
				continue
			}
			for _, issue := range result.Issues {
				if info, err := json.Marshal(issue); err == nil {
					note(string(info))
				}
			}
			if len(result.WardFacts)>0 || result.WardRankCoverage!=nil {
                projectWardMetricFacts(item.Tool,result.WardFacts,result.WardRankCoverage,add,note)
                continue
            }
            if result.Status != "ok" && result.Status != "partial" {
				note("Tra cứu chỉ tiêu: " + result.Status)
				continue
			}
			if snap := result.SnapshotRanking; snap != nil {
				scope := "Thành phố Đà Nẵng"
				if len(result.Areas) == 1 && result.Areas[0].FullName != "" {
					scope = result.Areas[0].FullName
				}
				for _, row := range snap.Items {
					add(item.Tool, assistant.Evidence{
						Kind: "catalog",
						CatalogText: fmt.Sprintf(
							"%s: hạng %d, %s = %v %s. Phạm vi: %s; bộ địa giới: %s. "+
								"%s, chưa rõ kỳ thống kê. Có %d/%d địa bàn được xếp hạng. Nguồn: %s.",
							row.Name, row.Rank, snap.Metric, row.Value, snap.Unit,
							scope, result.BoundaryCode, snap.PeriodLabel,
							snap.RankedWards, snap.TotalWards, snap.Source,
						),
					})
				}
				continue
			}
			observation := func(area tools.MarketAreaReference, o tools.AreaIndicatorObservation, rank int64) {
				if o.Year == 0 || o.Unit == "" || (o.Source.Name == "" && o.Source.Table == "") {
					note("Có dòng số liệu thiếu năm, đơn vị hoặc nguồn nên không được dùng.")
					return
				}
				ev := assistant.Evidence{Kind: "indicator", Area: &area, Observation: &o}
				if rank > 0 {
					ev.DisplayValue = fmt.Sprintf("Hạng %d · %v %s", rank, o.Value, o.Unit)
				}
				add(item.Tool, ev)
			}
			for _, snapshot := range result.Snapshots {
				for _, o := range snapshot.Observations {
					observation(snapshot.Area, o, 0)
				}
			}
			for _, series := range result.Series {
				for _, group := range series.Series {
					for _, point := range group.Points {
						observation(series.Area, tools.AreaIndicatorObservation{
							IndicatorCode: series.Indicator.Code, IndicatorName: series.Indicator.Name,
							Year: point.Year, Value: point.Value, Unit: group.Unit,
							Dimensions: group.Dimensions, Source: point.Source,
						}, 0)
					}
				}
			}
			if rank := result.Ranking; rank != nil {
				if rank.Indicator.Code=="income_per_capita_annual" && len(rank.Items)>0 {
					scope:="phạm vi đã truy vấn"
					if len(result.Areas)==1 { scope=result.Areas[0].FullName }
					add(item.Tool,assistant.Evidence{Kind:"catalog",CatalogText:fmt.Sprintf("Thu nhập bình quân đầu người năm %d · %s · %d địa bàn có dữ liệu được xếp hạng, hiển thị %d. Không coi địa bàn thiếu dữ liệu là 0. Nguồn: %s.",rank.Year,scope,rank.Total,len(rank.Items),rank.Items[0].Source.Name)})
				}
				for _, row := range rank.Items {
					observation(tools.MarketAreaReference{
						ID: row.AreaID, Code: row.Code, Name: row.Name, FullName: row.FullName,
						BoundaryCode: rank.Boundary.Code, BoundaryName: rank.Boundary.Name,
					}, tools.AreaIndicatorObservation{
						IndicatorCode: rank.Indicator.Code, IndicatorName: rank.Indicator.Name,
						Year: rank.Year, Value: row.Value, Unit: row.Unit, Source: row.Source,
					}, row.Rank)
				}
			}
		case "describe_query_schema":
			// Metadata chỉ giúp Planner chọn tham số.
			continue

		case "query_dataset":
			projectDatasetResult(item.Data, add, note)
		case "rank_enterprise_wards":
			projectDatasetResult(item.Data, func(_ string, view assistant.Evidence) { add(item.Tool,view) }, note)
		default:
			projectPlaceTool(item.Tool, item.Data, add, note)
		}
	}
	rows, limited := selectProjectedSources(groups, maxRows, maxBytes)
	if truncated || limited {
		notes = append(notes, "Đã giới hạn số dòng bằng chứng; đây không phải toàn bộ kết quả.")
	}
	return rows, notes
}

// Allocate the shared evidence budget across actual tool responses rather
// than allowing the first large result to monopolize it. Retain the original
// order within and between responses for ranking/list semantics and rekey
// only after selection. The subsequent Composer selector does relevance
// filtering without changing the authoritative evidence returned to the bridge.
func selectProjectedSources(groups [][]mcpagent.Evidence, maxRows, maxBytes int) ([]mcpagent.Evidence, bool) {
	selected := make([][]bool, len(groups))
	totalRows, totalBytes, maxGroup := 0, 0, 0
	for i, group := range groups {
		selected[i] = make([]bool, len(group))
		if len(group) > maxGroup {
			maxGroup = len(group)
		}
		for _, row := range group {
			totalRows++
			totalBytes += len(row.Data)
		}
	}
	limited := totalRows > maxRows || totalBytes > maxBytes
	usedRows, usedBytes := 0, 0
	for pos := 0; pos < maxGroup && usedRows < maxRows; pos++ {
		for i, group := range groups {
			if pos >= len(group) || usedRows >= maxRows {
				continue
			}
			size := len(group[pos].Data)
			if usedBytes+size > maxBytes {
				continue
			}
			selected[i][pos] = true
			usedRows++
			usedBytes += size
		}
	}
	rows := make([]mcpagent.Evidence, 0, usedRows)
	for i, group := range groups {
		for pos, row := range group {
			if !selected[i][pos] {
				continue
			}
			var view assistant.Evidence
			if json.Unmarshal(row.Data, &view) != nil {
				continue
			}
			view.ID = fmt.Sprintf("E%d", len(rows)+1)
			data, err := json.Marshal(view)
			if err != nil {
				continue
			}
			rows = append(rows, mcpagent.Evidence{ID: view.ID, Tool: row.Tool, Data: data})
		}
	}
	return rows, limited
}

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
	var rows []mcpagent.Evidence
	var notes []string
	usedBytes, truncated := 0, false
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
		view.ID = fmt.Sprintf("E%d", len(rows)+1)
		data, err := json.Marshal(view)
		if err != nil {
			return
		}
		if len(rows) >= 80 || usedBytes+len(data) > (120<<10) {
			truncated = true
			return
		}
		usedBytes += len(data)
		rows = append(rows, mcpagent.Evidence{ID: view.ID, Tool: tool, Data: data})
	}
	for _, item := range raw {
		switch item.Tool {
		case "get_legal_document", "get_legal_document_section", "list_local_legal_documents":
			projectLegalReader(item,add,note)
		case "evaluate_investment_candidates", "get_area_investment_profile", "get_infrastructure_access", "get_investment_incentives", "get_data_coverage":
			projectAdvisory(item,add,note)
		case "get_planning_constraints", "get_environmental_constraints", "get_land_policy", "search_land_prices", "list_land_recovery_projects":
			var gap struct { Message string }
			if json.Unmarshal(item.Data,&gap)==nil { note(gap.Message) }
		case "search_legal_evidence":
			var hit tools.SearchLegalEvidenceOutput
			if json.Unmarshal(item.Data, &hit) != nil {
				continue
			}
			if hit.Status != "ok" {
				note(hit.Clarification)
				note("Tra cứu pháp lý: " + hit.Status)
				continue
			}
			for _, legal := range hit.Evidence {
				if legal.DocumentNumber == "" || strings.TrimSpace(legal.Content) == "" {
					continue
				}
				if legal.DateRank < 0 {
					legal.EffectiveFrom = ""
				}
				add(item.Tool, assistant.Evidence{Kind:"legal", Legal:&legal})
			}

		case "search_enterprises", "get_enterprise_detail", "get_enterprise_statistics", "find_enterprises_nearby":
			projectEnterprise(item,add,note)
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
			if result.Status != "ok" && result.Status != "partial" {
				note("Tra cứu chỉ tiêu: " + result.Status)
				continue
			}
			observation := func(area tools.MarketAreaReference, o tools.AreaIndicatorObservation, rank int64) {
				if o.Year == 0 || o.Unit == "" || (o.Source.Name == "" && o.Source.Table == "") {
					note("Có dòng số liệu thiếu năm, đơn vị hoặc nguồn nên không được dùng.")
					return
				}
				ev := assistant.Evidence{Kind:"indicator", Area:&area, Observation:&o}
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
							IndicatorCode:series.Indicator.Code, IndicatorName:series.Indicator.Name,
							Year:point.Year, Value:point.Value, Unit:group.Unit,
							Dimensions:group.Dimensions, Source:point.Source,
						}, 0)
					}
				}
			}
			if rank := result.Ranking; rank != nil {
				for _, row := range rank.Items {
					observation(tools.MarketAreaReference{
						ID:row.AreaID, Code:row.Code, Name:row.Name, FullName:row.FullName,
						BoundaryCode:rank.Boundary.Code, BoundaryName:rank.Boundary.Name,
					}, tools.AreaIndicatorObservation{
						IndicatorCode:rank.Indicator.Code, IndicatorName:rank.Indicator.Name,
						Year:rank.Year, Value:row.Value, Unit:row.Unit, Source:row.Source,
					}, row.Rank)
				}
			}
		default:
			projectPlaceTool(item.Tool,item.Data,add,note)
		}
	}
	if truncated {
		notes = append(notes, "Đã giới hạn số dòng bằng chứng; đây không phải toàn bộ kết quả.")
	}
	return rows, notes
}

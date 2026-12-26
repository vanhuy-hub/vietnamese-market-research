package mcpbridge

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"app/internal/assistant"
	"app/internal/mcpagent"
)

const planningAreaCaveat = "Chỉ dựa trên bản chụp dữ liệu quy hoạch đã nhập; không xác nhận hiện trạng sử dụng đất, hiệu lực pháp lý hoặc khả năng cấp phép/đầu tư. Không cộng diện tích giữa lớp quy hoạch."

func officialPlanningSource(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme != "https" || parsed.User != nil ||
		!strings.EqualFold(parsed.Hostname(), "thongtinquyhoachxaydung.danang.gov.vn") ||
		(parsed.Port() != "" && parsed.Port() != "443") {
		return ""
	}
	return parsed.String()
}

type planningAreaRow struct {
	AreaID int64 `json:"area_id"`
	AreaCode string `json:"area_code"`
	AreaName string `json:"area_name"`
	LayerID int `json:"layer_id"`
	LayerName string `json:"layer_name"`
	Name string `json:"name"`
	BoundaryCode string `json:"boundary_code"`
	RunID int64 `json:"run_id"`
	CapturedAt string `json:"captured_at"`
	SourceURL string `json:"source_url"`
	Status string `json:"status"`
	Note string `json:"note"`
	AreaKm2 *float64 `json:"area_km2"`
	FeatureCount *int64 `json:"feature_count"`
	CoverageAreaKm2 *float64 `json:"coverage_area_km2"`
	CoveragePct *float64 `json:"coverage_pct"`
	LineLengthKm *float64 `json:"line_length_km"`
	LandTypes json.RawMessage `json:"land_types"`
	FeatureID int64 `json:"feature_id"`
	ObjectID *int64 `json:"object_id"`
	ProjectName string `json:"project_name"`
	DecisionNumber string `json:"decision_number"`
	RawYear json.RawMessage `json:"raw_year"`
}

func planningStatusNote(status string) string {
	switch status {
	case "not_imported": return "Chưa nhập lớp quy hoạch."
	case "missing_summary", "not_prepared", "missing_data": return "Chưa có tổng hợp không gian cho địa bàn/lớp này."
	case "no_geometry": return "Không có hình học địa giới hợp lệ để truy vấn."
	case "invalid_scope", "invalid_request", "unsupported": return "Địa bàn, lớp hoặc tham số không hợp lệ."
	case "query_error": return "Truy vấn quy hoạch thất bại."
	default: return "Chưa đủ thông tin kết luận về độ phủ quy hoạch."
	}
}

func projectPlanningArea(item mcpagent.Evidence, add func(string,assistant.Evidence), note func(string)) {
	var out struct {
		planningAreaRow
		Items []planningAreaRow `json:"items"`
		Message string `json:"message"`
		MatchedCount *int64 `json:"matched_count"`
		Truncated bool `json:"truncated"`
	}
	if json.Unmarshal(item.Data,&out)!=nil {
		note("Không đọc được dữ liệu quy hoạch địa bàn.")
		return
	}
	if out.Status!="ok" && out.Status!="partial" && out.Status!="no_match" && out.Status!="empty" {
		note(planningStatusNote(out.Status))
		return
	}
	if out.Truncated { note("Danh sách kết quả quy hoạch đã giới hạn; không coi số dòng hiển thị là tổng số.") }
	if len(out.Items)==0 && (out.Status=="no_match" || out.Status=="empty") {
		out.Items=[]planningAreaRow{out.planningAreaRow}
	}
	for _, row:=range out.Items {
		if row.SourceURL=="" { row.SourceURL=out.SourceURL }
		if row.CapturedAt=="" { row.CapturedAt=out.CapturedAt }
		if row.RunID==0 { row.RunID=out.RunID }
		if row.AreaName=="" { row.AreaName=out.AreaName }
		if row.AreaCode=="" { row.AreaCode=out.AreaCode }
		if row.BoundaryCode=="" { row.BoundaryCode=out.BoundaryCode }
		if row.Status=="" { row.Status=out.Status }
		if item.Tool!="list_planning_layers" && row.LayerID==0 { row.LayerID=out.LayerID }
		if row.LayerID<0 || row.LayerID>8 { continue }
		name:=row.LayerName
		if name=="" { name=row.Name }
		if name=="" { name=fmt.Sprintf("Lớp %d",row.LayerID) }
		if row.Status!="ok" && row.Status!="partial" && row.Status!="no_match" && row.Status!="empty" && row.Status!="ready" && row.Status!="imported" {
			note(fmt.Sprintf("%s · %s: %s",row.AreaName,name,planningStatusNote(row.Status)))
			if item.Tool=="list_planning_layers" {
				add(item.Tool,assistant.Evidence{Kind:"catalog",CatalogText:fmt.Sprintf("Danh mục lớp dữ liệu %d · %s: %s Đây chỉ là trạng thái dữ liệu trong kho.",row.LayerID,name,planningStatusNote(row.Status))})
			}
			continue
		}
		source:=officialPlanningSource(row.SourceURL)
		if source=="" || strings.TrimSpace(row.CapturedAt)=="" || row.RunID<=0 {
			note(fmt.Sprintf("Lớp %d thiếu nguồn hoặc ngày/bản nhập hợp lệ.",row.LayerID))
			continue
		}
		if item.Tool!="list_planning_layers" && (row.AreaName=="" || row.BoundaryCode!="vn_admin_2025_34") {
			note("Kết quả quy hoạch thiếu địa bàn hoặc bộ địa giới hợp lệ.")
			continue
		}
		context:=fmt.Sprintf("%s (%s), bộ địa giới %s; lớp %d · %s, run_id=%d, ngày thu thập %s (không phải ngày hiệu lực).",row.AreaName,row.AreaCode,row.BoundaryCode,row.LayerID,name,row.RunID,row.CapturedAt)
		if item.Tool=="list_planning_layers" {
			context=fmt.Sprintf("Lớp %d · %s, run_id=%d, ngày thu thập %s (không phải ngày hiệu lực).",row.LayerID,name,row.RunID,row.CapturedAt)
		}
		if row.Status=="no_match" || row.Status=="empty" {
			context+=" Không có đối tượng khớp trong bản chụp và phạm vi/bộ lọc đã truy vấn; không chứng minh địa bàn không có quy hoạch."
		}
		if item.Tool=="get_planning_coverage" {
			if row.AreaKm2!=nil { context+=fmt.Sprintf(" Diện tích địa giới: %s km².",datasetVNNumber(*row.AreaKm2,2)) }
			if row.FeatureCount!=nil { context+=fmt.Sprintf(" Số đối tượng giao địa bàn: %d.",*row.FeatureCount) }
			if row.CoverageAreaKm2!=nil { context+=fmt.Sprintf(" Diện tích phủ: %s km².",datasetVNNumber(*row.CoverageAreaKm2,2)) }
			if row.CoveragePct!=nil { context+=fmt.Sprintf(" Tỷ lệ phủ trên diện tích địa giới: %s%%.",datasetVNNumber(*row.CoveragePct,2)) }
			if row.LineLengthKm!=nil { context+=fmt.Sprintf(" Chiều dài phần tuyến trong địa bàn: %s km.",datasetVNNumber(*row.LineLengthKm,2)) }
			if row.Note!="" { context+=" "+boundText(row.Note,300) }
			add(item.Tool,assistant.Evidence{Kind:"planning",SourceURL:source,DisplayValue:name,CatalogText:context+" "+planningAreaCaveat})
			if len(row.LandTypes)>0 {
				var groups []struct {
					Code string `json:"code"`
					Label string `json:"label"`
					AreaKm2 *float64 `json:"area_km2"`
					ShareArea *float64 `json:"share_of_area_pct"`
					ShareCoverage *float64 `json:"share_of_coverage_pct"`
					FeatureCount *int64 `json:"feature_count"`
				}
				if json.Unmarshal(row.LandTypes,&groups)==nil {
					for _, group:=range groups {
						detail:=fmt.Sprintf(" Nhóm đất %s (%s).",boundText(group.Label,150),boundText(group.Code,80))
						if group.AreaKm2!=nil { detail+=" Diện tích: "+datasetVNNumber(*group.AreaKm2,2)+" km²." }
						if group.ShareArea!=nil { detail+=" Tỷ lệ trên địa giới: "+datasetVNNumber(*group.ShareArea,2)+"%." }
						if group.ShareCoverage!=nil { detail+=" Tỷ lệ trên vùng phủ: "+datasetVNNumber(*group.ShareCoverage,2)+"%." }
						if group.FeatureCount!=nil { detail+=fmt.Sprintf(" Số đối tượng: %d.",*group.FeatureCount) }
						add(item.Tool,assistant.Evidence{Kind:"planning",SourceURL:source,DisplayValue:name,CatalogText:context+detail+" "+planningAreaCaveat})
					}
				}
			}
			continue
		} else if item.Tool=="search_planning_projects" && row.Status!="no_match" && row.Status!="empty" {
			if row.FeatureID<=0 || (row.LayerID!=7 && row.LayerID!=8) { continue }
			context+=fmt.Sprintf(" Đồ án: %s; feature_id=%d.",boundText(row.ProjectName,300),row.FeatureID)
			if row.ObjectID!=nil { context+=fmt.Sprintf(" OBJECTID=%d.",*row.ObjectID) }
			if row.DecisionNumber!="" { context+=" Số quyết định ghi trong nguồn: "+boundText(row.DecisionNumber,200)+"." }
			if len(row.RawYear)>0 && string(row.RawYear)!="null" && len(row.RawYear)<100 { context+=" Trường năm gốc chưa diễn giải: "+string(row.RawYear)+"." }
		}
		if out.MatchedCount!=nil && item.Tool=="search_planning_projects" { context+=fmt.Sprintf(" Số đồ án khớp bộ lọc: %d.",*out.MatchedCount) }
		if out.Truncated { context+=" Danh sách đã giới hạn." }
		if row.Note!="" { context+=" "+boundText(row.Note,300) }
		add(item.Tool,assistant.Evidence{Kind:"planning",SourceURL:source,DisplayValue:name,CatalogText:context+" "+planningAreaCaveat})
	}
}

func projectPlanningDataset(raw json.RawMessage, add func(string,assistant.Evidence), note func(string)) {
	var out struct {
		Status string `json:"status"`
		Dataset string `json:"dataset"`
		ScopeNote string `json:"scope_note"`
		Snapshot string `json:"snapshot_label"`
		BoundaryCode string `json:"boundary_code"`
		SourceURL string `json:"source_url"`
		RunID int64 `json:"run_id"`
		LayerID int `json:"layer_id"`
		ScopeCount *int `json:"scope_count"`
		AvailableScopeCount *int `json:"available_scope_count"`
		NoMatchScopeCount *int `json:"no_match_scope_count"`
		UnknownCount *int `json:"unknown_filter_count"`
		QualityNoteCount *int `json:"quality_note_count"`
		UnpreparedSummaryCount *int `json:"unprepared_summary_count"`
		ScopeStatusCounts map[string]int `json:"scope_status_counts"`
		MatchedCount *int `json:"matched_count"`
		Truncated bool `json:"truncated"`
		Metrics []string `json:"metrics"`
		GroupBy []string `json:"group_by"`
		Filters map[string]any `json:"filters"`
		Rows []map[string]any `json:"rows"`
	}
	if json.Unmarshal(raw,&out)!=nil { note("Không đọc được dataset quy hoạch."); return }
	if out.Status!="ok" && out.Status!="partial" && out.Status!="empty" {
		note(planningStatusNote(out.Status)); return
	}
	source:=officialPlanningSource(out.SourceURL)
	if out.BoundaryCode!="vn_admin_2025_34" || source=="" || out.RunID<=0 || strings.TrimSpace(out.Snapshot)=="" || out.LayerID<0 || out.LayerID>8 {
		note("Dataset quy hoạch thiếu nguồn, phạm vi hoặc bản nhập hợp lệ."); return
	}
	filterJSON, err:=json.Marshal(out.Filters)
	if err!=nil { return }
	scope:=fmt.Sprintf("Dataset %s; lớp %d; bản nhập %d, bản chụp %s (không phải ngày hiệu lực); bộ địa giới %s; bộ lọc %s. %s",out.Dataset,out.LayerID,out.RunID,out.Snapshot,out.BoundaryCode,string(filterJSON),boundText(out.ScopeNote,800))
	summary:=scope
	if out.ScopeCount!=nil { summary+=fmt.Sprintf(" Số địa bàn trong phạm vi: %d.",*out.ScopeCount) }
	if out.AvailableScopeCount!=nil {
		if out.Dataset=="planning_projects" { summary+=fmt.Sprintf(" Số địa bàn có dữ liệu truy vấn được: %d.",*out.AvailableScopeCount) } else { summary+=fmt.Sprintf(" Số địa bàn có dữ liệu tổng hợp: %d.",*out.AvailableScopeCount) }
	}
	if out.NoMatchScopeCount!=nil { summary+=fmt.Sprintf(" Số địa bàn không có đối tượng khớp bản chụp: %d.",*out.NoMatchScopeCount) }
	if out.UnknownCount!=nil { summary+=fmt.Sprintf(" Số địa bàn thiếu dữ liệu để kiểm tra: %d.",*out.UnknownCount) }
	if out.MatchedCount!=nil { summary+=fmt.Sprintf(" Số dòng khớp: %d.",*out.MatchedCount) }
	if out.QualityNoteCount!=nil { summary+=fmt.Sprintf(" Số địa bàn có ghi chú chất lượng: %d.",*out.QualityNoteCount) }
	if out.UnpreparedSummaryCount!=nil { summary+=fmt.Sprintf(" Số địa bàn chưa có tổng hợp kiểm tra chất lượng: %d.",*out.UnpreparedSummaryCount) }
	if len(out.ScopeStatusCounts)>0 { if data,err:=json.Marshal(out.ScopeStatusCounts);err==nil { summary+=" Trạng thái dữ liệu theo địa bàn: "+string(data)+"." } }
	if out.Status=="partial" { summary+=" Chỉ có dữ liệu một phần; không coi là toàn bộ phạm vi." }
	if out.Status=="empty" { summary+=" Không có dòng khớp trong dữ liệu đã truy vấn; không chứng minh địa bàn không có quy hoạch." }
	if out.Truncated { summary+=" Danh sách đã giới hạn." }
	add("query_dataset",assistant.Evidence{Kind:"planning",SourceURL:source,DisplayValue:fmt.Sprintf("Lớp %d · dữ liệu quy hoạch",out.LayerID),CatalogText:summary+" "+planningAreaCaveat})
	labels:=map[string]string{"land_area_km2":"Diện tích nhóm đất (km²)","land_share_pct":"Tỷ lệ diện tích nhóm đất trên diện tích địa giới (%)","land_coverage_share_pct":"Tỷ lệ diện tích nhóm đất trên vùng phủ của lớp (%)","feature_count":"Số đối tượng","project_count":"Số đồ án"}
	for _, row:=range out.Rows {
		var fields []string
		for _, key:=range []string{"area_code","area_name","ward_code","ward_name","land_type_code","land_type_name","project_name","decision_number","raw_year","feature_id","object_id"} {
			if row[key]==nil { continue }
			value,err:=json.Marshal(row[key])
			if err==nil && len(value)<=512 { fields=append(fields,key+": "+string(value)) }
		}
		if value,ok:=row["coverage_pct"].(float64);ok { fields=append(fields,"Tỷ lệ phủ của lớp trên địa giới (%): "+datasetVNNumber(value,2)) }
		for _, metric:=range out.Metrics {
			label:=labels[metric]
			if label=="" { continue }
			value,ok:=row[metric].(float64)
			if !ok { fields=append(fields,label+": chưa đủ dữ liệu"); continue }
			digits:=2
			if metric=="feature_count" || metric=="project_count" { digits=0 }
			fields=append(fields,label+": "+datasetVNNumber(value,digits))
		}
		if len(fields)==0 {continue}
		add("query_dataset",assistant.Evidence{Kind:"planning",SourceURL:source,DisplayValue:fmt.Sprintf("Lớp %d · dữ liệu quy hoạch",out.LayerID),CatalogText:scope+" "+strings.Join(fields,"; ")+". "+planningAreaCaveat})
	}
}

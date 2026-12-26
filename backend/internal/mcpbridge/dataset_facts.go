package mcpbridge

import (
	"encoding/json"
	"fmt"
	"strings"

	"app/internal/assistant"
)

func projectDatasetResult(
	raw json.RawMessage,
	add func(string, assistant.Evidence),
	note func(string),
) {
	var result struct {
		Status       string           `json:"status"`
		Dataset      string           `json:"dataset"`
		Source       string           `json:"source"`
		ScopeNote    string           `json:"scope_note"`
		Snapshot     string           `json:"snapshot_label"`
		BoundaryCode string           `json:"boundary_code"`
		MatchedCount int              `json:"matched_count"`
		UnknownCount int              `json:"unknown_filter_count"`
		Truncated    bool             `json:"truncated"`
		Metrics      []string         `json:"metrics"`
		GroupBy      []string         `json:"group_by"`
		Filters      map[string]any   `json:"filters"`
		Rows         []map[string]any `json:"rows"`
	}

	if err := json.Unmarshal(raw, &result); err != nil {
		note("Không đọc được kết quả truy vấn dataset.")
		return
	}

	if result.Dataset=="danang_enterprises" {
		projectAllEnterpriseDataset(raw,add,note)
		return
	}

	if result.Dataset=="planning_land_use" || result.Dataset=="planning_projects" {
		projectPlanningDataset(raw,add,note)
		return
	}

	switch result.Status {
	case "ok", "empty":
	case "unsupported", "invalid_request":
		note("Dataset không hỗ trợ hoặc tham số không hợp lệ.")
		return
	default:
		note("Không hoàn tất truy vấn dataset; chưa thể kết luận về dữ liệu.")
		return
	}

	if result.Dataset != "ward_indicators" &&
		result.Dataset != "danang_supporting_industries" {
		return
	}

	if result.Source == "" || result.ScopeNote == "" ||
		result.BoundaryCode != "vn_admin_2025_34" {
		note("Kết quả dataset thiếu nguồn hoặc phạm vi hợp lệ.")
		return
	}

	filterJSON, err := json.Marshal(result.Filters)
	if err != nil {
		note("Không đọc được bộ lọc dataset.")
		return
	}

	scope := result.ScopeNote
	if result.Dataset == "danang_supporting_industries" {
		scope += " Điểm bản đồ có thể gồm ứng viên MVP chưa xác minh; nhóm và lọc xã/phường dựa trên điểm tham khảo, không xác nhận địa chỉ đăng ký hoặc vị trí thực tế."
	}
	if result.Snapshot != "" {
		scope += " " + result.Snapshot + "."
	}

	summary := fmt.Sprintf(
		"%s. Bộ lọc: %s. Số dòng gốc khớp: %d. "+
			"Số dòng kết quả: %d. Số dòng thiếu dữ liệu để kiểm tra bộ lọc: %d. Nguồn: %s.",
		scope, string(filterJSON), result.MatchedCount,
		len(result.Rows), result.UnknownCount, result.Source,
	)

	if result.Truncated {
		summary += " Kết quả đã giới hạn số dòng."
	}
	if result.Status == "empty" {
		summary += " Không có dòng khớp trong phạm vi đã truy vấn."
	}

	add("query_dataset", assistant.Evidence{
		Kind:        "catalog",
		CatalogText: summary,
	})

	labels := map[string]string{
		"population":         "Dân số",
		"population_density": "Mật độ dân số",
		"area_km2":           "Diện tích địa giới",
		"enterprise_count":   "Số hồ sơ doanh nghiệp",
		"mapped_count":       "Số hồ sơ có điểm bản đồ (gồm điểm tham khảo)",
	}
	units := map[string]string{
		"population":         "người",
		"population_density": "người/km²",
		"area_km2":           "km²",
		"enterprise_count":   "hồ sơ",
		"mapped_count":       "hồ sơ",
	}
	coverageKeys := map[string]string{
		"population":         "population_coverage",
		"population_density": "density_coverage",
		"area_km2":           "area_coverage",
	}

	for _, row := range result.Rows {
		name := "Tổng phạm vi lọc"
		parts := []string{}

		for _, group := range result.GroupBy {
			switch group {
			case "ward":
				ward, _ := row["ward_name"].(string)
				if ward == "" {
					ward = "Chưa xác định xã/phường"
				}
				parts = append(parts, ward)
			case "industry_group":
				industry, _ := row["industry_group"].(string)
				if industry == "" {
					industry = "Chưa phân nhóm ngành"
				}
				parts = append(parts, industry)
			}
		}
		if len(parts) > 0 {
			name = strings.Join(parts, " · ")
		}

		values := []string{}
		for _, metric := range result.Metrics {
			label, known := labels[metric]
			if !known {
				continue
			}

			value, ok := row[metric].(float64)
			if !ok {
				values = append(values, label+": chưa đủ dữ liệu")
				continue
			}

			digits := 0
			if metric == "population_density" || metric == "area_km2" {
				digits = 2
			}

			text := fmt.Sprintf("%s: %s %s",
				label, datasetVNNumber(value, digits),
				units[metric],
			)

			if count, ok := row[coverageKeys[metric]].(float64); ok {
				if total, ok := row["ward_count"].(float64); ok {
					text += fmt.Sprintf(" (đủ dữ liệu %.0f/%.0f địa bàn)", count, total)
				}
			}
			values = append(values, text)
		}

		if len(values) > 0 {
			add("query_dataset", assistant.Evidence{
				Kind: "catalog",
				CatalogText: fmt.Sprintf(
					"%s: %s. %s Nguồn: %s.",
					name, strings.Join(values, "; "),
					scope, result.Source,
				),
			})
		}
	}
}

func datasetVNNumber(v float64, digits int) string {
	p := strings.SplitN(fmt.Sprintf("%.*f", digits, v), ".", 2)
	integer := p[0]

	sign := ""
	if strings.HasPrefix(integer, "-") {
		sign = "-"
		integer = strings.TrimPrefix(integer, "-")
	}
	for i := len(integer) - 3; i > 0; i -= 3 {
		integer = integer[:i] + "." + integer[i:]
	}
	if len(p) == 2 {
		fraction := strings.TrimRight(p[1], "0")
		if fraction != "" {
			return sign + integer + "," + fraction
		}
	}
	return sign + integer
}

func projectAllEnterpriseDataset(raw json.RawMessage, add func(string,assistant.Evidence), note func(string)) {
	var out struct {
		Status string `json:"status"`
		Source string `json:"source"`
		SourceScope string `json:"source_scope"`
		BoundaryCode string `json:"boundary_code"`
		Snapshot string `json:"snapshot_label"`
		ScopeNote string `json:"scope_note"`
		MatchedTotal *int64 `json:"matched_total"`
		MappedTotal *int64 `json:"mapped_total"`
		UnmappedTotal *int64 `json:"unmapped_total"`
		ReferenceTotal *int64 `json:"reference_total"`
		ShareDenominator *int64 `json:"share_denominator"`
		OutsideScopeCount *int64 `json:"outside_scope_count"`
		UnknownIndustryCount *int64 `json:"unknown_industry_count"`
		MatchedCount *int64 `json:"matched_count"`
		Truncated bool `json:"truncated"`
		Metrics []string `json:"metrics"`
		Filters map[string]any `json:"filters"`
		Rows []map[string]any `json:"rows"`
	}
	if json.Unmarshal(raw,&out)!=nil {
		note("Không đọc được kết quả thống kê doanh nghiệp."); return
	}
	if out.Status!="ok" && out.Status!="empty" {
		if out.Status=="invalid_request" { note("Danh mục hoặc phạm vi địa bàn doanh nghiệp không hợp lệ.") } else if out.Status=="missing_data" { note("Danh mục được chọn chưa có hồ sơ đã nhập; không thể xếp hạng.") } else { note("Không hoàn tất truy vấn thống kê doanh nghiệp.") }
		return
	}
	if out.BoundaryCode!="vn_admin_2025_34" || out.Source=="" || out.ScopeNote=="" {
		note("Kết quả doanh nghiệp thiếu phạm vi hoặc nguồn."); return
	}
	filters,err:=json.Marshal(out.Filters)
	if err!=nil { return }
	scope:=fmt.Sprintf("%s Phạm vi nguồn: %s (source=%s), bộ địa giới %s; bộ lọc: %s. %s",
		enterpriseCatalogNote,out.Source,out.SourceScope,out.BoundaryCode,string(filters),out.ScopeNote)
	if out.Snapshot!="" { scope+=" Lần cập nhật dữ liệu: "+out.Snapshot+" (không phải năm thống kê)." }
	summary:=scope
	if out.MatchedTotal!=nil { summary+=fmt.Sprintf(" Tổng hồ sơ khớp nguồn/ngành toàn thành phố: %d.",*out.MatchedTotal) }
	if out.UnmappedTotal!=nil { summary+=fmt.Sprintf(" Hồ sơ khớp nguồn/ngành chưa có điểm toàn thành phố: %d.",*out.UnmappedTotal) }
	if out.OutsideScopeCount!=nil { summary+=fmt.Sprintf(" Hồ sơ có điểm nhưng ngoài bộ lọc địa bàn: %d.",*out.OutsideScopeCount) }
	if out.MatchedCount!=nil { summary+=fmt.Sprintf(" Hồ sơ khớp phạm vi địa bàn: %d.",*out.MatchedCount) }
	if out.MappedTotal!=nil { summary+=fmt.Sprintf(" Hồ sơ có điểm trong phạm vi lọc trước giới hạn top-N: %d.",*out.MappedTotal) }
	if out.ShareDenominator!=nil { summary+=fmt.Sprintf(" Mẫu số tỷ trọng: %d hồ sơ có điểm đủ điều kiện trước giới hạn top-N.",*out.ShareDenominator) }
	if out.ReferenceTotal!=nil { summary+=fmt.Sprintf(" Hồ sơ trong phạm vi lọc có điểm tham khảo: %d.",*out.ReferenceTotal) }
	if out.UnknownIndustryCount!=nil { summary+=fmt.Sprintf(" Hồ sơ trong phạm vi chưa phân nhóm ngành: %d.",*out.UnknownIndustryCount) }
	if out.Truncated { summary+=" Danh sách giới hạn theo yêu cầu, không dùng số dòng hiển thị làm tổng." }
	if out.Status=="empty" { summary+=" Không có nhóm/dòng phù hợp trong kho đã nhập; không kết luận ngoài thực tế không có doanh nghiệp." }
	add("query_dataset",assistant.Evidence{Kind:"catalog",CatalogText:summary})
	labels:=map[string]string{"enterprise_count":"Số hồ sơ doanh nghiệp","mapped_count":"Số hồ sơ có điểm bản đồ","reference_count":"Số hồ sơ có điểm tham khảo","share_pct":"Tỷ trọng trong số hồ sơ có điểm đủ điều kiện trước top-N (%)"}
	for _, row:=range out.Rows {
		var fields []string
		if name,ok:=row["ward_name"].(string);ok && name!="" {
			code,_:=row["ward_code"].(string)
			kind,_:=row["ward_type"].(string)
			fields=append(fields,fmt.Sprintf("Địa bàn %s (mã %s, loại %s)",boundText(name,200),code,kind))
		}
		if industry,ok:=row["industry_group"].(string);ok && industry!="" { fields=append(fields,"Nhóm ngành: "+boundText(industry,200)) }
		for _, metric:=range out.Metrics {
			label:=labels[metric]
			if label=="" { continue }
			v,ok:=row[metric].(float64)
			if !ok { fields=append(fields,label+": chưa đủ dữ liệu"); continue }
			digits:=0
			if metric=="share_pct" { digits=2 }
			fields=append(fields,label+": "+datasetVNNumber(v,digits))
		}
		if len(fields)==0 { continue }
		context:=scope
		if out.ShareDenominator!=nil { context+=fmt.Sprintf(" Mẫu số tỷ trọng trong phạm vi lọc trước top-N: %d hồ sơ có điểm.",*out.ShareDenominator) }
		add("query_dataset",assistant.Evidence{Kind:"catalog",CatalogText:strings.Join(fields,"; ")+". "+context})
	}
}

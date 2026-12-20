package mcpbridge

import (
	"encoding/json"
	"fmt"

	"app/internal/assistant"
	"app/internal/mcpagent"
)

const enterpriseCatalogNote = "Nguồn: danh mục doanh nghiệp công nghiệp hỗ trợ Đà Nẵng đã nhập; không phải tổng doanh nghiệp ngoài thực tế. Lọc xã/phường dựa trên điểm văn phòng đã gắn địa giới. Điểm theo đường/KCN và khoảng cách đường chim bay đến điểm đó chỉ gần đúng."

func projectEnterprise(item mcpagent.Evidence, add func(string,assistant.Evidence), note func(string)) {
	var out struct {
		ScopeValid bool `json:"scope_valid"`
		Message string `json:"message"`
		AreaName string `json:"area_name"`
		BoundaryCode string `json:"boundary_code"`
		MatchedCount int64 `json:"matched_count"`
		LocatedCount int64 `json:"located_count"`
		Truncated bool `json:"truncated"`
		GroupLimit int `json:"group_limit"`
		RadiusM *float64 `json:"radius_m"`
		Items []json.RawMessage `json:"items"`
		IndustryGroups json.RawMessage `json:"industry_groups"`
		Wards json.RawMessage `json:"wards"`
	}
	if json.Unmarshal(item.Data,&out)!=nil { return }
	if !out.ScopeValid {
		if out.Message!="" { note(out.Message) } else { note("Địa bàn không khớp bộ địa giới hoặc không phải cấp tỉnh/xã.") }
		return
	}
	note(enterpriseCatalogNote)
	if out.Truncated { note("Danh sách hồ sơ đã giới hạn; số hồ sơ phù hợp lấy từ matched_count, không đếm dòng hiển thị.") }
	summary:=fmt.Sprintf("%s Địa bàn: %s; bộ địa giới: %s; hồ sơ khớp bộ lọc: %d; trong đó có điểm: %d.",
		enterpriseCatalogNote,out.AreaName,out.BoundaryCode,out.MatchedCount,out.LocatedCount)
	if out.RadiusM!=nil { summary+=fmt.Sprintf(" Bán kính truy vấn: %g m.",*out.RadiusM) }
	if item.Tool=="get_enterprise_statistics" {
		summary+=fmt.Sprintf(" Tối đa %d nhóm mỗi danh sách. Nhóm ngành: %s. Xã/phường theo vị trí: %s.",
			out.GroupLimit,out.IndustryGroups,out.Wards)
	}
	add(item.Tool,assistant.Evidence{Kind:"catalog",CatalogText:summary})
	for _, row:=range out.Items {
		if len(row)==0 || len(row)>4096 { continue }
		add(item.Tool,assistant.Evidence{Kind:"catalog",CatalogText:enterpriseCatalogNote+" Hồ sơ: "+string(row)})
	}
}

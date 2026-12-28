package mcpbridge

import (
	"encoding/json"
	"fmt"
	"strings"

	"app/internal/assistant"
	"app/internal/mcpagent"
)

const enterpriseCatalogNote = "Nguồn: danh mục doanh nghiệp Đà Nẵng đã nhập; không phải tổng doanh nghiệp ngoài thực tế. Lọc xã/phường dựa trên điểm văn phòng đã gắn địa giới. Điểm theo đường/KCN và khoảng cách đường chim bay đến điểm đó chỉ gần đúng. Thống kê theo xã/phường, bán kính và khoảng cách sử dụng điểm bản đồ, gồm cả ứng viên MVP chưa xác minh, nên chỉ mang tính tham khảo; không xác nhận địa chỉ đăng ký hoặc vị trí thực tế."

func projectEnterprise(item mcpagent.Evidence, add func(string,assistant.Evidence), note func(string)) {
	var out struct {
		ScopeValid bool `json:"scope_valid"`
        Status string `json:"status"`
        AnchorFeatureID *int64 `json:"anchor_feature_id"`
        AnchorName string `json:"anchor_name"`
        AnchorSnapshot string `json:"anchor_snapshot"`
        DistanceBasis string `json:"distance_basis"`
		SourceScope string `json:"source_scope"`
        IndustryFilter string `json:"industry_filter"`
        QueryFilter string `json:"query_filter"`
		SourceLabel string `json:"source_label"`
		Message string `json:"message"`
		AreaName string `json:"area_name"`
		BoundaryCode string `json:"boundary_code"`
		MatchedCount int64 `json:"matched_count"`
		LocatedCount int64 `json:"located_count"`
		ReferenceLocationCount *int64 `json:"reference_location_count"`
		MVPLocationCount *int64 `json:"mvp_location_count"`
		Truncated bool `json:"truncated"`
		GroupLimit int `json:"group_limit"`
		RadiusM *float64 `json:"radius_m"`
		Items []json.RawMessage `json:"items"`
		IndustryGroups json.RawMessage `json:"industry_groups"`
		Wards json.RawMessage `json:"wards"`
	}
	if json.Unmarshal(item.Data,&out)!=nil { return }
	if !out.ScopeValid || out.Status=="missing_data" {
		if out.Message!="" { note(out.Message) } else { note("Địa bàn không khớp bộ địa giới hoặc không phải cấp tỉnh/xã.") }
		return
	}
	scopeLabel := out.SourceLabel
    if scopeLabel == "" {
        scopeLabel = "Các danh mục đã nhập, hợp nhất theo doanh nghiệp"
        if out.SourceScope!="" && out.SourceScope!="all" { scopeLabel=out.SourceScope }
    }
    provenance := enterpriseCatalogNote+" Phạm vi nguồn: "+scopeLabel+". Với nhiều nguồn, mỗi doanh nghiệp chỉ đóng góp một hồ sơ; nhóm ngành theo một hồ sơ nguồn ưu tiên."
    if out.IndustryFilter!="" { provenance+=" Bộ lọc ngành: "+boundText(out.IndustryFilter,120)+"." }
    if out.QueryFilter!="" { provenance+=" Từ khóa hồ sơ: "+boundText(out.QueryFilter,120)+"." }
    note(provenance)
	if out.Truncated { note("Danh sách hồ sơ đã giới hạn; số hồ sơ phù hợp lấy từ matched_count, không đếm dòng hiển thị.") }
	summary:=fmt.Sprintf("%s Địa bàn: %s; bộ địa giới: %s; hồ sơ khớp bộ lọc: %d; trong đó có điểm: %d.",
		provenance,out.AreaName,out.BoundaryCode,out.MatchedCount,out.LocatedCount)
	if out.ReferenceLocationCount!=nil { summary+=fmt.Sprintf(" Số hồ sơ có điểm tham khảo: %d.",*out.ReferenceLocationCount) }
	if out.MVPLocationCount!=nil { summary+=fmt.Sprintf(" Trong đó điểm ứng viên MVP: %d.",*out.MVPLocationCount) }
	if out.RadiusM!=nil {
        summary+=fmt.Sprintf(" Bán kính truy vấn: %g m.",*out.RadiusM)
        if out.DistanceBasis=="minimum_distance_to_osm_geometry" && out.AnchorFeatureID!=nil {
            summary+=fmt.Sprintf(" Mốc OSM: %s (ID %d), snapshot %s. Khoảng cách ngắn nhất từ điểm văn phòng đến geometry OSM; điểm nằm trong polygon có thể cách 0 m. Không phải khoảng cách tuyến đường.",out.AnchorName,*out.AnchorFeatureID,out.AnchorSnapshot)
        } else { summary+=" Khoảng cách đường chim bay giữa hai điểm; nếu mốc tham khảo thì cả hai đầu có thể gần đúng." }
    }
    if out.Status=="empty" { summary+=" Không có hồ sơ khớp bộ lọc trong danh mục đã tra, không có nghĩa địa bàn không có doanh nghiệp thực tế." }
	if item.Tool=="get_enterprise_statistics" || item.Tool=="compare_enterprise_areas" {
		summary+=fmt.Sprintf(" Tối đa %d nhóm mỗi danh sách. Nhóm ngành: %s. Xã/phường theo vị trí: %s.",
			out.GroupLimit,out.IndustryGroups,out.Wards)
	}
	add(item.Tool,assistant.Evidence{Kind:"catalog",CatalogText:summary})
	for _, row:=range out.Items {
		if len(row)==0 || len(row)>4096 { continue }
		add(item.Tool,assistant.Evidence{Kind:"catalog",CatalogText:provenance+" Hồ sơ: "+string(row)})
	}
}
 
// Preserve the caveat outside model prose, including lookup-only responses.
func appendEnterpriseReferenceWarning(result *assistant.Result) {
    for _, row := range result.Evidence {
        if strings.Contains(row.CatalogText, enterpriseCatalogNote) ||
            strings.Contains(row.CatalogText, "Điểm bản đồ có thể gồm ứng viên MVP chưa xác minh") {
            result.Message = strings.TrimSpace(result.Message + "\n\nVị trí, xã/phường và khoảng cách doanh nghiệp được xác định theo điểm bản đồ (gồm điểm ứng viên chưa xác minh), chỉ mang tính tham khảo; không xác nhận địa chỉ hay vị trí thực tế.")
            return
        }
    }
}
// Project each comparison result independently, retaining the same scope and
// location-quality caveats. A missing/invalid scope never becomes zero.
func projectEnterpriseComparison(item mcpagent.Evidence, add func(string,assistant.Evidence), note func(string)) {
    var out struct { Status string `json:"status"`; Results []json.RawMessage `json:"results"`; Note string `json:"note"` }
    if json.Unmarshal(item.Data,&out)!=nil || len(out.Results)>4 {return}
    if out.Note!="" {note(out.Note)}
    if out.Status=="partial" {note("Có địa bàn chưa có dữ liệu hoặc nằm ngoài phạm vi; không dùng làm số 0 để so sánh.")}
    for _, raw:=range out.Results {
        sub:=item
        sub.Data=raw
        projectEnterprise(sub,add,note)
    }
}

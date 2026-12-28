package mcpbridge

import (
	"encoding/json"
	"fmt"
	"math"

	"app/internal/assistant"
	"app/internal/assistant/tools"
)

// Project bounded, sourced cells only. An empty radius result is a scoped
// observation, never a count of all real infrastructure or proof of absence.
func projectAccessibility(raw json.RawMessage,add func(string,assistant.Evidence),note func(string)) {
	var out tools.AreaAccessibilityOutput
	if json.Unmarshal(raw,&out)!=nil || out.BoundaryCode!="vn_admin_2025_34" ||
		out.RadiusM<1 || out.RadiusM>25000 || math.IsNaN(out.RadiusM) || math.IsInf(out.RadiusM,0) ||
		out.Method!="straight_line_from_area_point_on_surface_to_osm_geometry" || len(out.Cells)>8 {
		note("Không đọc được dữ liệu khoảng cách OSM đã xác minh.")
		return
	}
	note(out.Message)
	for _, cell:=range out.Cells {
		if cell.AreaID<=0 || cell.AreaName=="" {note("Chưa xác minh được địa bàn hoặc hình học.");continue}
		area:=&tools.MarketAreaReference{ID:cell.AreaID,Code:cell.AreaCode,Name:cell.AreaName,FullName:cell.AreaName,
			AdminLevel:cell.AdminLevel,BoundaryCode:out.BoundaryCode}
		if cell.Status!="found" || cell.Nearest==nil || cell.MatchCount==nil || *cell.MatchCount<1 {
			if cell.Status=="no_match_in_radius" {
				note(fmt.Sprintf("%s · %s: chưa tìm thấy đối tượng OSM trong bán kính %s m; không kết luận ngoài phạm vi này.",cell.AreaName,cell.FeatureType,screenVNNumber(out.RadiusM,2)))
			} else {note(cell.AreaName+" · "+cell.FeatureType+": chưa xác minh được kết quả khoảng cách.")}
			continue
		}
		n:=cell.Nearest
		if n.FeatureType!=cell.FeatureType || n.OSMID<=0 || n.SourceSnapshot=="" || n.Measure<0 ||
			n.Measure>out.RadiusM || math.IsNaN(n.Measure) || math.IsInf(n.Measure,0) {continue}
		name:=n.Name
		if name=="" {name="Đối tượng OSM chưa có tên"}
		radiusLabel:=""
		if out.RadiusDefaulted {radiusLabel=" (mặc định)"}
		fact:=fmt.Sprintf("%s · %s: %s đối tượng OSM trong bán kính %s m%s; gần nhất ghi nhận %s cách điểm đại diện %s m đường chim bay tới hình học. Snapshot của đối tượng gần nhất: %s. Không phải khoảng cách đường bộ, thời gian di chuyển hoặc xác nhận lối vào.",
			cell.AreaName,cell.FeatureType,screenVNNumber(float64(*cell.MatchCount),0),screenVNNumber(out.RadiusM,2),radiusLabel,
			name,screenVNNumber(n.Measure,2),n.SourceSnapshot)
		url:=""
		switch n.OSMType {
		case "n","node": url=fmt.Sprintf("https://www.openstreetmap.org/node/%d",n.OSMID)
		case "w","way": url=fmt.Sprintf("https://www.openstreetmap.org/way/%d",n.OSMID)
		case "r","relation": url=fmt.Sprintf("https://www.openstreetmap.org/relation/%d",n.OSMID)
		}
		add("analyze_area_accessibility",assistant.Evidence{Kind:"osm",Area:area,CatalogText:fact,DisplayValue:fact,
			OSM:&assistant.OSMEvidence{IsFeature:true,FeatureID:n.ID,FeatureURL:url,FeatureType:n.FeatureType,Label:name,Snapshot:n.SourceSnapshot}})
	}
}

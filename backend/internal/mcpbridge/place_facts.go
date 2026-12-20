package mcpbridge

import (
 "encoding/json"
 "fmt"
 "strings"

 "app/internal/assistant"
 "app/internal/assistant/tools"
 "app/internal/domains"
 dbgen "app/internal/platform/database/sqlc"
)

func projectPlaceTool(tool string, raw json.RawMessage, add func(string, assistant.Evidence), note func(string)) bool {
 bad := func() { note("Không đọc được kết quả của " + tool + ".") }
 decode := func(dst any) bool {
  if string(raw) == "null" || json.Unmarshal(raw,dst)!=nil { bad(); return false }
  return true
 }
 catalog := func(kind, prefix string, value any, area *tools.MarketAreaReference) {
  b,err := json.Marshal(value)
  if err!=nil || len(b)>4096 { return }
  add(tool, assistant.Evidence{Kind:kind, CatalogText:prefix+" "+string(b), Area:area})
 }
 observation := func(area tools.MarketAreaReference, o tools.AreaIndicatorObservation, display string) {
  if o.IndicatorCode=="" || o.Year<=0 || o.Unit=="" || (o.Source.Name=="" && o.Source.Table=="") {
   note("Có kết quả thiếu mã chỉ tiêu, năm, đơn vị hoặc nguồn nên không dùng làm số liệu.")
   return
  }
  add(tool,assistant.Evidence{Kind:"indicator",Area:&area,Observation:&o,DisplayValue:display})
 }
 osmFeature := func(f domains.OSMFeature, extra string) {
  if f.OSMID<=0 || f.FeatureType=="" { return }
  url := ""
  switch f.OSMType {
  case "node","way","relation":
   url=fmt.Sprintf("https://www.openstreetmap.org/%s/%d",f.OSMType,f.OSMID)
  }
  label:=f.Name
  if label=="" { label=f.FeatureType }
  add(tool,assistant.Evidence{Kind:"osm",DisplayValue:strings.TrimSpace(label+" "+extra),
   OSM:&assistant.OSMEvidence{IsFeature:true,FeatureID:f.ID,FeatureURL:url,FeatureType:f.FeatureType,Label:label,Snapshot:f.SourceSnapshot}})
 }

 switch tool {
 case "resolve_admin_area","resolve_admin_area_at_date":
  var r tools.ResolveAdminAreaOutput
  if !decode(&r) { break }
  if len(r.Candidates)>1 { note("Phân giải địa bàn trả nhiều ứng viên, không tự chọn nếu chưa đủ phân biệt.") }
  if len(r.Candidates)==0 { note("Không tìm thấy địa bàn trong bộ địa giới đã tra.") }
  for _, c:=range r.Candidates {
   if c.ID<=0 || c.Code=="" { continue }
   a:=tools.MarketAreaReference{ID:c.ID,Code:c.Code,Name:c.Name,FullName:c.FullName,AdminLevel:c.AdminLevel,BoundaryCode:r.BoundaryCode}
   if c.ParentName!=nil { a.ParentName=*c.ParentName }
   catalog("geography","Ứng viên từ danh mục địa giới:",c,&a)
  }
 case "get_admin_area":
  var r domains.AdminAreaDetail
  if !decode(&r) || r.ID<=0 || r.Code=="" { break }
  a:=tools.MarketAreaReference{ID:r.ID,Code:r.Code,Name:r.Name,FullName:r.FullName,AdminLevel:r.AdminLevel,BoundaryCode:r.BoundaryCode,BoundaryName:r.BoundaryName}
  if r.ParentName!=nil { a.ParentName=*r.ParentName }
  catalog("geography","Thông tin từ danh mục địa giới:",a,&a)
 case "get_locality_boundary":
  var r dbgen.GetAssistantLocalityBoundaryRow
  if decode(&r) && r.BoundaryCode!="" && r.AreaKm2>0 { catalog("geography","Diện tích km² ước tính từ polygon, không phải thống kê chính thức:",r,nil) }
 case "get_boundary_coverage":
  var r domains.BoundaryCoverage
  if decode(&r) && r.BoundaryCode!="" { catalog("catalog","Độ phủ kho GIS theo bộ địa giới/cấp hành chính; không phải thống kê chính thức:",r,nil) }
 case "list_boundary_sets","list_provinces","list_wards","list_locality_neighbors","list_province_lineage","list_indicator_coverage","list_indicator_years","list_osm_snapshots","list_osm_feature_wards":
  var rows []map[string]json.RawMessage
  if !decode(&rows) { break }
  if len(rows)==0 { note("Không có bản ghi của "+tool+" trong phạm vi truy vấn; không suy ra không tồn tại ngoài kho.") }
  kind, prefix := "geography","Bản ghi danh mục GIS:"
  switch tool {
  case "list_indicator_coverage","list_indicator_years":
   kind,prefix="catalog","Độ phủ hoặc năm có bản ghi chỉ tiêu, không phải giá trị quan sát:"
  case "list_osm_snapshots":
   kind,prefix="catalog","Ngày quan sát bản OSM, không phải ngày hiệu lực địa giới:"
  case "list_osm_feature_wards":
   kind,prefix="catalog","Xã/phường giao với đối tượng đã lập bản đồ OpenStreetMap:"
  case "list_locality_neighbors":
   prefix="Địa phương cùng cấp có đoạn ranh giới chung theo dữ liệu GIS:"
  case "list_province_lineage":
   prefix="Đối chiếu địa giới; không suy ra hiệu lực văn bản:"
  }
  for _, row:=range rows { if len(row)>0 { catalog(kind,prefix,row,nil) } }
 case "get_indicator_definition":
  var r tools.GetIndicatorDefinitionOutput
  if decode(&r) && r.Indicator.Code!="" { catalog("catalog","Định nghĩa và nguồn chỉ tiêu, không phải số đo địa bàn:",r,nil) }
 case "list_available_years":
  var r tools.ListAvailableYearsOutput
  if !decode(&r) { break }
  if len(r.Years)==0 { note("Không tìm thấy năm dữ liệu cho địa bàn đã tra.") } else {
   catalog("catalog","Năm có bản ghi trong kho; không đảm bảo mọi chỉ tiêu đều có:",r,&r.Area)
  }
 case "get_area_highlights":
  var r tools.GetAreaHighlightsOutput
  if !decode(&r) { break }
  if len(r.Highlights)==0 { note("Chưa có chỉ tiêu nổi bật trong phạm vi dữ liệu đã tra.") }
  for _, h:=range r.Highlights {
    observation(r.Area,tools.AreaIndicatorObservation{IndicatorCode:h.Indicator.Code,IndicatorName:h.Indicator.Name,Year:r.Year,Value:h.Value,Unit:h.Unit,Source:h.Source},fmt.Sprintf("Hạng %d · %v %s",h.Rank,h.Value,h.Unit))
  }
 case "screen_areas":
  var r tools.ScreenAreasOutput
  if !decode(&r) { break }
  if len(r.Items)==0 { note("Không có địa bàn khớp các ngưỡng trong tập dữ liệu đã tra; không phải kết luận đầu tư.") }
  if r.Total>int64(len(r.Items)) { note("Kết quả lọc chỉ là một trang, không phải danh sách đầy đủ.") }
  for _, item:=range r.Items {
   a:=tools.MarketAreaReference{ID:item.AreaID,Code:item.Code,Name:item.Name,FullName:item.FullName,BoundaryCode:r.Boundary.Code,BoundaryName:r.Boundary.Name}
   for _, v:=range item.Values {
    observation(a,tools.AreaIndicatorObservation{IndicatorCode:v.IndicatorCode,Year:r.Year,Value:v.Value,Unit:v.Unit,Source:v.Source},"")
   }
  }
 case "get_area_osm_summary":
  var r domains.OSMSummary
  if !decode(&r) { break }
  a:=tools.MarketAreaReference{ID:r.AreaID,Code:r.AreaCode,Name:r.AreaName,AdminLevel:r.AdminLevel}
  n:=0
  for _, row:=range r.Items {
   if row.FeatureCount<=0 || row.FeatureType=="" { continue }
   snapshot:=row.SourceSnapshot
   if snapshot=="" { snapshot=r.Snapshot }
   display:=fmt.Sprintf("%d đối tượng được lập bản đồ OpenStreetMap",row.FeatureCount)
   if row.LengthKM!=nil { display+=fmt.Sprintf(", khoảng %.2f km",*row.LengthKM) }
   if row.AreaKM2!=nil { display+=fmt.Sprintf(", khoảng %.2f km²",*row.AreaKM2) }
   add(tool,assistant.Evidence{Kind:"osm",Area:&a,DisplayValue:display,OSM:&assistant.OSMEvidence{
    FeatureType:row.FeatureType,Label:row.FeatureType,FeatureCount:row.FeatureCount,LengthKM:row.LengthKM,AreaKM2:row.AreaKM2,Snapshot:snapshot}})
   n++
  }
  if n==0 { note("Chưa có đối tượng trong dữ liệu OpenStreetMap đã tra; không kết luận số lượng thực là 0.") }
 case "list_area_osm_features":
  var r domains.AreaOSMFeatureList
  if !decode(&r) { break }
  if len(r.Features)==0 { note("Chưa có đối tượng OSM phù hợp trong phạm vi đã tra, không khẳng định không tồn tại.") }
  if r.Total>int64(len(r.Features)) { note("Danh sách OSM đã phân trang.") }
  for _, f:=range r.Features { osmFeature(f,"· OpenStreetMap") }
 case "search_named_osm":
  var rows []domains.OSMFeature
  if !decode(&rows) { break }
  if len(rows)==0 { note("Không tìm thấy tên phù hợp trong dữ liệu OpenStreetMap đã tra.") }
  for _, f:=range rows { osmFeature(f,"· OpenStreetMap") }
 case "get_area_osm_feature","get_osm_feature_by_id":
  var r domains.OSMFeatureDetail
  if decode(&r) { osmFeature(r.OSMFeature,"· OpenStreetMap") }
 case "list_nearby_osm","rank_area_osm":
  var r domains.OSMSpatialResults
  if !decode(&r) { break }
  if len(r.Items)==0 { note("Không tìm thấy bản ghi OSM phù hợp hoặc có phép đo trong phạm vi đã tra.") }
  if r.Total>int64(len(r.Items)) { note("Danh sách không đầy đủ; bị giới hạn hoặc có đối tượng chưa đo được.") }
  for _, item:=range r.Items {
   if tool=="list_nearby_osm" {
    osmFeature(item.OSMFeature,fmt.Sprintf("· %.2f m đường chim bay (OpenStreetMap)",item.Measure))
   } else {
    unit:=""
    switch item.FeatureType {
    case "peak": unit="m độ cao"
    case "water_body": unit="km² phần giao địa bàn"
    }
    if unit!="" { osmFeature(item.OSMFeature,fmt.Sprintf("· %.2f %s (OpenStreetMap)",item.Measure,unit)) }
   }
  }
 case "distance_to_osm":
  var r domains.OSMSpatialDistance
  if decode(&r) { catalog("catalog","Khoảng cách OpenStreetMap tính bằng mét, đường chim bay; không phải độ dài hành trình:",r,nil) }
 case "get_osm_geometry":
  var r domains.OSMSpatialGeometry
  if decode(&r) {
   if !r.HasMembership { note("Chưa xác minh phần giao của đối tượng OSM với địa bàn.") }
   m:=map[string]float64{"longitude":r.Longitude,"latitude":r.Latitude}
   if r.AreaKM2>0 { m["area_km2"]=r.AreaKM2 }
   if r.HasMembership && r.IntersectionAreaKM2>0 { m["intersection_area_km2"]=r.IntersectionAreaKM2 }
   catalog("catalog","Tọa độ đại diện và diện tích km² tính từ hình học OpenStreetMap:",m,nil)
  }
 case "list_historical_osm":
  var r domains.HistoricalOSMList
  if !decode(&r) { break }
  if !r.Available || r.ObservedAt=="" || !r.HasPolygon {
   note("Thiếu snapshot OSM lịch sử hoặc polygon địa giới yêu cầu; không thay bằng OSM hiện tại.")
   break
  }
  if r.Truncated { note("Danh sách OSM lịch sử đã bị giới hạn.") }
  if len(r.Features)==0 { note("Snapshot lịch sử không có bản ghi khớp; không khẳng định địa bàn không có đối tượng.") }
  for _, f:=range r.Features {
   osmFeature(domains.OSMFeature{OSMType:f.OSMType,OSMID:f.OSMID,FeatureType:f.FeatureType,Name:f.Name,SourceSnapshot:r.ObservedAt},"· snapshot lịch sử OpenStreetMap "+r.ObservedAt)
  }
 default:
  return false
 }
 return true
}


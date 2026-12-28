package mcpbridge

import (
	"encoding/json"
	"strings"
	"testing"

	"app/internal/assistant"
	"app/internal/assistant/tools"
	"app/internal/domains"
)

func TestAccessibilityProjectionOnlyMeasuredCells(t *testing.T) {
	count:=int64(4)
	payload:=tools.AreaAccessibilityOutput{Status:"partial",BoundaryCode:"vn_admin_2025_34",RadiusM:5000,RadiusDefaulted:true,
		Method:"straight_line_from_area_point_on_surface_to_osm_geometry",Cells:[]tools.AreaAccessibilityCell{
			{AreaID:1,AreaName:"Phường thử",AreaCode:"20209",AdminLevel:3,FeatureType:"port",Status:"found",MatchCount:&count,Nearest:&domains.OSMSpatialItem{
				Measure:123.45,OSMFeature:domains.OSMFeature{ID:7,OSMID:88,OSMType:"n",FeatureType:"port",Name:"Cảng thử",SourceSnapshot:"vietnam-261201"},
			}},
			{AreaID:1,AreaName:"Phường thử",FeatureType:"airport",Status:"no_match_in_radius"},
			{AreaID:1,AreaName:"Phường thử",FeatureType:"hospital",Status:"query_error"},
		}}
	raw,err:=json.Marshal(payload)
	if err!=nil {t.Fatal(err)}
	var rows []assistant.Evidence
	var notes []string
	projectAccessibility(raw,func(_ string,e assistant.Evidence){rows=append(rows,e)},func(s string){notes=append(notes,s)})
	if len(rows)!=1 || rows[0].OSM==nil || rows[0].OSM.FeatureURL!="https://www.openstreetmap.org/node/88" ||
		!strings.Contains(rows[0].CatalogText,"123,45") || !strings.Contains(rows[0].CatalogText,"đường chim bay") {
		t.Fatalf("bad projection: %+v",rows)
	}
	if !strings.Contains(strings.Join(notes," "),"chưa tìm thấy") || !strings.Contains(strings.Join(notes," "),"chưa xác minh") {t.Fatal(notes)}
}

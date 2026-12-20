package mcpbridge

import (
 "encoding/json"
 "strings"
 "testing"

 "app/internal/assistant"
)

func TestPlaceProjectionSeparatesOSMHistoryGapFromFacts(t *testing.T) {
 var result []assistant.Evidence
 var notes []string
 add:=func(_ string,e assistant.Evidence){result=append(result,e)}
 note:=func(s string){notes=append(notes,s)}
 handled:=projectPlaceTool("list_historical_osm",json.RawMessage(`{"Available":false,"Features":[{"OSMType":"way","OSMID":4,"FeatureType":"water_body","Name":"Hồ A"}]}`),add,note)
 if !handled || len(result)!=0 || len(notes)!=1 || !strings.Contains(notes[0],"lịch sử") { t.Fatalf("handled=%v facts=%v notes=%v",handled,result,notes) }
 projectPlaceTool("list_historical_osm",json.RawMessage(`{"Available":true,"HasPolygon":true,"ObservedAt":"2024-01-01","Features":[{"OSMType":"way","OSMID":4,"FeatureType":"water_body","Name":"Hồ A"}]}`),add,note)
 if len(result)!=1 || result[0].OSM==nil || result[0].OSM.Snapshot!="2024-01-01" || result[0].OSM.FeatureURL!="https://www.openstreetmap.org/way/4" { t.Fatalf("unexpected evidence %+v", result) }
}
func TestPlaceProjectionCoverageIsNotObservation(t *testing.T) {
 var result []assistant.Evidence
 projectPlaceTool("get_boundary_coverage",json.RawMessage(`{"boundary_code":"vn_admin_2025_34","admin_level":1,"area_count":34,"polygon_count":32,"osm_linked_area_count":25}`),func(_ string,e assistant.Evidence){ result=append(result,e) },func(string){})
 if len(result)!=1 || result[0].Kind!="catalog" || result[0].Observation!=nil || !strings.Contains(result[0].CatalogText,"không phải thống kê chính thức") { t.Fatalf("unexpected evidence %+v",result) }
}


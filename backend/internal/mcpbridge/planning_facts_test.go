package mcpbridge

import (
    "encoding/json"
    "strings"
    "testing"

    "app/internal/assistant"
    "app/internal/domains"
    "app/internal/mcpagent"
)

func TestPlanningProjectionSnapshotStates(t *testing.T) {
    run := int64(91)
    captured := "2026-12-23T00:00:00Z"
    source := "https://thongtinquyhoachxaydung.danang.gov.vn/arcgis/rest/services/SoXayDung/QuyHoachDoThi/MapServer/4"
    value := domains.PlanningLookupResult{BoundaryCode:"vn_admin_2025_34",Longitude:108.2,Latitude:16.06,
        Layers:[]domains.PlanningLookupLayer{
            {LayerID:3,Status:"not_imported"},
            {LayerID:4,Name:"Quy hoạch chi tiết",Status:"matched",RunID:&run,CapturedAt:&captured,SourceURL:&source,
                Features:[]domains.PlanningLookupFeature{{LayerID:4,RunID:run,FeatureID:52,ObjectID:12,CategoryCode:"ODT",RendererLabel:"Đất ở",OnBoundary:true,Properties:json.RawMessage(`{"TenLoaiDat":"Đất ở"}`)}}},
            {LayerID:5,Status:"no_match",RunID:&run,CapturedAt:&captured,SourceURL:&source},
        }}
    rows, notes := projectSources([]mcpagent.Evidence{rawTool(t,"get_planning_at_point",struct{domains.PlanningLookupResult; Origin string `json:"origin"`}{value,"vietmap_address"}),
        rawTool(t,"search_planning_location",map[string]any{"status":"ok","exact_token":"secret-token"})})
    if len(rows)!=2 { t.Fatalf("evidence=%d; notes=%v",len(rows),notes) }
    if !strings.Contains(strings.Join(notes," "),"chưa nhập dữ liệu") { t.Fatal(notes) }
    var fact assistant.Evidence
    if err:=json.Unmarshal(rows[0].Data,&fact);err!=nil { t.Fatal(err) }
    if fact.SourceURL!=source || !strings.Contains(fact.CatalogText,"OBJECTID=12") ||
        !strings.Contains(fact.CatalogText,"ODT") || !strings.Contains(fact.CatalogText,"trên biên polygon") {
        t.Fatalf("bad fact: %+v",fact)
    }
    if strings.Contains(fact.CatalogText,"108.2") || strings.Contains(fact.CatalogText,"16.06") { t.Fatal("provider coordinates persisted") }
    if strings.Contains(string(rows[0].Data),"secret-token") || strings.Contains(strings.Join(notes," "),"secret-token") {
        t.Fatal("planner token leaked")
    }
    if validateClaim("Địa điểm này được phép xây dựng",[]string{fact.ID},map[string]assistant.Evidence{fact.ID:fact}) {
        t.Fatal("planning snapshot cannot prove permits")
    }
}

func TestPlanningToolsRemainVisibleAcrossCatalogs(t *testing.T) {
    for _, domain := range []string{"general","legal","advisory","planning","osm","market","enterprise","geography"} {
        scope:=toolsForDomain(domain)
        for _, tool:=range []string{"search_planning_location","resolve_planning_location","get_planning_at_point"} {
            if !scope[tool] { t.Errorf("%s missing %s",domain,tool) }
        }
    }
}

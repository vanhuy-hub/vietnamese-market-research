package mcpquery

import (
    "app/internal/assistant/tools"
    "app/internal/domains"
    dbgen "app/internal/platform/database/sqlc"
    "context"
    "encoding/json"
    "testing"
)
type wardRankFixture struct{CatalogReader}
func(wardRankFixture) ListMarketIndicatorsByCodes(context.Context,[]string)([]dbgen.ListMarketIndicatorsByCodesRow,error){return []dbgen.ListMarketIndicatorsByCodesRow{{Code:tools.WardIncomeCode}},nil}
func(wardRankFixture) GetMarketAreaByID(context.Context,int64)(dbgen.GetMarketAreaByIDRow,error){return dbgen.GetMarketAreaByIDRow{ID:48,Code:"48",Name:"Đà Nẵng",FullName:"Thành phố Đà Nẵng",AdminLevel:1,BoundaryCode:tools.WardMetricBoundary},nil}
func TestWardTargetRankUsesFullFilteredScope(t *testing.T){
    wards:=[]domains.WardSummary{};for i,row:=range []struct{n,typ string;v float64}{{"A","ward",95},{"B","commune",99},{"C","ward",80},{"D","ward",85}}{
        b,_:=json.Marshal([]map[string]any{{"metric_key":"annual:income_per_capita_annual:1:triệu đồng/người/năm","metric_name":"Thu nhập","unit":"triệu đồng/người/năm","period_key":"2026","period_label":"Năm 2026","source_name":"QĐ 6019","value":row.v}})
        wards=append(wards,domains.WardSummary{ID:int64(i+1),Code:row.n,Name:row.n,FullName:row.n,AdminLevel:3,AdminType:row.typ,ParentCode:"48",ParentID:48,ComparisonMetrics:b})
    }
    s:=Service{DB:wardRankFixture{},ResolveArea:func(context.Context,tools.ResolveAdminAreaInput)(tools.ResolveAdminAreaOutput,error){return tools.ResolveAdminAreaOutput{Candidates:[]tools.AdminAreaCandidate{{ID:48,Name:"Đà Nẵng",FullName:"Thành phố Đà Nẵng",AdminLevel:1}}},nil},ListWards:func(context.Context,string,string)([]domains.WardSummary,error){return wards,nil}}
    r,err:=s.Query(context.Background(),IndicatorQuery{Operation:"rank",Indicators:[]string{tools.WardIncomeCode},RankParent:"Thành phố Đà Nẵng",RankTarget:"C",WardType:"ward",Year:2026,Limit:1});if err!=nil{t.Fatal(err)}
    if r.Status!="ok"||len(r.WardFacts)!=1||r.WardFacts[0].Rank!=3||r.WardRankCoverage.WithData!=3||r.WardRankCoverage.Total!=3{t.Fatalf("wrong target rank: %+v",r)}
}

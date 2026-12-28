package tools

import (
    "app/internal/domains"
    "context"
    "encoding/json"
    "testing"
)

func wardMetricFixture(id int64,typ string,pop,inc *float64)domains.WardSummary{
    metrics:=[]map[string]any{
        {"metric_key":"snapshot:danang_map_ward_population","metric_name":"Dân số","unit":"người","period_key":"snapshot:7","period_label":"Bản chụp 2026","source_name":"Bản đồ Đà Nẵng","value":pop},
        {"metric_key":"annual:income_per_capita_annual:9:triệu đồng/người/năm","metric_name":"Thu nhập bình quân","unit":"triệu đồng/người/năm","period_key":"2026","period_label":"Năm 2026","source_name":"QĐ 6019/QĐ-UBND","value":inc},
    }
    raw,_:=json.Marshal(metrics);return domains.WardSummary{ID:id,Code:map[int64]string{1:"00001",2:"00002",3:"00003",4:"00004",5:"00005"}[id],Name:"Đơn vị",FullName:"Đơn vị",AdminLevel:3,AdminType:typ,ParentID:48,ParentCode:"48",ComparisonMetrics:raw}
}
func number(v float64)*float64{return &v}
func TestWardMetricScreenAndBeforeLimitAndMissing(t *testing.T){
    wards:=[]domains.WardSummary{wardMetricFixture(1,"ward",number(90000),number(60)),wardMetricFixture(2,"ward",number(60000),number(80)),wardMetricFixture(3,"commune",number(70000),number(90)),wardMetricFixture(4,"ward",number(80000),nil),wardMetricFixture(5,"ward",number(51000),number(72))}
    tool:=ScreenAreasTool{ListWards:func(context.Context,string,string)([]domains.WardSummary,error){return wards,nil}}
    in:=ScreenAreasInput{AdminLevel:3,ParentAreaID:48,Year:2026,WardType:"ward",AllowMixedPeriods:true,Limit:1,Criteria:[]ScreenAreaCriterionInput{{IndicatorCode:"danang_map_ward_population",Operator:"gt",Threshold:50000},{IndicatorCode:WardIncomeCode,Operator:"gt",Threshold:70}}}
    got,err:=tool.Execute(context.Background(),in);if err!=nil{t.Fatal(err)};screen:=got.WardScreen
    if screen==nil||screen.Total!=4||screen.Missing!=1||screen.Evaluated!=3||screen.Matched!=2||len(screen.Rows)!=1||screen.Rows[0].Area.ID!=2||!screen.MixedPeriods{t.Fatalf("wrong screening: %+v",screen)}
    f:=screen.Rows[0].Facts;if f[0].Year!=0||f[1].Year!=2026||f[0].PeriodKey==f[1].PeriodKey{t.Fatalf("lost period provenance: %+v",f)}
    in.AllowMixedPeriods=false;if _,err=tool.Execute(context.Background(),in);err==nil{t.Fatal("mixed periods allowed without explicit request")}
}
func TestWardMetricFactsNeverReplaceMissingOrMixSources(t *testing.T){
    wards:=[]domains.WardSummary{wardMetricFixture(1,"ward",number(50000),number(70)),wardMetricFixture(2,"ward",number(80000),nil)}
    rows,err:=ReadWardMetricFacts(wards,WardIncomeCode,2026);if err!=nil||len(rows)!=1||rows[0].Year!=2026{t.Fatalf("rows=%+v err=%v",rows,err)}
    rows,err=ReadWardMetricFacts(wards,WardIncomeCode,2025);if err!=nil||len(rows)!=0{t.Fatalf("unexpected 2025 row: %+v",rows)}
    wards=append(wards,wards[0]);if _,err=ReadWardMetricFacts(wards,WardIncomeCode,2026);err==nil{t.Fatal("duplicate ward accepted")}
}

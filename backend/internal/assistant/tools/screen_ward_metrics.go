package tools

import (
    "context"
    "fmt"
    "math"
    "sort"
    "strings"
)

type WardMetricScreenRow struct {
    Area MarketAreaReference `json:"area"`
    Facts []WardMetricFact `json:"facts"`
}
type WardMetricScreen struct {
    WardType string `json:"ward_type"`
    MixedPeriods bool `json:"mixed_periods"`
    Total int `json:"total"`
    Evaluated int `json:"evaluated"`
    Missing int `json:"missing"`
    Matched int `json:"matched"`
    Offset int `json:"offset"`
    Criteria []ScreenAreaCriterionInput `json:"criteria"`
    Rows []WardMetricScreenRow `json:"rows"`
}

func (tool *ScreenAreasTool) screenWardMetrics(ctx context.Context,in ScreenAreasInput,sortCode string)(ScreenAreasOutput,error){
    if tool.ListWards==nil || in.AdminLevel!=3 || in.ParentAreaID<=0 || (in.BoundaryCode!="" && in.BoundaryCode!=WardMetricBoundary) {return ScreenAreasOutput{},fmt.Errorf("current Da Nang parent and admin_level=3 required")}
    if !ValidWardType(in.WardType) || len(in.Criteria)<1 || len(in.Criteria)>6 || in.Year<0 || (in.Year!=0&&(in.Year<1800||in.Year>2200)){return ScreenAreasOutput{},fmt.Errorf("invalid ward type, criteria or year")}
    codes:=[]string{}; required:=map[string]bool{}
    add:=func(code string)error{if !IsWardPeerMetric(code){return fmt.Errorf("unsupported ward metric: %s",code)};if !required[code]{codes=append(codes,code);required[code]=true};return nil}
    for i:=range in.Criteria {c:=&in.Criteria[i];c.IndicatorCode=strings.ToLower(strings.TrimSpace(c.IndicatorCode));c.Operator=strings.ToLower(strings.TrimSpace(c.Operator));switch c.Operator{case "gt","gte","lt","lte","eq":default:return ScreenAreasOutput{},fmt.Errorf("invalid operator")};if math.IsNaN(c.Threshold)||math.IsInf(c.Threshold,0){return ScreenAreasOutput{},fmt.Errorf("non-finite threshold")};if e:=add(c.IndicatorCode);e!=nil{return ScreenAreasOutput{},e}}
    if e:=add(sortCode);e!=nil{return ScreenAreasOutput{},e}
    nonAnnual:=required["area"]||required["danang_map_ward_population"]||required["danang_map_ward_population_density"]
    annual:=required[WardIncomeCode]
    mixed:=nonAnnual&&annual
    if mixed&&!in.AllowMixedPeriods{return ScreenAreasOutput{},fmt.Errorf("allow_mixed_periods=true required for snapshot/geography and annual metrics; their periods differ")}
    if nonAnnual&&!annual&&in.Year!=0{return ScreenAreasOutput{},fmt.Errorf("snapshot/geographic area has no statistical year")}
    if annual&&in.Year==0{return ScreenAreasOutput{},fmt.Errorf("year is required for annual income screening")}
    limit,offset:=int(in.Limit),int(in.Offset);if limit==0{limit=10};if limit<1||limit>30||offset<0{return ScreenAreasOutput{},fmt.Errorf("invalid pagination")}
    direction:=strings.ToLower(strings.TrimSpace(in.SortDirection));if direction==""{direction="desc"};if direction!="asc"&&direction!="desc"{return ScreenAreasOutput{},fmt.Errorf("invalid sort direction")}
    wards,e:=tool.ListWards(ctx,WardMetricBoundary,"48");if e!=nil{return ScreenAreasOutput{},e};if len(wards)==0{return ScreenAreasOutput{},fmt.Errorf("ward scope unavailable")}
    scope:=map[int64]bool{}; for _,w:=range wards{if w.ParentID!=in.ParentAreaID || w.ParentCode!="48" || w.AdminLevel!=3{return ScreenAreasOutput{},fmt.Errorf("parent_area_id does not resolve to current Da Nang")};if WardTypeMatches(in.WardType,w.AdminType){scope[w.ID]=true}}
    byArea:=map[int64]map[string]WardMetricFact{}
    for _,code:=range codes {if e:=ctx.Err();e!=nil{return ScreenAreasOutput{},e};facts,e:=ReadWardMetricFacts(wards,code,in.Year);if e!=nil{return ScreenAreasOutput{},e};for _,f:=range facts{if !scope[f.Area.ID]{continue};if byArea[f.Area.ID]==nil{byArea[f.Area.ID]=map[string]WardMetricFact{}};byArea[f.Area.ID][code]=f}}
    result:=WardMetricScreen{WardType:in.WardType,MixedPeriods:mixed,Total:len(scope),Offset:offset,Criteria:in.Criteria,Rows:[]WardMetricScreenRow{}}
    if result.WardType==""{result.WardType="all"}
    for id:=range scope {facts:=byArea[id];if len(facts)!=len(codes){result.Missing++;continue};result.Evaluated++;ok:=true;for _,c:=range in.Criteria{if !matchesScreenThreshold(facts[c.IndicatorCode].Value,c.Operator,c.Threshold){ok=false;break}};if !ok{continue};row:=WardMetricScreenRow{};for _,code:=range codes{row.Facts=append(row.Facts,facts[code]);row.Area=facts[code].Area};result.Rows=append(result.Rows,row)}
    sort.Slice(result.Rows,func(i,j int)bool{a,b:=result.Rows[i].Area,result.Rows[j].Area;av,bv:=byArea[a.ID][sortCode].Value,byArea[b.ID][sortCode].Value;if av==bv{return a.Code<b.Code};if direction=="asc"{return av<bv};return av>bv})
    result.Matched=len(result.Rows);if offset>=len(result.Rows){result.Rows=result.Rows[:0]}else{result.Rows=result.Rows[offset:min(offset+limit,len(result.Rows))]}
    return ScreenAreasOutput{Boundary:MarketBoundaryOutput{Code:WardMetricBoundary,Name:"Địa giới 34 tỉnh/thành"},Year:in.Year,Total:int64(result.Matched),SortDirection:direction,WardScreen:&result},nil
}

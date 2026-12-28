package mcpquery

import (
    "app/internal/assistant/tools"
    "context"
    "fmt"
    "sort"
    "strings"
)

func hasWardSnapshot(codes []string)bool{for _,code:=range codes{if tools.IsWardSnapshotCode(code){return true}};return false}
func wardAreas(areas []tools.MarketAreaReference)bool{if len(areas)==0{return false};for _,a:=range areas{if a.AdminLevel!=3||a.BoundaryCode!=tools.WardMetricBoundary{return false}};return true}

// Ward facts are separate cells carrying observation-specific provenance. No
// annual year is invented for a population snapshot or administrative area.
func(s Service) queryWardFacts(ctx context.Context,in IndicatorQuery,out QueryResult)(QueryResult,error){
    missing:=func(code,area,msg string){out.Issues=append(out.Issues,Issue{Code:"missing_ward_metric",Area:area,Indicator:code,Message:msg})}
    if s.ListWards==nil{return out,fmt.Errorf("ward metrics reader is not configured")}
    if !wardAreas(out.Areas){out.Status="invalid_request";missing("","","Snapshot metrics require verified current Da Nang wards, not province totals or old boundaries.");return out,nil}
    nonAnnual,annual:=false,false
    for _,code:=range out.Indicators{if tools.IsWardSnapshotCode(code)||code=="area"{nonAnnual=true}else{annual=true}}
    if nonAnnual&&annual&&!in.AllowMixedPeriods{out.Status="invalid_request";missing("","","Cần allow_mixed_periods=true khi lấy song song bản chụp/địa giới và chỉ tiêu theo năm. Không gộp chúng thành cùng kỳ.");return out,nil}
    if nonAnnual&&!annual&&in.Year!=0{out.Status="invalid_request";missing("","","Dữ liệu bản chụp/địa giới không có năm thống kê; bỏ year.");return out,nil}
    wards,err:=s.ListWards(ctx,tools.WardMetricBoundary,"48");if err!=nil{return out,err};if len(wards)==0{return out,fmt.Errorf("ward scope unavailable")}
    selected:=map[int64]bool{};for _,a:=range out.Areas{selected[a.ID]=true}
    for _,w:=range wards{if selected[w.ID]{delete(selected,w.ID)}}
    if len(selected)>0{out.Status="invalid_request";missing("","","Phạm vi bản chụp chỉ bao gồm xã/phường thuộc thành phố Đà Nẵng hiện tại.");return out,nil}
    out.Year=0;out.YearSelection="per_metric_period"
    for _,code:=range out.Indicators{
        if err:=ctx.Err();err!=nil{return out,err}
        if !tools.IsWardPeerMetric(code){missing(code,"","Chỉ tiêu chưa hỗ trợ trong cùng truy vấn bản chụp; dùng truy vấn annual riêng.");continue}
        facts,err:=tools.ReadWardMetricFacts(wards,code,in.Year);if err!=nil{return out,err}
        by:=map[int64]tools.WardMetricFact{};for _,f:=range facts{by[f.Area.ID]=f}
        for _,a:=range out.Areas{if f,ok:=by[a.ID];ok{out.WardFacts=append(out.WardFacts,f)}else{missing(code,a.FullName,"Không có quan sát đúng địa bàn và kỳ yêu cầu; không thay bằng 0.")}}
    }
    if nonAnnual&&annual {out.Issues=append(out.Issues,Issue{Code:"mixed_periods",Message:"Các chỉ tiêu có kỳ dữ liệu khác nhau; chỉ so sánh từng chỉ tiêu giữa các địa bàn, không tính tỷ lệ chung hoặc gọi cùng năm."})}
    out.Status=resultStatus(len(out.WardFacts),len(out.Issues));return out,nil
}

func(s Service) rankWardMetrics(ctx context.Context,in IndicatorQuery,out QueryResult,code string)(QueryResult,error){
    invalid:=func(msg string)(QueryResult,error){out.Status="invalid_request";out.Issues=append(out.Issues,Issue{Code:"invalid_ward_rank",Indicator:code,Message:msg});return out,nil}
    if !tools.IsWardPeerMetric(code)||in.RankParent==""||!tools.ValidWardType(in.WardType){return invalid("Xếp hạng có loại xã/phường hoặc mục tiêu hiện hỗ trợ bộ dữ liệu dân số, mật độ, diện tích địa giới và thu nhập Đà Nẵng; cần rank_parent.")}
    if out.BoundaryCode!=""&&out.BoundaryCode!=tools.WardMetricBoundary{return invalid("Chỉ hỗ trợ địa giới Đà Nẵng hiện tại.")}
    if code!=tools.WardIncomeCode&&in.Year!=0{return invalid("Chỉ tiêu bản chụp hoặc diện tích địa giới không có năm thống kê.")}
    parents,issues:=s.resolveAreas(ctx,[]string{in.RankParent},tools.WardMetricBoundary,out.Issues);out.Issues=issues;if err:=ctx.Err();err!=nil{return out,err}
    if len(parents)!=1||parents[0].Code!="48"||parents[0].AdminLevel!=1||parents[0].BoundaryCode!=tools.WardMetricBoundary{return invalid("rank_parent phải là thành phố Đà Nẵng.")}
    if s.ListWards==nil{return out,fmt.Errorf("ward metrics reader not configured")}
    wards,err:=s.ListWards(ctx,tools.WardMetricBoundary,"48");if err!=nil{return out,err};if len(wards)==0{return out,fmt.Errorf("ward scope unavailable")}
    scope:=map[int64]bool{};var targetIDs []int64
    target:=normalize(in.RankTarget)
    for _,w:=range wards{if w.ParentID!=parents[0].ID||w.ParentCode!="48"||w.AdminLevel!=3{return invalid("Địa giới không khớp tỉnh cha.")};if !tools.WardTypeMatches(in.WardType,w.AdminType){continue};scope[w.ID]=true;if target!=""&&(target==normalize(w.Name)||target==normalize(w.FullName)){targetIDs=append(targetIDs,w.ID)}}
    if target!=""&&len(targetIDs)!=1{return invalid("rank_target cần tên xã/phường duy nhất trong phạm vi; không tự chọn địa bàn gần đúng.")}
    facts,err:=tools.ReadWardMetricFacts(wards,code,in.Year);if err!=nil{return out,err}
    var ranked []tools.WardMetricFact;for _,f:=range facts{if scope[f.Area.ID]{ranked=append(ranked,f)}}
    sort.Slice(ranked,func(i,j int)bool{a,b:=ranked[i],ranked[j];if a.Value==b.Value{return a.Area.Code<b.Area.Code};if in.Order=="asc"{return a.Value<b.Value};return a.Value>b.Value})
    for i:=range ranked{if i==0||ranked[i].Value!=ranked[i-1].Value{ranked[i].Rank=i+1}else{ranked[i].Rank=ranked[i-1].Rank}}
    wardType:=strings.TrimSpace(in.WardType);if wardType==""{wardType="all"}
    out.WardRankCoverage=&tools.WardMetricCoverage{Total:len(scope),WithData:len(ranked),WardType:wardType,IndicatorCode:code}
    out.Areas=parents;out.BoundaryCode=tools.WardMetricBoundary;out.YearSelection="ward_metric_period";out.Year=0;if len(ranked)>0{out.Year=ranked[0].Year}
    if target!=""{for _,f:=range ranked{if f.Area.ID==targetIDs[0]{out.WardFacts=append(out.WardFacts,f);break}};if len(out.WardFacts)==0{out.Issues=append(out.Issues,Issue{Code:"target_missing_metric",Indicator:code,Area:in.RankTarget,Message:"Địa bàn này thiếu chỉ tiêu được xếp hạng."})}}else{limit:=int(in.Limit);if limit==0{limit=10};out.WardFacts=ranked[:min(limit,len(ranked))]}
    out.Status=resultStatus(len(out.WardFacts),len(out.Issues));return out,nil
}

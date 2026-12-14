package assistant

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"app/internal/assistant/tools"
	dbgen "app/internal/platform/database/sqlc"
)

type coverageReader interface {
	ListAssistantIndicatorCoverage(context.Context,dbgen.ListAssistantIndicatorCoverageParams)([]dbgen.ListAssistantIndicatorCoverageRow,error)
}

var (
	rankSize=regexp.MustCompile(`\b(?:top\s+([0-9]{1,3})|([0-9]{1,3})\s+(?:tinh|xa|phuong))\b`)
	screenOp=regexp.MustCompile(`(?i)(>=|<=|>|<|=|lớn hơn|cao hơn|thấp hơn|nhỏ hơn|ít nhất|tối đa|trên|dưới)\s*([0-9]+(?:[.,][0-9]+)*)`)
)

func rankingQuestion(q string)bool{
	return hasPhrase(q,"xep hang","thu hang","hang thu may","cao nhat","thap nhat","lon nhat","nho nhat","dung thu may","xep thu may") || rankSize.MatchString(q) && hasPhrase(q,"top")
}
// A cohort request ("top 5 tỉnh", "các xã của Bắc Ninh") takes
// precedence over inferred target detection.
func rankCohortQuestion(q string)bool{
	return rankSize.MatchString(q) || hasPhrase(q,"top","cao nhat","thap nhat","lon nhat","nho nhat",
		"cac tinh","cac xa","cac phuong","cac thanh pho","xa phuong","xa va phuong","cac dia ban")
}
func screeningQuestion(q string)bool{return screenOp.MatchString(q)&&!hasPhrase(foldQuestion(q),"cao nhat","thap nhat","lon nhat","nho nhat")}

func noIndicatorAtArea(area AreaContext)Result{
	if area.AdminLevel==3 {
		message:="Kho chưa có chỉ tiêu này cho "+areaLabel(area)+"."
		if area.ParentName!=""{message+=" Bạn có thể tra riêng số liệu của "+area.ParentName+"."}
		return Result{Status:"insufficient_evidence",Message:message}
	}
	return noMarketData(area.Name)
}

func (t Toolset) executeMarketScope(ctx context.Context,route Route)(Result,error){
	n:=foldQuestion(route.Question)
	level:=route.RankLevel
	areaTextInput:=route.Question+" "+route.AreaName+" "+strings.Join(route.AreaNames," ")
	wardScope:=wardLanguage(areaTextInput) && !hasPhrase(n,"cap tinh tren ca nuoc")
	if level==0 {
		level=1
		if wardScope{level=3}
	}
	target:=route.Intent==IntentIndicatorRanking && (route.RankTarget ||
		hasPhrase(n,"dung thu may","xep thu may","xep hang may","hang thu may","thu hang bao nhieu"))
	probeTarget:=route.Intent==IntentIndicatorRanking && (target || !rankCohortQuestion(n))
	var area AreaContext
	if route.Intent==IntentAreaScreening || route.Intent==IntentIndicatorRanking || (route.Intent==IntentIndicatorCoverage && level==3) {
		var areas []AreaContext
		var err error
		if probeTarget {
			areas,err=t.findMarketAreas(ctx,route)
			if err!=nil{return Result{},err}
			if len(areas)>0 || namedWardMention(foldQuestion(areaTextInput)) || route.AreaName!="" || len(route.AreaNames)>0{target=true}
		}
		if !target {
			areas,err=t.findProvinces(ctx,route)
			if err!=nil{return Result{},err}
		}
		if len(areas)==1 {
			area=areas[0]
			if target && route.RankLevel==0 {level=area.AdminLevel}
		}else if (level==3 || target) && route.Intent!=IntentIndicatorCoverage {
			out:=pendingMarket(route,"area","Hãy ghi rõ địa bàn cần xếp hạng hoặc tỉnh chứa các xã/phường cần tra.",nil)
			if len(areas)>1{out.Areas=candidateAreas(areas);out.Pending.AreaChoices=areas[:min(10,len(areas))]}
			return out,nil
		}
	}
	if area.BoundaryCode!="" {route.BoundaryCode=area.BoundaryCode}
	if level==3 && route.BoundaryCode==boundaryBefore2025 &&
		(route.Intent==IntentIndicatorRanking || route.Intent==IntentAreaScreening || route.Intent==IntentIndicatorCoverage) {
		return clarification("Xếp hạng, lọc và đo độ phủ cấp xã/phường hiện hỗ trợ bộ địa giới sau sáp nhập. Bạn vẫn có thể tra riêng một xã/phường theo bộ địa giới cũ nếu có dữ liệu."),nil
	}
	var parentID,targetID int64
	if level==3 {
		if area.AdminLevel==3 {parentID=area.ParentID}else{parentID=area.ID}
		if parentID<=0 && route.Intent!=IntentIndicatorCoverage {return pendingMarket(route,"area","Chọn tỉnh/thành phố cha trước khi tra xã/phường.",nil),nil}
	}
	if target {
		if area.ID<=0{return pendingMarket(route,"area","Bạn muốn xem thứ hạng của địa bàn nào?",nil),nil}
		if area.AdminLevel!=level{return clarification("Địa bàn được chọn không cùng cấp với bảng xếp hạng."),nil}
		targetID=area.ID
	}
	if route.Intent==IntentAreaScreening {
		return t.answerScreening(ctx,route,level,parentID)
	}
	code:=route.IndicatorCode
	if code=="" {
		terms,err:=t.ResolveIndicator.Terms(ctx)
		if err!=nil{return Result{},err}
		query:=route.IndicatorQuery
		if query==""{query=route.Question}
		codes:=tools.MatchTerms(terms,query)
		if len(codes)!=1{
			var areas []AreaContext
			if area.ID>0 {areas=[]AreaContext{area}}
			return pendingMarket(route,"indicator","Hãy ghi rõ tên một chỉ tiêu.",areas),nil
		}
		code=codes[0]
	}
	if route.Intent==IntentIndicatorDefinition{return t.answerIndicatorDefinition(ctx,code)}
	if t.Coverage==nil{return Result{},fmt.Errorf("thiếu tool độ phủ chỉ tiêu")}
	rows,err:=t.Coverage.ListAssistantIndicatorCoverage(ctx,dbgen.ListAssistantIndicatorCoverageParams{
		BoundaryCode:route.BoundaryCode,IndicatorCode:code,ParentAreaID:parentID,
		TotalOnly:route.Intent!=IntentIndicatorCoverage,
	})
	if err!=nil{return Result{},err}
	if route.Intent==IntentIndicatorCoverage {
		out:=Result{Status:"answered",Message:"Độ phủ trong kho số liệu (chỉ đếm địa bàn có dữ liệu).",
			Evidence:[]Evidence{{ID:"M1",Kind:"catalog",CatalogText:"Kho chỉ tiêu Market Atlas"}}}
		var lines []string
		for _,r:=range rows {
			if route.Year!=0 && route.Year!=r.PeriodYear{continue}
			if level==3 && r.AdminLevel!=3{continue}
			if len(lines)>=14{break}
			lines=append(lines,fmt.Sprintf("• %d: %s %s",r.PeriodYear,formatOSMCount(r.AreaCount),adminLevelLabel(r.AdminLevel)))
		}
		if len(lines)==0{return Result{Status:"insufficient_evidence",Message:"Chưa có độ phủ cho chỉ tiêu trong phạm vi đã chọn."},nil}
		out.Claims=[]Claim{{Text:strings.Join(lines,"\n"),EvidenceIDs:[]string{"M1"}}}
		return out,nil
	}
	year:=route.Year
	if year==0 {
		var targetYears map[int16]bool
		if targetID>0{
			available,err:=t.getIndicatorYears(ctx,[]AreaContext{area},[]string{code},0)
			if err!=nil{return Result{},err}
			targetYears=make(map[int16]bool)
			for _,y:=range available[targetID][code]{targetYears[y]=true}
		}
		for _,r:=range rows {
			if r.AdminLevel==level && r.AreaCount>=2 && (targetYears==nil || targetYears[r.PeriodYear]){
				year=r.PeriodYear
				break
			}
		}
	}
	if year==0{return Result{Status:"insufficient_evidence",Message:"Chưa có kỳ dữ liệu đủ ít nhất hai địa bàn để xếp hạng."},nil}
	order:=route.RankOrder
	if order==""{
		order="desc"
		if hasPhrase(n,"thap nhat","nho nhat","tang dan"){order="asc"}
	}
	limit:=route.RankLimit
	if limit==0{
		limit=5
		if len(rankSize.FindStringSubmatch(n))>0{
			m:=rankSize.FindStringSubmatch(n);raw:=m[1]+m[2]
			if v,e:=strconv.Atoi(raw);e==nil{limit=int32(v)}
		}else if hasPhrase(n,"cao nhat","thap nhat","lon nhat","nho nhat"){limit=1}
	}
	if target{limit=1}
	if limit<1 || limit>20{return clarification("Chọn từ 1 đến 20 địa bàn để hiển thị."),nil}
	if t.Rankings==nil{return Result{},fmt.Errorf("thiếu công cụ xếp hạng")}
	list,err:=t.Rankings.Execute(ctx,tools.ListAreaRankingsInput{IndicatorCode:code,Year:year,BoundaryCode:route.BoundaryCode,Order:order,
		Limit:limit,AdminLevel:level,ParentAreaID:parentID,TargetAreaID:targetID})
	if err!=nil{return Result{},err}
	if len(list.Items)==0{return Result{Status:"insufficient_evidence",Message:"Không có số liệu xếp hạng cùng đơn vị cho địa bàn và năm này."},nil}
	out:=Result{Status:"answered",Message:fmt.Sprintf("%s năm %d · %s · %s %s có dữ liệu.",list.Indicator.Name,year,list.Boundary.Name,formatOSMCount(list.Total),adminLevelLabel(level)),
		Market:&MarketContext{IndicatorCode:code,IndicatorCodes:[]string{code},Year:year,RankOrder:order,RankLimit:limit,RankLevel:level,BoundaryCode:list.Boundary.Code}}
	if area.ID>0{
		area.BoundaryCode=list.Boundary.Code
		out.Market.Areas=[]AreaContext{area}
	}
	for _,item:=range list.Items{
		ref:=tools.MarketAreaReference{ID:item.AreaID,Code:item.Code,Name:item.Name,FullName:item.FullName,AdminLevel:level,BoundaryCode:list.Boundary.Code}
		row:=tools.AreaIndicatorObservation{IndicatorCode:code,IndicatorName:list.Indicator.Name,Year:year,Value:item.Value,Unit:item.Unit,Source:item.Source}
		id:=addMarketEvidence(&out,ref,row)
		label:=item.Name
		if target{label=areaLabel(area)}
		out.Claims=append(out.Claims,Claim{Text:fmt.Sprintf("Hạng %d/%s: %s · %s.",item.Rank,formatOSMCount(list.Total),label,quantity(item.Value,item.Unit)),EvidenceIDs:[]string{id}})
	}
	return out,nil
}

	func (t Toolset) answerIndicatorDefinition(ctx context.Context,code string)(Result,error){
	if t.Definition==nil{return Result{},fmt.Errorf("thiếu công cụ định nghĩa chỉ tiêu")}
	out,err:=t.Definition.Execute(ctx,tools.GetIndicatorDefinitionInput{IndicatorCode:code})
	if err!=nil{return Result{},err}
	text:=strings.TrimSpace(out.Indicator.Description)
	if text==""{text="Chưa có mô tả chi tiết trong danh mục."}
	if out.Indicator.DefaultUnit!=""{text+=" Đơn vị: "+out.Indicator.DefaultUnit+"."}
	result:=Result{Status:"answered",Message:out.Indicator.Name,Market:&MarketContext{IndicatorCode:code,IndicatorCodes:[]string{code}}}
	var ids []string
	for i,src:=range out.Sources[:min(8,len(out.Sources))]{
		label:=strings.TrimSpace(src.Name+" "+src.DatasetTitle)
		if label==""{continue}
		id:=fmt.Sprintf("M%d",i+1)
		ids=append(ids,id)
		result.Evidence=append(result.Evidence,Evidence{ID:id,Kind:"catalog",CatalogText:label})
	}
	if len(ids)==0 {ids=[]string{"M1"};result.Evidence=[]Evidence{{ID:"M1",Kind:"catalog",CatalogText:"Danh mục chỉ tiêu Market Atlas"}}}
	result.Claims=[]Claim{{Text:text,EvidenceIDs:ids}}
	return result,nil
}

func adminLevelLabel(level int16)string{
	if level==3{return "xã/phường"}
	return "tỉnh/thành phố"
}

func thresholdValue(s string)(float64,error){
	if strings.Contains(s,","){s=strings.ReplaceAll(strings.ReplaceAll(s,".",""),",",".")}else if matched,_:=regexp.MatchString(`^[0-9]{1,3}(\.[0-9]{3})+$`,s);matched{s=strings.ReplaceAll(s,".","")}
	v,err:=strconv.ParseFloat(s,64)
	if err==nil&&(math.IsNaN(v)||math.IsInf(v,0)){err=fmt.Errorf("invalid threshold")}
	return v,err
}

func screenThresholdUnit(tail string)string{
	for _,entry:=range []struct{prefix,unit string}{
		{"trieu nguoi","nguoi"},{"nghin nguoi","nguoi"},{"ngan nguoi","nguoi"},
		{"nguoi","nguoi"},{"km2","km2"},{"km 2","km2"},{"ha","ha"},{"tan","tan"},{"diem","diem"},{"phan tram",""},
	} {
		if strings.HasPrefix(tail+" ",entry.prefix+" "){return entry.unit}
	}
	return ""
}

func (t Toolset) answerScreening(ctx context.Context,route Route,level int16,parentID int64)(Result,error){
	if route.Year==0{return clarification("Hãy ghi rõ năm dữ liệu và ngưỡng, ví dụ: “Lọc tỉnh có dân số trên 1 triệu người năm 2024”."),nil}
	if t.Screening==nil{return Result{},fmt.Errorf("thiếu công cụ lọc địa bàn")}
	terms,err:=t.ResolveIndicator.Terms(ctx)
	if err!=nil{return Result{},err}
	var criteria []tools.ScreenAreaCriterionInput
	last:=0
	matches:=screenOp.FindAllStringSubmatchIndex(route.Question,-1)
	for i,m:=range matches{
		codes:=tools.MatchTerms(terms,route.Question[last:m[0]])
		if len(codes)!=1{continue}
		op:=foldQuestion(route.Question[m[2]:m[3]])
		if op==""{op=route.Question[m[2]:m[3]]}
		operator:=map[string]string{">=":"gte","<=":"lte",">":"gt","<":"lt","=":"eq","lon hon":"gt","cao hon":"gt","thap hon":"lt","nho hon":"lt","it nhat":"gte","toi da":"lte","tren":"gt","duoi":"lt"}[op]
		val,e:=thresholdValue(route.Question[m[4]:m[5]])
		if e!=nil || operator==""{return clarification("Ngưỡng phải là một số hợp lệ."),nil}
		end:=len(route.Question)
		if i+1<len(matches){end=matches[i+1][0]}
		remainder:=route.Question[m[5]:end]
		tail:=foldQuestion(remainder)
		if strings.HasPrefix(tail,"trieu nguoi") || strings.HasPrefix(tail,"nghin nguoi") || strings.HasPrefix(tail,"ngan nguoi"){
			if codes[0]!="population"{return clarification("Đơn vị ngưỡng không phù hợp chỉ tiêu."),nil}
			if strings.HasPrefix(tail,"trieu nguoi"){val*=1e6}else{val*=1e3}
		}else if strings.HasPrefix(tail,"trieu ")||strings.HasPrefix(tail,"nghin ")||strings.HasPrefix(tail,"ngan ")||strings.HasPrefix(tail,"ty "){
			return clarification("Hãy nhập ngưỡng theo đúng đơn vị gốc của chỉ tiêu, không dùng bội số chưa hỗ trợ."),nil
		}
		if math.IsInf(val,0)||math.IsNaN(val){return clarification("Ngưỡng vượt phạm vi số có thể xử lý."),nil}
		if t.Definition!=nil{
			def,err:=t.Definition.Execute(ctx,tools.GetIndicatorDefinitionInput{IndicatorCode:codes[0]})
			if err!=nil{return Result{},err}
			if unit:=screenThresholdUnit(tail);unit!="" && unit!=foldQuestion(def.Indicator.DefaultUnit) {
				return clarification("Hãy nhập ngưỡng của "+def.Indicator.Name+" theo đơn vị "+def.Indicator.DefaultUnit+"."),nil
			}
		}
		criteria=append(criteria,tools.ScreenAreaCriterionInput{IndicatorCode:codes[0],Operator:operator,Threshold:val})
		last=m[5]
	}
	if len(criteria)==0 || len(criteria)!=len(matches) || len(criteria)>10{return clarification("Hãy nêu rõ tên chỉ tiêu và một ngưỡng cho từng điều kiện lọc."),nil}
	seen:=map[string]bool{}
	for _,c:=range criteria{if seen[c.IndicatorCode]{return clarification("Mỗi chỉ tiêu hiện chỉ nhận một ngưỡng lọc trong một lượt."),nil};seen[c.IndicatorCode]=true}
	out,err:=t.Screening.Execute(ctx,tools.ScreenAreasInput{BoundaryCode:route.BoundaryCode,Year:route.Year,Criteria:criteria,Limit:10,AdminLevel:level,ParentAreaID:parentID})
	if err!=nil{return Result{},err}
	if len(out.Items)==0{return Result{Status:"insufficient_evidence",Message:"Không tìm thấy địa bàn có đủ dữ liệu và thỏa tất cả điều kiện."},nil}
	result:=Result{Status:"answered",Message:fmt.Sprintf("%s địa bàn khớp điều kiện năm %d.",formatOSMCount(out.Total),out.Year)}
	if out.Total>int64(len(out.Items)){result.Message+=" Hiện 10 địa bàn đầu."}
	names:=map[string]string{}
	for _,c:=range out.Criteria{names[c.Indicator.Code]=c.Indicator.Name}
	for _,item:=range out.Items{
		ref:=tools.MarketAreaReference{ID:item.AreaID,Code:item.Code,Name:item.Name,FullName:item.FullName,AdminLevel:level,BoundaryCode:out.Boundary.Code}
		var ids,parts []string
		for _,v:=range item.Values{
			row:=tools.AreaIndicatorObservation{IndicatorCode:v.IndicatorCode,IndicatorName:names[v.IndicatorCode],Year:out.Year,Value:v.Value,Unit:v.Unit,Source:v.Source}
			ids=append(ids,addMarketEvidence(&result,ref,row))
			parts=append(parts,row.IndicatorName+": "+quantity(v.Value,v.Unit))
		}
		if len(ids)>0{result.Claims=append(result.Claims,Claim{Text:item.Name+" · "+strings.Join(parts,"; ")+".",EvidenceIDs:ids})}
	}
	return result,nil
}

func(t Toolset) answerHighlights(ctx context.Context,route Route,area AreaContext,state *MarketContext)(Result,error){
	if area.AdminLevel!=1{return clarification("Điểm nổi bật hiện so sánh ở cấp tỉnh; số liệu của xã/phường có thể tra riêng."),nil}
	if t.Highlights==nil||t.AreaYears==nil{return Result{},fmt.Errorf("thiếu công cụ điểm nổi bật")}
	year:=route.Year
	if year==0{
		available,err:=t.AreaYears.Execute(ctx,tools.ListAvailableYearsInput{AreaID:area.ID})
		if err!=nil{return Result{},err}
		if available.LatestYear!=nil{year=*available.LatestYear}
	}
	if year==0{return noIndicatorAtArea(area),nil}
	out,err:=t.Highlights.Execute(ctx,tools.GetAreaHighlightsInput{AreaID:area.ID,Year:year})
	if err!=nil{return Result{},err}
	if len(out.Highlights)==0{return noIndicatorAtArea(area),nil}
	state.Year=year
	result:=Result{Status:"answered",Message:fmt.Sprintf("Điểm nổi bật của %s năm %d.",area.Name,year)}
	for _,h:=range out.Highlights[:min(6,len(out.Highlights))]{
		row:=tools.AreaIndicatorObservation{IndicatorCode:h.Indicator.Code,IndicatorName:h.Indicator.Name,Year:year,Value:h.Value,Unit:h.Unit,Source:h.Source}
		id:=addMarketEvidence(&result,out.Area,row)
		label:=fmt.Sprintf("%s: %s, hạng %d/%d.",h.Indicator.Name,quantity(h.Value,h.Unit),h.Rank,h.ComparedAreaCount)
		result.Claims=append(result.Claims,Claim{Text:label,EvidenceIDs:[]string{id}})
	}
	return result,nil
}

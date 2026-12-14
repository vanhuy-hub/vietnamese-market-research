package assistant

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"app/internal/assistant/advisory"
	"app/internal/assistant/advisory/composer"
	"app/internal/assistant/advisory/planner"
	"app/internal/assistant/advisory/scoring"
	"app/internal/assistant/orchestrator"
	"app/internal/assistant/tools"
	"app/internal/domains"
)

type investmentMetric struct{ code, indicator string }

var investmentMetrics = []investmentMetric{
	{"freight_volume","freight_volume"},
	{"active_enterprises","active_enterprises"},
	{"locality_population","population"},
}

func investmentFollowUp(q string, previous ConversationState) bool {
	return previous.LastIntent==IntentInvestmentAdvisory && previous.Investment!=nil &&
		(strings.HasPrefix(q,"con ") || strings.HasPrefix(q,"the con ")) &&
		len(strings.Fields(q))<=9 &&
		!hasPhrase(q,"dan so","dien tich","ma tinh","xa phuong","luat","quy hoach","ha tang","trach nhiem","thu tuc","quy dinh","nam","xep hang","o dau")
}

func isInvestmentAdvisory(req Request, previous ConversationState) bool {
	if req.Intent==IntentInvestmentAdvisory{return req.DocumentKey==""}
	if (req.Intent!="" && req.Intent!="auto") || req.DocumentKey!="" {return false}
	q:=foldQuestion(req.Question)
	if q=="" || articleSlot.MatchString(q) || clauseSlot.MatchString(q) || normalizedLegalNumber(req.Question)!="" ||
		hasPhrase(q,"ma tinh","ma xa","ma phuong","liet ke","bao nhieu","gia co phieu","mua co phieu","dau tu co phieu","mua chung khoan","loi nhuan co phieu") {return false}
	if investmentFollowUp(q,previous){return true}
	if hasPhrase(q,"co nen dau tu","nen dau tu o dau","muon dau tu","du dinh dau tu","so sanh dau tu","chon dia diem cho du an") ||
		hasPhrase(q,"dau tu nganh","dau tu linh vuc") && hasPhrase(q,"o","tai","vao") {return true}
	return hasPhrase(q,"dau tu","mo kho","dat kho","dat nha may","chuoi cung ung","logistics","kho van","kho bai","kho hang","kho lanh","dat trung tam phan phoi") &&
		hasPhrase(q,"so sanh","o dau tot hon","phu hop","co nen","on khong","co on","co kha thi","kha thi","dia phuong nao","chon tinh nao","nen chon","uu nhuoc diem","dau tu giua")
}

func advisoryAreaQuestion(q string) string {
	for _,alias:=range []string{"tphcm","tp hcm","thanh pho hcm","sai gon"}{
		q=strings.ReplaceAll(" "+q+" "," "+alias+" "," ho chi minh ")
		q=strings.TrimSpace(q)
	}
	return q
}

func (s *Service) answerInvestmentAdvisory(ctx context.Context, req Request, previous ConversationState)(Result,ConversationState,error) {
	out:=Result{Intent:IntentInvestmentAdvisory,Status:"needs_clarification"}
	next:=previous
	stop:=func(msg string)(Result,ConversationState,error){out.Message=msg;return out,next,nil}
	q:=foldQuestion(req.Question)
	planned:=req.investmentPlan
	follow:=planned==nil && investmentFollowUp(q,previous)
	scope,problem:=inputTemporalScope(req)
	if problem!=""{return stop(problem)}
	if b,mixed:=questionBoundary(q); mixed || b==boundaryBefore2025 || scope.BoundaryCode!="" && scope.BoundaryCode!=boundaryAfter2025 ||
		scope.BoundaryAsOf!="" || scope.DataAsOf!="" || scope.SnapshotID!=0{
		return stop("Bản đầu chỉ sàng lọc theo bộ địa giới 34 tỉnh/thành. Chưa đối chiếu lịch sử hoặc ảnh chụp OSM cũ.")
	}
	if wardLanguage(q){return stop("Bản đầu so sánh cấp tỉnh/thành. Hãy ghi tên tỉnh/thành; chưa kết luận cho xã, phường hay lô đất cụ thể.")}
	if req.AsOf!="" {
		day,err:=time.Parse(time.DateOnly,req.AsOf)
		if err!=nil || req.AsOf < "2025-07-01" || day.After(time.Now().Add(24*time.Hour)){
			return stop("Mốc xét văn bản cần nằm từ 01/07/2025 đến hiện tại, phù hợp bộ địa giới cấp tỉnh đang dùng.")
		}
	}
	year:=req.Year
	var logisticsYear int16
	if year==0 {
		if ys:=distinctMarketYears(q);len(ys)==1 {year=ys[0]} else if len(ys)>1 {
			return stop("Hãy chọn một năm dữ liệu chung để không so sánh chéo năm.")
		}
	}
	logisticsYear=year
	if year==0 && follow {year=previous.Investment.Year}
	if year!=0 && (year<1900 || int(year)>time.Now().Year()){return stop("Hãy chọn một năm dữ liệu đã qua hoặc năm hiện tại.")}

	dataCtx,cancelData:=context.WithTimeout(ctx,18*time.Second)
	defer cancelData()
	var areas []AreaContext
	var err error
	if planned!=nil{
		areas=planned.resolved
	}else{
		route:=Route{Request:Request{Question:advisoryAreaQuestion(q),BoundaryCode:boundaryAfter2025}}
		if req.AreaName!=""{route.AreaName=advisoryAreaQuestion(foldQuestion(req.AreaName))}
		areas,err=s.tools.findProvinces(dataCtx,route)
	}
	if err!=nil {
		if ctx.Err()!=nil{return Result{},previous,ctx.Err()}
		out.Status="insufficient_evidence"
		return stop("Chưa truy được danh mục địa phương. Chưa thể sàng lọc.")
	}
	if len(areas)==0 || follow && len(areas)!=1 {return stop("Bạn muốn sàng lọc ở tỉnh/thành nào? Ví dụ: “Đầu tư kho logistics ở Bắc Ninh có ổn không?”.")}
	if len(areas)>4 {return stop("Mỗi lượt hỗ trợ tối đa 4 tỉnh/thành. Hãy chọn lại các địa phương để đối chiếu.")}
	if planned==nil && hasPhrase(q,"so sanh","dau tu giua","tot hon","nen chon") && !follow && len(areas)<2 {
		return stop("Mình mới xác định được một tỉnh/thành. Bạn muốn so sánh với địa phương nào?")
	}
	names:=make([]string,0,len(areas))
	for _,a:=range areas{names=append(names,areaLabel(a))}
	understanding:=req.Question
	if follow && previous.Investment.Sector=="logistics" && !planner.MentionsLogistics(understanding) {
		// Sector context influences only profile selection, not query facts or IDs.
		if len([]rune(understanding))<=1900 {understanding+=" (cùng dự án logistics đã chọn)"}
	}
	var plan planner.Output
	if planned==nil{
		plan=s.advisoryService.Plan(dataCtx,understanding,names)
		if !planner.MentionsLogistics(understanding) && hasPhrase(q,"kho hang","kho lanh","kho trung chuyen"){
			plan.Sector="logistics"
		}
	}else{
		// The general Planner has already interpreted the question. Avoid a
		// second LLM call that could overwrite that decision.
		if planned.sector=="logistics" && !planner.MentionsLogistics(understanding){understanding+=" logistics"}
		plan=(advisory.Service{}).Plan(dataCtx,understanding,names)
		if planned.sector!=""{plan.Sector=planned.sector}
	}
	if plan.Sector==""{plan.Sector="unknown"}
	logistics:=plan.Sector=="logistics"
	capabilities:=orchestrator.Capabilities{}
	if planned!=nil {capabilities=orchestrator.CompileCapabilities(planned.dataNeeds)}
	metrics:=investmentMetrics
	if !logistics {metrics=investmentMetrics[1:]}
	includeLabor:=capabilities.Labor
	if planned!=nil {
		for _,c:=range planned.criteria {if c.Key=="trained_labor"{includeLabor=true}}
	}
	if includeLabor {metrics=append(append([]investmentMetric(nil),metrics...),investmentMetric{"trained_labor","trained_labor_rate"})}
	metrics=focusInvestmentMetrics(metrics,plan.Criteria)
	if year==0 {year=s.tools.investmentYear(dataCtx,areas,metrics)}
	report:=advisory.Report{Mode:plan.Mode,Sector:plan.Sector,Year:year,Focus:append([]string(nil),plan.Criteria...),BoundaryCode:boundaryAfter2025,Candidates:make([]advisory.Candidate,0,len(areas))}
	profile:=scoring.LogisticsV1()
	if logistics {report.ProfileCode,report.ProfileVersion=profile.Code,profile.Version}
	yearNote:="Chưa tìm được năm chung đủ để đối chiếu chỉ tiêu."
	if year>0 {yearNote=fmt.Sprintf("Chỉ tiêu định lượng dùng cùng năm %d; OSM là dữ liệu bản đồ đang có, không phải số liệu lịch sử hoặc chứng minh khả năng tiếp cận.",year)}
	out.Status="answered"
	out.Message="Sàng lọc đầu tư cấp tỉnh, không kết luận nên đầu tư hoặc dự án đủ điều kiện. "+yearNote
	if !logistics {out.Message+=" Chưa có bộ tiêu chí đã kiểm tra cho ngành này; chỉ đối chiếu dữ liệu nền, không chấm điểm ngành."}
	out.TemporalScope=&TemporalScope{BoundaryCode:boundaryAfter2025}
	out.Investment=&report
	if logistics || capabilities.Logistics {
		profileData, profileErr:=s.logisticsProfile(dataCtx,areas,logisticsYear,false)
		if profileErr!=nil && ctx.Err()!=nil {return Result{},previous,ctx.Err()}
		profileData.writeTo(&out)
		if len(profileData.values)>0 && profileData.year!=year {
			out.Message+=fmt.Sprintf(" Chỉ tiêu logistics đối chiếu riêng theo năm %d.",profileData.year)
		}
	}
	wantOSM,wantLegal:=logistics,logistics
	if planned!=nil {
		if planned.schemaVersion!=2 {wantOSM,wantLegal=true,true} else {
			wantOSM=wantOSM || capabilities.Logistics || capabilities.Infrastructure
			wantLegal=capabilities.Legal || planned.mode=="due_diligence" || planned.mode=="assess_risks"
		}
	}
	cohorts,extras:=s.collectInvestmentData(dataCtx,areas,metrics,year,logistics,wantOSM,wantLegal,req.AsOf)
	if ctx.Err()!=nil{return Result{},previous,ctx.Err()}
	validEvidence:=map[string]bool{}
	var summaryFindings []composer.Finding
	findings:=map[string]Claim{}
	allScores := logistics
	type observedMetric struct {value float64; unit,label,id string}
	comparableMetrics:=make([]map[string]observedMetric,len(areas))
	for i:=range comparableMetrics {comparableMetrics[i]=map[string]observedMetric{}}
	for i,a:=range areas {
		name:=areaLabel(a)
		row:=advisory.Candidate{Name:name}
		observations:=make([]scoring.Observation,0,len(metrics))
		var evidenceForScore []string
		for mi,m:=range metrics{
			cohort:=cohorts[mi]
			value,peers,comparable:=investmentCohort(cohort,a.ID,year,m.indicator)
			if value==nil{continue}
			v:=value.Value
			ref:=tools.MarketAreaReference{ID:a.ID,Code:a.Code,Name:a.Name,FullName:a.FullName,AdminLevel:a.AdminLevel,BoundaryCode:a.BoundaryCode}
			item:=tools.AreaIndicatorObservation{IndicatorCode:m.indicator,IndicatorName:cohort.Indicator.Name,Year:year,Value:v,Unit:value.Unit,Source:value.Source}
			id:=addMarketEvidence(&out,ref,item)
			validEvidence[id]=true
			label:=cohort.Indicator.Name
			if label==""{label=m.indicator}
			display:=quantity(v,value.Unit)
			if comparable {display+=fmt.Sprintf(" · %d tỉnh/thành có số liệu đối chiếu",len(peers))}
			claim:=sectionClaim(name,label,display,id)
			out.Claims=append(out.Claims,claim)
			if len(summaryFindings)<8 {
				fid:="F"+id
				summaryFindings=append(summaryFindings,composer.Finding{ID:fid,Text:name+" — "+label+": "+display,EvidenceIDs:[]string{id}})
				findings[fid]=claim
			}
			status:=scoring.Incompatible
			if comparable {
				status=scoring.Available
				evidenceForScore=append(evidenceForScore,id)
				comparableMetrics[i][m.code]=observedMetric{v,value.Unit,label,id}
			}
			observations=append(observations,scoring.Observation{Code:m.code,Value:&v,Peer:peers,Status:status,EvidenceIDs:[]string{id}})
		}
		extra:=extras[i]
		for _, ev:=range extra.osm.Evidence {
			if ev.OSM==nil {continue}
			ev.ID=fmt.Sprintf("O%d",len(out.Evidence)+1)
			out.Evidence=append(out.Evidence,ev)
			out.Claims=append(out.Claims,sectionClaim("Hạ tầng ghi nhận trên OpenStreetMap",name+" · "+ev.OSM.Label,ev.DisplayValue+" (không tính vào điểm)",ev.ID))
		}
		for _, ev:=range extra.legal {
			ev.ID=fmt.Sprintf("L%d",len(out.Evidence)+1)
			out.Evidence=append(out.Evidence,ev)
			out.Claims=append(out.Claims,sectionClaim(name,"Văn bản cần thẩm định",ev.Legal.DocumentNumber+" · "+ev.Legal.DocumentTitle,ev.ID))
		}
		if logistics {
			assess:=scoring.Evaluate(profile,observations,[]scoring.Constraint{
				{Code:"site_planning",Status:scoring.Unknown,Reason:"Chưa xác minh quy hoạch tại vị trí dự án."},
				{Code:"environmental_permits",Status:scoring.Unknown,Reason:"Chưa có loại, công suất và thông tin hồ sơ môi trường."},
				{Code:"site_land_and_utilities",Status:scoring.Unknown,Reason:"Chưa xác minh đất, giá thuê, điện/nước và lối vào khu đất."},
			})
			row.Assessment=&assess
			if assess.Status!=scoring.Rankable{allScores=false}
			out.Claims=append(out.Claims,investmentDerivedClaim(name,"Độ phủ tiêu chí tính điểm",fmt.Sprintf("%.0f%% trọng số",100*assess.Coverage),evidenceForScore))
			if assess.ProvisionalScore!=nil {
				out.Claims=append(out.Claims,investmentDerivedClaim(name,"Điểm sàng lọc tạm",fmt.Sprintf("%.0f/100; chưa dùng để xếp hạng cuối",*assess.ProvisionalScore),evidenceForScore))
			}else if assess.Score!=nil {
				out.Claims=append(out.Claims,investmentDerivedClaim(name,"Điểm sàng lọc",fmt.Sprintf("%.0f/100",*assess.Score),evidenceForScore))
			}
		}
		report.Candidates=append(report.Candidates,row)
	}
	if len(areas)==2 {
		for _, m:=range metrics {
			left,aOK:=comparableMetrics[0][m.code]
			right,bOK:=comparableMetrics[1][m.code]
			if !aOK || !bOK || left.unit!=right.unit {continue}
			diff:=left.value-right.value
			text:="Hai địa phương có cùng giá trị trong bộ dữ liệu."
			if diff>0 {text=names[0]+" cao hơn "+names[1]+" khoảng "+quantity(diff,left.unit)+"."}
			if diff<0 {text=names[1]+" cao hơn "+names[0]+" khoảng "+quantity(-diff,left.unit)+"."}
			out.Claims=append(out.Claims,investmentDerivedClaim("Chênh lệch cùng năm",left.label,text,[]string{left.id,right.id}))
		}
	}
	if logistics && !allScores {out.Message+=" Không chốt địa phương nào tốt hơn khi điều kiện bắt buộc chưa được kiểm tra."}
	if planned!=nil && len(planned.criteria)>0 && logistics{out.Message+=" Điểm tạm dùng bộ trọng số chuẩn; các ưu tiên mới được ghi riêng, chưa dùng để đổi trọng số."}
	if len(out.Evidence)==0 {
		out.Status="insufficient_evidence"
		out.Message+=" Chưa có nguồn dữ liệu phù hợp để đối chiếu trong kho."
	}
	if planned!=nil {
		out.Claims=append(out.Claims,investmentCriteriaClaims(*planned)...)
		if len(planned.warnings)>0 || len(capabilities.Limited)>0{
			out.Claims=append(out.Claims,Claim{Section:"Chưa xác minh",Text:"Một số tiêu chí chưa có dữ liệu cấp dự án hoặc chưa được hỗ trợ tính điểm; các số liệu đã xác minh vẫn được hiển thị."})
		}
		switch planned.mode {
		case "assess_risks","due_diligence","scenario_analysis":
			out.Claims=append(out.Claims,Claim{Section:"Phạm vi phân tích",Text:"Kết quả là sàng lọc cấp tỉnh, chưa mô phỏng hiệu quả tài chính hay xác nhận rủi ro tại vị trí dự án."})
		}
	}
	out.Claims=append(out.Claims,Claim{Section:"Cần xác minh trước khi quyết định",Text:"Địa điểm hoặc khu công nghiệp cụ thể; giá và diện tích đất/kho; điện, nước; đường vào thực tế; quy hoạch và hồ sơ môi trường.",EvidenceIDs:[]string{}})
	// Gemini may reorder already-cited highlights, never replace risks/data/score.
	// Keep only findings whose IDs point to original market evidence.
	if !logistics && s.advisoryService.Composer!=nil && len(summaryFindings)>1 {
		highlights:=make([]Claim,0,3)
		for _,id:=range s.advisoryService.Order(dataCtx,summaryFindings){
			f,ok:=findings[id]
			if !ok || len(f.EvidenceIDs)!=1 || !validEvidence[f.EvidenceIDs[0]]{continue}
			f.Section="Số liệu để đối chiếu · "+f.Section
			highlights=append(highlights,f)
			if len(highlights)==3{break}
		}
		out.Claims=append(highlights,out.Claims...)
	}
	nextPlan:=investmentDirective{sector:plan.Sector,legalAsOf:req.AsOf}
	if planned!=nil{nextPlan=*planned;nextPlan.sector=plan.Sector;nextPlan.legalAsOf=req.AsOf}
	nextPlan.areas=make([]string,0,len(areas))
	for _,a:=range areas{nextPlan.areas=append(nextPlan.areas,areaQuery(a))}
	next=investmentState(nextPlan,year)
	return out,next,nil
}

// Advisory preference changes presentation order, never the hard gates,
// sample membership, weight profile or set of scored observations.
func focusInvestmentMetrics(metrics []investmentMetric, focus []string) []investmentMetric {
	result:=make([]investmentMetric,0,len(metrics))
	seen:=make(map[string]bool,len(metrics))
	for _,code:=range focus {
		for _,m:=range metrics {
			if m.code==code && !seen[code] {result=append(result,m);seen[code]=true}
		}
	}
	for _,m:=range metrics {if !seen[m.code] {result=append(result,m)}}
	return result
}

func (t Toolset) investmentYear(ctx context.Context,areas []AreaContext, metrics []investmentMetric) int16 {
	codes:=make([]string,0,len(metrics))
	for _,m:=range metrics{codes=append(codes,m.indicator)}
	years,err:=t.getIndicatorYears(ctx,areas,codes,int16(time.Now().Year()))
	if err!=nil {return 0}
	counts:=map[int16]int{}
	for _,m:=range metrics {
		common:=map[int16]int{}
		for _,a:=range areas {
			seen:=map[int16]bool{}
			for _,y:=range years[a.ID][m.indicator]{if !seen[y] {seen[y]=true;common[y]++}}
		}
		for y,n:=range common {if n==len(areas){counts[y]++}}
	}
	var year int16
	for y,count:=range counts {if count>counts[year] || count==counts[year] && y>year {year=y}}
	return year
}

type investmentExtras struct {osm Result; legal []Evidence}

func (s *Service) collectInvestmentData(ctx context.Context,areas []AreaContext,metrics []investmentMetric,year int16,logistics,wantOSM,wantLegal bool, asOf string)([]tools.ListAreaRankingsOutput,[]investmentExtras){
	ranks:=make([]tools.ListAreaRankingsOutput,len(metrics))
	extras:=make([]investmentExtras,len(areas))
	var wg sync.WaitGroup
	sem:=make(chan struct{},4)
	run:=func(fn func(context.Context)){
		wg.Add(1)
		go func(){
			defer wg.Done()
			select {case sem<-struct{}{}: case <-ctx.Done():return}
			defer func(){<-sem}()
			call,cancel:=context.WithTimeout(ctx,5*time.Second)
			defer cancel()
			fn(call)
		}()
	}
	if s.tools.Rankings!=nil && year>0 {
		for i,m:=range metrics {run(func(call context.Context){
			v,err:=s.tools.Rankings.Execute(call,tools.ListAreaRankingsInput{IndicatorCode:m.indicator,BoundaryCode:boundaryAfter2025,Year:year,AdminLevel:1,Order:"desc",Limit:50})
			if err==nil {ranks[i]=v}
		})}
	}
	for i,a:=range areas {
		if wantOSM && s.tools.GetAreaOSMSummary!=nil {run(func(call context.Context){
			v,err:=s.tools.osmFacts(call,a,[]string{string(domains.OSMMajorRoad),string(domains.OSMPort),string(domains.OSMIndustrialArea)},0)
			if err==nil {extras[i].osm=v}
		})}
		if wantLegal && s.tools.SearchLegalEvidence!=nil {run(func(call context.Context){
			question,keywords:=investmentLegalQuery(logistics,a.Name)
			v,err:=s.tools.SearchLegalEvidence.Execute(call,tools.SearchLegalEvidenceInput{
				Question:question,
				Operation:"legal_applicability",AreaID:a.ID,AsOf:legalDate(asOf),KeywordOnly:true,Limit:4,
				Keywords:keywords,
			})
			if err==nil && v.Status=="ok" {
				ev:=legalEvidence(v)
				for _, e:=range ev {if e.Legal!=nil && e.Legal.DateRank==0 && e.Legal.AreaRank>=0 && e.Legal.AreaRank<=2 {extras[i].legal=append(extras[i].legal,e)}}
				if len(extras[i].legal)>2{extras[i].legal=extras[i].legal[:2]}
			}
		})}
	}
	wg.Wait()
	return ranks,extras
}

// The SQL ranking source filters to empty dimensions and the exact requested
// year and boundary. Reject truncated or mixed units and partial crosswalks.
func investmentCohort(out tools.ListAreaRankingsOutput,id int64,year int16,code string)(*tools.AreaRankingItemOutput,[]float64,bool){
	if out.Year!=year || out.Boundary.Code!=boundaryAfter2025 || out.Indicator.Code!=code {return nil,nil,false}
	var candidate *tools.AreaRankingItemOutput
	for _,v:=range out.Items {
		if v.AreaID==id && !math.IsNaN(v.Value) && !math.IsInf(v.Value,0) && v.Value>=0 && fullInvestmentCoverage(v.Source) {
			copy:=v
			candidate=&copy
			break
		}
	}
	if candidate==nil || strings.TrimSpace(candidate.Unit)=="" || out.Total!=int64(len(out.Items)) || len(out.Items)<3 || len(out.Items)>34{return candidate,nil,false}
	seen:=map[int64]bool{}
	peers:=make([]float64,0,len(out.Items))
	for _,v:=range out.Items {
		if v.AreaID<=0 || seen[v.AreaID] || v.Unit!=candidate.Unit {return candidate,nil,false}
		seen[v.AreaID]=true
		if !math.IsNaN(v.Value) && !math.IsInf(v.Value,0) && v.Value>=0 && fullInvestmentCoverage(v.Source) {peers=append(peers,v.Value)}
	}
	return candidate,peers,len(peers)>=3
}

func fullInvestmentCoverage(src tools.IndicatorSourceReference) bool {
	if strings.TrimSpace(src.Name)=="" && strings.TrimSpace(src.Table)=="" {return false}
	return src.ExpectedSourceAreaCount==nil || *src.ExpectedSourceAreaCount<=0 ||
		src.SourceAreaCount!=nil && *src.SourceAreaCount>=*src.ExpectedSourceAreaCount
}


func investmentDerivedClaim(section,label,value string,ids []string) Claim {
	return Claim{Section:section,Label:label,Value:value,Text:label+": "+value,EvidenceIDs:append([]string{},ids...)}
}

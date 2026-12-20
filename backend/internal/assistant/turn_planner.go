package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"app/internal/assistant/orchestrator"
	"app/internal/assistant/registry"
	"app/internal/assistant/planner"
	"app/internal/assistant/tools"
)

const generalPlannerTimeout = 12 * time.Second
const generalPlannerAttempt = 5 * time.Second

type investmentDirective struct {
	mode, sector string
	schemaVersion int
	dataNeeds, warnings []string
	areas []string
	resolved []AreaContext
	criteria []planner.Criterion
	projectArea, budget, workers string
	legalAsOf string
}

func (s *Service) SetTurnPlanner(client planner.TurnClient) { s.turnPlanner=client }

func (s *Service) planFreeTurn(ctx context.Context,req Request,previous ConversationState)(planner.TurnPlan,error){
	in:=planner.TurnInput{Question:req.Question,PreviousMode:string(previous.LastIntent)}
	if p:=previous.Investment;p!=nil && previous.LastIntent==IntentInvestmentAdvisory{
		if p.Mode!=""{in.PreviousMode=clipPlannerText(p.Mode,40)}
		in.Sector=clipPlannerText(p.Sector,40)
		in.Year=p.Year
		in.ProjectArea=validatedStoredSlot(p.ProjectArea,projectAreaPattern)
		in.Budget=validatedStoredSlot(p.Budget,projectBudgetPattern)
		in.Workers=validatedStoredSlot(p.Workers,projectWorkersPattern)
		for _,name:=range p.AreaNames[:min(4,len(p.AreaNames))]{
			if safe:=clipPlannerText(name,100);safe!=""{in.Locations=append(in.Locations,safe)}
		}
		in.Criteria=mergeInvestmentCriteria(p.Criteria,nil)
	}
	if previous.LastIntent==IntentLegalLookup && previous.Legal!=nil{
		in.DocumentTitle=clipPlannerText(previous.Legal.DocumentTitle,180)
	}
	started:=time.Now()
	stage,stop:=context.WithTimeout(ctx,generalPlannerTimeout)
	defer stop()
	var out planner.TurnPlan
	var err error
	for attempt:=0; attempt<2; attempt++ {
		call,cancel:=context.WithTimeout(stage,generalPlannerAttempt)
		out,err=s.turnPlanner.PlanTurn(call,in)
		if err==nil && call.Err()!=nil {err=call.Err()}
		cancel()
		if err==nil {
			out=planner.RepairTurn(out)
			err=planner.ValidateTurn(out)
		}
		if err==nil && out.SchemaVersion==2 {
			for _,items:=range [][]string{out.Locations,out.Add,out.Remove}{
				if len(groundedTurnLocations(items,req.Question))!=len(items){err=errUngroundedPlan; break}
			}
			if out.SearchScope!="" && !hasPhrase(foldQuestion(req.Question),foldQuestion(out.SearchScope)){err=errUngroundedPlan}
		}
		if err==nil{
			slog.Info("assistant general planner ready","operation",out.Operation,"latency_ms",time.Since(started).Milliseconds(),"retry_count",attempt)
			return out,nil
		}
		slog.Info("assistant general planner fallback","reason",planner.FailureCode(err),"latency_ms",time.Since(started).Milliseconds(),"retry_count",attempt)
		if stage.Err()!=nil || !retryTurnPlan(err) {break}
	}
	return out,err
}

var errUngroundedPlan=errors.New("plan entities not grounded")

func retryTurnPlan(err error) bool {
	return errors.Is(err,context.DeadlineExceeded) || errors.Is(err,planner.ErrProviderTimeout) ||
		errors.Is(err,planner.ErrProviderTruncated) || errors.Is(err,planner.ErrProviderInvalidJSON) ||
		errors.Is(err,planner.ErrProviderInvalidPlan)
}

func turnClarification(missing string) Result {
	message:=map[string]string{
		"locations":"Bạn muốn đánh giá hoặc so sánh những địa phương nào?",
		"search_scope":"Bạn muốn sàng lọc toàn quốc hay một khu vực cụ thể?",
		"sector":"Bạn dự định đầu tư ngành hoặc loại dự án gì?",
		"project_details":"Bạn cho mình biết loại dự án, địa điểm và quy mô dự kiến nhé.",
		"site":"Bạn cho mình tên khu công nghiệp, địa chỉ hoặc tọa độ của vị trí cần kiểm tra nhé.",
		"indicator":"Bạn muốn đối chiếu số liệu nào, ví dụ dân số, lao động hay lượng hàng vận chuyển?",
		"comparison_goal":"Bạn định dùng kết quả so sánh để chọn địa điểm cho loại dự án nào?",
	}[missing]
	if message==""{message="Bạn cho mình biết mục tiêu cần phân tích và địa phương liên quan nhé."}
	return clarification(message)
}

func mergeInvestmentCriteria(old,changes []planner.Criterion) []planner.Criterion {
	result:=make([]planner.Criterion,0,8)
	index:=map[string]int{}
	for _,list:=range [][]planner.Criterion{old[:min(len(old),8)],changes[:min(len(changes),8)]}{
		for _,c:=range list{
			if !planner.ValidCriterion(c){continue}
			if i,found:=index[c.Key];found{result[i]=c;continue}
			if len(result)<8{index[c.Key]=len(result);result=append(result,c)}
		}
	}
	return result
}

func requestAreaText(s string)string{return advisoryAreaQuestion(foldQuestion(s))}

// Model locations are hints, never authority to add another place. The
// catalog resolves actual IDs only after Go verifies names against the turn.
func groundedTurnLocations(names []string,question string)[]string{
	q:=requestAreaText(question)
	var result []string
	for _,name:=range names{
		if n:=requestAreaText(name); n!="" && hasPhrase(q,n){result=append(result,name)}
	}
	return result
}

func lookupNamedProvinces(ctx context.Context,t Toolset,boundary string,names []string)([]AreaContext,error){
	if len(names)==0{return nil,nil}
	return t.findProvinces(ctx,Route{Request:Request{AreaNames:names,BoundaryCode:boundary}})
}

func (s *Service) executeInvestmentTurn(ctx context.Context,req Request,previous ConversationState,p planner.TurnPlan)(Result,ConversationState,error){
	stop:=func(status,message string)(Result,ConversationState,error){
		return Result{Status:status,Intent:IntentInvestmentAdvisory,Message:message},previous,nil
	}
	q:=foldQuestion(req.Question)
	if p.Level=="ward" || p.Level=="site" || wardLanguage(q){
		return stop("insufficient_evidence","Chưa hỗ trợ chấm điểm đầu tư đến xã/phường hoặc lô đất. Có thể sàng lọc cấp tỉnh; vị trí cụ thể cần hồ sơ quy hoạch, quỹ đất và hạ tầng đã xác minh.")
	}
	scope,problem:=inputTemporalScope(req)
	if problem!=""{return stop("needs_clarification",problem)}
	if b,mixed:=questionBoundary(q);mixed || b==boundaryBefore2025 || scope.BoundaryCode!="" && scope.BoundaryCode!=boundaryAfter2025 ||
		scope.BoundaryAsOf!="" || scope.DataAsOf!="" || scope.SnapshotID!=0{
		return stop("insufficient_evidence","Hiện chỉ hỗ trợ phân tích đầu tư theo bộ 34 tỉnh/thành; không tự thay địa giới hoặc mốc dữ liệu lịch sử bạn yêu cầu.")
	}
	d:=investmentDirective{mode:p.Operation,sector:p.Sector,schemaVersion:p.SchemaVersion,criteria:mergeInvestmentCriteria(nil,p.Criteria),dataNeeds:p.DataNeeds,warnings:p.Warnings}
	if d.mode=="analyze_incentives" {d.mode="compare_incentives"}
	d.projectArea,d.budget,d.workers=investmentProjectSlots(req.Question)
	if req.AsOf==""{
		day,err:=explicitLegalQuestionDate(q)
		if err!=nil{return stop("needs_clarification","Ngày xét hiệu lực không hợp lệ. Hãy dùng YYYY-MM-DD.")}
		req.AsOf=day
	}
	catalog,cancel:=context.WithTimeout(ctx,legalDBTimeout)
	defer cancel()
	// Resolve new mentions once, not a search over model-supplied places.
	var direct []AreaContext
	var err error
	if p.Operation!="revise_investment_analysis"{
		var literal []AreaContext
		literal,err=s.tools.findProvinces(catalog,Route{Request:Request{Question:requestAreaText(req.Question),AreaName:requestAreaText(req.AreaName),BoundaryCode:boundaryAfter2025}})
		direct=literal
		if err==nil && req.AreaName==""{
			names:=groundedTurnLocations(p.Locations,req.Question)
			if len(names)>0 && len(names)==len(p.Locations){
				// A province mentioned as a customer market is not necessarily
				// a project site. Honor grounded role assignment from the plan.
				proposed,lookupErr:=lookupNamedProvinces(catalog,s.tools,boundaryAfter2025,names)
				if lookupErr!=nil{err=lookupErr}
				if len(proposed)==len(names) && (p.Operation!="compare_investment_locations" || len(proposed)>=2){direct=proposed}
			}
		}
	}
	if err!=nil{
		if ctx.Err()!=nil{return Result{},previous,ctx.Err()}
		return stop("insufficient_evidence","Chưa truy được danh mục địa phương. Bạn thử lại sau nhé.")
	}
	if p.Operation=="revise_investment_analysis"{
		prior:=previous.Investment
		if prior==nil || previous.LastIntent!=IntentInvestmentAdvisory || prior.BoundaryCode!=boundaryAfter2025 ||
			len(prior.AreaNames)==0 || len(prior.AreaNames)>4{
			return stop("needs_clarification","Chưa có phân tích đầu tư nào để điều chỉnh. Bạn muốn đánh giá dự án gì và ở những tỉnh/thành nào?")
		}
		existing,err:=lookupNamedProvinces(catalog,s.tools,boundaryAfter2025,prior.AreaNames)
		if err!=nil || len(existing)!=len(prior.AreaNames){
			if ctx.Err()!=nil{return Result{},previous,ctx.Err()}
			return stop("needs_clarification","Không xác minh lại được danh sách tỉnh/thành của lượt trước. Hãy gửi lại tên các địa bàn cần phân tích.")
		}
		addNames,removeNames:=groundedTurnLocations(p.Add,req.Question),groundedTurnLocations(p.Remove,req.Question)
		if len(addNames)!=len(p.Add) || len(removeNames)!=len(p.Remove){return stop("needs_clarification","Bạn muốn thêm hoặc bỏ tỉnh/thành nào? Hãy ghi rõ tên địa phương.")}
		removeCue:=hasPhrase(q,"bo","loai","xoa","khong xet","khong tinh","khong lay","khong dua","khong so sanh")
		if len(removeNames)>0 && !removeCue || len(addNames)>0 && removeCue{
			return stop("needs_clarification","Bạn muốn thêm hay bỏ địa phương vừa nêu khỏi danh sách?")
		}
		add,addErr:=lookupNamedProvinces(catalog,s.tools,boundaryAfter2025,addNames)
		remove,removeErr:=lookupNamedProvinces(catalog,s.tools,boundaryAfter2025,removeNames)
		if addErr!=nil || removeErr!=nil || len(add)!=len(addNames) || len(remove)!=len(removeNames){
			if ctx.Err()!=nil{return Result{},previous,ctx.Err()}
			return stop("needs_clarification","Không xác minh được tỉnh/thành cần thêm hoặc bỏ. Bạn kiểm tra lại tên địa phương nhé.")
		}
		members:=map[int64]bool{}
		for _,a:=range existing{members[a.ID]=true}
		for _,a:=range remove{if !members[a.ID]{return stop("needs_clarification","Địa phương cần bỏ không nằm trong danh sách đang phân tích.")}}
		for _,a:=range remove{for _,b:=range add{if a.ID==b.ID{return stop("needs_clarification","Cùng một địa phương không thể vừa thêm vừa bỏ.")}}}
		direct=mergeInvestmentAreas(existing,add,remove)
		if d.sector==""{
			switch prior.Sector{
			case "logistics","electronics","food_processing","retail","chemicals","manufacturing","other","unknown":d.sector=prior.Sector
			}
		}
		d.criteria=mergeInvestmentCriteria(prior.Criteria,p.Criteria)
		if d.projectArea==""{d.projectArea=validatedStoredSlot(prior.ProjectArea,projectAreaPattern)}
		if d.workers==""{d.workers=validatedStoredSlot(prior.Workers,projectWorkersPattern)}
		if d.budget==""{d.budget=validatedStoredSlot(prior.Budget,projectBudgetPattern)}
		if req.AsOf==""{if _,err:=time.Parse(time.DateOnly,prior.LegalAsOf);err==nil{req.AsOf=prior.LegalAsOf}}
		if req.Year==0 && len(distinctMarketYears(q))==0{req.Year=prior.Year}
		d.mode=prior.Mode
		switch d.mode{case "compare_incentives","screen_locations","assess_project","compare_investment_locations":default:d.mode="assess_project"}
		if d.mode!="compare_incentives"{
			d.mode="assess_project"
			if len(direct)>1{d.mode="compare_investment_locations"}
		}
		if len(add)+len(remove)+len(p.Criteria)==0 && p.Sector=="" && len(distinctMarketYears(q))==0 &&
			req.AsOf==prior.LegalAsOf && d.projectArea==prior.ProjectArea && d.budget==prior.Budget && d.workers==prior.Workers{
			return stop("insufficient_evidence","Chưa hỗ trợ thay đổi này trong phân tích đang mở. Có thể thêm/bỏ tỉnh, đổi ngành, nêu ưu tiên hoặc bổ sung quy mô dự án.")
		}
	}
	if len(direct)==0{
		if d.mode=="screen_locations"{
			national:=hasPhrase(q,"toan quoc","ca nuoc","34 tinh thanh")
			restricted:=hasPhrase(q,"mien bac","phia bac","mien nam","phia nam","mien trung","tay nguyen","ven bien","gan","ban kinh")
			if !national && !restricted {
				previous.Pending=&PendingClarification{Kind:"investment_scope",OriginalQuestion:req.Question,Year:req.Year,BoundaryCode:req.BoundaryCode,TemporalScope:req.TemporalScope}
				return stop("needs_clarification","Bạn muốn sàng lọc toàn quốc hay một khu vực cụ thể?")
			}
			if national && !restricted && d.sector=="logistics"{
				out,err:=s.screenNationalLogistics(ctx,req,d)
				return out,previous,err
			}
			return stop("insufficient_evidence","Chưa có xếp hạng theo đầy đủ điều kiện dự án cho phạm vi này. Có thể so sánh 1–4 tỉnh/thành; nếu sàng lọc logistics toàn quốc, có thể dùng khối lượng hàng vận chuyển làm bước tham khảo.")
		}
		return stop("needs_clarification","Chưa xác định được tỉnh/thành để phân tích. Bạn ghi tên địa phương cần đánh giá nhé.")
	}
	if len(direct)>4{return stop("needs_clarification","Hãy chọn tối đa 4 tỉnh/thành để đối chiếu cùng lúc.")}
	if len(direct)<2 && d.mode=="compare_investment_locations"{
		return stop("needs_clarification","Mình mới xác định được một tỉnh/thành. Bạn muốn so sánh thêm với địa phương nào?")
	}
	d.resolved=direct
	for _,a:=range direct{d.areas=append(d.areas,areaQuery(a))}
	if d.mode=="get_area_profile"{
		if d.sector=="logistics" || hasPhrase(q,"logistics","logistic","logictic","kho van","hau can"){
			return s.answerLogisticsProfile(ctx,req,previous,direct)
		}
		next:=req
		next.Intent=IntentLocalityOverview
		return s.AnswerTurn(ctx,next,previous)
	}
	if d.mode=="compare_incentives"{
		return s.answerInvestmentIncentives(ctx,req,previous,d,direct)
	}
	req.investmentPlan=&d
	return s.answerInvestmentAdvisory(ctx,req,previous)
}

func mergeInvestmentAreas(existing,add,remove []AreaContext)[]AreaContext{
	var out []AreaContext
	seen:=map[int64]bool{}
	for _,a:=range remove{seen[a.ID]=true}
	for _,list:=range [][]AreaContext{existing,add}{
		for _,a:=range list{if !seen[a.ID]{out=append(out,a);seen[a.ID]=true}}
	}
	return out
}

func (s *Service) answerInvestmentIncentives(ctx context.Context,req Request,previous ConversationState,d investmentDirective,areas []AreaContext)(Result,ConversationState,error){
	out:=Result{Status:"lookup_only",Intent:IntentInvestmentAdvisory,AsOf:legalDate(req.AsOf),
		TemporalScope:&TemporalScope{BoundaryCode:boundaryAfter2025},
		Message:"Đối chiếu căn cứ ưu đãi theo từng tỉnh/thành và ngày xét hiệu lực; chưa kết luận dự án đủ điều kiện hưởng ưu đãi."}
	day,err:=time.Parse(time.DateOnly,out.AsOf)
	if err!=nil || out.AsOf<"2025-07-01" || day.After(time.Now().Add(24*time.Hour)){
		out.Status,out.Message="needs_clarification","Ngày xét hiệu lực phải từ 01/07/2025 đến hôm nay nếu dùng bộ 34 tỉnh/thành."
		return out,previous,nil
	}
	const keywords = `"ưu đãi đầu tư" OR "hỗ trợ đầu tư" OR "miễn tiền thuê đất" OR "giảm tiền thuê đất"`
	var r registry.Registry
	p:=orchestrator.Plan{}
	for i,a:=range areas{
		name:=fmt.Sprintf("investment_incentives_%d",i)
		err:=r.Register(registry.Func{Definition:registry.Spec{Name:name,Capabilities:[]string{"investment_incentives"},MaxTimeout:5*time.Second},
			Run:func(call context.Context,_ json.RawMessage)(registry.Result,error){
				if s.tools.SearchLegalEvidence==nil {return registry.Result{Status:registry.Unavailable},nil}
				hits,err:=s.tools.SearchLegalEvidence.Execute(call,tools.SearchLegalEvidenceInput{
					Question:"Chính sách ưu đãi đầu tư, hỗ trợ đầu tư và miễn giảm tiền thuê đất",
					Operation:"legal_applicability",Keywords:keywords,AreaID:a.ID,AsOf:out.AsOf,KeywordOnly:true,Limit:6,
				})
				if err!=nil {return registry.Result{},err}
				if hits.Status!="ok" {return registry.Result{Status:registry.NotFound},nil}
				var evidence []Evidence
				for _,e:=range legalEvidence(hits){
					if ev:=e.Legal;ev!=nil && ev.DateRank==0 && ev.AreaRank>=0 && ev.AreaRank<=2 {evidence=append(evidence,e)}
				}
				if len(evidence)==0 {return registry.Result{Status:registry.NotFound},nil}
				return registry.Result{Status:registry.OK,Data:evidence},nil
			},
		})
		if err!=nil {return Result{},previous,err}
		p.Data=append(p.Data,orchestrator.Call{ID:name,Tool:name})
	}
	bundle,err:=orchestrator.Execute(ctx,&r,p)
	if err!=nil {return Result{},previous,err}
	for i,a:=range areas{
		obs:=bundle.Observations[i]
		evidence,_:=obs.Result.Data.([]Evidence)
		if obs.Result.Status==registry.Unavailable{
			out.Claims=append(out.Claims,investmentDerivedClaim(areaLabel(a),"Tra cứu","Tạm thời chưa kiểm tra được nguồn cho địa phương này",nil))
			continue
		}
		if len(evidence)==0{
			out.Claims=append(out.Claims,investmentDerivedClaim(areaLabel(a),"Chưa xác minh","Kho hiện tại chưa có căn cứ đủ về hiệu lực và phạm vi; không có nghĩa địa phương không có ưu đãi",nil))
			continue
		}
		keys:=map[string]bool{}
		for _,e:=range evidence{
			ev:=e.Legal
			key:=fmt.Sprintf("%s/%s/%s",ev.DocumentID,ev.Article,ev.Clause)
			if keys[key] || len(keys)>=3{continue}
			keys[key]=true
			e.ID=fmt.Sprintf("L%d",len(out.Evidence)+1)
			ev.CitationID=e.ID
			out.Evidence=append(out.Evidence,e)
			kind:="Căn cứ theo phạm vi địa phương"
			if ev.AreaRank==2{kind="Căn cứ toàn quốc"}
			ref:=ev.DocumentNumber+" · "+ev.DocumentTitle
			if ev.Article!=""{ref+=" · Điều "+ev.Article}
			if ev.Clause!=""{ref+=", khoản "+ev.Clause}
			out.Claims=append(out.Claims,sectionClaim(areaLabel(a),kind,ref,e.ID))
			if sample:=strings.Join(strings.Fields(ev.Content)," ");sample!=""{
				runes:=[]rune(sample)
				if len(runes)>300{sample=string(runes[:300])+"…"}
				out.Claims=append(out.Claims,investmentDerivedClaim(areaLabel(a),"Trích đoạn để kiểm tra",sample,[]string{e.ID}))
			}
		}
	}
	if len(out.Evidence)==0{out.Status="insufficient_evidence"} else {
		s.composeInvestmentDecision(ctx,req,"analyze_incentives",d.sector,areas,&out)
		if ctx.Err()!=nil{return Result{},previous,ctx.Err()}
	}
	d.legalAsOf=req.AsOf
	return out,investmentState(d,req.Year),nil
}

package assistant

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"app/internal/assistant/tools"
)

var (
	articleSlot = regexp.MustCompile(`\bdieu ([0-9]+[a-z]?)\b`)
	clauseSlot = regexp.MustCompile(`\bkhoan ([0-9]+)\b`)
	yearFollow = regexp.MustCompile(`^(?:(?:the|con|vao) )?(?:nam )?((?:18|19|20|21|22)[0-9]{2})$`)
	legalNumber = regexp.MustCompile(`(?i)\b[0-9]+\s*/\s*(?:[0-9]{4}\s*/\s*[A-ZĐ][A-ZĐ0-9-]*|VBHN-[A-ZĐ][A-ZĐ0-9-]*)`)
)

func slot(re *regexp.Regexp, text string) string {
	if match := re.FindStringSubmatch(text); len(match) > 1 { return match[1] }
	return ""
}

func legalDate(value string) string {
	if _, err := time.Parse(time.DateOnly,value); err == nil { return value }
	return time.Now().In(time.FixedZone("ICT",7*3600)).Format(time.DateOnly)
}

func hasLegalQuestion(text string) bool {
	return articleSlot.MatchString(text) || clauseSlot.MatchString(text) ||
		hasPhrase(text,"luat","nghi dinh","thong tu","nghi quyet","quy hoach")
}

func documentEntity(q, normalized string) (string, bool) {
	if number := normalizedLegalNumber(q); number != "" { return number, false }
	title:=namedLegalTitle(normalized)
	switch title {
	case "luat quy hoach do thi va nong thon":
		return "Luật Quy hoạch đô thị và nông thôn",false
	case "luat quy hoach 2025":
		return "Luật Quy hoạch 2025",false
	case "luat quy hoach":
		return "Luật Quy hoạch",false
	case "luat dat dai":
		return "Luật Đất đai",false
	case "luat bao ve moi truong":
		return "Luật Bảo vệ môi trường",false
	case "luat moi truong":
		if !hasPhrase(normalized,"sua doi","bo sung","hop nhat","vbhn","du thao","luat thay the"){
			return "Luật Bảo vệ môi trường",false
		}
	}
	if title!=""{return title,false}
	if strings.HasPrefix(normalized,"van ban ") && !hasPhrase(normalized,"van ban nay","van ban do","van ban vua doc","van ban vua tra"){
		return strings.TrimPrefix(normalized,"van ban "),true
	}
	return "",false
}

func permittedSlot(text string, re *regexp.Regexp) string {
	resolved := slot(re,text)
	if len(resolved) > 5 { return "" }
	return resolved
}

// AnswerTurn never uses previous messages as evidence. Only selected values guide fresh queries.
func (s *Service) AnswerTurn(ctx context.Context, req Request, previous ConversationState) (Result, ConversationState, error) {
	q := strings.TrimSpace(req.Question)
	n := foldQuestion(q)
	if req.AsOf != "" {
		if _, err := time.Parse(time.DateOnly,req.AsOf); err != nil {
			return clarification("Ngày xét hiệu lực phải theo dạng YYYY-MM-DD."),previous,nil
		}
	}
	if n == "bat dau lai" || n == "chu de khac" {
		return Result{Status:"lookup_only", Message:"Đã đặt lại ngữ cảnh. Bạn muốn tra cứu gì?"}, ConversationState{}, nil
	}
	if count := utf8.RuneCountInString(q); count == 0 || count > 2000 {
		return clarification("Hãy nhập câu hỏi từ 1 đến 2.000 ký tự."), previous, nil
	}
	auto := req.Intent == "" || req.Intent == "auto"
	ctx, cancel := context.WithTimeout(ctx,assistantTurnTimeout)
	defer cancel()
	previous = versionState(previous)
	if req.DocumentKey!="" || req.DocumentMode!="" {
		out,err:=s.answerPinnedDocument(ctx,req)
		return out,previous,err
	}
	if auto && previous.Pending!=nil && previous.Pending.Kind=="investment_scope" {
		pending:=previous.Pending
		previous.Pending=nil
		if scope:=followInvestmentScope(n); scope!=""{
			priorReq:=Request{Question:pending.OriginalQuestion,Year:pending.Year,BoundaryCode:pending.BoundaryCode,TemporalScope:pending.TemporalScope}
			plan,ok:=recoverTurn(priorReq,previous)
			if ok && plan.Operation=="screen_locations" && len([]rune(priorReq.Question))<1900{
				priorReq.Question+=" "+scope
				return s.executeInvestmentTurn(ctx,priorReq,previous,plan)
			}
		}
	}
	sourceTopic:=investorDutySource(req,previous)
	recovery, canRecover := recoverTurn(req,previous)
	if auto && s.turnPlanner==nil && canRecover && !isReplyToPending(q,previous.Pending) {
		return s.executeInvestmentTurn(ctx,req,previous,recovery)
	}
	if auto && s.turnPlanner!=nil && !isReplyToPending(q,previous.Pending) {
		req.turnPlannerRouted=true
		p,err:=s.planFreeTurn(ctx,req,previous)
		if ctx.Err()!=nil{return Result{},previous,ctx.Err()}
		if canRecover && sourceTopic==nil && (err!=nil || preferRecoveredOperation(recovery.Operation,p.Operation)){
			return s.executeInvestmentTurn(ctx,req,previous,recovery)
		}
		if err!=nil{
			req.turnPlannerFailed=true
		}else if sourceTopic==nil || p.Operation=="unsupported" {
			switch p.Operation {
			case "compare_investment_locations","assess_project","screen_locations","compare_incentives","analyze_incentives","assess_risks","due_diligence","scenario_analysis","revise_investment_analysis","get_area_profile":
				return s.executeInvestmentTurn(ctx,req,previous,p)
			case "clarify":
				return turnClarification(p.Missing),previous,nil
			case "unsupported":
				return Result{Status:"unsupported",Message:"Mình không thể thực hiện yêu cầu này. Mình chỉ hỗ trợ tra cứu và phân tích dựa trên dữ liệu có nguồn."},previous,nil
			case "legal":
				req.forceLegalPlanner=true
			case "locality_overview","indicator_lookup","indicator_comparison":
				if normalizedLegalNumber(q)=="" && !articleSlot.MatchString(n) && !strictLegalApplicability(n){
					switch p.Operation{
					case "locality_overview":req.plannedMarketIntent=IntentLocalityOverview
					case "indicator_lookup":req.plannedMarketIntent=IntentAreaSnapshot
					case "indicator_comparison":req.plannedMarketIntent=IntentIndicatorComparison
					}
					if p.Indicator!="" && req.IndicatorCode==""{req.IndicatorQuery=p.Indicator}
				}
			}
		}
	}
	if auto && !req.forceLegalPlanner && req.plannedMarketIntent=="" {
		if out, view, handled, err := s.tools.answerGuideOrTransition(ctx,req,previous); handled {
			if err != nil { return Result{}, previous, err }
			if view != "" && out.Status == "answered" {
				previous = ConversationState{SchemaVersion:conversationSchemaVersion,LastIntent:out.Intent,LastOperation:out.Intent,ProvinceView:view}
			}
			return out, previous, nil
		}
	}
	if !req.forceLegalPlanner && req.plannedMarketIntent=="" && isInvestmentAdvisory(req,previous) {return s.answerInvestmentAdvisory(ctx,req,previous)}
	if auto && previous.Pending != nil && !isReplyToPending(req.Question, previous.Pending) &&
		candidateForLegalPlanner(req, previous) {
		previous.Pending = nil
	}
	var directive *legalPlannerDirective
	var plannedResponse *Result
	if auto && sourceTopic!=nil && !isReplyToPending(q,previous.Pending) {
		directive=sourceTopic
	} else {
		directive,plannedResponse=s.planLegalTurn(ctx, req, previous, auto)
	}
	if plannedResponse != nil {
		return *plannedResponse, previous, nil
	}
	if directive == nil && auto && previous.Pending == nil && s.legalPlanner == nil {
		directive = deterministicContextualComparison(req, previous)
		if directive == nil { directive = deterministicNamedSourceTopic(req) }
	}
	if directive != nil && len(directive.Comparison) > 0 {
		return s.answerPlannedLegalComparison(ctx, req, previous, directive)
	}
	if directive != nil {
		req.Intent = IntentLegalLookup
		req.legalPlannedOperation = directive.Operation
		req.legalSearchQuery = directive.SearchQuery
	}
	if req.forceLegalPlanner && directive==nil{req.Intent=IntentLegalLookup}
	resetTemporal:=auto && previous.LastIntent!=IntentLegalLookup && requestIsCurrentAgain(req.Question)
	if resetTemporal {
		next,ok:=currentTemporalRequest(req,previous)
		previous.TemporalScope,previous.Market,previous.Area,previous.Pending=nil,nil,nil,nil
		if !ok{return Result{Status:"lookup_only",Message:"Đã dùng địa giới mặc định và dữ liệu hiện có. Bạn muốn tra lại địa bàn nào?"},previous,nil}
		req=next
	} else if auto {
		req=inheritTemporalContext(req,previous)
	}
	if directive == nil && auto && !resetTemporal && previous.Market == nil && previous.Pending == nil && previous.LastIntent != IntentLegalLookup {
		prior, err := s.marketFromRecentQuestions(ctx,req)
		if err != nil { return Result{},previous,err }
		if prior != nil {
			previous.Market,previous.LastIntent = prior,IntentAreaSnapshot
		}
	}
	state := previous
	var legal *LegalContext
	var lookup, chosenID string
	if directive != nil {
		lookup, chosenID = directive.Lookup, directive.DocumentID
		legal = &LegalContext{ArticleNumber:directive.Article,ClauseNumber:directive.Clause}
		if directive.LegalAsOf != "" && req.AsOf == "" {
			req.AsOf = directive.LegalAsOf
		}
	}
	if auto && previous.Pending != nil {
		p := previous.Pending
		choice,choiceID,isDocumentReply:=pendingLegalDocumentReply(q,p)
		short := !isDocumentReply && utf8.RuneCountInString(q) <= 140 && !s.standaloneTurn(ctx, req)
		_,routePrompt:=routeQuestion(req)
		switch {
		case p.Kind=="document" && (isDocumentReply ||
			short && !articleSlot.MatchString(n) && !clauseSlot.MatchString(n) && !legalSubjectFollowUp(n) &&
			!planningOSMBrowse(q,n)):
			req.Intent = IntentLegalLookup
			req.Question = p.OriginalQuestion
			if p.TemporalScope!=nil{req.TemporalScope=p.TemporalScope}
			if p.AreaName!=""{req.AreaName=p.AreaName}
			if p.BoundaryCode!=""{req.BoundaryCode=p.BoundaryCode}
			if p.Legal != nil { copy := *p.Legal; legal = &copy }
			if utf8.RuneCountInString(req.Question) > 2000 || strings.TrimSpace(req.Question) == "" {
				return clarification("Không còn câu hỏi gốc hợp lệ. Vui lòng gửi lại."),ConversationState{},nil
			}
			lookup,chosenID=choice,choiceID
			if !isDocumentReply {
				lookup=q
				if entity,_:=documentEntity(q,n);entity!=""{lookup=entity}
			}
		case p.Kind == "area" || p.Kind == "comparison_area" || p.Kind == "indicator":
			next,filled,err := s.completeMarketPending(ctx,req,p)
			if err != nil { return Result{},previous,err }
			if filled {
				req = next
			} else if short && routePrompt!="" && p.Kind != "indicator" && !hasLegalQuestion(n) {
				result := clarification("Hãy nhập tên tỉnh, xã hoặc phường. Nếu trùng tên, thêm tỉnh/thành phố cha.")
				result.Intent = p.MarketIntent
				result.Areas=candidateAreas(p.AreaChoices)
				return result,state,nil
			}
		}
	}
	if auto && !resetTemporal && req.Question == q && req.Intent != IntentLegalLookup {
		next,err:=s.marketFollowUp(ctx,req,previous)
		if err != nil { return Result{},previous,err }
		req=next
	}
	documentContext:=previous.LastIntent==IntentLegalLookup && previous.Legal!=nil && previous.Legal.DocumentID!=""
	carryLegal:=directive==nil && (auto || req.Intent==IntentLegalLookup) && (req.Intent=="" || req.Intent=="auto" || req.Intent==IntentLegalLookup) && documentContext && !planningOSMBrowse(q,n) && legalConversationFollowUp(n) && !documentHint(q,n)
	law := req.Intent == IntentLegalLookup || (auto && (carryLegal || articleSlot.MatchString(n) ||
		strings.HasPrefix(n,"van ban ") || (questionIsLegal(q,n) && documentHint(q,n))))
	if law {
		if legal == nil { legal = &LegalContext{} }
		if lookup == "" && directive == nil { lookup,_ = documentEntity(q,n) }
		if article := slot(articleSlot,foldQuestion(req.Question)); article != "" { legal.ArticleNumber = article }
		if clause := slot(clauseSlot,foldQuestion(req.Question)); clause != "" { legal.ClauseNumber = clause }
		if lookup=="" && carryLegal{
			lookup=previous.Legal.DocumentNumber
			if lookup==""{lookup=previous.Legal.DocumentTitle}
			chosenID=previous.Legal.DocumentID
			// Only a numbered clause needs the previously selected Article.
			// A topical locator such as "điều nào" searches the whole document.
			if legal.ArticleNumber=="" && legal.ClauseNumber!="" {legal.ArticleNumber=previous.Legal.ArticleNumber}
			if !legal.AsOfExplicit && previous.Legal.AsOfExplicit && !legalRequestsPresentDay(n){
				legal.AsOf,legal.AsOfExplicit=previous.Legal.AsOf,true
			}
		}
		cfg:=strings.TrimSpace(req.AsOf)
		if cfg=="" {
			var dateErr error
			cfg,dateErr=explicitLegalQuestionDate(foldQuestion(req.Question))
			if dateErr!=nil{return clarification("Ngày xét hiệu lực trong câu hỏi không hợp lệ."),previous,nil}
		}
		if cfg=="" && legal.AsOfExplicit && !legalRequestsPresentDay(n){
			if _,err:=time.Parse(time.DateOnly,legal.AsOf);err==nil{cfg=legal.AsOf}
		}
		legal.AsOfExplicit=cfg!=""
		req.legalDateDefaulted=!legal.AsOfExplicit
		legal.AsOf=legalDate(cfg)
		if legal.AsOfExplicit{req.AsOf=legal.AsOf}
		legal.ArticleNumber = permittedSlot("dieu "+legal.ArticleNumber,articleSlot)
		legal.ClauseNumber = permittedSlot("khoan "+legal.ClauseNumber,clauseSlot)
		if directive != nil {
			req.LegalReadMode=directive.ReadMode
		} else {
			req.LegalReadMode=legalReadingMode(req.Question,lookup,legal.ArticleNumber)
		}
		ask := func(message string, choices []tools.DocumentCandidate) (Result, ConversationState, error) {
			state.LastIntent = IntentLegalLookup
			state.Pending = &PendingClarification{Kind:"document", OriginalQuestion:req.Question, Legal:legal, Choices:choices, TemporalScope:req.TemporalScope,
				AreaName:req.AreaName,BoundaryCode:req.BoundaryCode}
			result := clarification(message)
			result.Intent, result.AsOf, result.Choices = IntentLegalLookup, legal.AsOf, choices
			if len(choices) > 0 { result.Status = "needs_selection" }
			return result,state,nil
		}
		if lookup == "" && legal.ArticleNumber != "" {
			return ask("Bạn muốn tra Điều "+legal.ArticleNumber+" của văn bản nào? Có thể nhập tên hoặc số hiệu.",nil)
		}
		if lookup != "" {
			if s.tools.ResolveLegalDocument == nil { return Result{}, previous, fmt.Errorf("thiếu tool tra văn bản") }
			if utf8.RuneCountInString(lookup) > 140 {
				return ask("Hãy nhập tên ngắn hoặc số hiệu của văn bản.",nil)
			}
			lookupCtx,cancelLookup:=context.WithTimeout(ctx,legalDBTimeout)
			matches,err:=s.tools.ResolveLegalDocument.Execute(lookupCtx,lookup,legal.AsOf)
			cancelLookup()
			if err != nil { return Result{},previous,fmt.Errorf("tra danh mục văn bản: %w",err) }
			doc:=pickExactLegalDocument(matches,lookup,chosenID)
			if doc == nil {
				if len(matches) == 0 { return ask("Chưa thấy văn bản theo tên này. Bạn có thể nhập số hiệu hoặc tên đầy đủ.",nil) }
				return ask("Hãy chọn văn bản theo số thứ tự hoặc số hiệu dưới đây.",matches)
			}
			legal.DocumentID,legal.DocumentNumber,legal.DocumentTitle = doc.ID,doc.Number,doc.Title
			if directive != nil && directive.Operation == "resolve_document" {
				state.Pending=nil
				state.Legal,state.LastIntent,state.LastOperation=legal,IntentLegalLookup,IntentLegalLookup
				return Result{Status:"lookup_only",Intent:IntentLegalLookup,
					Message:"Đã chọn "+doc.Number+" · "+doc.Title+". Bạn muốn đọc Điều/Khoản hay tìm chủ đề nào?"},state,nil
			}
			if legal.ArticleNumber == "" && req.LegalReadMode=="" && previous.Pending != nil && previous.Pending.Kind=="document" &&
				!s.standaloneTurn(ctx,Request{Question:q,BoundaryCode:req.BoundaryCode}) && !strictLegalApplicability(foldQuestion(req.Question)) {
				return Result{Status:"lookup_only", Intent:IntentLegalLookup, AsOf:legal.AsOf,
					Message:"Đã chọn "+doc.Number+" · "+doc.Title+". Bạn muốn tra Điều nào?"},
					ConversationState{SchemaVersion:conversationSchemaVersion,LastIntent:IntentLegalLookup,Legal:legal},nil
			}
			req.Legal = legal
			req.AsOf = legal.AsOf
			req.Intent = IntentLegalLookup
		} else if auto && (articleSlot.MatchString(n) || clauseSlot.MatchString(n)) {
			req.Intent = IntentLegalLookup
		}
	}
	if req.Legal == nil {
		folded := foldQuestion(req.Question)
		if hasPhrase(folded,"dieu chinh cuc bo") && hasPhrase(folded,"quy hoach tinh") {
			req.Keywords = `"điều chỉnh cục bộ" "quy hoạch tỉnh" OR "điều chỉnh cục bộ" "quy hoạch cấp tỉnh"`
		}
	}

	answer,err := s.Answer(ctx,req)
	if err != nil { return Result{},previous,err }
	if answer.Intent!=IntentLegalLookup && answer.Intent!="" {
		advanceTemporalState(&state,answer)
	}
	if answer.Pending != nil {
		state.Pending, state.LastIntent,state.LastOperation = answer.Pending,answer.Intent,answer.Intent
		return answer,state,nil
	}
	state.Pending = nil
	if answer.Intent != "" { state.LastIntent,state.LastOperation = answer.Intent,answer.Intent }
	if answer.Intent == IntentLegalLookup { state.Legal = req.Legal }
	if answer.Market != nil { state.Legal=nil }
	if (answer.Intent==IntentIndicatorRanking || isOSMIntent(answer.Intent) && requestsDatedOSM(answer.TemporalScope)) &&
		answer.Market!=nil && len(answer.Market.Areas)==0 {
		state.Market,state.Area=answer.Market,nil
	}
	if answer.Market != nil && len(answer.Market.Areas)>0 {
		state.Market=answer.Market
		area := answer.Market.Areas[0]
		state.Area=&area
	}
	return answer,state,nil
}

func documentHint(q, normalized string) bool {
	entity,_ := documentEntity(q,normalized)
	return entity != ""
}

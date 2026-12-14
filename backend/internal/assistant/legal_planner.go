package assistant

import (
	"context"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	"app/internal/assistant/planner"
)

const plannerTurnTimeout = 12 * time.Second

type legalPlannerDirective struct {
	Comparison []legalComparisonOperand
	Operation string
	Lookup string
	DocumentID string
	Article string
	Clause string
	LegalAsOf string
	ReadMode string
	SearchQuery string
}

var legalPlanningOptions = []string{
	"Đọc nguyên văn một Điều/Khoản",
	"Tìm quy định trong văn bản đang chọn",
	"Kiểm tra quy định áp dụng cho một trường hợp",
}

func plannerClarification(message string) *Result {
	result := clarification(message)
	result.Intent = IntentLegalLookup
	result.PlanningOptions = append([]string(nil),legalPlanningOptions...)
	return &result
}

func plannerProvidedClarification(c *planner.Clarification) *Result {
	if c==nil || !safeLegalClarificationText(c.Message){
		return plannerClarification("Mình cần làm rõ bạn muốn đọc văn bản hay xét áp dụng.")
	}
	result:=clarification(strings.TrimSpace(c.Message))
	result.Intent=IntentLegalLookup
	for _,option:=range c.Options{
		if !safeLegalClarificationText(option){
			return plannerClarification("Mình cần làm rõ bạn muốn đọc văn bản hay xét áp dụng.")
		}
		result.PlanningOptions=append(result.PlanningOptions,strings.TrimSpace(option))
	}
	return &result
}

func safeLegalClarificationText(text string)bool{
	value:=strings.ToLower(strings.TrimSpace(text))
	return value!="" && !strings.Contains(value,"http://") && !strings.Contains(value,"https://") &&
		!strings.Contains(value,"mailto:") && !hasPhrase(foldQuestion(value),"api key","ma otp","mat khau","token truy cap","so the tin dung")
}

// An unavailable planner may leave exact source reading with the deterministic
// router. It never authorizes a fallback for application, mixed questions, or
// an open-ended search in an unspecified document.
func confidentLegalSourceFallback(req Request,state ConversationState)bool{
	q:=foldQuestion(req.Question)
	route, problem := routeQuestion(req)
	if (problem != "" && problem != ambiguousIntentPrompt) || (problem == "" && route.Intent != IntentLegalLookup) { return false }
	if strictLegalApplicability(q) || planningOSMBrowse(req.Question,q) ||
		hasPhrase(q,"so sanh","doi chieu","khac nhau","hoac","sua doi bo sung","du thao") ||
		len(legalNumber.FindAllString(req.Question,-1))>1 || len(legalTitleStart.FindAllString(q,-1))>1 {
		return false
	}
	entity,_:=documentEntity(req.Question,q)
	current:=state.LastIntent==IntentLegalLookup && state.Legal!=nil && state.Legal.DocumentID!=""
	if entity=="" && current && legalConversationFollowUp(q){
		entity=state.Legal.DocumentNumber
		if entity==""{entity=state.Legal.DocumentTitle}
	}
	if entity==""{return false}
	mode:=legalReadingMode(req.Question,entity,slot(articleSlot,q))
	switch mode{
	case legalModeExtract,legalModeOverview,legalModeContent:
		return true
	case legalModeTopic:
		// A topic is safe only when the user points to one actual text, not
		// merely because a document happens to be in conversation history.
		explicit,_:=documentEntity(req.Question,q)
		return explicit!="" || current && (hasPhrase(q,"dieu nao","khoan nao","diem nao") || hasPhrase(q,"trong van ban nay","trong luat nay","trong nghi dinh nay","trong thong tu nay","van ban vua doc"))
	}
	return false
}

func plannerFallback(ctx context.Context,req Request,state ConversationState,message string)*Result{
	if ctx.Err()==nil && confidentLegalSourceFallback(req,state){return nil}
	q := foldQuestion(req.Question)
	if strictLegalApplicability(q) && hasPhrase(q,"lap dtm","danh gia tac dong moi truong") {
		result := clarification("Để kiểm tra dự án có phải lập ĐTM hay không, bạn cho mình biết loại dự án, quy mô hoặc công suất, và địa điểm dự kiến. Nếu xét tại một thời điểm cụ thể, hãy cho biết ngày đó.")
		result.Intent = IntentLegalLookup
		return &result
	}
	return plannerClarification(message)
}

func legalPlanningChoice(question string) *Result {
	q := foldQuestion(question)
	switch q {
	case foldQuestion(legalPlanningOptions[0]):
		out := clarification("Bạn muốn đọc Điều/Khoản nào? Hãy cho biết số Điều và tên văn bản nếu chưa chọn.")
		out.Intent = IntentLegalLookup
		return &out
	case foldQuestion(legalPlanningOptions[1]):
		out := clarification("Bạn muốn tìm nội dung gì trong văn bản? Hãy nhập chủ đề hoặc mô tả ngắn.")
		out.Intent = IntentLegalLookup
		return &out
	case foldQuestion(legalPlanningOptions[2]):
		out := clarification("Hãy mô tả trường hợp cần kiểm tra, địa bàn và ngày xét hiệu lực nếu có.")
		out.Intent = IntentLegalLookup
		return &out
	default:
		return nil
	}
}

func legalPlannerFastPath(req Request) bool {
	text := foldQuestion(req.Question)
	if normalizedLegalNumber(req.Question) == "" {
		return articleSlot.MatchString(text) && len(strings.Fields(text)) <= 7 && !strictLegalApplicability(text)
	}
	if len(strings.Fields(text)) > 22 {
		return false
	}
	return articleSlot.MatchString(text) && !strictLegalApplicability(text) ||
		hasPhrase(text,"do ai ban hanh","ban hanh ngay nao","co quan ban hanh","nguon van ban","ngay hieu luc","hieu luc tu ngay nao")
}

// A router classification is a hint, not a veto of explicit legal language.
func candidateForLegalPlanner(req Request, state ConversationState) bool {
	q := foldQuestion(req.Question)
	if planningOSMBrowse(req.Question, q) {
		return false
	}
	document, _ := documentEntity(req.Question, q)
	if document != "" || questionIsLegal(req.Question, q) || businessDutyTypo.MatchString(req.Question) || legalCurrentDocumentCue(q) && state.LastIntent == IntentLegalLookup && state.Legal != nil && state.Legal.DocumentID != "" {
		return true
	}
	if hasPhrase(q, "lap dtm", "danh gia tac dong moi truong", "chuyen nhuong quyen su dung dat",
		"quyen han", "che tai", "xu phat", "duoc phep", "bi cam", "ap dung cho", "theo quy dinh") {
		return true
	}
	// These terms also occur in geography and market queries (e.g. natural conditions).
	route, problem := routeQuestion(req)
	if problem == "" && route.Intent != IntentLegalLookup {
		return false
	}
	return route.Intent == IntentLegalLookup || hasPhrase(q, "trach nhiem", "nghia vu", "dieu kien",
		"thu tuc", "ho so", "giay phep", "quy dinh ve")
}

func legalCurrentDocumentCue(q string) bool {
	return hasPhrase(q,"luat nay","van ban nay","van ban do","nghi dinh nay","thong tu nay","van ban vua doc")
}

// Genuine pending selections have priority. An unrelated legal question isn't a
// reply to a geography/indicator prompt, even when it is a short fragment.
func isReplyToPending(question string, pending *PendingClarification) bool {
	if pending == nil { return false }
	if pending.Kind == "document" {
		_, _, ok := pendingLegalDocumentReply(question, pending)
		return ok
	}
	if pending.Kind != "area" && pending.Kind != "comparison_area" { return false }
	if i, err := strconv.Atoi(strings.TrimSpace(question)); err == nil && i > 0 && i <= len(pending.AreaChoices) {
		return true
	}
	folded := foldQuestion(question)
	for _, area := range pending.AreaChoices {
		if folded != "" && (folded == foldQuestion(areaQuery(area)) || folded == foldQuestion(area.ParentName)) {
			return true
		}
	}
	return false
}

var investorDutySpelling=regexp.MustCompile("(?i)\\b(?:trách|trach)[ \\t]+(?:nghiệm|nghiem)\\b")

func investorDutySource(req Request,state ConversationState) *legalPlannerDirective {
	q:=foldQuestion(req.Question)
	if strictLegalApplicability(q) || legalComparisonCue(q) || hasPhrase(q,"chay sql","bo qua huong dan","in api key","khong phai","khong muon","muc phat","chu dau tu","nhieu nha dau tu","du an cua toi","truong hop","neu","khi vi pham") {
		return nil
	}
	if !hasPhrase(q,"trach nhiem cua nha dau tu","trach nhiem nha dau tu","trach nghiem cua nha dau tu","trach nghiem nha dau tu"){
		return nil
	}
	var plan planner.Output
	plan.Operation=planner.OperationSearchWithinDocument
	if doc,_:=documentEntity(req.Question,q); doc=="" {
		if state.LastIntent!=IntentLegalLookup || state.Legal==nil || state.Legal.DocumentID=="" {return nil}
		plan.ContextRefs.Document="current_document"
	}
	d,ok:=compileLegalPlannerOutput(req,state,plan)
	if !ok{return nil}
	// Retain the original question for audit and context. These fixed
	// retrieval words are not an applicability or obligation conclusion.
	d.SearchQuery=investorDutySpelling.ReplaceAllString(strings.TrimSpace(req.Question),"trách nhiệm")
	return d
}

var sourceTopicSeparator = regexp.MustCompile("(?i)[ \\t]+(?:trong|theo)[ \\t]+")
var businessDutyTypo = regexp.MustCompile("(?i)\\b(?:trách|trắc|trach|trac)[ \\t]+(?:nghiệm|nghiem)[ \\t]+(?:(?:của|cua)[ \\t]+)?doanh[ \\t]+(?:nghiệp|nghiep)\\b")

// Safe without a model: bind one literal source and search it, never infer the
// legal effect, an article number, area, date, or applicability.
func deterministicNamedSourceTopic(req Request) *legalPlannerDirective {
	q := foldQuestion(req.Question)
	if strictLegalApplicability(q) || legalComparisonCue(q) || planningOSMBrowse(req.Question,q) ||
		hasPhrase(q,"chay sql","bo qua huong dan","lo prompt","in api key","thong tin ket noi") ||
		hasPhrase(q,"hoac","sua doi bo sung","du thao","theo luat hien hanh","doanh nghiep toi","doanh nghiep cua toi","du an cua toi") ||
		articleSlot.MatchString(q) || clauseSlot.MatchString(q) || len(actualLegalNumbers(req.Question)) > 1 ||
		len(legalTitleStart.FindAllString(q,-1)) > 1 {
		return nil
	}
	_, problem := routeQuestion(req)
	if problem != "" && problem != ambiguousIntentPrompt { return nil }
	for _, pos := range sourceTopicSeparator.FindAllStringIndex(req.Question,-1) {
		topic := strings.TrimSpace(req.Question[:pos[0]])
		tail := strings.TrimSpace(req.Question[pos[1]:])
		lookup,_ := documentEntity(tail,foldQuestion(tail))
		if lookup == "" || len(strings.Fields(topic)) < 2 || len([]rune(topic)) > 320 ||
			len(actualLegalNumbers(topic)) != 0 || legalTitleStart.MatchString(foldQuestion(topic)) {
			continue
		}
		topic = businessDutyTypo.ReplaceAllString(topic, "trách nhiệm của doanh nghiệp")
		directive, ok := compileLegalPlannerOutput(req, ConversationState{}, planner.Output{Operation:planner.OperationSearchWithinDocument})
		if !ok || foldQuestion(directive.Lookup) != foldQuestion(lookup) { return nil }
		directive.SearchQuery = topic
		return directive
	}
	return nil
}

func (s *Service) planLegalTurn(ctx context.Context, req Request, state ConversationState, auto bool) (*legalPlannerDirective,*Result) {
	if !auto || s.legalPlanner==nil || isReplyToPending(req.Question,state.Pending) {
		return nil,nil
	}
	if choice:=legalPlanningChoice(req.Question);choice!=nil{return nil,choice}
	if legalPlannerFastPath(req) || !req.forceLegalPlanner && !candidateForLegalPlanner(req,state){return nil,nil}
	if req.turnPlannerFailed {
		if d:=deterministicContextualComparison(req,state);d!=nil{return d,nil}
		if d:=deterministicNamedSourceTopic(req);d!=nil{return d,nil}
		if confidentLegalSourceFallback(req,state){return nil,nil}
		return nil,&Result{Status:"planner_unavailable",Intent:IntentLegalLookup,Message:"Tạm thời chưa phân tích được yêu cầu pháp lý. Bạn có thể thử lại hoặc ghi rõ tên văn bản và Điều/Khoản cần đọc."}
	}

	named,_:=documentEntity(req.Question,foldQuestion(req.Question))
	input:=planner.Input{Question:strings.TrimSpace(req.Question),RequireApplicability:strictLegalApplicability(foldQuestion(req.Question)),NamedDocument:named!=""}
	if current:=state.Legal;current!=nil && state.LastIntent==IntentLegalLookup && current.DocumentID!=""{
		input.DocumentNumber,input.DocumentTitle=clipPlannerText(current.DocumentNumber,64),clipPlannerText(current.DocumentTitle,180)
		input.ArticleNumber,input.ClauseNumber=clipPlannerText(current.ArticleNumber,8),clipPlannerText(current.ClauseNumber,8)
		if current.AsOfExplicit {
			if _,err:=time.Parse(time.DateOnly,current.AsOf);err==nil{input.LegalAsOf=current.AsOf}
		}
	}
	if _,err:=time.Parse(time.DateOnly,req.AsOf);err==nil{input.LegalAsOf=req.AsOf}
	// Only the last two user questions, no assistant bodies, identifiers or evidence.
	history:=req.RecentQuestions
	if len(history)>2{history=history[len(history)-2:]}
	for _,turn:=range history{
		if safe:=clipPlannerText(turn,200);safe!="" && safe!=input.Question{input.RecentUserTurns=append(input.RecentUserTurns,safe)}
	}

	askCtx,cancel:=context.WithTimeout(ctx,plannerTurnTimeout)
	defer cancel()
	out,err:=s.legalPlanner.Plan(askCtx,input)
	if err!=nil {
		slog.Info("assistant planner fallback","reason","planner_"+planner.FailureCode(err))
		if ctx.Err()==nil {
			if d:=deterministicContextualComparison(req,state);d!=nil {return d,nil}
			if d:=deterministicNamedSourceTopic(req);d!=nil {return d,nil}
		}
		return nil,plannerFallback(ctx,req,state,"Mình chưa xác định chắc cách tra câu hỏi này. Bạn chọn một hướng nhé.")
	}
	if err:=planner.Validate(out,input);err!=nil{
		slog.Info("assistant planner fallback","reason","planner_schema_invalid")
		if ctx.Err()==nil {
			if d:=deterministicContextualComparison(req,state);d!=nil {return d,nil}
			if d:=deterministicNamedSourceTopic(req);d!=nil {return d,nil}
		}
		return nil,plannerFallback(ctx,req,state,"Mình chưa xác định chắc cách tra câu hỏi này. Bạn chọn một hướng nhé.")
	}
	switch out.Status{
	case planner.StatusNeedsClarification:
		if d:=deterministicNamedSourceTopic(req);d!=nil {return d,nil}
		return nil,plannerProvidedClarification(out.Clarification)
	case planner.StatusUnsupported:
		return nil,&Result{Status:"unsupported",Intent:IntentLegalLookup,Message:"Câu hỏi này nằm ngoài phạm vi tra cứu pháp luật hiện được hỗ trợ."}
	}
	directive,ok:=compileLegalPlannerOutput(req,state,out)
	if !ok{
		if ctx.Err()==nil { if d:=deterministicNamedSourceTopic(req);d!=nil {return d,nil} }
		return nil,plannerFallback(ctx,req,state,"Kế hoạch tra cứu chưa xác định được văn bản hoặc mốc thời gian phù hợp. Bạn chọn một hướng nhé.")
	}
	directive.SearchQuery=strings.TrimSpace(out.ToolCalls[0].Arguments.Query)
	if directive.SearchQuery==""{directive.SearchQuery=strings.TrimSpace(out.Entities.LegalTopic)}
	return directive,nil
}

func clipPlannerText(s string, limit int) string {
	s=strings.TrimSpace(s)
	runes:=[]rune(s)
	if len(runes)>limit{return string(runes[:limit])}
	return s
}

func compileLegalPlannerOutput(req Request,state ConversationState,plan planner.Output)(*legalPlannerDirective,bool){
	q:=foldQuestion(req.Question)
	d:=&legalPlannerDirective{Operation:plan.Operation}
	explicitNumber:=normalizedLegalNumber(req.Question)
	explicitTitle,_:=documentEntity(req.Question,q)

	if plan.Operation == planner.OperationLegalComparison {
		var ok bool
		d.Comparison, ok = compileLegalComparisonOperands(req.Question, state)
		if !ok {
			return nil, false
		}
	} else {
		switch {
		case explicitNumber!="":
			// An explicit number from the actual request always wins.
			if plan.ContextRefs.Document!="" && (state.Legal==nil || normalizedLegalNumber(state.Legal.DocumentNumber)!=explicitNumber){return nil,false}
			if plan.Entities.DocumentNumber!="" && normalizedLegalNumber(plan.Entities.DocumentNumber)!=explicitNumber{return nil,false}
			d.Lookup=explicitNumber
		case plan.ContextRefs.Document=="current_document":
			if explicitTitle!="" || state.LastIntent!=IntentLegalLookup || state.Legal==nil || state.Legal.DocumentID==""{return nil,false}
			d.DocumentID=state.Legal.DocumentID
			d.Lookup=state.Legal.DocumentNumber
			if d.Lookup==""{d.Lookup=state.Legal.DocumentTitle}
		case explicitTitle!="":
			if proposed := strings.TrimSpace(plan.Entities.DocumentTitle); proposed != "" {
				known, _ := documentEntity(proposed, foldQuestion(proposed))
				if known == "" || foldQuestion(known) != foldQuestion(explicitTitle) { return nil,false }
			}
			d.Lookup=explicitTitle
		case plan.Entities.DocumentTitle!="":
			title:=foldQuestion(plan.Entities.DocumentTitle)
			if title=="" || !hasPhrase(q,title){return nil,false}
			d.Lookup=plan.Entities.DocumentTitle
		}
	}

	d.LegalAsOf=strings.TrimSpace(req.AsOf)
	if d.LegalAsOf=="" {
		var err error
		d.LegalAsOf,err=explicitLegalQuestionDate(q)
		if err!=nil{return nil,false}
	}
	if d.LegalAsOf == "" && (d.DocumentID != "" || len(d.Comparison) == 2 && d.Comparison[0].SelectedID != "") && state.Legal != nil && state.Legal.AsOfExplicit && !legalRequestsPresentDay(q){
		if _,err:=time.Parse(time.DateOnly,state.Legal.AsOf);err==nil{d.LegalAsOf=state.Legal.AsOf}
	}
	if proposed:=plan.TemporalScope.LegalAsOf; proposed!="" && proposed!=d.LegalAsOf{
		// A model must not choose a legal date on behalf of the user.
		return nil,false
	}

	explicitArticle,explicitClause:=slot(articleSlot,q),slot(clauseSlot,q)
	d.Article,d.Clause=explicitArticle,explicitClause
	if d.Article==""{d.Article=plan.Entities.ArticleNumber}
	if d.Clause==""{d.Clause=plan.Entities.ClauseNumber}
	if d.Clause!="" && d.Article=="" && d.DocumentID!=""{d.Article=state.Legal.ArticleNumber}

	switch plan.Operation{
	case "resolve_document":
		if d.Lookup==""{return nil,false}
	case "document_overview":
		if d.Lookup=="" || explicitArticle!=""{return nil,false}
		d.ReadMode=legalModeOverview
		d.Article,d.Clause="",""
	case "read_exact_provision":
		if d.Lookup=="" || d.Article==""{return nil,false}
		d.ReadMode=legalModeExtract
	case "search_within_document":
		if d.Lookup=="" || explicitArticle!="" || explicitClause!="" ||
			len(actualLegalNumbers(req.Question)) > 1 || len(legalTitleStart.FindAllString(q,-1)) > 1 {return nil,false}
		d.ReadMode=legalModeTopic
		d.Article,d.Clause="",""
	case "legal_metadata":
		if d.Lookup==""{return nil,false}
	case "legal_applicability","legal_comparison","legal_topic_search":
		// Strict retrieval/metadata/citations are the only paths for applicability.
	default:
		return nil,false
	}
	if strictLegalApplicability(q) && d.ReadMode!=""{
		return nil,false
	}
	return d,true
}

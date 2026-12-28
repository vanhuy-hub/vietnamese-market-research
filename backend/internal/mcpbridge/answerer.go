package mcpbridge

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"app/internal/assistant"
	"app/internal/mcpagent"
	"app/internal/utils"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type Answerer struct {
	engine *mcpagent.Engine
	slots chan struct{}
}

func New(ctx context.Context, server *mcp.Server, key, model string) (*Answerer, func() error, error) {
	st, ct := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil { return nil, nil, err }
	client := mcp.NewClient(&mcp.Implementation{Name:"market-api", Version:"0.1.0"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		_ = ss.Close()
		return nil, nil, err
	}
	closeMCP := func() error { return errors.Join(cs.Close(), ss.Close()) }
	engine, err := mcpagent.New(ctx, cs, key, model, false, nil)
	if err != nil {
		_ = closeMCP()
		return nil, nil, err
	}
	return &Answerer{engine:engine, slots:make(chan struct{}, 4)}, closeMCP, nil
}

func boundText(s string, limit int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= limit { return s }
	return string([]rune(s)[:limit])
}

func (a *Answerer) AnswerTurn(parent context.Context, req assistant.Request,
	state assistant.ConversationState,
) (assistant.Result, assistant.ConversationState, error) {
	if err := parent.Err(); err != nil { return assistant.Result{}, state, err }
	q := strings.TrimSpace(req.Question)
	if q == "" || utf8.RuneCountInString(q)>2000 || strings.ContainsRune(q,0) {
		return assistant.Result{}, state, utils.NewAppError("VALIDATION_ERROR",
			"Câu hỏi phải dài từ 1 đến 2.000 ký tự.", http.StatusBadRequest, nil)
	}
	select {
	case a.slots <- struct{}{}:
		defer func(){ <-a.slots }()
	default:
		return assistant.Result{}, state, utils.NewAppError("ASSISTANT_BUSY",
			"Đang có nhiều lượt tra cứu. Bạn thử lại sau.", http.StatusTooManyRequests, nil)
	}

	ctx, cancel := context.WithTimeout(parent, 50*time.Second)
	defer cancel()
	ctx=mcpagent.WithCompositionID(ctx,uuid.NewString())
	history := mcpagent.TurnContext{
		BoundaryCode: boundText(req.BoundaryCode,100),
	}
	if state.MCP != nil {
		prior := state.MCP.PriorQuestions
		if len(prior)>3 { prior = prior[len(prior)-3:] }
		for _, question := range prior {
			history.PriorQuestions = append(history.PriorQuestions, boundText(question, 1200))
		}
		history.Pending = boundText(state.MCP.Pending,300)
	}
	previous := ""
	if state.MCP != nil { previous = state.MCP.Domain }
	domain := chooseDomain(q, previous)
	if state.MCP != nil && state.MCP.Scope != nil && (domain == previous || domain == "general") {
		history.VerifiedScope = contextLabels(*state.MCP.Scope)
	}
	var trustedOverview, landUseFallback *assistant.Result
	prepare := func(items []mcpagent.Evidence) ([]mcpagent.Evidence,[]string) {
		if domain=="overview" { trustedOverview=singleTrustedOverview(items) }
		if domain=="planning" { landUseFallback=trustedLandUseFallback(q, items) }
		return projectSources(items)
	}
	raw, sources, err := a.engine.RunWithTools(ctx, q, history, false, prepare, toolsForDomain(domain),func()bool{return trustedOverview!=nil})
	if parent.Err() != nil { return assistant.Result{}, state, parent.Err() }

	result := assistant.Result{Status:"insufficient_evidence"}
	available := make(map[string]assistant.Evidence, len(sources))
	provenance := make(map[string]string,len(sources))
	hasDiscoverySources := false
	for _, source := range sources {
		var row assistant.Evidence
		if json.Unmarshal(source.Data,&row)!=nil || row.ID!=source.ID { continue }
		available[row.ID] = row
		provenance[row.ID]=source.Tool
		if (source.Tool=="search_legal_documents_by_topic" || source.Tool=="search_investment_policies") && row.Legal!=nil { hasDiscoverySources=true }
		result.Evidence = append(result.Evidence,row)
		if row.AdvisoryReport!=nil && result.Investment==nil {
			result.Intent=assistant.IntentInvestmentAdvisory
			result.Investment=row.AdvisoryReport
			result.MCPRunID=uuid.NewString()
			result.AsOf=row.AdvisoryAsOf
		}
	}
	if trustedOverview!=nil {
		// The tool already produced a complete, sourced overview. Preserve
		// its structure even if optional model composition failed.
		result=*trustedOverview
	} else if err != nil && landUseFallback != nil && len(raw.Claims)==0 {
		result=*landUseFallback
	} else {
	if err != nil && len(result.Evidence)==0 {
		status, code := http.StatusServiceUnavailable, "ASSISTANT_UNAVAILABLE"
		if errors.Is(ctx.Err(),context.DeadlineExceeded) {
			status, code = http.StatusGatewayTimeout, "ASSISTANT_TIMEOUT"
		}
		return assistant.Result{}, state, utils.NewAppError(code,
			"Chưa thể hoàn tất tra cứu. Bạn có thể thử lại.", status, nil)
	}
	applyProjectedAnswer(q,domain,raw,err,&result,available,provenance,hasDiscoverySources,mcpagent.CompositionID(ctx))
	}
	if landUseFallback != nil && len(result.Claims)==0 && result.Status!="answered" { result=*landUseFallback }
	appendEnterpriseReferenceWarning(&result)
	next := state
	recent := append(history.PriorQuestions, boundText(q,1200))
	if len(recent)>3 { recent = recent[len(recent)-3:] }
	next.MCP = &assistant.MCPContext{PriorQuestions:recent, Domain:domain}
	if domain==previous && state.MCP!=nil { next.MCP.Scope=state.MCP.Scope }
	if result.Status=="answered" || result.Status=="answered_from_evidence" || (result.Status=="lookup_only" && result.Investment!=nil) {
		scope := verifiedScope(result.Evidence)
		if r:=result.Investment;r!=nil {
			scope.Sector,scope.ProfileCode,scope.LastRunID=r.Sector,r.ProfileCode,result.MCPRunID
			if r.ProfileCode!="" && r.ProfileVersion!="" { scope.ProfileCode=r.ProfileCode+"-"+r.ProfileVersion }
			scope.Year,scope.BoundaryCode,scope.LegalAsOf=r.Year,r.BoundaryCode,result.AsOf
			scope.Areas=nil
			for _, candidate:=range r.Candidates { scope.Areas=append(scope.Areas,candidate.Name) }
		}
		next.MCP.Scope=&scope
	}
	if result.Status=="partial_answer" && domain!="advisory" {
		// Partial answers do not implicitly pin resolver alternatives or
		// unverified geography. Only cited substantive rows may inform scope.
		var cited []assistant.Evidence
		citedIDs:=map[string]bool{}
		for _, claim:=range result.Claims {for _,id:=range claim.EvidenceIDs {citedIDs[id]=true}}
		for _, row:=range result.Evidence {
			if !citedIDs[row.ID] || provenance[row.ID]=="resolve_admin_area" || provenance[row.ID]=="resolve_legal_document" {continue}
			cited=append(cited,row)
		}
		scope:=verifiedScope(cited)
		if len(scope.Areas)==1 || scope.DocumentNumber!="" || len(scope.Indicators)>0 {
			if strings.TrimSpace(raw.Clarification)=="" {next.MCP.Scope=&scope}
		}
	}
	if domain=="advisory" {
		brief:=assistant.MCPScope{}
		if domain==previous && state.MCP!=nil && state.MCP.Scope!=nil {
			brief=*state.MCP.Scope
		}
		if next.MCP.Scope==nil { next.MCP.Scope=&brief }
		copyScope:=*next.MCP.Scope
		copyScope.ProjectArea,copyScope.Budget,copyScope.Workers=brief.ProjectArea,brief.Budget,brief.Workers
		if area,budget,workers:=assistant.RecognizeMCPProjectSlots(q);area!="" || budget!="" || workers!="" {
			if area!="" { copyScope.ProjectArea=area }
			if budget!="" { copyScope.Budget=budget }
			if workers!="" { copyScope.Workers=workers }
		}
		next.MCP.Scope=&copyScope
	}

	if result.Status=="needs_clarification" { next.MCP.Pending = result.Message }
	return result, next, nil
}


// applyProjectedAnswer never uses failed/unprojected tool outputs. Model
// claims retain their existing validator; deterministic fallback is limited
// to the renderer's exact typed/projected facts with valid source IDs.
func applyProjectedAnswer(question,domain string, raw mcpagent.Answer, composerErr error, result *assistant.Result, available map[string]assistant.Evidence, provenance map[string]string, hasDiscoverySources bool, compositionIDs ...string) {
	used:=map[string]bool{}
	dropped:=0
	audit:=newClaimAudit(question,domain,composerErr!=nil,strings.TrimSpace(raw.Clarification)!="",compositionIDs...)
	defer audit.finish(result)
	for i, claim:=range raw.Claims {
		section:=""
		kind:=claim.Kind
		// Older composer replies may omit kind. Do not allow a plainly
		// prescriptive investment recommendation to bypass the new check
		// merely by being mislabeled as a fact.
		if (kind=="" || kind=="fact") && isPrescriptiveInvestmentClaim(question,claim.Text) {kind="recommendation"}
		audit.generated[diagnosticClaimKind(kind)]++
		if reason:=claimRejectionReason(claim.Text,claim.Sources,available); reason!="" {
			dropped++
			audit.reject(i+1,kind,reason,claim.Sources)
			continue
		}
		switch kind {
		case "interpretation","recommendation":
			if reason:=conditionalClaimRejectionReason(question,kind,claim.Text,claim.Sources,available,provenance); reason!="" {
				dropped++
				audit.reject(i+1,kind,reason,claim.Sources)
				continue
			}
			section="Nhận định"
			if kind=="recommendation" {section="Khuyến nghị có điều kiện"}
		}
		result.Claims=append(result.Claims,assistant.Claim{Section:section,Text:claim.Text,EvidenceIDs:claim.Sources})
		audit.accepted[diagnosticClaimKind(kind)]++
		for _, id:=range claim.Sources {used[id]=true}
	}
	missing:=strings.TrimSpace(raw.Missing)
	clarification:=strings.TrimSpace(raw.Clarification)
	result.Message=missing
	addMessage:=func(note string){if note!="" {result.Message=strings.TrimSpace(result.Message+"\n\n"+note)}}
	incomplete:=composerErr!=nil || dropped>0 || missing!="" || clarification!=""
	switch {
	case len(result.Claims)>0:
		result.Status="answered"
		if incomplete {
			result.Status="partial_answer"
			if dropped>0 {addMessage("Một số nhận định chưa khớp đủ với nguồn; chỉ hiển thị phần đã có căn cứ.")}
			if clarification=="" {
				// The renderer receives all evidence so it can still detect
				// scope ambiguity; append only relevant uncited facts.
				fallback:=renderEvidenceFallback(question,domain,result.Evidence,provenance)
				if appendUncitedFallbackClaims(result, fallback, used,available)>0 {
					addMessage("Bổ sung dữ liệu đã tra cứu trực tiếp từ nguồn.")
				}
			}
			addMessage(clarification)
		}
	case clarification!="":
		result.Status,result.Message="needs_clarification",clarification
		if hasDiscoverySources {addMessage("Có nguồn đọc tham khảo bên dưới, chưa xác nhận hiệu lực áp dụng.")} else {result.Evidence=nil}
		result.Investment,result.MCPRunID=nil,""
		return
	case len(result.Evidence)>0:
		fallback:=renderEvidenceFallback(question,domain,result.Evidence,provenance)
		for _, claim:=range fallback {
			if len(claim.EvidenceIDs)==0 {continue}
			valid:=true
			for _, id:=range claim.EvidenceIDs {if _,ok:=available[id];!ok {valid=false;break}}
			if !valid {continue}
			result.Claims=append(result.Claims,claim)
			for _, id:=range claim.EvidenceIDs {used[id]=true}
		}
		if len(result.Claims)>0 {
			result.Status="partial_answer"
			if missing=="" && clarification=="" && isCompleteDirectEvidenceFallback(question,domain,result.Evidence,result.Claims,provenance) {
				result.Status="answered_from_evidence"
				addMessage("Trả lời trực tiếp từ dữ liệu đã tra cứu; chưa tổng hợp bằng mô hình.")
			} else {addMessage("Hiển thị trực tiếp các dữ liệu có căn cứ; chưa đủ để kết luận toàn bộ câu hỏi.")}
			addMessage(clarification)
		} else if composerErr!=nil || dropped>0 || hasDiscoverySources {
			result.Status="lookup_only"
			addMessage("Đã tra được nguồn bên dưới, nhưng chưa tổng hợp được câu trả lời có đủ trích dẫn.")
			sourceOnly:=hasDiscoverySources
			for _, row:=range result.Evidence {if row.Legal!=nil && row.Legal.DateRank<0 {sourceOnly=true;break}}
			if sourceOnly {addMessage("Đây là nguồn để đọc nội dung; chưa xác nhận hiệu lực áp dụng.")}
		}
	default:
		// No usable evidence: preserve the existing insufficient-evidence result.
	}
	if len(result.Claims)>0 {
		cited:=result.Evidence[:0]
		allLegal,sourceOnly:=true,false
		for _, row:=range result.Evidence {
			if !used[row.ID] && row.AdvisoryReport==nil {continue}
			cited=append(cited,row)
			allLegal=allLegal && row.Legal!=nil
			sourceOnly=sourceOnly || (row.Legal!=nil && row.Legal.DateRank<0)
		}
		result.Evidence=cited
		if allLegal {result.Intent=assistant.IntentLegalLookup}
		if sourceOnly {addMessage("Phần trích luật dùng để đọc nội dung văn bản, không xác nhận hiệu lực áp dụng.")}
	}
	if result.Message=="" && len(result.Claims)==0 {result.Message="Chưa tìm được nguồn đủ để trả lời câu hỏi này."}
}


// appendUncitedFallbackClaims supplements valid model claims without repeating
// sources or exceeding the response claim budget. Renderer handles relevance.
func appendUncitedFallbackClaims(result *assistant.Result, fallback []assistant.Claim, used map[string]bool, available map[string]assistant.Evidence) int {
	added:=0
	for _, claim:=range fallback {
		if added>=6 || len(result.Claims)>=20 {break}
		if len(claim.EvidenceIDs)==0 {continue}
		valid:=true
		for _, id:=range claim.EvidenceIDs {
			if _,ok:=available[id];!ok || used[id] {valid=false;break}
		}
		if !valid {continue}
		result.Claims=append(result.Claims,claim)
		for _,id:=range claim.EvidenceIDs {used[id]=true}
		added++
	}
	return added
}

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
	var trustedOverview *assistant.Result
	prepare := func(items []mcpagent.Evidence) ([]mcpagent.Evidence,[]string) {
		if domain=="overview" { trustedOverview=singleTrustedOverview(items) }
		return projectSources(items)
	}
	raw, sources, err := a.engine.RunWithTools(ctx, q, history, false, prepare, toolsForDomain(domain),func()bool{return trustedOverview!=nil})
	if parent.Err() != nil { return assistant.Result{}, state, parent.Err() }

	result := assistant.Result{Status:"insufficient_evidence"}
	available := make(map[string]assistant.Evidence, len(sources))
	for _, source := range sources {
		var row assistant.Evidence
		if json.Unmarshal(source.Data,&row)!=nil || row.ID!=source.ID { continue }
		available[row.ID] = row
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
	} else {
	if err != nil {
		if len(result.Evidence)>0 {
			result.Status, result.Message = "lookup_only", "Đã tra được nguồn bên dưới, nhưng chưa tổng hợp được câu trả lời."
			appendEnterpriseReferenceWarning(&result)
			return result, state, nil
		}
		status, code := http.StatusServiceUnavailable, "ASSISTANT_UNAVAILABLE"
		if errors.Is(ctx.Err(),context.DeadlineExceeded) {
			status, code = http.StatusGatewayTimeout, "ASSISTANT_TIMEOUT"
		}
		return assistant.Result{}, state, utils.NewAppError(code,
			"Chưa thể hoàn tất tra cứu. Bạn có thể thử lại.", status, nil)
	}

	used := map[string]bool{}
	for _, claim := range raw.Claims {
		if !validateClaim(claim.Text, claim.Sources, available) { continue }
		result.Claims = append(result.Claims, assistant.Claim{Text:claim.Text, EvidenceIDs:claim.Sources})
		for _, id := range claim.Sources { used[id] = true }
	}

	result.Message = strings.TrimSpace(raw.Missing)
	switch {
	case len(result.Claims)>0:
		result.Status = "answered"
		cited := result.Evidence[:0]
		allLegal, sourceOnly := true, false
		for _, row := range result.Evidence {
			if !used[row.ID] && row.AdvisoryReport==nil { continue }
			cited = append(cited,row)
			allLegal = allLegal && row.Legal!=nil
			sourceOnly = sourceOnly || (row.Legal!=nil && row.Legal.DateRank<0)
		}
		result.Evidence = cited
		if allLegal { result.Intent = assistant.IntentLegalLookup }
		if sourceOnly {
			result.Message = strings.TrimSpace(result.Message + "\n\nPhần trích luật dùng để đọc nội dung văn bản, không xác nhận hiệu lực áp dụng.")
		}
	case len(raw.Claims)>0 && len(result.Evidence)>0:
		result.Status, result.Message = "lookup_only", "Các nhận định không khớp đủ với nguồn. Đây là kết quả tra cứu đã xác minh."
	case strings.TrimSpace(raw.Clarification)!="":
		result.Status, result.Message = "needs_clarification", strings.TrimSpace(raw.Clarification)
		result.Evidence = nil
		result.Investment,result.MCPRunID=nil,""
	default:
		if result.Message == "" { result.Message = "Chưa tìm được nguồn đủ để trả lời câu hỏi này." }
	}
	}
	appendEnterpriseReferenceWarning(&result)
	next := state
	recent := append(history.PriorQuestions, boundText(q,1200))
	if len(recent)>3 { recent = recent[len(recent)-3:] }
	next.MCP = &assistant.MCPContext{PriorQuestions:recent, Domain:domain}
	if domain==previous && state.MCP!=nil { next.MCP.Scope=state.MCP.Scope }
	if result.Status=="answered" || (result.Status=="lookup_only" && result.Investment!=nil) {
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

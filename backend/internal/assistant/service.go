package assistant

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"app/internal/assistant/advisory"
	"app/internal/assistant/planner"
	"app/internal/assistant/tools"
	"app/internal/rag/search"
)

const (
	assistantTurnTimeout = 60 * time.Second
	marketAnswerTimeout = 25 * time.Second
	legalDBTimeout = 5 * time.Second
)

type LegalComposer interface {
	Compose(context.Context, string, string, search.Result) (search.Answer, error)
}

type Service struct {
	advisoryService advisory.Service
	legalReader pinnedLegalReader
	tools    Toolset
	composer LegalComposer
	legalPlanner planner.Client
	turnPlanner planner.TurnClient
}

// SetLegalPlanner is called at startup, before handlers are registered.
func (s *Service) SetLegalPlanner(client planner.Client) { s.legalPlanner = client }

func (s *Service) SetAdvisoryService(value advisory.Service) {s.advisoryService=value}

func NewService(toolset Toolset, composer LegalComposer) (*Service, error) {
	if toolset.ListProvinces == nil || toolset.ResolveAdminArea == nil || toolset.ResolveIndicator == nil ||
		toolset.IndicatorYears == nil || toolset.GetAreaIndicators == nil || toolset.GetIndicatorSeries == nil ||
		toolset.GetAreaOSMSummary == nil || toolset.SearchLegalEvidence == nil || composer == nil ||
		toolset.ResolveIndicator.Catalog == nil || toolset.ResolveLegalDocument == nil ||
		toolset.Wards == nil || toolset.ListWards == nil || toolset.GetAdminArea == nil ||
		toolset.OSMFeatures == nil || toolset.Coverage == nil || toolset.Rankings == nil ||
		toolset.Screening == nil || toolset.Highlights == nil || toolset.AreaYears == nil ||
		toolset.Definition == nil || toolset.Locality == nil {
		return nil, errors.New("assistant: thiếu tool hoặc composer")
	}
	return &Service{tools: toolset, composer: composer}, nil
}

func (s *Service) Answer(ctx context.Context, req Request) (Result, error) {
	started := time.Now()
	ctx, cancel := context.WithTimeout(ctx, assistantTurnTimeout)
	defer cancel()

	if !req.turnPlannerRouted && (req.Intent == "" || req.Intent == "auto") {
		if out, _, handled, err := s.tools.answerGuideOrTransition(ctx,req,ConversationState{}); handled { return out,err }
	}
	if !req.turnPlannerRouted && isInvestmentAdvisory(req,ConversationState{}) {
		out,_,err:=s.answerInvestmentAdvisory(ctx,req,ConversationState{})
		return out,err
	}
	route, question := routeQuestion(req)
	if question == ambiguousIntentPrompt && s.tools.ResolveIndicator != nil {
		lookupCtx, stopLookup := context.WithTimeout(ctx, legalDBTimeout)
		terms, err := s.tools.ResolveIndicator.Terms(lookupCtx)
		stopLookup()
		if err != nil { return Result{}, fmt.Errorf("tra danh mục chỉ tiêu: %w", err) }
		if len(tools.MatchTerms(terms, req.Question)) > 0 {
			req.IndicatorQuery = req.Question
			route, question = routeQuestion(req)
		}
	}
	if question != "" {
		if question==ambiguousIntentPrompt && req.turnPlannerRouted {
			if req.turnPlannerFailed{return Result{Status:"planner_unavailable",Message:"Tạm thời chưa phân tích được yêu cầu này. Bạn có thể thử lại sau."},nil}
			return turnClarification(""),nil
		}
		return clarification(question), nil
	}

	if route.Intent != IntentLegalLookup {
		marketCtx, cancelMarket := context.WithDeadline(ctx, started.Add(marketAnswerTimeout))
		defer cancelMarket()
		ctx = marketCtx
	}
	if route.Intent==IntentLegalLookup && route.LegalReadMode=="" {
		var stop *Result
		var err error
		scopeCtx, stopScope := context.WithTimeout(ctx, legalDBTimeout)
		route,stop,err=s.tools.scopeDatedLegalRequest(scopeCtx,route)
		stopScope()
		if err!=nil{return Result{},err}
		if stop!=nil{return withTemporalResult(route,*stop),nil}
	} else if route.Intent!=IntentAreaVersionsComparison && route.Intent!=IntentLegalLookup {
		var stop *Result
		var err error
		route,stop,err=s.tools.selectTemporalBoundary(ctx,route)
		if err!=nil{return Result{},err}
		if stop!=nil{return withTemporalResult(route,*stop),nil}
	}
	if gap:=unsupportedMarketScope(route);gap!="" {
		return withTemporalResult(route,Result{Status:"insufficient_evidence",Message:gap}),nil
	}
	if wantsDatedOSM(route.Intent) && requestsDatedOSM(route.TemporalScope) {
		result,err:=s.tools.historicalOSMGap(ctx,route)
		return withTemporalResult(route,result),err
	}
	if route.Intent==IntentBoundaryCoverage{
		result,err:=s.tools.answerBoundaryCoverage(ctx,route)
		return withTemporalResult(route,result),err
	}
	if route.Intent==IntentAreaVersionsComparison{
		result,err:=s.tools.answerAreaVersionsComparison(ctx,route)
		return withTemporalResult(route,result),err
	}
	out, err := s.tools.execute(ctx, route)
	if err != nil {
		return Result{}, err
	}
	switch {
	case out.Stop != nil:
		result:=withTemporalResult(route,*out.Stop)
		if (isOSMIntent(route.Intent) || route.Intent==IntentAreaProfile || route.Intent==IntentLocalityOverview) &&
			result.TemporalScope!=nil && result.TemporalScope.BoundaryCode==boundaryBefore2025 && len(result.Evidence)>0 && !requestsDatedOSM(route.TemporalScope) {
			result.Message=strings.TrimSpace(result.Message+" Dữ liệu OpenStreetMap đang có được đối chiếu với ranh giới cũ; không phải ảnh chụp lịch sử trước sáp nhập.")
		}
		return result,nil
	case out.Legal != nil:
		result, err := s.answerLegal(ctx, route.Question, *out.Legal)
		return withTemporalResult(route,result),err
	default:
		return Result{}, errors.New("executor không trả kết quả")
	}
}

func (s *Service) answerLegal(
	ctx context.Context, question string, out tools.SearchLegalEvidenceOutput,
) (Result, error) {
	if out.Route == string(search.RouteDocumentSourceRead) {
		return sourceReadAnswer(question, out)
	}
	result := Result{Status: out.Status, AsOf: out.AsOf}
	switch out.Status {
	case "needs_clarification":
		result.Message = out.Clarification
		return result, nil
	case "ambiguous_document":
		result.Message = "Có nhiều văn bản khớp. Hãy chỉ rõ văn bản cần tra."
		return result, nil
	case "unsupported":
		result.Message = "Câu hỏi ngoài phạm vi kho luật hiện tại."
		return result, nil
	case "ok", "insufficient_evidence":
		// Kiểm tra nguồn ở dưới.
	default:
		return Result{}, fmt.Errorf("trạng thái legal tool không hợp lệ: %q", out.Status)
	}

	evidence := legalEvidence(out)
	if out.Status == "insufficient_evidence" || len(evidence) == 0 {
		result.Status = "insufficient_evidence"
		result.Message = "Chưa tìm thấy căn cứ đủ để kết luận trong kho hiện tại."
		return result, nil
	}

	lookupFallback := func(reason string) (Result,error) {
		slog.Info("assistant composer fallback", "reason", reason)
		result.Status = "lookup_only"
		result.Message = "Đã tra được nguồn nhưng chưa tổng hợp được câu trả lời. Bạn có thể xem căn cứ bên dưới; chưa có kết luận về quy định áp dụng."
		result.Claims = nil
		result.Evidence = evidence
		return result,nil
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return Result{}, context.Canceled
	}
	answer, err := s.composer.Compose(ctx, question, out.AsOf, toRAGResult(out, evidence))
	if errors.Is(ctx.Err(), context.Canceled) {
		return Result{}, context.Canceled
	}
	if err != nil {
		return lookupFallback(search.ComposerFailureCode(err))
	}
	result.Status = answer.Status
	switch answer.Status {
	case "lookup_only":
		result.Message = "Chỉ hiển thị căn cứ tìm được, không sinh kết luận."
		result.Evidence = evidence
	case "insufficient_evidence":
		result.Status = "lookup_only"
		result.Message = "Đã tìm được các đoạn liên quan nhưng chưa có đủ căn cứ đúng phạm vi để kết luận. Bạn có thể mở nguồn bên dưới hoặc chỉ rõ văn bản cần tra."
		result.Evidence = evidence
	case "needs_clarification":
		result.Evidence = evidence
		result.Message = "Đã tìm được các đoạn liên quan. Hãy ghi rõ Điều/Khoản hoặc nội dung cần tra để mình kiểm tra chính xác hơn."
	case "answered":
		for _, claim := range answer.Claims {
			result.Claims = append(result.Claims,
				Claim{Text: claim.Text, EvidenceIDs: claim.CitationIDs})
		}
		if err := validateCitations(result.Claims, evidence); err != nil {
			return lookupFallback("invalid_citations")
		}
		result.Evidence = evidence
	default:
		return lookupFallback("invalid_status")
	}
	return result, nil
}

func toRAGResult(out tools.SearchLegalEvidenceOutput, evidence []Evidence) search.Result {
	result := search.Result{Mode: out.Route, AnswerMode: search.AnswerMode(out.AnswerMode)}
	for _, item := range evidence {
		e := item.Legal // Danh sách chỉ do legalEvidence tạo.
		result.Evidence = append(result.Evidence, search.Evidence{
			ID: item.ID, ChunkID: e.ChunkID, DocumentID: e.DocumentID,
			Number: e.DocumentNumber, Title: e.DocumentTitle, Kind: e.DocumentType,
			IssuerName: e.IssuerName, Article: e.Article, Clause: e.Clause,
			Content: e.Content, Status: e.ValidityStatus, IssuedAt: e.IssuedAt,
			EffectiveFrom: e.EffectiveFrom, SourceURL: e.SourceURL, PDFURL: e.PDFURL,
			PageFrom:e.PageFrom,PageTo:e.PageTo,
			DateRank: e.DateRank, AreaRank: e.AreaRank,
		})
	}
	return result
}

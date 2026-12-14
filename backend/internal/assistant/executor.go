package assistant

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"app/internal/assistant/tools"
)

type toolOutput struct {
	Stop       *Result
	Legal      *tools.SearchLegalEvidenceOutput
}

func (t Toolset) lookupProvince(ctx context.Context, route Route) (tools.AdminAreaCandidate, *Result, error) {
	if t.ListProvinces == nil {
		return tools.AdminAreaCandidate{}, nil, errors.New("thiếu danh mục tỉnh của assistant")
	}
	provinces, err := t.ListProvinces(ctx, route.BoundaryCode)
	if err != nil {
		return tools.AdminAreaCandidate{}, nil, fmt.Errorf("list assistant provinces: %w", err)
	}
	needle := foldQuestion(route.AreaName)
	question := foldQuestion(route.Question)
	var matches []tools.AdminAreaCandidate
	for _, p := range provinces {
		if p.ID <= 0 || p.AdminLevel != 1 {
			continue
		}
		short, full := foldQuestion(p.Name), foldQuestion(p.FullName)
		if needle != "" {
			if needle != short && needle != full {
				continue
			}
		} else if !hasPhrase(question, full, short) {
			continue
		}
		matches = append(matches, tools.AdminAreaCandidate{
			ID: p.ID, Code: p.Code, Name: p.Name, FullName: p.FullName,
			AdminLevel: p.AdminLevel, AdminType: p.AdminType,
		})
	}
	if len(matches) != 1 {
		result := clarification("Chưa xác định được tỉnh trong bộ địa giới đang dùng. Hãy ghi rõ tên một tỉnh hoặc thành phố.")
		if len(matches) == 0 && route.Auto && route.Intent != IntentGeographyLookup {
			result.Pending = &PendingClarification{Kind:"area", OriginalQuestion:route.Question,
				BoundaryCode:route.BoundaryCode, IndicatorCode:route.IndicatorCode, Year:route.Year}
		}
		if len(matches) > 1 {
			result.Message = "Câu hỏi nhắc đến nhiều tỉnh. Hãy chọn một tỉnh để tra cứu."
			result.Areas = matches[:min(6, len(matches))]
		}
		return tools.AdminAreaCandidate{}, &result, nil
	}
	return matches[0], nil, nil
}

func (t Toolset) execute(ctx context.Context, route Route) (toolOutput, error) {
	if isSpatialOSMIntent(route.Intent) {
		result, err := t.answerSpatialOSM(ctx, route)
		return toolOutput{Stop: &result}, err
	}
	if route.Intent == IntentOSMFeatureDetail && route.FeatureID == 0 && namedOSMDetailQuestion(route.Question) {
		result, err := t.answerNamedOSMRequest(ctx, route)
		return toolOutput{Stop: &result}, err
	}
	if isAdminIntent(route.Intent) {
		result,err:=t.adminLookup(ctx,route)
		return toolOutput{Stop:&result},err
	}
	if route.Intent==IntentIndicatorRanking || route.Intent==IntentAreaScreening || route.Intent==IntentIndicatorCoverage || route.Intent==IntentIndicatorDefinition {
		result,err:=t.executeMarketScope(ctx,route)
		return toolOutput{Stop:&result},err
	}
	if route.Intent == IntentLocalityNeighbors || route.Intent == IntentLocalityOverview {
		result, err := t.answerLocality(ctx, route)
		return toolOutput{Stop: &result}, err
	}
	if isMarketIntent(route.Intent) {
		result, err := t.marketAnswer(ctx, route)
		return toolOutput{Stop: &result}, err
	}
	areaID:=route.resolvedLegalAreaID
	if route.LegalReadMode == "" && route.AreaName != "" && areaID==0 { 
		out, err := t.ResolveAdminArea.Execute(ctx, tools.ResolveAdminAreaInput{
			Query: route.AreaName, BoundaryCode: route.BoundaryCode, Limit: 20,
		})
		if err != nil {
			return toolOutput{}, fmt.Errorf("resolve admin area: %w", err)
		}

		var exact []tools.AdminAreaCandidate
		var choices []tools.AdminAreaCandidate
		for _, candidate := range out.Candidates {
			if candidate.ID <= 0 || (route.Intent == IntentAreaSnapshot && candidate.AdminLevel != 1) {
				continue
			}
			choices = append(choices, candidate)
			if strings.EqualFold(candidate.Name, route.AreaName) ||
				strings.EqualFold(candidate.FullName, route.AreaName) {
				exact = append(exact, candidate)
			}
		}
		if len(exact) != 1 || len(out.Candidates) >= 20 {
			result := clarification("Chưa xác định được một địa bàn duy nhất. Hãy chọn lại tên hoặc phiên bản địa giới.")
			result.Areas = choices
			return toolOutput{Stop: &result}, nil
		}
		areaID = exact[0].ID
	}

	switch route.Intent {
	case IntentLegalLookup:
		input := tools.SearchLegalEvidenceInput{
			Question: route.Question, AreaID: areaID, AsOf: route.AsOf, Keywords: route.Keywords,
			KeywordOnly: route.KeywordOnly, Limit: 8, ReadMode: route.LegalReadMode, Operation: route.legalPlannedOperation, SearchQuery: route.legalSearchQuery, ComparisonDocuments: route.legalComparisonDocuments,
		}
		if route.Legal != nil {
			input.DocumentID = route.Legal.DocumentID
			input.DocumentNumber = route.Legal.DocumentNumber
			input.ArticleNumber = route.Legal.ArticleNumber
			input.ClauseNumber = route.Legal.ClauseNumber
		}
		out, err := t.SearchLegalEvidence.Execute(ctx, input)
		if err == nil && out.Status == "insufficient_evidence" && input.Keywords != "" {
			input.Keywords = ""
			out, err = t.SearchLegalEvidence.Execute(ctx, input)
		}
		if err != nil {
			return toolOutput{}, fmt.Errorf("search legal evidence: %w", err)
		}
		return toolOutput{Legal: &out}, nil

	default:
		return toolOutput{}, errors.New("executor nhận intent không được hỗ trợ")
	}
}

package assistant

import (
	"context"
	"fmt"
	"strings"

	"app/internal/assistant/planner"
	"app/internal/rag/search"
)

type legalComparisonOperand struct {
	Lookup string
	SelectedID string
}

func legalComparisonCue(text string) bool {
	return hasPhrase(text, "so sanh", "doi chieu", "khac gi", "khac nhau", "so voi")
}

func currentLegalComparisonCue(text string) bool {
	return hasPhrase(text, "van ban nay", "van ban do", "van ban vua doc", "van ban dang chon",
		"luat nay", "luat do", "nghi dinh nay", "nghi dinh do", "thong tu nay", "thong tu do") ||
		strings.HasPrefix(text, "so sanh voi ") || strings.HasPrefix(text, "doi chieu voi ")
}

func actualLegalNumbers(question string) []string {
	var numbers []string
	seen := map[string]bool{}
	for _, raw := range legalNumber.FindAllString(question, -1) {
		n := normalizedLegalNumber(raw)
		if n != "" && !seen[n] {
			seen[n] = true
			numbers = append(numbers, n)
		}
	}
	return numbers
}

// Compile operands from the user's literal text and the selected server context,
// never from the model's proposed lookup or execution arguments.
func compileLegalComparisonOperands(question string, state ConversationState) ([]legalComparisonOperand, bool) {
	text := foldQuestion(question)
	if !legalComparisonCue(text) {
		return nil, false
	}
	numbers := actualLegalNumbers(question)
	currentRef := currentLegalComparisonCue(text)
	if len(numbers) == 2 && !currentRef {
		return []legalComparisonOperand{{Lookup: numbers[0]}, {Lookup: numbers[1]}}, true
	}
	current := state.Legal
	if len(numbers) > 1 || !currentRef || state.LastIntent != IntentLegalLookup || current == nil ||
		strings.TrimSpace(current.DocumentID) == "" {
		return nil, false
	}
	selectedLookup := strings.TrimSpace(current.DocumentNumber)
	if selectedLookup == "" {
		selectedLookup = strings.TrimSpace(current.DocumentTitle)
	}
	if selectedLookup == "" {
		return nil, false
	}
	var newLookup string
	if len(numbers) == 1 {
		newLookup = numbers[0]
		if normalizedLegalNumber(selectedLookup) == newLookup {
			return nil, false
		}
	} else {
		for _, marker := range []string{" so voi ", " voi "} {
			if i := strings.LastIndex(" "+text, marker); i >= 0 {
				tail := (" " + text)[i+len(marker):]
				newLookup = namedLegalTitle(tail)
				break
			}
		}
		if newLookup == "" || foldQuestion(newLookup) == foldQuestion(current.DocumentTitle) {
			return nil, false
		}
	}
	return []legalComparisonOperand{{Lookup: selectedLookup, SelectedID: current.DocumentID}, {Lookup: newLookup}}, true
}

func deterministicContextualComparison(req Request, state ConversationState) *legalPlannerDirective {
	// Rescue only the unambiguous selected-document + explicit number case.
	// The comparison still verifies both documents and their eligibility.
	targets, ok := compileLegalComparisonOperands(req.Question, state)
	if !ok || targets[0].SelectedID == "" || len(actualLegalNumbers(req.Question)) != 1 {
		return nil
	}
	directive, ok := compileLegalPlannerOutput(req, state, planner.Output{Operation: planner.OperationLegalComparison})
	if !ok {
		return nil
	}
	return directive
}

func (s *Service) answerPlannedLegalComparison(ctx context.Context, req Request, state ConversationState, d *legalPlannerDirective) (Result, ConversationState, error) {
	clarify := func(message string) (Result, ConversationState, error) {
		out := clarification(message)
		out.Intent = IntentLegalLookup
		return out, state, nil
	}
	if len(d.Comparison) != 2 {
		return clarify("Hãy nêu rõ hai văn bản bạn muốn so sánh.")
	}
	if s.tools.ResolveLegalDocument == nil {
		return Result{}, state, fmt.Errorf("thiếu tool tra danh mục văn bản để so sánh")
	}
	req.AsOf = legalDate(d.LegalAsOf)
	req.legalDateDefaulted = d.LegalAsOf == ""
	lookupCtx, cancel := context.WithTimeout(ctx, legalDBTimeout)
	defer cancel()

	documents := make([]search.ComparisonDocument, 0, 2)
	for _, operand := range d.Comparison {
		matches, err := s.tools.ResolveLegalDocument.Execute(lookupCtx, operand.Lookup, req.AsOf)
		if err != nil {
			return Result{}, state, fmt.Errorf("xác minh văn bản để so sánh: %w", err)
		}
		doc := pickExactLegalDocument(matches, operand.Lookup, operand.SelectedID)
		if doc == nil || strings.TrimSpace(doc.ID) == "" || strings.TrimSpace(doc.Number) == "" ||
			operand.SelectedID != "" && normalizedLegalNumber(operand.Lookup) != "" &&
			normalizedLegalNumber(doc.Number) != normalizedLegalNumber(operand.Lookup) {
			return clarify("Chưa xác minh duy nhất văn bản "+operand.Lookup+" trong kho. Hãy nêu số hiệu chính xác của cả hai văn bản.")
		}
		documents = append(documents, search.ComparisonDocument{ID: doc.ID, Number: doc.Number})
	}
	if documents[0].ID == documents[1].ID {
		return clarify("Hai tham chiếu đang trỏ tới cùng một văn bản. Hãy nêu văn bản thứ hai.")
	}

	// No single-document or source-reading flag may leak into this comparison.
	req.Intent, req.Legal, req.LegalReadMode = IntentLegalLookup, nil, ""
	req.legalPlannedOperation = planner.OperationLegalComparison
	req.legalSearchQuery = d.SearchQuery
	req.legalComparisonDocuments = documents
	out, err := s.Answer(ctx, req)
	if err != nil {
		return Result{}, state, err
	}
	state.Pending = nil
	state.LastIntent, state.LastOperation = IntentLegalLookup, IntentLegalLookup
	return out, state, nil
}

package assistant

import (
	"errors"
	"fmt"
	"strings"

	"app/internal/assistant/tools"
	"app/internal/rag/search"
)
//Chặn nguồn luật chưa đủ hiệu lực / phạm vi , gán ID theo lượt , tạo câu chứa số liệu từ DB 
func legalEvidence(out tools.SearchLegalEvidenceOutput) []Evidence {
	evidence := make([]Evidence, 0, len(out.Evidence))
	readingSource := out.Route == string(search.RouteDocumentSourceRead)
	for _, row := range out.Evidence {
		eligible := row.DateRank == 0 && row.AreaRank >= 0 && row.AreaRank <= 2
		if readingSource {
			eligible = row.DateRank == -1 && row.AreaRank == -1 && row.DocumentID != ""
		}
		if !eligible || strings.TrimSpace(row.Content) == "" {
			continue
		}
		item := row
		id := fmt.Sprintf("L%d", len(evidence)+1)
		item.CitationID = id
		evidence = append(evidence, Evidence{ID: id, Kind: "legal", Legal: &item})
	}
	return evidence
}

func indicatorResult(route Route, out tools.GetAreaIndicatorsOutput) Result {
	result := Result{Status: "answered"}
	for _, row := range out.Observations {
		if (route.Intent != IntentAreaProfile && row.Year != route.Year) || (route.IndicatorCode != "" && !strings.EqualFold(row.IndicatorCode, route.IndicatorCode)) {
			continue
		}
		item, area := row, out.Area
		id := fmt.Sprintf("E%d", len(result.Evidence)+1)
		areaName := strings.TrimSpace(area.Name)
		if areaName == "" {
			areaName = strings.TrimSpace(area.FullName)
		}
		if area.ParentName!="" {areaName+=" · "+area.ParentName}
		label := strings.TrimSpace(row.IndicatorName)
		if areaName != "" {
			label += " " + areaName
		}
		if breakdown := formatIndicatorBreakdown(row.Dimensions); breakdown != "" {
			label += " (" + breakdown + ")"
		}
		value := quantity(row.Value, row.Unit)
		text := fmt.Sprintf("%s năm %d: %s.", label, row.Year, value)
		result.Evidence = append(result.Evidence, Evidence{
			ID: id, Kind: "economic", Area: &area, Observation: &item, DisplayValue: value,
		})
		result.Claims = append(result.Claims, Claim{Text: text, EvidenceIDs: []string{id}})
	}
	if route.Intent == IntentAreaProfile && len(result.Claims) > 0 {
		result.Message = "Chưa có đủ dữ liệu về địa hình, thổ nhưỡng và tài nguyên."
	}
	if len(result.Claims) == 0 {
		return Result{
			Status: "insufficient_evidence",
			Message: fmt.Sprintf("Chưa có số liệu phù hợp năm %d ở địa bàn này.", route.Year),
		}
	}
	return result
}

func validateCitations(claims []Claim, evidence []Evidence) error {
	allowed := make(map[string]bool, len(evidence))
	for _, item := range evidence {
		allowed[item.ID] = true
	}
	if len(claims) == 0 {
		return errors.New("không có claim cho trạng thái answered")
	}
	for _, claim := range claims {
		if strings.TrimSpace(claim.Text) == "" || len(claim.EvidenceIDs) == 0 {
			return errors.New("claim thiếu nội dung hoặc citation")
		}
		for _, id := range claim.EvidenceIDs {
			if !allowed[id] {
				return fmt.Errorf("citation %q không thuộc lượt trả lời", id)
			}
		}
	}
	return nil
}
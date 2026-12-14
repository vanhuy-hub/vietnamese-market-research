package assistant

import (
	"strings"

	"app/internal/assistant/tools"
	"app/internal/rag/search"
)

func sourceReadAnswer(question string, out tools.SearchLegalEvidenceOutput) (Result, error) {
	result := Result{Status: "insufficient_evidence", Message: "Chưa có đoạn văn bản nguồn phù hợp trong kho."}
	evidence := legalEvidence(out)
	if out.Status != "ok" || len(evidence) == 0 {
		return result, nil
	}

	// Render only the stored text and headings. A source-reading request
	// never reaches the legal applicability composer.
	grounding := toRAGResult(out, evidence)
	answer, err := search.BuildDirectAnswer(question, grounding)
	if err != nil {
		return Result{}, err
	}
	if answer.Status != "answered" {
		return result, nil
	}

	doc := evidence[0].Legal
	result.Status = answer.Status
	result.Evidence = evidence
	result.Message = strings.TrimSpace(doc.DocumentTitle + " (" + doc.DocumentNumber + ")")
	if grounding.AnswerMode == search.AnswerSourceOverview {
		result.Message += ". Các mục dưới đây là đề mục tiêu biểu từ văn bản nguồn, không phải bản tóm tắt mọi điều khoản."
	} else if grounding.AnswerMode == search.AnswerSourceTopic {
		result.Message += ". Đây là các Điều/Khoản có nội dung liên quan trong bản đang đọc. Xem trích dẫn để kiểm tra từng điều."
	} else if grounding.AnswerMode == search.AnswerSourceDigest {
		result.Message += ". Tóm lược bằng trích đoạn; xem nguồn để đọc đầy đủ điều kiện và ngoại lệ."
	} else {
		result.Message += ". Trích đoạn từ văn bản nguồn."
		if len(evidence) == 8 {
			result.Message += " Hiển thị tối đa 8 đoạn; xem văn bản gốc để đọc đầy đủ."
		}
	}
	if doc.ValidityStatus != "effective" || doc.EffectiveFrom == "" {
		result.Message += " Kho chưa xác minh đầy đủ hiệu lực; phần này không xác định quy định đang áp dụng."
	} else {
		result.Message += " Phần này chỉ đọc nội dung, không xác định quy định đang áp dụng."
	}
	for _, claim := range answer.Claims {
		result.Claims = append(result.Claims, Claim{Text: claim.Text, EvidenceIDs: claim.CitationIDs})
	}
	if err := validateCitations(result.Claims, evidence); err != nil {
		return Result{}, err
	}
	return result, nil
}

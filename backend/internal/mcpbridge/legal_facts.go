package mcpbridge

import (
	"encoding/json"
	"strings"

	"app/internal/assistant"
	"app/internal/assistant/tools"
	"app/internal/legalreader"
	"app/internal/mcpagent"
)

// Reader tools provide catalogue facts or excerpts, not an applicability verdict.
func projectLegalReader(item mcpagent.Evidence, add func(string, assistant.Evidence), note func(string)) {
	addDocument := func(doc legalreader.Document, article, excerpt string, from, to int) {
		if strings.TrimSpace(doc.Number) == "" || strings.TrimSpace(doc.Title) == "" || strings.TrimSpace(excerpt) == "" { return }
		add(item.Tool, assistant.Evidence{Kind: "legal", Legal: &tools.LegalEvidenceOutput{
			DocumentNumber: doc.Number, DocumentTitle: doc.Title, DocumentType: doc.Type, IssuerName: doc.Issuer,
			IssuedAt: doc.IssuedAt, EffectiveFrom: doc.EffectiveFrom, ValidityStatus: doc.Validity, SourceURL: doc.SourceURL, PDFURL: doc.PDFURL,
			Article: article, Content: excerpt, PageFrom: from, PageTo: to, DateRank: -1, AreaRank: -1,
		}})
	}
	metadata := func(doc legalreader.Document, location string) {
		message := location + doc.Number + " · " + doc.Title
		if doc.Issuer != "" { message += " · Cơ quan ban hành: " + doc.Issuer }
		if doc.IssuedAt != "" { message += " · Ngày ban hành: " + doc.IssuedAt }
		if doc.EffectiveFrom != "" { message += " · Ngày hiệu lực theo metadata: " + doc.EffectiveFrom }
		if doc.Validity != "" { message += " · Trạng thái metadata: " + doc.Validity }
		message += ". Thông tin danh mục, không xác nhận hiệu lực hay phạm vi áp dụng."
		addDocument(doc, "", message, 0, 0)
	}
	switch item.Tool {
	case "get_legal_document":
		var payload legalreader.Detail
		if json.Unmarshal(item.Data, &payload) != nil { return }
		metadata(payload.Document, "")
	case "list_local_legal_documents":
		var payload legalreader.Directory
		if json.Unmarshal(item.Data, &payload) != nil { return }
		for _, d := range payload.Local { metadata(d, "Danh mục địa phương: ") }
		for _, d := range payload.National { metadata(d, "Danh mục toàn quốc: ") }
		if len(payload.Local) + len(payload.National) == 0 { note("Danh mục không trả văn bản; không suy ra không có quy định.") }
	case "get_legal_document_section":
		// Document identity must be in the same verified tool response as the excerpt.
		var payload struct {
			Document legalreader.Document `json:"document"`
			Section legalreader.Section `json:"section"`
			Segments []legalreader.Segment `json:"segments"`
		}
		if json.Unmarshal(item.Data, &payload) != nil { return }
		if payload.Document.Number == "" { note("Trích đoạn thiếu số hiệu nguồn đã xác minh."); return }
		article := ""
		if strings.HasPrefix(payload.Section.Key, "a-") { article = strings.TrimPrefix(payload.Section.Key, "a-") }
		for _, row := range payload.Segments {
			addDocument(payload.Document, article, row.Content, int(row.PageFrom), int(row.PageTo))
		}
	}
}

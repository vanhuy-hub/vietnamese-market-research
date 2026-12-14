package tools

import (
	"context"
	"strings"

	dbgen "app/internal/platform/database/sqlc"
)

type DocumentCandidate struct {
	ID string `json:"id"`
	Number string `json:"number"`
	Title string `json:"title"`
	DocumentType string `json:"document_type"`
	ValidityStatus string `json:"validity_status"`
	EffectiveFrom string `json:"effective_from,omitempty"`
	EffectiveTo string `json:"effective_to,omitempty"`
	EffectiveOnDate bool `json:"effective_on_date"`
	MatchRank int32 `json:"-"`
}

type LegalDocumentReader interface {
	SearchAssistantLegalDocuments(context.Context, dbgen.SearchAssistantLegalDocumentsParams) ([]dbgen.SearchAssistantLegalDocumentsRow, error)
}

type ResolveLegalDocumentTool struct { Reader LegalDocumentReader }

func (t ResolveLegalDocumentTool) Execute(ctx context.Context, query, asOf string) ([]DocumentCandidate, error) {
	rows, err := t.Reader.SearchAssistantLegalDocuments(ctx, dbgen.SearchAssistantLegalDocumentsParams{
		SearchText: strings.TrimSpace(query), LookupDate: asOf,
	})
	if err != nil { return nil, err }
	out := make([]DocumentCandidate, 0, len(rows))
	for _, row := range rows {
		number := row.DocumentNumber
		if fields := strings.Fields(number); len(fields) != 0 { number = fields[0] }
		out = append(out, DocumentCandidate{ID:row.ID, Number:number, Title:row.Title,
			DocumentType:row.DocumentType, ValidityStatus:row.ValidityStatus,
			EffectiveFrom:row.EffectiveFrom, EffectiveTo:row.EffectiveTo,
			EffectiveOnDate:row.EffectiveOnDate, MatchRank:row.MatchRank})
	}
	return out, nil
}

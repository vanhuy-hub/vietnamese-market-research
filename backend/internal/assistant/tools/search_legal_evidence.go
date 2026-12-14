package tools

import (
	ragsearch "app/internal/rag/search"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultLegalEvidenceLimit = 5
	maxLegalEvidenceLimit     = 8
)

type SearchLegalEvidenceTool struct {
	database     *pgxpool.Pool
	googleAPIKey string
}

func NewSearchLegalEvidenceTool(
	databasePool *pgxpool.Pool,
	googleAPIKey string,
) (*SearchLegalEvidenceTool, error) {
	if databasePool == nil {
		return nil, errors.New(
			"database pool is required",
		)
	}

	return &SearchLegalEvidenceTool{
		database: databasePool,

		googleAPIKey: strings.TrimSpace(
			googleAPIKey,
		),
	}, nil
}

type SearchLegalEvidenceInput struct {
	ComparisonDocuments []ragsearch.ComparisonDocument `json:"-"`
	SearchQuery string `json:"-"`
	Operation string `json:"-"`
	ReadMode string `json:"-"`
	DocumentID string
	DocumentNumber string
	ArticleNumber string
	ClauseNumber string
	Question string `json:"question" jsonschema:"Câu hỏi pháp lý đầy đủ của người dùng"`

	// Keywords có thể bỏ trống.
	// RAG router sẽ tự rút từ khóa từ question.
	Keywords string `json:"keywords,omitempty" jsonschema:"Từ khóa tìm kiếm; bỏ trống để router tự tạo"`

	// AreaID bằng 0 nghĩa là người dùng chưa chỉ định địa bàn.
	AreaID int64 `json:"area_id,omitempty" jsonschema:"gis.admin_areas.id; bằng 0 nếu câu hỏi không gắn với địa phương"`

	// AsOf xác định ngày dùng để đánh giá hiệu lực văn bản.
	// Nếu bỏ trống, tool dùng ngày hiện tại theo giờ Việt Nam.
	AsOf string `json:"as_of,omitempty" jsonschema:"Ngày đánh giá hiệu lực dạng YYYY-MM-DD"`

	// true: chỉ PostgreSQL full-text search.
	// false: kết hợp full-text và vector search.
	KeywordOnly bool `json:"keyword_only,omitempty" jsonschema:"Chỉ tìm theo từ khóa và không tạo query embedding"`

	Limit int `json:"limit,omitempty" jsonschema:"Số evidence tối đa trả về, từ 1 đến 8"`
}

type LegalEvidenceOutput struct {
	PageFrom int `json:"page_from,omitempty"`
	PageTo int `json:"page_to,omitempty"`
	CitationID string `json:"citation_id"`

	ChunkID    string `json:"chunk_id"`
	DocumentID string `json:"document_id"`

	DocumentNumber string `json:"document_number"`
	DocumentTitle  string `json:"document_title"`
	DocumentType   string `json:"document_type"`
	IssuerName     string `json:"issuer_name"`

	Article string `json:"article,omitempty"`
	Clause  string `json:"clause,omitempty"`
	Content string `json:"content"`

	ValidityStatus string `json:"validity_status"`
	IssuedAt       string `json:"issued_at,omitempty"`
	EffectiveFrom  string `json:"effective_from,omitempty"`

	SourceURL string `json:"source_url,omitempty"`
	PDFURL    string `json:"pdf_url,omitempty"`

	// DateRank=0 nghĩa là metadata hiệu lực đủ tin cậy
	// tại ngày truy vấn.
	DateRank int `json:"date_rank"`

	// AreaRank:
	//   0: đúng địa bàn;
	//   1: văn bản cấp trên áp dụng xuống;
	//   2: văn bản toàn quốc.
	AreaRank int `json:"area_rank"`

	KeywordRank int `json:"keyword_rank,omitempty"`
	VectorRank  int `json:"vector_rank,omitempty"`

	Score float64 `json:"score"`
}

type SearchLegalEvidenceOutput struct {
	Status string `json:"status"`

	Route      string `json:"route"`
	AnswerMode string `json:"answer_mode"`

	Question string `json:"question"`
	AsOf     string `json:"as_of"`
	AreaID   int64  `json:"area_id"`

	Clarification string `json:"clarification,omitempty"`

	// Số evidence retrieval tìm được nhưng bị loại vì metadata
	// hiệu lực/phạm vi chưa đủ để tạo câu trả lời.
	RejectedEvidenceCount int `json:"rejected_evidence_count"`

	Evidence []LegalEvidenceOutput `json:"evidence"`
}

func (tool *SearchLegalEvidenceTool) Execute(
	ctx context.Context,
	input SearchLegalEvidenceInput,
) (SearchLegalEvidenceOutput, error) {
	question := strings.TrimSpace(input.Question)

	if question == "" {
		return SearchLegalEvidenceOutput{},
			errors.New("question is required")
	}

	if input.AreaID < 0 {
		return SearchLegalEvidenceOutput{},
			errors.New("area_id cannot be negative")
	}

	limit := input.Limit

	if limit == 0 {
		limit = defaultLegalEvidenceLimit
	}

	if limit < 1 || limit > maxLegalEvidenceLimit {
		return SearchLegalEvidenceOutput{},
			fmt.Errorf(
				"limit must be between 1 and %d",
				maxLegalEvidenceLimit,
			)
	}

	asOf := strings.TrimSpace(input.AsOf)

	if asOf == "" {
		// Việt Nam không áp dụng daylight saving time,
		// nên UTC+7 phù hợp cho ngày hiệu lực pháp lý.
		vietnamTime := time.FixedZone(
			"Asia/Ho_Chi_Minh",
			7*60*60,
		)

		asOf = time.Now().
			In(vietnamTime).
			Format("2006-01-02")
	}

	result, err := ragsearch.Retrieve(
		ctx,
		tool.database,
		ragsearch.Options{
			ComparisonDocuments: input.ComparisonDocuments,
			Question: question,
			ReadMode: input.ReadMode,
			SearchQuery: input.SearchQuery,
			Operation: input.Operation,
			DocumentID: input.DocumentID,
			DocumentNumber: input.DocumentNumber,
			ArticleNumber: input.ArticleNumber,
			ClauseNumber: input.ClauseNumber,

			Keywords: strings.TrimSpace(
				input.Keywords,
			),

			AsOf: asOf,

			GoogleAPIKey: tool.googleAPIKey,

			AreaID: input.AreaID,

			KeywordOnly: input.KeywordOnly,
		},
	)

	if err != nil {
		var clarificationError *ragsearch.ClarificationError

		if errors.As(
			err,
			&clarificationError,
		) {
			return SearchLegalEvidenceOutput{
				Status: "needs_clarification",

				Route: string(
					ragsearch.RouteClarification,
				),

				AnswerMode: string(
					ragsearch.AnswerNone,
				),

				Question: question,
				AsOf:     asOf,
				AreaID:   input.AreaID,

				Clarification: clarificationError.Message,

				Evidence: make(
					[]LegalEvidenceOutput,
					0,
				),
			}, nil
		}

		return SearchLegalEvidenceOutput{},
			fmt.Errorf(
				"retrieve legal evidence: %w",
				err,
			)
	}

	if result.Mode == string(
		ragsearch.RouteUnsupported,
	) {
		return SearchLegalEvidenceOutput{
			Status: "unsupported",

			Route:      result.Mode,
			AnswerMode: string(result.AnswerMode),

			Question: question,
			AsOf:     asOf,
			AreaID:   input.AreaID,

			Evidence: make(
				[]LegalEvidenceOutput,
				0,
			),
		}, nil
	}

	// Chỉ đưa evidence đủ điều kiện vào tập nguồn
	// mà LLM được phép sử dụng.
	usableEvidence := make(
		[]ragsearch.Evidence,
		0,
		len(result.Evidence),
	)

	rejectedCount := 0

	readingSource := result.Mode == string(ragsearch.RouteDocumentSourceRead)
	for _, item := range result.Evidence {
		if readingSource {
			if item.DocumentID == input.DocumentID && item.DateRank == -1 && item.AreaRank == -1 {
				usableEvidence = append(usableEvidence, item)
			}
			continue
		}
		if item.DateRank != 0 {
			rejectedCount++
			continue
		}

		if item.AreaRank < 0 || item.AreaRank > 2 {
			rejectedCount++
			continue
		}

		usableEvidence = append(
			usableEvidence,
			item,
		)
	}

	status := "ok"

	switch {
	case result.Ambiguous:
		status = "ambiguous_document"

	case len(usableEvidence) == 0:
		status = "insufficient_evidence"
	}

	evidenceCount := min(
		limit,
		len(usableEvidence),
	)

	evidence := make(
		[]LegalEvidenceOutput,
		0,
		evidenceCount,
	)

	for _, item := range usableEvidence[:evidenceCount] {
		evidence = append(
			evidence,
			LegalEvidenceOutput{
				CitationID: item.ID,

				ChunkID:    item.ChunkID,
				DocumentID: item.DocumentID,

				DocumentNumber: item.Number,
				DocumentTitle:  item.Title,
				DocumentType:   item.Kind,
				IssuerName:     item.IssuerName,

				Article: item.Article,
				Clause:  item.Clause,
				Content: item.Content,

				ValidityStatus: item.Status,
				IssuedAt:       item.IssuedAt,
				EffectiveFrom:  item.EffectiveFrom,

				SourceURL: item.SourceURL,
				PDFURL:    item.PDFURL,
				PageFrom: item.PageFrom,
				PageTo: item.PageTo,

				DateRank: item.DateRank,
				AreaRank: item.AreaRank,

				KeywordRank: item.KeywordRank,
				VectorRank:  item.VectorRank,
				Score:       item.Score,
			},
		)
	}

	return SearchLegalEvidenceOutput{
		Status: status,

		Route:      result.Mode,
		AnswerMode: string(result.AnswerMode),

		Question: question,
		AsOf:     asOf,
		AreaID:   input.AreaID,

		RejectedEvidenceCount: rejectedCount,

		Evidence: evidence,
	}, nil
}

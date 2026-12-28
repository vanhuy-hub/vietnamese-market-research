package search

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	dbgen "app/internal/platform/database/sqlc"

	"github.com/jackc/pgx/v5/pgxpool"
)

const RouteDocumentSourceRead Route = "document_source_read"
const AnswerSourceOverview AnswerMode = "source_overview"
const AnswerSourceDigest AnswerMode = "source_digest"
const AnswerSourceTopic AnswerMode = "source_topic"

func sourceReadMode(mode string) bool {
	switch mode {
	case "extract", "overview", "content", "topic":
		return true
	default:
		return false
	}
}

func retrieveDocumentSource(ctx context.Context, db *pgxpool.Pool, options Options) (Result, error) {
	if options.ReadMode == "topic" {
		return retrieveSourceTopic(ctx, db, options)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	plan := RouteQuestion(options)
	mode := AnswerExtract
	if options.ReadMode == "overview" || plan.ArticleNumber == "" {
		mode = AnswerSourceOverview
	} else if options.ReadMode == "content" {
		mode = AnswerSourceDigest
	}
	out := Result{Mode: string(RouteDocumentSourceRead), AnswerMode: mode}
	// Never allow an unresolved document title to widen this read query.
	doc := strings.TrimSpace(options.DocumentID)
	if doc == "" || (mode == AnswerSourceOverview && (plan.ClauseNumber != "" || plan.PointLabel != "")) {
		return out, nil
	}
	if mode == AnswerSourceOverview {
		plan.ArticleNumber, plan.ClauseNumber, plan.PointLabel = "", "", ""
	}
	rows, err := dbgen.New(db).ReadLegalDocumentSource(ctx, dbgen.ReadLegalDocumentSourceParams{
		DocumentID: doc, ArticleNumber: plan.ArticleNumber, ClauseNumber: plan.ClauseNumber, PointLabel: plan.PointLabel,
	})
	if err != nil {
		return Result{}, err
	}
	for _, row := range rows {
		source, pdf := webURL(row.SourceUrl), webURL(row.SourceFile)
		if parsed, err := url.Parse(source); err == nil && strings.HasSuffix(strings.ToLower(parsed.Path), ".pdf") {
			if pdf == "" {
				pdf = source
			}
			source = ""
		}
		content := row.Content
		if mode == AnswerSourceOverview {
			heading := "Điều " + row.ArticleNumber + ". " + row.ArticleTitle
			content = heading
			if row.ArticleNumber == "" {
				content = "Trang PDF " + strconv.Itoa(int(row.PageFrom)) + " · Trích xuất theo trang; bảng biểu có thể mất định dạng, cần đối chiếu PDF.\n" + previewSourceText(row.Content)
			}
			if row.ArticleNumber == "1" {
				if excerpt := previewSourceText(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(row.Content), heading))); excerpt != "" {
					content += "\n" + excerpt
				}
			}
		}
		if mode == AnswerSourceDigest {
			content = previewSourceText(row.Content)
		}
		out.Evidence = append(out.Evidence, Evidence{
			ChunkID: row.ChunkID, DocumentID: row.DocumentID, Number: row.DocumentNumber,
			Title: row.DocumentTitle, Kind: row.DocumentType, IssuerName: row.IssuerName,
			Article: row.ArticleNumber, Clause: row.ClauseNumber, Content: content,
			PageFrom: int(row.PageFrom), PageTo: int(row.PageTo), Status: row.ValidityStatus,
			EffectiveFrom: row.EffectiveFrom, SourceURL: source, PDFURL: pdf,
			// Negative rank marks read-only citations, never applicability evidence.
			DateRank: -1, AreaRank: -1,
		})
	}
	assignCitationIDs(out.Evidence)
	return out, nil
}

// A short extract from the scope provision gives the overview context in the
// source's own words, without turning the outline into model-generated advice.
func previewSourceText(text string) string {
	words := strings.Fields(text)
	if len(words) <= 85 {
		return strings.Join(words, " ")
	}
	return strings.Join(words[:85], " ") + "…"
}

// Topic reads are bibliographic queries: no eligible language can be inferred
// from their score. When query embedding is unavailable, still try local text.
func retrieveSourceTopic(ctx context.Context, db *pgxpool.Pool, options Options) (Result, error) {
	out := Result{Mode: string(RouteDocumentSourceRead), AnswerMode: AnswerSourceTopic}
	if strings.TrimSpace(options.DocumentID) == "" {
		return out, nil
	}
	retrievalText, priorityPhrases := sourceTopicQuery(options)
	vector := ""
	if !options.KeywordOnly && strings.TrimSpace(options.GoogleAPIKey) != "" {
		embedded, err := embedQuery(ctx, retrievalText, options.GoogleAPIKey)
		if err == nil {
			vector = embedded
		} else if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
	}

	queryCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	find := func(text, queryVector string) ([]Evidence, error) {
		rows, err := dbgen.New(db).SearchLegalDocumentSourceTopic(queryCtx, dbgen.SearchLegalDocumentSourceTopicParams{
			DocumentID: options.DocumentID, Question: text, PriorityPhrases: priorityPhrases, QueryVector: queryVector, EmbeddingModel: embeddingModel,
		})
		if err != nil {
			return nil, err
		}
		hits := make([]Evidence, 0, len(rows))
		for i, row := range rows {
			source, pdf := webURL(row.SourceUrl), webURL(row.SourceFile)
			if parsed, err := url.Parse(source); err == nil && strings.HasSuffix(strings.ToLower(parsed.Path), ".pdf") {
				if pdf == "" {
					pdf = source
				}
				source = ""
			}
			heading := "Điều " + row.ArticleNumber
			excerpt := previewSourceText(row.Content)
			if row.ArticleNumber == "" {
				heading = "Trang PDF " + strconv.Itoa(int(row.PageFrom)) + " · Trích xuất theo trang; bảng biểu có thể mất định dạng, cần đối chiếu PDF."
				excerpt = row.Content
			}
			if row.ClauseNumber != "" {
				heading += ", khoản " + row.ClauseNumber
			}
			if row.ArticleTitle != "" {
				heading += " · " + row.ArticleTitle
			}
			hits = append(hits, Evidence{
				Score:   1.0 / float64(61+i),
				ChunkID: row.ChunkID, DocumentID: row.DocumentID, Number: row.DocumentNumber, Title: row.DocumentTitle,
				Kind: row.DocumentType, IssuerName: row.IssuerName, Article: row.ArticleNumber, Clause: row.ClauseNumber,
				Content:  heading + "\n" + excerpt,
				PageFrom: int(row.PageFrom), PageTo: int(row.PageTo), Status: row.ValidityStatus,
				EffectiveFrom: row.EffectiveFrom, SourceURL: source, PDFURL: pdf, DateRank: -1, AreaRank: -1,
			})
		}
		return hits, nil
	}
	hits, err := find(retrievalText, vector)
	if err != nil {
		return Result{}, err
	}
	if original := normalizeQuestion(options.Question); !strings.EqualFold(original, retrievalText) && queryCtx.Err() == nil {
		if extra, lookupErr := find(original, ""); lookupErr == nil {
			// Existing source query caps each channel; keep a single excerpt per article.
			for i := range extra {
				extra[i].Score = 0
			}
			hits = addOriginalKeywordRanks(hits, extra)
			sortEvidence(hits)
		}
	}
	seen := make(map[string]bool, len(hits))
	for _, hit := range hits {
		key := hit.Article
		if key == "" {
			key = "page:" + strconv.Itoa(hit.PageFrom)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out.Evidence = append(out.Evidence, hit)
		if len(out.Evidence) == 6 {
			break
		}
	}
	assignCitationIDs(out.Evidence)
	return out, nil
}

// sourceTopicQuery expands common-language terminology only for a verified source.
// Keep the model's topic for keyword/vector search; prioritize actual headings.
func sourceTopicQuery(options Options) (string, []string) {
	query := retrievalQuestion(options)
	if options.DocumentID == "" || strings.TrimSpace(options.DocumentNumber) != "72/2020/QH14" {
		return query, nil
	}
	const responsibility = "trách nhiệm của doanh nghiệp"
	original := strings.ToLower(options.Question)
	aliases := []string{responsibility, "trách nhiệm doanh nghiệp", "trách nghiệm của doanh nghiệp",
		"trách nghiệm doanh nghiệp", "trắc nghiệm của doanh nghiệp", "trắc nghiệm doanh nghiệp",
		"trach nghiem cua doanh nghiep", "trach nghiem doanh nghiep", "trac nghiem cua doanh nghiep", "trac nghiem doanh nghiep"}
	matched := false
	for _, alias := range aliases {
		if strings.Contains(original, alias) {
			matched = true
			break
		}
	}
	if !matched {
		return query, nil
	}
	for _, narrower := range []string{"chất thải", "tái chế", "nhập khẩu", "giấy phép", "đánh giá tác động", "sự cố", "quan trắc", "bồi thường"} {
		if strings.Contains(original, narrower) {
			return query, nil
		}
	}
	for _, alias := range aliases[1:] {
		if lower := strings.ToLower(query); strings.Contains(lower, alias) {
			query = strings.ReplaceAll(lower, alias, responsibility)
			break
		}
	}

	return query, []string{"cơ sở sản xuất, kinh doanh, dịch vụ", "trách nhiệm tái chế", "trách nhiệm thu gom, xử lý chất thải"}
}

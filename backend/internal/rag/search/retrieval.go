package search

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func retrieveMetadataRoute(
	ctx context.Context,
	db *pgxpool.Pool,
	plan QuestionPlan,
) (Result, error) {
	hits, err := retrieveDocumentMetadata(
		ctx,
		db,
		plan,
	)
	if err != nil {
		return Result{}, fmt.Errorf(
			"retrieve document metadata: %w",
			err,
		)
	}

	assignCitationIDs(hits)

	return Result{
		Mode:       string(plan.Route),
		AnswerMode: plan.AnswerMode,
		Evidence:   hits,
		Ambiguous:  hasMultipleDocuments(hits),
	}, nil
}

func retrieveExactRoute(
	ctx context.Context,
	db *pgxpool.Pool,
	plan QuestionPlan,
) (Result, error) {
	hits, err := retrieveExactProvision(
		ctx,
		db,
		plan,
	)
	if err != nil {
		return Result{}, fmt.Errorf(
			"retrieve exact provision: %w",
			err,
		)
	}

	assignCitationIDs(hits)

	return Result{
		Mode:       string(plan.Route),
		AnswerMode: plan.AnswerMode,
		Evidence:   hits,
		Ambiguous:  hasMultipleDocuments(hits),
	}, nil
}

func retrieveHybridRoute(
	ctx context.Context,
	db *pgxpool.Pool,
	options Options,
	plan QuestionPlan,
) (Result, error) {
	queryVector := ""

	if !options.KeywordOnly {
		vector, err := embedQuery(
			ctx,
			plan.SearchQuery,
			options.GoogleAPIKey,
		)
		if err != nil {
			return Result{}, err
		}

		queryVector = vector
	}

	hits, err := retrieveHybridHits(
		ctx,
		db,
		plan,
		queryVector,
	)
	if err != nil {
		return Result{}, err
	}

	assignCitationIDs(hits)

	return Result{
		Mode:       string(plan.Route),
		AnswerMode: plan.AnswerMode,
		Evidence:   hits,
		Ambiguous:  plan.DocumentNumber != "" && hasMultipleDocuments(hits),
	}, nil
}

func retrieveComparisonRoute(
	ctx context.Context,
	db *pgxpool.Pool,
	options Options,
	plan QuestionPlan,
) (Result, error) {
	result := Result{Mode: string(plan.Route), AnswerMode: AnswerGenerate}
	targets := append([]ComparisonDocument(nil), plan.ComparisonDocuments...)
	if len(targets) == 0 {
		for _, number := range plan.DocumentNumbers {
			targets = append(targets, ComparisonDocument{Number: number})
		}
	}

	// Verify the two documents against strict scope/effectivity before spending
	// embedding quota. An applicable result on one side never substitutes for
	// missing evidence on the other side.
	plans := make([]QuestionPlan, 0, len(targets))
	seenIDs := map[string]bool{}
	for _, target := range targets {
		documentPlan := plan
		documentPlan.DocumentID, documentPlan.DocumentNumber = target.ID, target.Number
		metadata, err := retrieveDocumentMetadata(ctx, db, documentPlan)
		if err != nil {
			return Result{}, fmt.Errorf("read comparison metadata for %s: %w", target.Number, err)
		}
		documents := eligibleComparisonEvidence(metadata, target.ID)
		if hasMultipleDocuments(documents) {
			result.Ambiguous = true
			return result, nil
		}
		if len(documents) == 0 || seenIDs[documents[0].DocumentID] {
			return result, nil
		}
		documentPlan.DocumentID = documents[0].DocumentID
		seenIDs[documentPlan.DocumentID] = true
		plans = append(plans, documentPlan)
	}
	if len(plans) != 2 {
		return result, nil
	}

	queryVector := ""
	if !options.KeywordOnly {
		vector, err := embedQuery(ctx, comparisonEmbeddingQuery(plan), options.GoogleAPIKey)
		if err != nil {
			return Result{}, err
		}
		queryVector = vector
	}

	groups := make([][]Evidence, 0, 2)
	for _, documentPlan := range plans {
		hits, err := retrieveHybridHits(ctx, db, documentPlan, queryVector)
		if err != nil {
			return Result{}, fmt.Errorf("retrieve comparison document %s: %w", documentPlan.DocumentNumber, err)
		}
		usable := eligibleComparisonEvidence(hits, documentPlan.DocumentID)
		if len(usable) == 0 {
			return result, nil
		}
		groups = append(groups, usable[:min(len(usable), 3)])
	}

	result.Evidence = interleaveEvidence(groups)
	assignCitationIDs(result.Evidence)
	return result, nil
}

func eligibleComparisonEvidence(items []Evidence, documentID string) []Evidence {
	eligible := make([]Evidence, 0, len(items))
	for _, item := range items {
		if item.DocumentID != "" && (documentID == "" || item.DocumentID == documentID) &&
			item.DateRank == 0 && item.AreaRank >= 0 && item.AreaRank <= 2 {
			eligible = append(eligible, item)
		}
	}
	return eligible
}

func comparisonEmbeddingQuery(plan QuestionPlan) string {
	if query := strings.TrimSpace(plan.SearchQuery); query != "" {
		return query
	}
	return plan.Question
}

func retrieveDocumentMetadata(
	ctx context.Context,
	db *pgxpool.Pool,
	plan QuestionPlan,
) ([]Evidence, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	rows, err := db.Query(
		ctx,
		docsCTE+`
			SELECT
				d.id,
				d.document_number,
				d.title,
				d.document_type,
				COALESCE(d.issuer_name, ''),
				d.validity_status,
				COALESCE(
					to_char(d.issued_at, 'YYYY-MM-DD'),
					''
				),
				COALESCE(
					to_char(d.effective_from, 'YYYY-MM-DD'),
					''
				),
				COALESCE(d.source_url, ''),
				COALESCE(d.source_file, ''),
				d.date_rank,
				d.area_rank
			FROM docs d
			ORDER BY d.updated_at DESC
		`,
		plan.DocumentNumber,
		plan.AreaID,
		plan.AsOf,
		plan.DocumentID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var evidence []Evidence

	for rows.Next() {
		var item Evidence
		var sourceURL string
		var sourceFile string

		if err := rows.Scan(
			&item.DocumentID,
			&item.Number,
			&item.Title,
			&item.Kind,
			&item.IssuerName,
			&item.Status,
			&item.IssuedAt,
			&item.EffectiveFrom,
			&sourceURL,
			&sourceFile,
			&item.DateRank,
			&item.AreaRank,
		); err != nil {
			return nil, err
		}

		item.ChunkID = "metadata:" + item.DocumentID
		item.Content = documentMetadataContent(item)
		item.SourceURL = webURL(sourceURL)
		item.PDFURL = webURL(sourceFile)

		evidence = append(evidence, item)
	}

	return evidence, rows.Err()
}

func retrieveExactProvision(
	ctx context.Context,
	db *pgxpool.Pool,
	plan QuestionPlan,
) ([]Evidence, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return queryEvidence(
		ctx,
		db,
		baseSQL+exactProvisionSQL,
		plan.DocumentNumber,
		plan.AreaID,
		plan.AsOf,
		plan.DocumentID,
		plan.ArticleNumber,
		plan.ClauseNumber,
		plan.PointLabel,
	)
}

func retrieveHybridHits(
	ctx context.Context,
	db *pgxpool.Pool,
	plan QuestionPlan,
	queryVector string,
) ([]Evidence, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	baseArgs := []any{
		plan.DocumentNumber,
		plan.AreaID,
		plan.AsOf,
		plan.DocumentID,
	}

	keywordHits, err := queryEvidence(
		ctx,
		db,
		baseSQL+keywordSQL,
		append(baseArgs, plan.Keywords)...,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"keyword retrieval: %w",
			err,
		)
	}

	var vectorHits []Evidence

	if queryVector != "" {
		vectorHits, err = queryEvidence(
			ctx,
			db,
			baseSQL+vectorSQL,
			append(
				baseArgs,
				queryVector,
				embeddingModel,
			)...,
		)
		if err != nil {
			return nil, fmt.Errorf(
				"vector retrieval: %w",
				err,
			)
		}
	}

	hits := mergeEvidence(keywordHits, vectorHits)
	// The raw wording contributes an independent lexical ranking; reuse the
	// normalized embedding rather than doubling provider quota for every turn.
	if strings.TrimSpace(plan.SearchQuery) != "" && !strings.EqualFold(normalizeQuestion(plan.SearchQuery), normalizeQuestion(plan.Question)) {
		original := deriveKeywords(plan.Question, plan.DocumentNumbers)
		if original != "" && !strings.EqualFold(original, plan.Keywords) && ctx.Err() == nil {
			extra, err := queryEvidence(ctx, db, baseSQL+keywordSQL, append(baseArgs, original)...)
			if err == nil {
				hits = addOriginalKeywordRanks(hits, extra)
			} // Optional lexical channel: a failure must not hide primary hits.
		}
	}
	sortEvidence(hits)

	if len(hits) > 8 {
		hits = hits[:8]
	}

	return hits, nil
}

func queryEvidence(
	ctx context.Context,
	db *pgxpool.Pool,
	sqlText string,
	args ...any,
) ([]Evidence, error) {
	rows, err := db.Query(
		ctx,
		sqlText,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var hits []Evidence

	for rows.Next() {
		var item Evidence
		var sourceURL string
		var sourceFile string

		if err := rows.Scan(
			&item.ChunkID,
			&item.DocumentID,
			&item.Number,
			&item.Title,
			&item.Kind,
			&item.IssuerName,
			&item.Article,
			&item.Clause,
			&item.Content,
			&item.PageFrom,
			&item.PageTo,
			&item.Status,
			&item.EffectiveFrom,
			&sourceURL,
			&sourceFile,
			&item.DateRank,
			&item.AreaRank,
		); err != nil {
			return nil, err
		}

		item.SourceURL = webURL(sourceURL)
		item.PDFURL = webURL(sourceFile)

		parsedSourceURL, parseErr := url.Parse(
			item.SourceURL,
		)
		if parseErr == nil &&
			strings.HasSuffix(
				strings.ToLower(parsedSourceURL.Path),
				".pdf",
			) {
			if item.PDFURL == "" {
				item.PDFURL = item.SourceURL
			}

			item.SourceURL = ""
		}

		hits = append(hits, item)
	}

	return hits, rows.Err()
}

func mergeEvidence(
	keywordHits []Evidence,
	vectorHits []Evidence,
) []Evidence {
	positions := make(
		map[string]int,
		len(keywordHits)+len(vectorHits),
	)

	hits := make(
		[]Evidence,
		0,
		len(keywordHits)+len(vectorHits),
	)

	add := func(rows []Evidence, keyword bool) {
		for index, item := range rows {
			position, exists := positions[item.ChunkID]

			if !exists {
				position = len(hits)
				positions[item.ChunkID] = position
				hits = append(hits, item)
			}

			rank := index + 1

			if keyword {
				hits[position].KeywordRank = rank
			} else {
				hits[position].VectorRank = rank
			}

			hits[position].Score +=
				1.0 / float64(60+rank)
		}
	}

	add(keywordHits, true)
	add(vectorHits, false)

	return hits
}

// addOriginalKeywordRanks preserves document/date/scope metadata selected by
// the server, deduplicates chunks and applies a bounded reciprocal rank bonus.
func addOriginalKeywordRanks(primary, original []Evidence) []Evidence {
	positions := make(map[string]int, len(primary))
	for index, item := range primary { positions[item.ChunkID] = index }
	seen := make(map[string]bool, len(original))
	for index, item := range original {
		if item.ChunkID == "" || seen[item.ChunkID] { continue }
		seen[item.ChunkID] = true
		position, exists := positions[item.ChunkID]
		if !exists {
			position = len(primary)
			positions[item.ChunkID] = position
			primary = append(primary, item)
		}
		primary[position].Score += 0.75 / float64(61+index)
	}
	return primary
}

func sortEvidence(hits []Evidence) {
	sort.SliceStable(
		hits,
		func(left int, right int) bool {
			a := hits[left]
			b := hits[right]

			if a.DateRank != b.DateRank {
				return a.DateRank < b.DateRank
			}

			if (a.AreaRank == 3) !=
				(b.AreaRank == 3) {
				return a.AreaRank != 3
			}

			if a.Score != b.Score {
				return a.Score > b.Score
			}

			if a.AreaRank != b.AreaRank {
				return a.AreaRank < b.AreaRank
			}

			return a.ChunkID < b.ChunkID
		},
	)
}

func interleaveEvidence(
	groups [][]Evidence,
) []Evidence {
	var result []Evidence

	for index := 0; ; index++ {
		added := false

		for _, group := range groups {
			if index >= len(group) {
				continue
			}

			result = append(result, group[index])
			added = true
		}

		if !added {
			break
		}
	}

	return result
}

func assignCitationIDs(hits []Evidence) {
	for index := range hits {
		hits[index].ID = fmt.Sprintf(
			"C%d",
			index+1,
		)
	}
}

func hasMultipleDocuments(
	hits []Evidence,
) bool {
	if len(hits) < 2 {
		return false
	}

	firstDocumentID := hits[0].DocumentID

	for _, item := range hits[1:] {
		if item.DocumentID != firstDocumentID {
			return true
		}
	}

	return false
}

func documentMetadataContent(item Evidence) string {
	return strings.Join(
		[]string{
			"Số hiệu: " + item.Number,
			"Tên văn bản: " + item.Title,
			"Loại văn bản: " + item.Kind,
			"Cơ quan ban hành: " + item.IssuerName,
			"Ngày ban hành: " + item.IssuedAt,
			"Trạng thái hiệu lực: " + item.Status,
			"Hiệu lực từ: " + item.EffectiveFrom,
		},
		"\n",
	)
}

func webURL(value string) string {
	parsedURL, err := url.Parse(
		strings.TrimSpace(value),
	)
	if err != nil {
		return ""
	}

	if parsedURL.Scheme != "http" &&
		parsedURL.Scheme != "https" {
		return ""
	}

	if parsedURL.Host == "" ||
		parsedURL.User != nil {
		return ""
	}

	return parsedURL.String()
}

// SQL parameters:
// $1: document number
// $2: admin area ID
// $3: as-of date
// $4: resolved document ID (empty means no ID filter)
const docsCTE = `
WITH RECURSIVE area_path(id, parent_id) AS (
	SELECT id, parent_id
	FROM gis.admin_areas
	WHERE id = $2::bigint

	UNION

	SELECT area.id, area.parent_id
	FROM gis.admin_areas area
	JOIN area_path path
	  ON area.id = path.parent_id
),
docs AS (
	SELECT
		document.*,

		CASE
			WHEN document.effective_from > $3::text::date
			  OR document.effective_to < $3::text::date
			THEN 2

			WHEN document.effective_from IS NOT NULL AND (
				document.validity_status = 'effective'
				OR (document.validity_status IN ('expired', 'repealed')
					AND document.effective_to IS NOT NULL
					AND document.status_verified_at IS NOT NULL)
			)
			THEN 0

			ELSE 1
		END AS date_rank,

		COALESCE(scope_result.area_rank, 3)
			AS area_rank

	FROM rag.legal_documents document

	LEFT JOIN LATERAL (
		SELECT min(
			CASE
				WHEN scope.scope_kind = 'national'
				THEN 2

				WHEN $2::bigint = 0
				THEN 3

				WHEN (period.effective_from IS NOT NULL AND $3::text::date < period.effective_from)
				  OR (period.effective_to IS NOT NULL AND $3::text::date > period.effective_to)
				  OR (scope.applies_from IS NOT NULL AND $3::text::date < scope.applies_from)
				  OR (scope.applies_to IS NOT NULL AND $3::text::date > scope.applies_to)
				THEN 4

				-- No carry-over by analogous code, name or crosswalk. A pre-existing
				-- document scoped to the new set requires explicit dated provenance.
				WHEN period.code = 'vn_admin_2025_34'
				  AND COALESCE(document.issued_at, document.effective_from) < period.effective_from
				  AND (scope.applies_from IS NULL
				    OR scope.applies_from < period.effective_from
				    OR scope.applicability_source_url IS NULL)
				THEN 4

				WHEN area.id = $2::bigint
				THEN 0

				WHEN scope.applies_to_descendants
				  AND EXISTS (
					  SELECT 1
					  FROM area_path path
					  WHERE path.id = area.id
				  )
				THEN 1

				ELSE 4
			END
		) AS area_rank

		FROM rag.document_scopes scope

		LEFT JOIN gis.admin_areas area
		  ON area.id = scope.admin_area_id
		LEFT JOIN gis.boundary_periods period
		  ON period.id = area.boundary_set_id

		WHERE scope.document_id = document.id
	) scope_result ON true

	WHERE document.ingestion_status = 'ready'
	  AND ($4::text = '' OR document.id = $4::text)
	  AND (
		  $1 = ''
		  OR upper(btrim(document.document_number)) = $1
		  OR upper(btrim(document.document_number))
		     LIKE $1 || ' %'
	  )
)
`

const baseSQL = docsCTE + `
SELECT
	chunk.id,
	document.id,
	document.document_number,
	document.title,
	document.document_type,
	COALESCE(document.issuer_name, ''),
	COALESCE(chunk.article_number, ''),
	COALESCE(chunk.clause_number, ''),
	chunk.content,
	COALESCE(chunk.page_from, 0),
	COALESCE(chunk.page_to, 0),
	document.validity_status,
	COALESCE(
		to_char(document.effective_from, 'YYYY-MM-DD'),
		''
	),
	COALESCE(document.source_url, ''),
	COALESCE(document.source_file, ''),
	document.date_rank,
	document.area_rank

FROM rag.legal_chunks chunk
JOIN docs document
  ON document.id = chunk.document_id
`

// $5: article number
// $6: clause number
// $7: point label
const exactProvisionSQL = `
WHERE regexp_replace(
	lower(btrim(chunk.article_number)),
	'^điều[[:space:]]+',
	''
) = $5
AND (
	$6 = ''
	OR lower(btrim(chunk.clause_number)) =
	   lower($6)
)
AND (
	$7 = ''
	OR lower(btrim(chunk.point_from)) =
	   lower($7)
	OR lower(btrim(chunk.point_to)) =
	   lower($7)
	OR lower($7) BETWEEN
	   lower(btrim(chunk.point_from))
	   AND lower(btrim(chunk.point_to))
)
ORDER BY
	chunk.article_number,
	chunk.clause_number,
	chunk.point_from,
	chunk.id
LIMIT 100
`

// $5: keyword query
const keywordSQL = `
WHERE document.date_rank < 2
  AND document.area_rank < 4
  AND to_tsvector(
	  'simple',
	  chunk.embedding_text
  ) @@ websearch_to_tsquery(
	  'simple',
	  $5
  )
ORDER BY
	ts_rank_cd(
		to_tsvector(
			'simple',
			chunk.embedding_text
		),
		websearch_to_tsquery(
			'simple',
			$5
		)
	) DESC,
	chunk.id
LIMIT 20
`

// $5: query vector
// $6: embedding model
const vectorSQL = `
JOIN rag.chunk_embeddings embedding
  ON embedding.chunk_id = chunk.id

WHERE document.date_rank < 2
  AND document.area_rank < 4
  AND embedding.model_name = $6
  AND embedding.content_sha256 =
      chunk.content_sha256
  AND embedding.embedding_input_sha256
      IS NOT NULL

ORDER BY
	embedding.embedding <=> $5::text::vector
LIMIT 20
`

package rag_embed

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"
	pgxvec "github.com/pgvector/pgvector-go/pgx"
)

func openDatabase(
	ctx context.Context,
	databaseURL string,
) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf(
			"parse DATABASE_URL: %w",
			err,
		)
	}

	config.AfterConnect = func(
		ctx context.Context,
		conn *pgx.Conn,
	) error {
		return pgxvec.RegisterTypes(ctx, conn)
	}

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf(
			"create PostgreSQL pool: %w",
			err,
		)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf(
			"ping PostgreSQL: %w",
			err,
		)
	}

	return pool, nil
}

func loadExistingHashes(
	ctx context.Context,
	pool *pgxpool.Pool,
	modelName string,
	chunks []preparedChunk,
) (map[string]string, error) {
	ids := make([]string, 0, len(chunks))

	for _, item := range chunks {
		ids = append(ids, item.Chunk.ID)
	}

	rows, err := pool.Query(
		ctx,
		`
			SELECT chunk_id, COALESCE(embedding_input_sha256, '')
			FROM rag.chunk_embeddings
			WHERE model_name = $1
			AND chunk_id = ANY($2::text[])
		`,
		modelName,
		ids,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"load existing embeddings: %w",
			err,
		)
	}
	defer rows.Close()

	result := make(map[string]string)

	for rows.Next() {
		var chunkID string
		var contentSHA256 string

		if err := rows.Scan(
			&chunkID,
			&contentSHA256,
		); err != nil {
			return nil, fmt.Errorf(
				"scan existing embedding: %w",
				err,
			)
		}

		result[chunkID] = contentSHA256
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf(
			"iterate existing embeddings: %w",
			err,
		)
	}

	return result, nil
}
func persistImportStart(
	ctx context.Context,
	pool *pgxpool.Pool,
	opts ImportOptions,
	payload chunkFile,
	reused []preparedChunk,
) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := upsertDocument(ctx, tx, opts, payload); err != nil {
			return err
		}

		return upsertChunks(ctx, tx, reused, nil)
	})
}

func persistEmbeddingBatch(
	ctx context.Context,
	pool *pgxpool.Pool,
	batch []preparedChunk,
	vectors map[string][]float32,
) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return upsertChunks(ctx, tx, batch, vectors)
	})
}
func upsertDocument(
	ctx context.Context,
	tx pgx.Tx,
	opts ImportOptions,
	payload chunkFile,
) error {
	_, err := tx.Exec(
		ctx,
		`
			INSERT INTO rag.legal_documents (
				id,
				document_number,
				title,
				document_type,
				issuer_name,
				validity_status,
				issued_at,
				effective_from,
				effective_to,
				source_url,
				source_file,
				source_sha256,
				status_verified_at,
				ingestion_status,
				ingestion_started_at,
				ingestion_completed_at,
				ingestion_error
			)
			VALUES (
				$1,
				$2,
				$3,
				$4,
				NULLIF($5, ''),
				COALESCE(NULLIF($6, ''), 'unknown'),
				NULLIF($7, '')::date,
				NULLIF($8, '')::date,
				NULLIF($9, '')::date,
				NULLIF($10, ''),
				NULLIF($11, ''),
				NULLIF($12, ''),
				CASE
					WHEN NULLIF($6, '') IS NOT NULL
					  OR NULLIF($7, '') IS NOT NULL
					  OR NULLIF($8, '') IS NOT NULL
					  OR NULLIF($9, '') IS NOT NULL
					THEN now()
				END,
				'pending',
				now(),
				NULL,
				NULL
			)
			ON CONFLICT (id)
			DO UPDATE SET
				document_number = EXCLUDED.document_number,
				title = EXCLUDED.title,
				document_type = EXCLUDED.document_type,

				issuer_name = COALESCE(
					EXCLUDED.issuer_name,
					rag.legal_documents.issuer_name
				),

				validity_status = COALESCE(
					NULLIF($6, ''),
					rag.legal_documents.validity_status
				),

				issued_at = COALESCE(
					EXCLUDED.issued_at,
					rag.legal_documents.issued_at
				),

				effective_from = COALESCE(
					EXCLUDED.effective_from,
					rag.legal_documents.effective_from
				),

				effective_to = COALESCE(
					EXCLUDED.effective_to,
					rag.legal_documents.effective_to
				),

				source_url = COALESCE(
					EXCLUDED.source_url,
					rag.legal_documents.source_url
				),

				source_file = COALESCE(
					EXCLUDED.source_file,
					rag.legal_documents.source_file
				),

				source_sha256 = COALESCE(
					EXCLUDED.source_sha256,
					rag.legal_documents.source_sha256
				),

				status_verified_at = CASE
					WHEN NULLIF($6, '') IS NOT NULL
					  OR NULLIF($7, '') IS NOT NULL
					  OR NULLIF($8, '') IS NOT NULL
					  OR NULLIF($9, '') IS NOT NULL
					THEN now()
					ELSE rag.legal_documents.status_verified_at
				END,

				ingestion_status = 'pending',
				ingestion_started_at = now(),
				ingestion_completed_at = NULL,
				ingestion_error = NULL,
				updated_at = now()
		`,
		payload.DocumentID,
		opts.DocumentNumber,
		opts.DocumentTitle,
		opts.DocumentType,
		opts.IssuerName,
		opts.ValidityStatus,
		opts.IssuedAt,
		opts.EffectiveFrom,
		opts.EffectiveTo,
		opts.SourceURL,
		payload.Source,
		opts.SourceSHA256,
	)
	if err != nil {
		return fmt.Errorf("upsert legal document: %w", err)
	}

	// Chỉ thay scope khi CLI truyền scope mới.
	if opts.NationalScope || opts.ScopeAdminAreaID > 0 {
		if _, err := tx.Exec(
			ctx,
			`DELETE FROM rag.document_scopes WHERE document_id = $1`,
			payload.DocumentID,
		); err != nil {
			return fmt.Errorf("replace document scopes: %w", err)
		}
	}

	if opts.ScopeAdminAreaID > 0 {
		_, err = tx.Exec(
			ctx,
			`
				INSERT INTO rag.document_scopes (
					document_id,
					scope_kind,
					admin_area_id,
					applies_to_descendants,
					original_scope_label
				)
				VALUES (
					$1,
					'administrative_area',
					$2,
					$3,
					NULLIF($4, '')
				)
			`,
			payload.DocumentID,
			opts.ScopeAdminAreaID,
			opts.AppliesToDescendant,
			opts.ScopeLabel,
		)
		if err != nil {
			return fmt.Errorf("insert document scope: %w", err)
		}
	}

	if opts.NationalScope {
		_, err = tx.Exec(
			ctx,
			`
				INSERT INTO rag.document_scopes (
					document_id,
					scope_kind,
					admin_area_id,
					applies_to_descendants,
					original_scope_label
				)
				VALUES ($1, 'national', NULL, true, 'Toàn quốc')
			`,
			payload.DocumentID,
		)
		if err != nil {
			return fmt.Errorf("insert national scope: %w", err)
		}
	}

	return nil
}

func upsertChunks(
	ctx context.Context,
	tx pgx.Tx,
	chunks []preparedChunk,
	vectors map[string][]float32,
) error {
	for _, item := range chunks {
		value := item.Chunk

		_, err := tx.Exec(
			ctx,
			`
				INSERT INTO rag.legal_chunks (
    id,
    document_id,
    article_number,
    article_title,
    clause_number,
    point_from,
    point_to,
    chunk_type,
    content,
    embedding_text,
    token_count,
    content_sha256,
    page_from,
    page_to
)
VALUES (
    $1, $2,
    NULLIF($3, ''),
    NULLIF($4, ''),
    NULLIF($5, ''),
    NULLIF($6, ''),
    NULLIF($7, ''),
    $8, $9, $10, $11, $12,
    NULLIF($13, 0),
    NULLIF($14, 0)
)
ON CONFLICT (id)
DO UPDATE SET
    document_id = EXCLUDED.document_id,
    article_number = EXCLUDED.article_number,
    article_title = EXCLUDED.article_title,
    clause_number = EXCLUDED.clause_number,
    point_from = EXCLUDED.point_from,
    point_to = EXCLUDED.point_to,
    chunk_type = EXCLUDED.chunk_type,
    content = EXCLUDED.content,
    embedding_text = EXCLUDED.embedding_text,
    token_count = EXCLUDED.token_count,
    content_sha256 = EXCLUDED.content_sha256,
    page_from = EXCLUDED.page_from,
    page_to = EXCLUDED.page_to,
    updated_at = now()
			`,
			value.ID,
			value.DocumentID,
			value.ArticleNumber,
			value.ArticleTitle,
			value.ClauseNumber,
			value.PointFrom,
			value.PointTo,
			value.Type,
			value.Content,
			value.EmbeddingText,
			value.TokenCount,
			item.ContentSHA256,
			value.PageFrom,
			value.PageTo,
		)
		if err != nil {
			return fmt.Errorf(
				"upsert chunk %q: %w",
				value.ID,
				err,
			)
		}

		vector, shouldWrite := vectors[value.ID]
		if !shouldWrite {
			continue
		}

		_, err = tx.Exec(
			ctx,
			`
		INSERT INTO rag.chunk_embeddings (
			chunk_id,
			model_name,
			model_dimensions,
			content_sha256,
			embedding_input_sha256,
			embedding_recipe_version,
			embedding
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (chunk_id, model_name)
		DO UPDATE SET
			model_dimensions = EXCLUDED.model_dimensions,
			content_sha256 = EXCLUDED.content_sha256,
			embedding_input_sha256 =
				EXCLUDED.embedding_input_sha256,
			embedding_recipe_version =
				EXCLUDED.embedding_recipe_version,
			embedding = EXCLUDED.embedding,
			embedded_at = now()
	`,
			value.ID,
			embeddingModel,
			embeddingDimensions,
			item.ContentSHA256,
			item.EmbeddingInputSHA256,
			embeddingRecipeVersion,
			pgvector.NewVector(vector),
		)
		if err != nil {
			return fmt.Errorf(
				"upsert embedding for chunk %q: %w",
				value.ID,
				err,
			)
		}
	}

	return nil
}


func markImportFailed(
	ctx context.Context,
	pool *pgxpool.Pool,
	documentID string,
	cause error,
) error {
	message := strings.ToValidUTF8(strings.ReplaceAll(cause.Error(), "\x00", ""), "\uFFFD")
	_, err := pool.Exec(ctx, `
		UPDATE rag.legal_documents
		SET ingestion_status = 'failed',
		    ingestion_completed_at = NULL,
		    ingestion_error = left($2::text, 1000),
		    updated_at = now()
		WHERE id = $1 AND ingestion_status = 'pending'
	`, documentID, message)
	if err != nil {
		return fmt.Errorf("mark import failed: %w", err)
	}
	return nil
}

func finalizeImport(
	ctx context.Context,
	pool *pgxpool.Pool,
	documentID string,
	chunks []preparedChunk,
) error {
	if len(chunks) == 0 {
		return fmt.Errorf("cannot finalize document %q without chunks", documentID)
	}

	ids := make([]string, 0, len(chunks))
	contentHashes := make([]string, 0, len(chunks))
	inputHashes := make([]string, 0, len(chunks))
	for _, item := range chunks {
		ids = append(ids, item.Chunk.ID)
		contentHashes = append(contentHashes, item.ContentSHA256)
		inputHashes = append(inputHashes, item.EmbeddingInputSHA256)
	}

	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
	var missing, stale int64
	var markedReady bool
	var documentTitle, documentNumber, documentType string
	err := tx.QueryRow(ctx, `
		WITH expected AS (
			SELECT *
			FROM unnest($2::text[], $3::text[], $4::text[])
				AS x(chunk_id, content_sha256, embedding_input_sha256)
		),
		checks AS (
			SELECT
				(SELECT count(*) FROM expected x
				 LEFT JOIN rag.legal_chunks c
				   ON c.id = x.chunk_id
				  AND c.document_id = $1
				  AND c.content_sha256 = x.content_sha256
				 LEFT JOIN rag.chunk_embeddings e
				   ON e.chunk_id = c.id
				  AND e.model_name = $5
				  AND e.model_dimensions = $6
				  AND e.content_sha256 = x.content_sha256
				  AND e.embedding_input_sha256 = x.embedding_input_sha256
				  AND e.embedding_recipe_version = $7
				 WHERE e.chunk_id IS NULL) AS missing,
				(SELECT count(*) FROM rag.legal_chunks c
				 WHERE c.document_id = $1
				   AND NOT EXISTS (
					SELECT 1 FROM expected x WHERE x.chunk_id = c.id
				   )) AS stale
		),
		completed AS (
			UPDATE rag.legal_documents d
			SET ingestion_status = 'ready',
			    ingestion_completed_at = now(),
			    ingestion_error = NULL,
			    updated_at = now()
			FROM checks
			WHERE d.id = $1 AND d.ingestion_status = 'pending'
			  AND checks.missing = 0 AND checks.stale = 0
			RETURNING d.id, d.title, d.document_number, d.document_type
		)
		SELECT missing, stale, EXISTS (SELECT 1 FROM completed),
			COALESCE((SELECT title FROM completed), ''),
			COALESCE((SELECT document_number FROM completed), ''),
			COALESCE((SELECT document_type FROM completed), '')
		FROM checks
	`, documentID, ids, contentHashes, inputHashes,
		embeddingModel, embeddingDimensions, embeddingRecipeVersion,
	).Scan(&missing, &stale, &markedReady, &documentTitle, &documentNumber, &documentType)
	if err != nil {
		return fmt.Errorf("check and finalize import: %w", err)
	}
	if missing > 0 || stale > 0 {
		return fmt.Errorf("document %q not ready: %d chunks missing current embeddings, %d stored chunks absent from this input", documentID, missing, stale)
	}
	if !markedReady {
		return fmt.Errorf("document %q was not pending; cannot mark ready", documentID)
	}
	// A ready document and its search aliases become visible together.
	_, err = insertDocumentAliases(ctx, tx, documentID, documentTitle, documentNumber, documentType)
	return err
	})
}

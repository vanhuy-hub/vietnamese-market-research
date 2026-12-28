-- name: ReadLegalDocumentSource :many
-- This query reads one already-resolved document, never compares applicability.
WITH input AS (
    SELECT sqlc.arg(document_id)::text AS doc_id,
           sqlc.arg(article_number)::text AS article,
           sqlc.arg(clause_number)::text AS clause,
           sqlc.arg(point_label)::text AS point
), selected AS (
    SELECT c.id, c.document_id,
           coalesce(c.article_number, '')::text AS article_number,
           coalesce(c.article_title, '')::text AS article_title,
           coalesce(c.clause_number, '')::text AS clause_number,
           c.content, coalesce(c.page_from, 0)::integer AS page_from,
           coalesce(c.page_to, 0)::integer AS page_to,
           row_number() OVER (
               PARTITION BY CASE WHEN btrim(coalesce(c.article_number,'')) = '' THEN 'page:' || c.page_from::text ELSE 'article:' || c.article_number END
               ORDER BY c.page_from NULLS LAST, c.id
           ) AS article_chunk,
           count(*) OVER (PARTITION BY CASE WHEN btrim(coalesce(c.article_number,'')) = '' THEN 'page:' || c.page_from::text ELSE 'article:' || c.article_number END) AS article_chunks
    FROM rag.legal_chunks c JOIN rag.legal_documents d ON d.id = c.document_id
    CROSS JOIN input i
    WHERE d.id = i.doc_id AND d.ingestion_status = 'ready'
      AND btrim(c.content) <> ''
      AND (
          (i.article = '' AND ((btrim(coalesce(c.article_number, '')) <> '' AND btrim(coalesce(c.article_title, '')) <> '') OR (c.chunk_type = 'preamble' AND c.page_from > 0 AND left(c.id, length(c.document_id)+6) = c.document_id || '-page-')))
          OR (i.article <> '' AND lower(btrim(c.article_number)) = lower(i.article))
      )
      AND (i.clause = '' OR lower(btrim(c.clause_number)) = lower(i.clause))
      AND (i.point = '' OR (c.point_from IS NOT NULL AND c.point_to IS NOT NULL
             AND (i.point = c.point_from OR i.point = c.point_to OR i.point BETWEEN c.point_from AND c.point_to)))
), numbered AS (
    SELECT s.*, row_number() OVER (ORDER BY s.page_from, s.id) AS position,
           count(*) OVER () AS result_count
    FROM selected s CROSS JOIN input i
    WHERE i.article <> '' OR s.article_chunk = 1
)
SELECT n.id AS chunk_id, d.id AS document_id, d.document_number,
       d.title AS document_title, d.document_type, coalesce(d.issuer_name, '')::text AS issuer_name,
       n.article_number, n.article_title, n.clause_number, n.content,
       n.page_from, n.page_to, d.validity_status,
       coalesce(to_char(d.effective_from, 'YYYY-MM-DD'), '')::text AS effective_from,
       coalesce(d.source_url, '')::text AS source_url, coalesce(d.source_file, '')::text AS source_file,
       n.result_count
FROM numbered n JOIN rag.legal_documents d ON d.id = n.document_id
CROSS JOIN input i
WHERE i.article <> '' OR n.result_count <= 8 OR n.position <= 2
      OR mod(n.position - 3, greatest(1, (n.result_count - 2 + 5) / 6)) = 0
ORDER BY n.position
LIMIT 8;


-- name: SearchLegalDocumentSourceTopic :many
-- Navigation within a single selected source. Ranks are not applicability.
WITH conditions AS (
    SELECT NULLIF(sqlc.arg(query_vector)::text,'')::vector AS embedding,
           sqlc.arg(document_id)::text AS doc_id,
           sqlc.arg(embedding_model)::text AS model,
           coalesce(sqlc.arg(priority_phrases)::text[], ARRAY[]::text[]) AS priority_phrases,
           to_tsquery('simple', (
               SELECT string_agg(quote_literal(token), ' | ')
               FROM unnest(tsvector_to_array(to_tsvector('simple', public.unaccent(sqlc.arg(question)::text)))) AS term(token)
               WHERE length(token) >= 2
                 AND token <> ALL(ARRAY['dieu','khoan','diem','quy','dinh','nao','cua','theo','trong','nhung','no','noi','dung','cho','biet','can','hay','van','ban','luat','nay','con'])
           )) AS term_query
), eligible AS MATERIALIZED (
    SELECT c.id,c.document_id,c.article_number,c.article_title,c.clause_number,c.page_from,c.page_to,c.content,
           c.content_sha256,
           CASE WHEN EXISTS (
               SELECT 1 FROM unnest(q.priority_phrases) AS phrase(value)
               WHERE to_tsvector('simple', public.unaccent(coalesce(c.article_title,'')))
                     @@ phraseto_tsquery('simple', public.unaccent(phrase.value))
           ) THEN 1 ELSE 0 END AS heading_match,
           setweight(to_tsvector('simple',public.unaccent(coalesce(c.article_title,''))), 'A')
           || setweight(to_tsvector('simple',public.unaccent(c.content)), 'B') AS searchable
    FROM rag.legal_chunks c JOIN rag.legal_documents d ON d.id=c.document_id
    CROSS JOIN conditions q
    WHERE d.id=q.doc_id AND d.ingestion_status='ready'
      AND (btrim(coalesce(c.article_number,''))<>'' OR (c.chunk_type = 'preamble' AND c.page_from > 0 AND left(c.id, length(c.document_id)+6) = c.document_id || '-page-')) AND btrim(c.content)<>''
), keyword_top AS MATERIALIZED (
    SELECT c.id,ts_rank_cd(c.searchable,q.term_query) AS strength
    FROM eligible c CROSS JOIN conditions q
    WHERE c.heading_match > 0 OR c.searchable @@ q.term_query
    ORDER BY c.heading_match DESC,strength DESC,c.id
    LIMIT 24
), vector_top AS MATERIALIZED (
    SELECT c.id,e.embedding <=> q.embedding AS distance
    FROM eligible c JOIN rag.chunk_embeddings e ON e.chunk_id=c.id
    CROSS JOIN conditions q
    WHERE q.embedding IS NOT NULL AND e.model_name=q.model
      AND e.content_sha256=c.content_sha256 AND e.embedding_input_sha256 IS NOT NULL
    ORDER BY distance,c.id
    LIMIT 24
), keyword_rank AS (
    SELECT id,row_number() OVER (ORDER BY strength DESC,id) AS position FROM keyword_top
), vector_rank AS (
    SELECT id,row_number() OVER (ORDER BY distance,id) AS position FROM vector_top WHERE distance <= 0.55
), combined AS (
    SELECT coalesce(k.id,v.id) AS chunk_id,
           coalesce(1.0/(60+k.position),0) + coalesce(1.0/(60+v.position),0) AS rank_score
    FROM keyword_rank k FULL JOIN vector_rank v ON k.id=v.id
), best_per_article AS (
    SELECT c.id, c.heading_match, r.rank_score, row_number() OVER (
        PARTITION BY CASE WHEN btrim(coalesce(c.article_number,'')) = '' THEN 'page:' || c.page_from::text ELSE 'article:' || c.article_number END ORDER BY c.heading_match DESC,r.rank_score DESC,c.page_from,c.id
    ) AS position
    FROM combined r JOIN eligible c ON c.id=r.chunk_id
)
SELECT c.id AS chunk_id,d.id AS document_id,d.document_number,
       d.title AS document_title,d.document_type,coalesce(d.issuer_name,'')::text AS issuer_name,
       coalesce(c.article_number,'')::text AS article_number,coalesce(c.article_title,'')::text AS article_title,
       coalesce(c.clause_number,'')::text AS clause_number,c.content,
       coalesce(c.page_from,0)::integer AS page_from,coalesce(c.page_to,0)::integer AS page_to,
       d.validity_status,coalesce(to_char(d.effective_from,'YYYY-MM-DD'),'')::text AS effective_from,
       coalesce(d.source_url,'')::text AS source_url,coalesce(d.source_file,'')::text AS source_file
FROM best_per_article b JOIN eligible c ON c.id=b.id
JOIN rag.legal_documents d ON d.id=c.document_id
WHERE b.position=1 AND (
    b.heading_match > 0 OR NOT EXISTS (SELECT 1 FROM best_per_article WHERE heading_match > 0)
)
ORDER BY b.heading_match DESC,b.rank_score DESC,c.page_from,c.id
LIMIT 6;

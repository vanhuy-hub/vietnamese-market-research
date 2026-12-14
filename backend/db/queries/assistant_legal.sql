-- name: SearchAssistantLegalDocuments :many
WITH input AS (
    SELECT public.unaccent(lower(btrim(sqlc.arg(search_text)::text))) AS term,
           btrim(regexp_replace(public.unaccent(lower(sqlc.arg(search_text)::text)), '[^a-z0-9]+', ' ', 'g')) AS name_term,
           sqlc.arg(lookup_date)::text::date AS as_of
), ranked AS (
    SELECT d.id, d.document_number, d.title, d.document_type, d.validity_status,
        coalesce(to_char(d.effective_from, 'YYYY-MM-DD'), '')::text AS effective_from,
        coalesce(to_char(d.effective_to, 'YYYY-MM-DD'), '')::text AS effective_to,
        (d.validity_status = 'effective' AND d.effective_from IS NOT NULL
          AND d.effective_from <= i.as_of AND (d.effective_to IS NULL OR d.effective_to >= i.as_of))::bool AS effective_on_date,
        (CASE
            WHEN split_part(public.unaccent(lower(btrim(d.document_number))), ' ', 1) = i.term THEN 0
            WHEN EXISTS (
                SELECT 1 FROM rag.document_aliases a
                WHERE a.document_id=d.id AND a.normalized_alias IN (i.term,i.name_term)
            ) THEN 1
            WHEN btrim(regexp_replace(public.unaccent(lower(d.title)), '[^a-z0-9]+', ' ', 'g')) = i.name_term THEN 2
            WHEN strpos(public.unaccent(lower(d.title)), i.term) > 0 THEN 3
            WHEN to_tsvector('simple', public.unaccent(lower(d.title))) @@ plainto_tsquery('simple', i.term) THEN 4
            ELSE 9
        END)::int AS match_rank
    FROM rag.legal_documents d CROSS JOIN input i
    WHERE d.ingestion_status = 'ready' AND i.name_term <> ''
)
SELECT * FROM ranked WHERE match_rank < 9 ORDER BY match_rank, effective_on_date DESC, id
LIMIT 9;
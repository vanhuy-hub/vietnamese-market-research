-- name: ListProvinceReaderDocuments :many
WITH buckets AS (
    SELECT d.id,d.document_number,d.title,d.document_type,
           coalesce(d.issuer_name,'')::text AS issuer,
           coalesce(to_char(d.issued_at,'YYYY-MM-DD'),'')::text AS issued_at,
           coalesce(to_char(d.effective_from,'YYYY-MM-DD'),'')::text AS effective_from,
           d.validity_status,
           coalesce(d.source_url,'')::text AS source_url,coalesce(d.source_file,'')::text AS pdf_url,
           CASE WHEN s.scope_kind='national' THEN 'national' ELSE 'local' END::text AS bucket
    FROM rag.legal_documents d
    JOIN rag.document_scopes s ON s.document_id=d.id
    LEFT JOIN gis.admin_areas a ON a.id=s.admin_area_id
    LEFT JOIN gis.boundary_sets b ON b.id=a.boundary_set_id
    WHERE d.ingestion_status='ready' AND
          (s.scope_kind='national' OR
          (s.scope_kind='administrative_area' AND a.admin_level=1
           AND a.code=sqlc.arg(province_code)::text AND b.code=sqlc.arg(boundary_code)::text))
)
SELECT DISTINCT id,document_number,title,document_type,issuer,issued_at,effective_from,
       validity_status,source_url,pdf_url,bucket
FROM buckets ORDER BY bucket,issued_at DESC,document_number,id;

-- name: GetProvinceReaderDocument :one
SELECT d.id,d.document_number,d.title,d.document_type,
       coalesce(d.issuer_name,'')::text AS issuer,
       coalesce(to_char(d.issued_at,'YYYY-MM-DD'),'')::text AS issued_at,
       coalesce(to_char(d.effective_from,'YYYY-MM-DD'),'')::text AS effective_from,
       d.validity_status,coalesce(d.source_url,'')::text AS source_url,coalesce(d.source_file,'')::text AS pdf_url
FROM rag.legal_documents d WHERE d.id=sqlc.arg(document_id)::text AND d.ingestion_status='ready';

-- name: ListProvinceReaderOutline :many
WITH sections AS (
    SELECT CASE WHEN coalesce(btrim(c.article_number),'')<>'' THEN 'a-' || lower(btrim(c.article_number))
                ELSE 'p-' || coalesce(c.page_from,0)::text END::text AS section_key,
           coalesce(btrim(c.article_number),'')::text AS article,
           coalesce(btrim(c.article_title),'')::text AS heading,
           coalesce(c.page_from,0)::int AS first_page,
           c.id
    FROM rag.legal_chunks c
    JOIN rag.legal_documents d ON d.id=c.document_id
    WHERE d.id=sqlc.arg(document_id)::text AND d.ingestion_status='ready'
)
SELECT DISTINCT ON (section_key) section_key,article,heading,first_page
FROM sections
ORDER BY section_key,first_page,heading='' ASC,id;

-- name: ListProvinceReaderSection :many
SELECT c.id,c.content,coalesce(c.page_from,0)::int AS page_from,coalesce(c.page_to,0)::int AS page_to
FROM rag.legal_chunks c
JOIN rag.legal_documents d ON d.id=c.document_id
WHERE d.id=sqlc.arg(document_id)::text AND d.ingestion_status='ready'
  AND CASE WHEN coalesce(btrim(c.article_number),'')<>'' THEN 'a-' || lower(btrim(c.article_number))
           ELSE 'p-' || coalesce(c.page_from,0)::text END=sqlc.arg(section_key)::text
ORDER BY c.page_from NULLS LAST, c.id;


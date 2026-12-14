-- name: MatchAssistantWards :many
WITH RECURSIVE selected_boundary AS (
    SELECT id, code
    FROM gis.boundary_sets
    WHERE (sqlc.arg(boundary_code)::text = '' AND is_active)
       OR code = sqlc.arg(boundary_code)::text
    ORDER BY is_active DESC, id DESC LIMIT 1
), input AS (
    SELECT ' ' || btrim(regexp_replace(lower(public.unaccent(sqlc.arg(question)::text)),
        '[^a-z0-9]+', ' ', 'g')) || ' ' AS q
), matched AS (
    SELECT a.id, a.code, a.name,
           COALESCE(a.source_properties->>'fullName', a.name)::text AS full_name,
           a.admin_level, a.admin_type, b.code AS boundary_code,
           a.boundary_set_id, a.parent_id, n.short_name
    FROM gis.admin_areas a JOIN selected_boundary b ON b.id = a.boundary_set_id
    CROSS JOIN input
    CROSS JOIN LATERAL (
        SELECT btrim(regexp_replace(lower(public.unaccent(a.name)), '[^a-z0-9]+', ' ', 'g')) AS short_name,
           btrim(regexp_replace(lower(public.unaccent(COALESCE(a.source_properties->>'fullName', a.name))), '[^a-z0-9]+', ' ', 'g')) AS full_name
    ) AS n
    WHERE a.admin_level = 3 AND (
        (n.full_name ~ '^(xa|phuong|thi tran|dac khu) ' AND strpos(input.q, ' ' || n.full_name || ' ') > 0)
        OR (n.short_name <> '' AND strpos(input.q, ' ' || CASE a.admin_type::text
            WHEN 'commune' THEN 'xa' WHEN 'ward' THEN 'phuong'
            WHEN 'township' THEN 'thi tran' WHEN 'special_zone' THEN 'dac khu' ELSE '~'
            END || ' ' || n.short_name || ' ') > 0)
    )
), ancestors AS (
    SELECT w.id AS ward_id, p.id, p.name, p.parent_id, p.admin_level, p.boundary_set_id
    FROM matched w
    JOIN gis.admin_areas p ON p.id = w.parent_id AND p.boundary_set_id = w.boundary_set_id
    WHERE p.admin_level < w.admin_level
    UNION ALL
    SELECT c.ward_id, p.id, p.name, p.parent_id, p.admin_level, p.boundary_set_id
    FROM ancestors c
    JOIN gis.admin_areas p ON p.id = c.parent_id AND p.boundary_set_id = c.boundary_set_id
    WHERE c.admin_level > 1 AND p.admin_level < c.admin_level
)
SELECT a.id, a.code, a.name, a.full_name, a.admin_level, a.admin_type, a.boundary_code,
       COALESCE(p.id, 0)::bigint AS parent_id,
       COALESCE(p.name, '')::text AS parent_name
FROM matched a
LEFT JOIN ancestors p ON p.ward_id = a.id AND p.admin_level = 1
WHERE sqlc.arg(parent_area_id)::bigint = 0 OR p.id = sqlc.arg(parent_area_id)::bigint
ORDER BY length(a.short_name) DESC, a.name, p.name, a.id
LIMIT 40;
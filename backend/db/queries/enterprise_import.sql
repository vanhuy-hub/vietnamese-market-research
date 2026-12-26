-- Keep canonical identity and source-specific reported rows separate.
-- An older or cross-source record must not replace the canonical metadata.
-- name: UpsertCanonicalDanangEnterprise :one
INSERT INTO business.enterprises AS e (
    tax_code, name, industry_code, industry_name, industry_group, office_address,
    source, source_key, source_file, source_sha256, import_snapshot_at, raw_data
)
VALUES (
    nullif(sqlc.arg(tax_code)::text, ''), sqlc.arg(name)::text,
    nullif(sqlc.arg(industry_code)::text, ''), nullif(sqlc.arg(industry_name)::text, ''),
    nullif(sqlc.arg(industry_group)::text, ''), sqlc.arg(office_address)::text,
    sqlc.arg(source)::text, sqlc.arg(source_key)::text,
    sqlc.arg(source_file)::text, sqlc.arg(file_hash)::text,
    sqlc.arg(snapshot_at)::text::timestamptz, sqlc.arg(raw_data)::jsonb
)
ON CONFLICT (source_key) DO UPDATE SET
    tax_code = CASE WHEN e.source = EXCLUDED.source AND e.import_snapshot_at <= EXCLUDED.import_snapshot_at AND lower(regexp_replace(btrim(e.office_address), '[[:space:]]+', ' ', 'g')) = lower(regexp_replace(btrim(EXCLUDED.office_address), '[[:space:]]+', ' ', 'g')) THEN EXCLUDED.tax_code ELSE e.tax_code END,
    name = CASE WHEN e.source = EXCLUDED.source AND e.import_snapshot_at <= EXCLUDED.import_snapshot_at AND lower(regexp_replace(btrim(e.office_address), '[[:space:]]+', ' ', 'g')) = lower(regexp_replace(btrim(EXCLUDED.office_address), '[[:space:]]+', ' ', 'g')) THEN EXCLUDED.name ELSE e.name END,
    industry_code = CASE WHEN e.source = EXCLUDED.source AND e.import_snapshot_at <= EXCLUDED.import_snapshot_at AND lower(regexp_replace(btrim(e.office_address), '[[:space:]]+', ' ', 'g')) = lower(regexp_replace(btrim(EXCLUDED.office_address), '[[:space:]]+', ' ', 'g')) THEN EXCLUDED.industry_code ELSE e.industry_code END,
    industry_name = CASE WHEN e.source = EXCLUDED.source AND e.import_snapshot_at <= EXCLUDED.import_snapshot_at AND lower(regexp_replace(btrim(e.office_address), '[[:space:]]+', ' ', 'g')) = lower(regexp_replace(btrim(EXCLUDED.office_address), '[[:space:]]+', ' ', 'g')) THEN EXCLUDED.industry_name ELSE e.industry_name END,
    industry_group = CASE WHEN e.source = EXCLUDED.source AND e.import_snapshot_at <= EXCLUDED.import_snapshot_at AND lower(regexp_replace(btrim(e.office_address), '[[:space:]]+', ' ', 'g')) = lower(regexp_replace(btrim(EXCLUDED.office_address), '[[:space:]]+', ' ', 'g')) THEN EXCLUDED.industry_group ELSE e.industry_group END,
    office_address = CASE WHEN e.source = EXCLUDED.source AND e.import_snapshot_at <= EXCLUDED.import_snapshot_at AND lower(regexp_replace(btrim(e.office_address), '[[:space:]]+', ' ', 'g')) = lower(regexp_replace(btrim(EXCLUDED.office_address), '[[:space:]]+', ' ', 'g')) THEN EXCLUDED.office_address ELSE e.office_address END,
    source_file = CASE WHEN e.source = EXCLUDED.source AND e.import_snapshot_at <= EXCLUDED.import_snapshot_at AND lower(regexp_replace(btrim(e.office_address), '[[:space:]]+', ' ', 'g')) = lower(regexp_replace(btrim(EXCLUDED.office_address), '[[:space:]]+', ' ', 'g')) THEN EXCLUDED.source_file ELSE e.source_file END,
    source_sha256 = CASE WHEN e.source = EXCLUDED.source AND e.import_snapshot_at <= EXCLUDED.import_snapshot_at AND lower(regexp_replace(btrim(e.office_address), '[[:space:]]+', ' ', 'g')) = lower(regexp_replace(btrim(EXCLUDED.office_address), '[[:space:]]+', ' ', 'g')) THEN EXCLUDED.source_sha256 ELSE e.source_sha256 END,
    import_snapshot_at = CASE WHEN e.source = EXCLUDED.source AND e.import_snapshot_at <= EXCLUDED.import_snapshot_at AND lower(regexp_replace(btrim(e.office_address), '[[:space:]]+', ' ', 'g')) = lower(regexp_replace(btrim(EXCLUDED.office_address), '[[:space:]]+', ' ', 'g')) THEN EXCLUDED.import_snapshot_at ELSE e.import_snapshot_at END,
    raw_data = CASE WHEN e.source = EXCLUDED.source AND e.import_snapshot_at <= EXCLUDED.import_snapshot_at AND lower(regexp_replace(btrim(e.office_address), '[[:space:]]+', ' ', 'g')) = lower(regexp_replace(btrim(EXCLUDED.office_address), '[[:space:]]+', ' ', 'g')) THEN EXCLUDED.raw_data ELSE e.raw_data END,
    updated_at = CASE WHEN e.source = EXCLUDED.source AND e.import_snapshot_at <= EXCLUDED.import_snapshot_at AND lower(regexp_replace(btrim(e.office_address), '[[:space:]]+', ' ', 'g')) = lower(regexp_replace(btrim(EXCLUDED.office_address), '[[:space:]]+', ' ', 'g')) THEN now() ELSE e.updated_at END
RETURNING id;

-- name: UpsertDanangEnterpriseSource :execrows
INSERT INTO business.enterprise_sources AS s (
    enterprise_id, source, source_key, source_file, source_sha256,
    import_snapshot_at, raw_data, name, tax_code, industry_code,
    industry_name, industry_group, office_address
)
VALUES (
    sqlc.arg(enterprise_id)::bigint, sqlc.arg(source)::text,
    sqlc.arg(source_key)::text, sqlc.arg(source_file)::text, sqlc.arg(file_hash)::text,
    sqlc.arg(snapshot_at)::text::timestamptz, sqlc.arg(raw_data)::jsonb,
    sqlc.arg(name)::text, nullif(sqlc.arg(tax_code)::text, ''),
    nullif(sqlc.arg(industry_code)::text, ''), nullif(sqlc.arg(industry_name)::text, ''),
    nullif(sqlc.arg(industry_group)::text, ''), sqlc.arg(office_address)::text
)
ON CONFLICT (source, source_key) DO UPDATE SET
    source_file = EXCLUDED.source_file,
    source_sha256 = EXCLUDED.source_sha256,
    import_snapshot_at = EXCLUDED.import_snapshot_at,
    raw_data = EXCLUDED.raw_data,
    name = EXCLUDED.name,
    tax_code = EXCLUDED.tax_code,
    industry_code = EXCLUDED.industry_code,
    industry_name = EXCLUDED.industry_name,
    industry_group = EXCLUDED.industry_group,
    office_address = EXCLUDED.office_address,
    updated_at = now()
WHERE s.enterprise_id = EXCLUDED.enterprise_id
  AND s.import_snapshot_at <= EXCLUDED.import_snapshot_at;

-- name: CanonicalDanangEnterpriseOfficeMatches :one
SELECT EXISTS (
    SELECT 1 FROM business.enterprises e
    WHERE e.id = sqlc.arg(enterprise_id)::bigint
      AND lower(regexp_replace(btrim(e.office_address), '[[:space:]]+', ' ', 'g')) =
          lower(regexp_replace(btrim(sqlc.arg(address)::text), '[[:space:]]+', ' ', 'g'))
)::boolean AS matches;

-- A different office address must not overwrite the canonical office point.
-- Higher-quality candidates win; equal-quality only if snapshot is newer.
-- A manually verified office is immutable to this import pipeline.
-- MVP-only display candidates are lower quality than all normal approximations.
-- name: UpsertCanonicalDanangOfficeLocation :execrows
INSERT INTO business.enterprise_locations AS l (
    enterprise_id, location_key, location_type, address, geom,
    boundary_set_id, admin_area_id, location_source, location_accuracy,
    verification_status, location_evidence, geocoded_at, import_snapshot_at
)
SELECT e.id, 'office', 'office', sqlc.arg(address)::text,
    ST_SetSRID(ST_MakePoint(sqlc.arg(longitude)::double precision, sqlc.arg(latitude)::double precision), 4326),
    sqlc.arg(boundary_set_id)::bigint, sqlc.arg(admin_area_id)::bigint,
    sqlc.arg(location_source)::text, sqlc.arg(location_accuracy)::text,
    'unverified', sqlc.arg(location_evidence)::jsonb,
    sqlc.arg(geocoded_at)::text::timestamptz, sqlc.arg(snapshot_at)::text::timestamptz
FROM business.enterprises e
JOIN business.enterprise_sources s ON s.enterprise_id = e.id
    AND s.source = sqlc.arg(source)::text
WHERE e.id = sqlc.arg(enterprise_id)::bigint
    AND lower(regexp_replace(btrim(e.office_address), '[[:space:]]+', ' ', 'g')) =
        lower(regexp_replace(btrim(sqlc.arg(address)::text), '[[:space:]]+', ' ', 'g'))
ON CONFLICT (enterprise_id, location_key) DO UPDATE SET
    address = EXCLUDED.address, geom = EXCLUDED.geom,
    boundary_set_id = EXCLUDED.boundary_set_id, admin_area_id = EXCLUDED.admin_area_id,
    location_source = EXCLUDED.location_source, location_accuracy = EXCLUDED.location_accuracy,
    verification_status = EXCLUDED.verification_status, location_evidence = EXCLUDED.location_evidence,
    geocoded_at = EXCLUDED.geocoded_at, import_snapshot_at = EXCLUDED.import_snapshot_at,
    updated_at = now()
WHERE l.verification_status <> 'verified'
  AND (EXCLUDED.location_accuracy <> 'mvp_unverified_candidate' OR l.verification_status = 'unverified')
  AND (
    lower(regexp_replace(btrim(l.address), '[[:space:]]+', ' ', 'g')) =
        lower(regexp_replace(btrim(EXCLUDED.address), '[[:space:]]+', ' ', 'g'))

  )
  AND (
      (CASE EXCLUDED.location_accuracy WHEN 'company_match_candidate' THEN 3 WHEN 'address_match_candidate' THEN 3 WHEN 'street_approximate' THEN 2 WHEN 'industrial_park_approximate' THEN 1 WHEN 'mvp_unverified_candidate' THEN 0 ELSE 0 END)
      >
      (CASE l.location_accuracy WHEN 'company_match_candidate' THEN 3 WHEN 'address_match_candidate' THEN 3 WHEN 'street_approximate' THEN 2 WHEN 'industrial_park_approximate' THEN 1 WHEN 'mvp_unverified_candidate' THEN 0 ELSE 0 END)
      OR (
          (CASE EXCLUDED.location_accuracy WHEN 'company_match_candidate' THEN 3 WHEN 'address_match_candidate' THEN 3 WHEN 'street_approximate' THEN 2 WHEN 'industrial_park_approximate' THEN 1 WHEN 'mvp_unverified_candidate' THEN 0 ELSE 0 END)
          =
          (CASE l.location_accuracy WHEN 'company_match_candidate' THEN 3 WHEN 'address_match_candidate' THEN 3 WHEN 'street_approximate' THEN 2 WHEN 'industrial_park_approximate' THEN 1 WHEN 'mvp_unverified_candidate' THEN 0 ELSE 0 END)
          AND l.import_snapshot_at < EXCLUDED.import_snapshot_at
      )
  );

-- name: FindCanonicalDanangEnterpriseID :one
SELECT id
FROM business.enterprises
WHERE source_key = sqlc.arg(source_key)::text;

-- A dataset is registered server-side from vetted import configuration.
-- name: RegisterEnterpriseCatalog :exec
INSERT INTO business.enterprise_catalogs (source, label, description)
VALUES (sqlc.arg(source)::text, sqlc.arg(label)::text, sqlc.arg(description)::text)
ON CONFLICT (source) DO UPDATE SET
    label = EXCLUDED.label,
    description = EXCLUDED.description;

-- name: ListEnterpriseCatalogs :many
SELECT source, label, description
FROM business.enterprise_catalogs
ORDER BY source;

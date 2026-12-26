BEGIN;

-- Summary freshness follows the immutable import run and the administrative geometry version.
CREATE TABLE planning.coverage_summaries (
    area_id bigint NOT NULL REFERENCES gis.admin_areas(id) ON DELETE CASCADE,
    run_id bigint NOT NULL REFERENCES planning.import_runs(id) ON DELETE CASCADE,
    area_updated_at timestamptz NOT NULL,
    payload jsonb NOT NULL CHECK (jsonb_typeof(payload) = 'object'),
    computed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (area_id, run_id)
);
CREATE INDEX planning_coverage_summaries_run_idx ON planning.coverage_summaries(run_id);
REVOKE ALL ON planning.coverage_summaries FROM PUBLIC;

CREATE VIEW planning.current_danang_areas AS
SELECT a.id AS area_id, a.code AS area_code, a.name AS area_name,
       a.admin_level, a.updated_at AS area_updated_at, a.geom
FROM gis.admin_areas a
JOIN gis.boundary_sets b ON b.id = a.boundary_set_id
LEFT JOIN gis.admin_areas p ON p.id = a.parent_id AND p.boundary_set_id = a.boundary_set_id
WHERE b.code = 'vn_admin_2025_34'
  AND ((a.admin_level = 1 AND a.code = '48')
    OR (a.admin_level = 3 AND p.admin_level = 1 AND p.code = '48'));
REVOKE ALL ON planning.current_danang_areas FROM PUBLIC;

CREATE VIEW mcp_public.planning_layers AS
SELECT l.id AS layer_id, l.kind, r.id AS run_id, r.captured_at, r.source_url,
       r.metadata->>'name' AS layer_name
FROM planning.layers l
LEFT JOIN LATERAL (
    SELECT r2.id, r2.captured_at, r2.source_url, r2.metadata
    FROM planning.import_runs r2
    WHERE r2.layer_id = l.id
    ORDER BY r2.captured_at DESC, r2.id DESC LIMIT 1
) r ON true;

CREATE VIEW mcp_public.planning_coverage AS
SELECT a.area_id, a.area_code, a.area_name, a.admin_level,
       l.layer_id, l.run_id, l.captured_at, l.source_url,
       (s.payload->>'area_km2')::double precision AS area_km2,
       (s.payload->>'feature_count')::bigint AS feature_count,
       (s.payload->>'coverage_area_km2')::double precision AS coverage_area_km2,
       (s.payload->>'coverage_pct')::double precision AS coverage_pct,
       (s.payload->>'line_length_km')::double precision AS line_length_km,
       COALESCE(s.payload->'land_types', '[]'::jsonb) AS land_types,
       CASE WHEN l.run_id IS NULL THEN 'not_imported'
            WHEN a.geom IS NULL OR ST_IsEmpty(a.geom) THEN 'no_geometry'
            WHEN NOT ST_IsValid(a.geom) THEN 'no_geometry'
            WHEN s.payload IS NULL THEN 'missing_summary'
            ELSE s.payload->>'status' END AS status,
       s.payload->>'note' AS note,
       s.computed_at, s.payload
FROM planning.current_danang_areas a
CROSS JOIN mcp_public.planning_layers l
LEFT JOIN planning.coverage_summaries s
    ON s.area_id = a.area_id AND s.run_id = l.run_id
   AND s.area_updated_at = a.area_updated_at;

-- Project coverage uses exact intersections against current geometry, not potentially stale links.
-- One row per area + layer + feature; a project may legitimately intersect many wards.
CREATE VIEW mcp_public.planning_projects AS
SELECT a.area_id, a.area_code, a.area_name, a.admin_level,
       l.layer_id, l.run_id, l.captured_at, l.source_url,
       f.id AS feature_id, f.object_id,
       CASE WHEN l.layer_id = 7 THEN NULLIF(btrim(f.properties->>'Tendoan'), '')
            ELSE NULLIF(btrim(f.properties->>'TenPhanKhu'), '') END AS project_name,
       CASE WHEN l.layer_id = 7 THEN NULLIF(btrim(f.properties->>'Quyetdinhphaply'), '')
            ELSE NULLIF(btrim(f.properties->>'QuyetDinhPhapLy'), '') END AS decision_number,
       CASE WHEN l.layer_id = 7 THEN COALESCE(NULLIF(btrim(f.properties->>'NamraQDphaply'), ''),
                                             NULLIF(btrim(f.properties->>'NamQH'), ''))
            ELSE NULLIF(btrim(f.properties->>'NamRaQDPL'), '') END AS raw_year
FROM planning.current_danang_areas a
JOIN mcp_public.planning_layers l ON l.layer_id IN (7,8) AND l.run_id IS NOT NULL
JOIN planning.features f ON f.run_id = l.run_id AND f.geometry_status = 'valid'
   AND ST_Dimension(f.geom) = 2 AND f.geom && a.geom
   AND CASE WHEN a.geom IS NULL OR ST_IsEmpty(a.geom) OR NOT ST_IsValid(a.geom)
            THEN false ELSE ST_Intersects(f.geom, a.geom) END;

REVOKE ALL ON mcp_public.planning_layers, mcp_public.planning_coverage, mcp_public.planning_projects FROM PUBLIC;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mcp_reader') THEN
        GRANT USAGE ON SCHEMA mcp_public TO mcp_reader;
        GRANT SELECT ON mcp_public.planning_layers, mcp_public.planning_coverage,
                        mcp_public.planning_projects TO mcp_reader;
    END IF;
END
$$;

COMMIT;

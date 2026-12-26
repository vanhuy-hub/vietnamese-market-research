CREATE VIEW mcp_public.ward_indicators AS
WITH wards AS (
    SELECT w.id, w.code, w.name,
           NULLIF(w.area_km2, 0)::double precision AS area_km2
    FROM gis.admin_areas w
    JOIN gis.boundary_sets b ON b.id = w.boundary_set_id
    JOIN gis.admin_areas city
      ON city.id = w.parent_id
     AND city.boundary_set_id = b.id
    WHERE b.code = 'vn_admin_2025_34'
      AND city.code = '48'
      AND city.admin_level = 1
      AND w.admin_level = 3
),
snapshot_run AS (
    SELECT run.id, run.metadata
    FROM silver.import_runs run
    WHERE run.status = 'completed'
      AND run.metadata->>'boundary_code' = 'vn_admin_2025_34'
      AND run.metadata->>'period_basis' = 'capture_date'
      AND run.metadata->>'source_page' =
          'https://bando.danang.gov.vn/'
      AND EXISTS (
          SELECT 1
          FROM silver.observations o
          JOIN gold.indicator_values f
            ON f.source_observation_id = o.id
          JOIN catalog.indicators i ON i.id = f.indicator_id
          JOIN wards w ON w.id = f.admin_area_id
          WHERE o.import_run_id = run.id
            AND f.geography_status = 'resolved'
            AND i.code IN (
                'danang_map_ward_population',
                'danang_map_ward_population_density'
            )
      )
    ORDER BY run.metadata->>'processed_at_utc' DESC NULLS LAST,
             run.id DESC
    LIMIT 1
),
metrics AS (
    SELECT
        f.admin_area_id,
        i.code,
        MAX(f.value)::double precision AS value
    FROM snapshot_run r
    JOIN silver.observations o ON o.import_run_id = r.id
    JOIN gold.indicator_values f ON f.source_observation_id = o.id
    JOIN catalog.indicators i ON i.id = f.indicator_id
    JOIN wards w ON w.id = f.admin_area_id
    WHERE f.geography_status = 'resolved'
      AND (
          (i.code = 'danang_map_ward_population' AND f.unit = 'người')
          OR
          (i.code = 'danang_map_ward_population_density' AND f.unit = 'người/km²')
      )
    GROUP BY f.admin_area_id, i.code
    HAVING COUNT(*) = 1
),
pivoted AS (
    SELECT admin_area_id,
           MAX(value) FILTER (
               WHERE code = 'danang_map_ward_population'
           ) AS population,
           MAX(value) FILTER (
               WHERE code = 'danang_map_ward_population_density'
           ) AS population_density
    FROM metrics
    GROUP BY admin_area_id
)
SELECT
    w.code AS ward_code,
    w.name AS ward_name,
    p.population,
    p.population_density,
    w.area_km2,
    CASE WHEN r.id IS NOT NULL THEN
        'Bản chụp ' || COALESCE(r.metadata->>'snapshot_year', '?')
    END AS snapshot_label
FROM wards w
LEFT JOIN pivoted p ON p.admin_area_id = w.id
LEFT JOIN snapshot_run r ON true;

REVOKE ALL ON mcp_public.ward_indicators FROM PUBLIC;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mcp_reader') THEN
        GRANT USAGE ON SCHEMA mcp_public TO mcp_reader;
        GRANT SELECT ON mcp_public.ward_indicators TO mcp_reader;
    END IF;
END
$$;
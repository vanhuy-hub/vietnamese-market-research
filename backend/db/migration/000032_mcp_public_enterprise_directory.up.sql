CREATE SCHEMA IF NOT EXISTS mcp_public;

CREATE VIEW mcp_public.enterprise_directory AS
SELECT
    e.industry_code,
    e.industry_name,
    NULLIF(btrim(e.industry_group), '') AS industry_group,
    ward.code AS ward_code,
    ward.name AS ward_name
FROM business.enterprises AS e
LEFT JOIN LATERAL (
    SELECT a.code, a.name
    FROM business.enterprise_locations AS l
    JOIN gis.boundary_sets AS b
      ON b.id = l.boundary_set_id
     AND b.code = 'vn_admin_2025_34'
    JOIN gis.admin_areas AS a
      ON a.id = l.admin_area_id
     AND a.boundary_set_id = b.id
     AND a.admin_level = 3
    JOIN gis.admin_areas AS city
      ON city.id = a.parent_id
     AND city.boundary_set_id = b.id
     AND city.admin_level = 1
     AND city.code = '48'
    WHERE l.enterprise_id = e.id
      AND l.location_key = 'office'
      AND l.verification_status IN ('unverified', 'verified')
) AS ward ON true
WHERE e.source = 'danang_supporting_industries';

REVOKE ALL ON mcp_public.enterprise_directory FROM PUBLIC;
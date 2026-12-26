BEGIN;

-- Add a distinct, map-only confidence state. Do not modify existing locations.
ALTER TABLE business.enterprise_locations
    DROP CONSTRAINT enterprise_locations_location_accuracy_check;
ALTER TABLE business.enterprise_locations
    ADD CONSTRAINT enterprise_locations_location_accuracy_check
    CHECK (
        location_accuracy IN (
            'company_match_candidate', 'address_match_candidate', 'street_approximate',
            'industrial_park_approximate', 'verified_exact', 'mvp_unverified_candidate'
        ) AND (location_accuracy <> 'mvp_unverified_candidate' OR verification_status <> 'verified')
    );

-- Keep supporting-industry membership counts but do not infer the ward from an MVP point.
CREATE OR REPLACE VIEW mcp_public.enterprise_directory AS
SELECT
    s.industry_code,
    s.industry_name,
    NULLIF(btrim(s.industry_group), '') AS industry_group,
    ward.code AS ward_code,
    ward.name AS ward_name
FROM business.enterprises AS e
JOIN business.enterprise_sources AS s ON s.enterprise_id=e.id AND s.source='danang_supporting_industries'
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
      AND lower(regexp_replace(btrim(l.address),'[[:space:]]+',' ','g')) = lower(regexp_replace(btrim(s.office_address),'[[:space:]]+',' ','g'))
      AND l.verification_status IN ('unverified', 'verified')
      AND l.location_accuracy <> 'mvp_unverified_candidate'
) AS ward ON true
;

COMMIT;

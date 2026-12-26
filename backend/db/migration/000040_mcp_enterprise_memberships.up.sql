BEGIN;
CREATE VIEW mcp_public.enterprise_catalogs AS
SELECT source,label FROM business.enterprise_catalogs;

CREATE VIEW mcp_public.enterprise_wards AS
SELECT a.id AS ward_id,a.boundary_set_id,a.code AS ward_code,
    coalesce(a.source_properties->>'fullName',a.name) AS ward_name,
    a.admin_type AS ward_type
FROM gis.admin_areas a
JOIN gis.boundary_sets b ON b.id=a.boundary_set_id AND b.code='vn_admin_2025_34'
JOIN gis.admin_areas city ON city.id=a.parent_id AND city.boundary_set_id=b.id
    AND city.admin_level=1 AND city.code='48'
WHERE a.admin_level=3;

CREATE VIEW mcp_public.enterprise_memberships AS
SELECT e.id AS enterprise_id,s.source,(s.source=e.source) AS is_primary,
    s.import_snapshot_at AS snapshot_at,s.industry_code,s.industry_name,
    nullif(btrim(s.industry_group),'') AS industry_group,
    loc.ward_code,loc.ward_name,loc.ward_type,
    coalesce(loc.is_reference,false) AS is_reference
FROM business.enterprise_sources s JOIN business.enterprises e ON e.id=s.enterprise_id
LEFT JOIN LATERAL (
    SELECT w.ward_code,w.ward_name,w.ward_type,
        (l.verification_status<>'verified' OR l.location_accuracy<>'verified_exact') AS is_reference
    FROM business.enterprise_locations l
    JOIN mcp_public.enterprise_wards w ON w.ward_id=l.admin_area_id AND w.boundary_set_id=l.boundary_set_id
    WHERE l.enterprise_id=e.id AND l.location_key='office'
      AND lower(regexp_replace(btrim(l.address),'[[:space:]]+',' ','g')) =
          lower(regexp_replace(btrim(s.office_address),'[[:space:]]+',' ','g'))
      AND l.verification_status IN ('unverified','verified')
) loc ON true;

REVOKE ALL ON mcp_public.enterprise_catalogs,mcp_public.enterprise_wards,mcp_public.enterprise_memberships FROM PUBLIC;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname='mcp_reader') THEN
        GRANT USAGE ON SCHEMA mcp_public TO mcp_reader;
        GRANT SELECT ON mcp_public.enterprise_catalogs,mcp_public.enterprise_wards,mcp_public.enterprise_memberships TO mcp_reader;
    END IF;
END
$$;
COMMIT;

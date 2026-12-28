#!/bin/sh
set -eu

log() { printf '%s\n' "[db-grant-mcp] $*"; }
fail() { printf '%s\n' "[db-grant-mcp] ERROR: $*" >&2; exit 1; }

if [ -z "${MCP_READER_PASSWORD:-}" ]; then
    if [ -n "${MCP_DATASET_DATABASE_URL:-}" ]; then
        fail "Thiếu MCP_READER_PASSWORD cho MCP dataset."
    fi
    log "MCP dataset chưa cấu hình, bỏ qua cấp quyền."
    exit 0
fi

# Explicit allowlist: new views require review and a change here, never
# GRANT SELECT ON ALL TABLES or ALTER DEFAULT PRIVILEGES.
psql --no-psqlrc --quiet --set=ON_ERROR_STOP=1 --set=ECHO=none --set=VERBOSITY=terse <<'SQL'
BEGIN;
DO $check$
DECLARE
    r pg_roles%ROWTYPE;
    view_name text;
    violation text;
    allowed_views text[] := ARRAY[
        'enterprise_directory', 'ward_indicators',
        'planning_layers', 'planning_coverage', 'planning_projects',
        'enterprise_catalogs', 'enterprise_wards', 'enterprise_memberships'
    ];
BEGIN
    SELECT * INTO r FROM pg_roles WHERE rolname='mcp_reader';
    IF NOT FOUND OR NOT r.rolcanlogin OR r.rolsuper OR r.rolcreatedb OR r.rolcreaterole
       OR r.rolreplication OR r.rolbypassrls
       OR EXISTS (SELECT 1 FROM pg_auth_members WHERE member=r.oid)
       OR EXISTS (SELECT 1 FROM pg_shdepend
                  WHERE refclassid='pg_authid'::regclass AND refobjid=r.oid AND deptype='o') THEN
        RAISE EXCEPTION 'Missing or unsafe mcp_reader role';
    END IF;

    FOREACH view_name IN ARRAY allowed_views LOOP
        IF NOT EXISTS (SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
                       WHERE n.nspname='mcp_public' AND c.relname=view_name AND c.relkind='v') THEN
            RAISE EXCEPTION 'Missing approved mcp_public view: %', view_name;
        END IF;
    END LOOP;

    IF has_database_privilege(r.oid,current_database(),'CREATE')
       OR EXISTS (SELECT 1 FROM pg_namespace n
                  WHERE n.nspname NOT LIKE 'pg\_%' ESCAPE '\' AND n.nspname<>'information_schema'
                    AND has_schema_privilege(r.oid,n.oid,'CREATE'))
       OR EXISTS (SELECT 1 FROM pg_default_acl d CROSS JOIN LATERAL aclexplode(d.defaclacl) a
                  WHERE a.grantee=r.oid)
       OR EXISTS (SELECT 1 FROM pg_namespace n
                  WHERE n.nspname NOT LIKE 'pg\_%' ESCAPE '\' AND n.nspname<>'information_schema'
                    AND has_schema_privilege(r.oid,n.oid,'USAGE WITH GRANT OPTION')) THEN
        RAISE EXCEPTION 'mcp_reader has unsafe CREATE, default ACL or schema grant-option privileges';
    END IF;

    -- Match only the known read-only PUBLIC grants installed by PostGIS.
    -- A look-alike object, direct grant, non-default write/sequence access,
    -- or newly accessible TIGER schema must still fail the role check.
    WITH expected_public_reads(schema_name, relation_name, relation_kind, extension_name, hidden_schema) AS (
        VALUES
            ('public', 'geography_columns', 'v', 'postgis', false),
            ('public', 'geometry_columns', 'v', 'postgis', false),
            ('public', 'spatial_ref_sys', 'r', 'postgis', false),
            ('topology', 'layer', 'r', 'postgis_topology', false),
            ('topology', 'topology', 'r', 'postgis_topology', false),
            ('topology', 'topology_id_seq', 'S', 'postgis_topology', false),
            ('tiger', 'geocode_settings', 'r', 'postgis_tiger_geocoder', true),
            ('tiger', 'geocode_settings_default', 'r', 'postgis_tiger_geocoder', true),
            ('tiger', 'loader_lookuptables', 'r', 'postgis_tiger_geocoder', true),
            ('tiger', 'loader_platform', 'r', 'postgis_tiger_geocoder', true),
            ('tiger', 'loader_variables', 'r', 'postgis_tiger_geocoder', true),
            ('tiger', 'pagc_gaz', 'r', 'postgis_tiger_geocoder', true),
            ('tiger', 'pagc_lex', 'r', 'postgis_tiger_geocoder', true),
            ('tiger', 'pagc_rules', 'r', 'postgis_tiger_geocoder', true)
    ), relation_scope AS (
        SELECT c.oid, c.relkind, c.relname, c.relacl, n.nspname, n.oid AS schema_oid
        FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
        WHERE n.nspname NOT LIKE 'pg\_%' ESCAPE '\'
          AND n.nspname<>'information_schema'
          AND c.relkind IN ('r','p','v','m','f','S')
    ), extension_public_reads AS (
        SELECT c.oid
        FROM relation_scope c
        JOIN expected_public_reads e ON e.schema_name=c.nspname
          AND e.relation_name=c.relname AND e.relation_kind=c.relkind::text
        WHERE (NOT e.hidden_schema OR NOT has_schema_privilege(r.oid,c.schema_oid,'USAGE'))
          AND EXISTS (
              SELECT 1 FROM pg_depend dep JOIN pg_extension ext ON ext.oid=dep.refobjid
              WHERE dep.classid='pg_class'::regclass AND dep.objid=c.oid
                AND dep.objsubid=0 AND dep.refclassid='pg_extension'::regclass
                AND dep.deptype='e' AND ext.extname=e.extension_name
          )
          AND EXISTS (SELECT 1 FROM aclexplode(c.relacl) a
                      WHERE a.grantee=0 AND a.privilege_type='SELECT' AND NOT a.is_grantable)
          AND NOT EXISTS (SELECT 1 FROM aclexplode(c.relacl) a WHERE a.grantee=r.oid)
          AND NOT EXISTS (
              SELECT 1 FROM pg_attribute att CROSS JOIN LATERAL aclexplode(att.attacl) a
              WHERE att.attrelid=c.oid AND att.attnum>0 AND a.grantee=r.oid
          )
    ), unsafe_relations AS (
        SELECT c.nspname, c.relname, CASE
            WHEN has_table_privilege(r.oid,c.oid,'INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
              OR has_any_column_privilege(r.oid,c.oid,'INSERT,UPDATE,REFERENCES')
                THEN 'write/references/trigger'
            WHEN has_table_privilege(r.oid,c.oid,'SELECT WITH GRANT OPTION')
              OR has_any_column_privilege(r.oid,c.oid,'SELECT WITH GRANT OPTION')
                THEN 'SELECT WITH GRANT OPTION'
            WHEN (has_table_privilege(r.oid,c.oid,'SELECT') OR has_any_column_privilege(r.oid,c.oid,'SELECT'))
              AND NOT (c.nspname='mcp_public' AND c.relkind='v' AND c.relname=ANY(allowed_views))
              AND NOT EXISTS (SELECT 1 FROM extension_public_reads e WHERE e.oid=c.oid)
                THEN 'unexpected SELECT'
            ELSE NULL END AS privilege
        FROM relation_scope c WHERE c.relkind IN ('r','p','v','m','f')
    ), unsafe_sequences AS (
        SELECT c.nspname, c.relname, CASE
            WHEN has_sequence_privilege(r.oid,c.oid,'USAGE,UPDATE')
                THEN 'sequence USAGE/UPDATE'
            WHEN has_sequence_privilege(r.oid,c.oid,'SELECT WITH GRANT OPTION')
                THEN 'sequence SELECT WITH GRANT OPTION'
            WHEN has_sequence_privilege(r.oid,c.oid,'SELECT')
              AND NOT EXISTS (SELECT 1 FROM extension_public_reads e WHERE e.oid=c.oid)
                THEN 'unexpected sequence SELECT'
            ELSE NULL END AS privilege
        FROM relation_scope c WHERE c.relkind='S'
    )
    SELECT format('%I.%I (%s)', v.nspname, v.relname, v.privilege)
    INTO violation
    FROM (
        SELECT * FROM unsafe_relations UNION ALL SELECT * FROM unsafe_sequences
    ) v
    WHERE v.privilege IS NOT NULL
    ORDER BY v.nspname, v.relname
    LIMIT 1;

    IF violation IS NOT NULL THEN
        RAISE EXCEPTION 'mcp_reader has unexpected relation or sequence rights: %; review grants manually', violation;
    END IF;
END
$check$;

GRANT USAGE ON SCHEMA mcp_public TO mcp_reader;
GRANT SELECT ON
    mcp_public.enterprise_directory, mcp_public.ward_indicators,
    mcp_public.planning_layers, mcp_public.planning_coverage, mcp_public.planning_projects,
    mcp_public.enterprise_catalogs, mcp_public.enterprise_wards, mcp_public.enterprise_memberships
TO mcp_reader;
COMMIT;
SQL

# Verify that the explicitly provided password authenticates against this DB;
# backend additionally validates that its configured dataset DSN uses mcp_reader.
if ! PGUSER=mcp_reader PGPASSWORD="$MCP_READER_PASSWORD" psql --no-psqlrc --quiet --set=ON_ERROR_STOP=1 \
    --command='SELECT 1 FROM mcp_public.enterprise_directory LIMIT 1;' >/dev/null 2>&1; then
    fail "Không đăng nhập/đọc view bằng mcp_reader. Kiểm tra MCP_READER_PASSWORD và quyền CONNECT; không tự reset mật khẩu."
fi
log "Đã cấp USAGE và SELECT trên 8 view duyệt sẵn."

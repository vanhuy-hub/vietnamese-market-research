#!/bin/sh
set -eu

log() { printf '%s\n' "[db-init-roles] $*"; }
fail() { printf '%s\n' "[db-init-roles] ERROR: $*" >&2; exit 1; }

if [ -z "${MCP_READER_PASSWORD:-}" ]; then
    if [ -n "${MCP_DATASET_DATABASE_URL:-}" ]; then
        fail "MCP_DATASET_DATABASE_URL đã cấu hình nhưng thiếu MCP_READER_PASSWORD."
    fi
    log "MCP dataset chưa cấu hình, bỏ qua provisioning role."
    exit 0
fi

# psql reads the password from the environment, not a command-line argument.
# Existing roles are never silently reset or upgraded.
psql --no-psqlrc --quiet --set=ON_ERROR_STOP=1 --set=ECHO=none --set=VERBOSITY=terse <<'SQL'
BEGIN;
DO $check$
DECLARE r pg_roles%ROWTYPE;
BEGIN
    SELECT * INTO r FROM pg_roles WHERE rolname='mcp_reader';
    IF FOUND THEN
        IF NOT r.rolcanlogin OR r.rolsuper OR r.rolcreatedb OR r.rolcreaterole
           OR r.rolreplication OR r.rolbypassrls
           OR EXISTS (SELECT 1 FROM pg_auth_members WHERE member=r.oid)
           OR EXISTS (SELECT 1 FROM pg_shdepend
                      WHERE refclassid='pg_authid'::regclass AND refobjid=r.oid AND deptype='o') THEN
            RAISE EXCEPTION 'Existing mcp_reader role is unsafe; review manually';
        END IF;
    END IF;
END
$check$;
\getenv reader_password MCP_READER_PASSWORD
SELECT format('CREATE ROLE mcp_reader LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS PASSWORD %L', :'reader_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='mcp_reader') \gexec
\unset reader_password
COMMIT;
SQL

log "Role mcp_reader sẵn sàng; mật khẩu hiện hữu không bị ghi đè."

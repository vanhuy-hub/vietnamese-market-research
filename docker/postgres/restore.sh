#!/bin/sh

set -eu

DUMP_PATH="${DUMP_PATH:-/backups/postgres-backup.dump}"
SKIP_DB_RESTORE="${SKIP_DB_RESTORE:-false}"
EXPECTED_SHA256="${POSTGRES_DUMP_SHA256:-}"

log() {
    printf '%s\n' "[db-restore] $*"
}

fail() {
    printf '%s\n' "[db-restore] ERROR: $*" >&2
    exit 1
}

if [ "$SKIP_DB_RESTORE" = "true" ]; then
    log "SKIP_DB_RESTORE=true, bỏ qua restore database."
    exit 0
fi

if [ ! -f "$DUMP_PATH" ]; then
    fail "Không tìm thấy dump tại $DUMP_PATH."
fi

if [ ! -s "$DUMP_PATH" ]; then
    fail "Dump $DUMP_PATH đang rỗng."
fi

ACTUAL_SHA256="$(sha256sum "$DUMP_PATH" | awk '{print $1}')"

if [ -n "$EXPECTED_SHA256" ]; then
    NORMALIZED_EXPECTED_SHA256="$(
        printf '%s' "$EXPECTED_SHA256" | tr '[:upper:]' '[:lower:]'
    )"

    if [ "$ACTUAL_SHA256" != "$NORMALIZED_EXPECTED_SHA256" ]; then
        fail "Checksum dump không đúng. Mong đợi $NORMALIZED_EXPECTED_SHA256, thực tế $ACTUAL_SHA256."
    fi
fi

MAGIC="$(
    od -An -tx1 -N5 "$DUMP_PATH" |
        tr -d '[:space:]'
)"

case "$MAGIC" in
    5047444d50)
        log "Đã nhận diện PostgreSQL custom dump PGDMP."
        ;;
    fffe*)
        fail "Dump bị chuyển thành UTF-16LE. Hãy export lại bằng pg_dump -Fc -f rồi docker compose cp; không dùng PowerShell redirect >."
        ;;
    efbbbf*)
        fail "Dump có UTF-8 BOM và không phải custom archive hợp lệ."
        ;;
    *)
        fail "Dump không phải PostgreSQL custom archive. Magic bytes: $MAGIC."
        ;;
esac

log "Đang chờ PostgreSQL TCP sẵn sàng..."

ATTEMPT=1
MAX_ATTEMPTS=30

until pg_isready \
    -h "$PGHOST" \
    -p "$PGPORT" \
    -U "$PGUSER" \
    -d "$PGDATABASE" >/dev/null 2>&1
do
    if [ "$ATTEMPT" -ge "$MAX_ATTEMPTS" ]; then
        fail "PostgreSQL chưa sẵn sàng sau $MAX_ATTEMPTS lần kiểm tra."
    fi

    log "PostgreSQL chưa sẵn sàng, thử lại $ATTEMPT/$MAX_ATTEMPTS..."
    ATTEMPT=$((ATTEMPT + 1))
    sleep 2
done

MARKER_EXISTS="$(
    psql \
        --no-psqlrc \
        --tuples-only \
        --no-align \
        --command="SELECT to_regclass('docker_meta.bootstrap_state') IS NOT NULL;"
)"



log "PostgreSQL TCP đã sẵn sàng."

if [ "$MARKER_EXISTS" = "t" ]; then
    RESTORED_SHA256="$(
        psql \
            --no-psqlrc \
            --tuples-only \
            --no-align \
            --command="
                SELECT dump_sha256
                FROM docker_meta.bootstrap_state
                ORDER BY completed_at DESC
                LIMIT 1;
            "
    )"

    if [ "$RESTORED_SHA256" = "$ACTUAL_SHA256" ]; then
        log "Dump này đã được restore trước đó. Bỏ qua."
        exit 0
    fi

    fail "Database đang chứa dump khác. Muốn dùng dump mới, hãy xóa volume postgres_data rồi chạy lại."
fi

USER_TABLE_COUNT="$(
    psql \
        --no-psqlrc \
        --tuples-only \
        --no-align \
        --command="
            SELECT count(*)
            FROM pg_catalog.pg_class AS c
            JOIN pg_catalog.pg_namespace AS n
              ON n.oid = c.relnamespace
            WHERE c.relkind IN ('r', 'p')
              AND n.nspname NOT IN (
                  'pg_catalog',
                  'information_schema',
                  'docker_meta',
                  'topology',
                  'tiger',
                  'tiger_data'
              )
              AND n.nspname NOT LIKE 'pg_toast%'
              AND NOT (
                  n.nspname = 'public'
                  AND c.relname = 'spatial_ref_sys'
              );
        "
)"

if [ "$USER_TABLE_COUNT" -ne 0 ]; then
    fail "Database không rỗng nhưng chưa có restore marker. Để bảo vệ dữ liệu, script không tự ghi đè. Đặt SKIP_DB_RESTORE=true hoặc reset volume."
fi
log "Xóa các extension PostGIS được image tự khởi tạo trước khi restore..."

psql \
    --no-psqlrc \
    --set=ON_ERROR_STOP=1 \
    <<'SQL'
DROP EXTENSION IF EXISTS postgis_tiger_geocoder CASCADE;
DROP EXTENSION IF EXISTS postgis_topology CASCADE;
DROP EXTENSION IF EXISTS postgis CASCADE;
DROP EXTENSION IF EXISTS fuzzystrmatch CASCADE;

DROP SCHEMA IF EXISTS tiger CASCADE;
DROP SCHEMA IF EXISTS topology CASCADE;

DROP TABLE IF EXISTS public.spatial_ref_sys CASCADE;
SQL


log "Bắt đầu restore $(basename "$DUMP_PATH")..."

pg_restore \
    --exit-on-error \
    --no-owner \
    --no-privileges \
    --username="$PGUSER" \
    --dbname="$PGDATABASE" \
    "$DUMP_PATH"

log "Restore thành công. Đang ghi trạng thái bootstrap..."

psql \
    --no-psqlrc \
    --set=ON_ERROR_STOP=1 \
    --set=dump_sha256="$ACTUAL_SHA256" \
    --set=dump_file="$(basename "$DUMP_PATH")" \
    <<'SQL'
CREATE SCHEMA IF NOT EXISTS docker_meta;

CREATE TABLE IF NOT EXISTS docker_meta.bootstrap_state (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    dump_sha256 text NOT NULL,
    dump_file text NOT NULL,
    completed_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO docker_meta.bootstrap_state (
    dump_sha256,
    dump_file
)
VALUES (
    :'dump_sha256',
    :'dump_file'
);
SQL

log "Hoàn tất bootstrap database."
FROM postgis/postgis:16-3.5

RUN set -eux; \
    echo "deb [signed-by=/usr/local/share/keyrings/postgres.gpg.asc] https://apt-archive.postgresql.org/pub/repos/apt bullseye-pgdg main" \
    > /etc/apt/sources.list.d/pgdg.list; \
    apt-get update; \
    apt-cache policy postgresql-16-pgvector; \
    apt-get install -y --no-install-recommends \
    postgresql-16-pgvector; \
    rm -rf /var/lib/apt/lists/*
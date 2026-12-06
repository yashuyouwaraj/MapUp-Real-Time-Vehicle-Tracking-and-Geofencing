set -eu

: "${POSTGRES_APP_PASSWORD:?POSTGRES_APP_PASSWORD is required}"

printf '%s\n%s\n%s\n%s\n' \
    '\password mapup_app' \
    "$POSTGRES_APP_PASSWORD" \
    "$POSTGRES_APP_PASSWORD" \
    'ALTER ROLE mapup_app LOGIN;' |
    psql -X -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB"

psql -X -v ON_ERROR_STOP=1 \
    --username "$POSTGRES_USER" \
    --dbname "$POSTGRES_DB" \
    -c 'GRANT CREATE ON SCHEMA public TO mapup_app'

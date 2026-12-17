#!/bin/sh
set +x
set -eu
cd "$(dirname "$0")/.."

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

mode=${1:-}
case "$mode" in
    up|import|api|test|stop) shift ;;
    *) fail "Usage: sh scripts/postgres.sh {up|import|api|test|stop}" ;;
esac
if [ "$mode" != api ] && [ "$#" -ne 0 ]; then
    fail "Only api accepts additional arguments"
fi

unset POSTGRES_PASSWORD READER_PASSWORD WRITER_PASSWORD OBSERVATORY_PORT
unset OBSERVATORY_HISTORY_URL OBSERVATORY_IMPORT_URL OBSERVATORY_TEST_READER_URL OBSERVATORY_TEST_WRITER_URL
project=portfolio-history
file=.env.postgres
OBSERVATORY_PORT=5433
if [ "$mode" = test ]; then
    project=portfolio-history-test
    file=.env.postgres-test
    OBSERVATORY_PORT=5434
fi

if [ ! -e "$file" ] && [ ! -L "$file" ]; then
    case "$mode" in
        up|test)
            admin=$(openssl rand -hex 24)
            reader=$(openssl rand -hex 24)
            writer=$(openssl rand -hex 24)
            (umask 077; set -C; printf 'POSTGRES_PASSWORD=%s\nREADER_PASSWORD=%s\nWRITER_PASSWORD=%s\n' \
                "$admin" "$reader" "$writer" > "$file")
            unset admin reader writer
            ;;
        *) fail "Local credentials missing; run sh scripts/postgres.sh up first" ;;
    esac
fi

[ -f "$file" ] && [ ! -L "$file" ] || fail "Invalid local credentials file"
while IFS='=' read -r key value || [ -n "${key:-}" ]; do
    case "$value" in
        *[!0123456789abcdef]*) fail "Invalid local credentials file" ;;
    esac
    [ "${#value}" -eq 48 ] || fail "Invalid local credentials file"
    case "$key" in
        POSTGRES_PASSWORD) [ -z "${POSTGRES_PASSWORD:-}" ] || fail "Duplicate local credential"; POSTGRES_PASSWORD=$value ;;
        READER_PASSWORD) [ -z "${READER_PASSWORD:-}" ] || fail "Duplicate local credential"; READER_PASSWORD=$value ;;
        WRITER_PASSWORD) [ -z "${WRITER_PASSWORD:-}" ] || fail "Duplicate local credential"; WRITER_PASSWORD=$value ;;
        *) fail "Invalid local credentials file" ;;
    esac
done < "$file"
[ -n "${POSTGRES_PASSWORD:-}" ] && [ -n "${READER_PASSWORD:-}" ] && [ -n "${WRITER_PASSWORD:-}" ] ||
    fail "Incomplete local credentials file"

compose() (
    export POSTGRES_PASSWORD OBSERVATORY_PORT
    docker compose -p "$project" --env-file "$file" "$@"
)

start_db() {
    compose up -d --wait --wait-timeout 90 db
    for migration in db/migrations/*.sql; do
        compose exec -T db psql -X -v ON_ERROR_STOP=1 -1 -U postgres -d observatory < "$migration"
    done
    (
        export READER_PASSWORD WRITER_PASSWORD
        compose exec -T -e READER_PASSWORD -e WRITER_PASSWORD db \
            psql -X -v ON_ERROR_STOP=1 -1 -U postgres -d observatory < db/local-roles.sql
    ) >/dev/null 2>&1 || fail "Local role setup failed"
}

reader_url="postgres://observatory_reader:${READER_PASSWORD}@127.0.0.1:${OBSERVATORY_PORT}/observatory?sslmode=disable"
writer_url="postgres://observatory_writer:${WRITER_PASSWORD}@127.0.0.1:${OBSERVATORY_PORT}/observatory?sslmode=disable"

case "$mode" in
    up) start_db ;;
    import)
        revision=$(git rev-parse --verify 'HEAD^{commit}')
        git show "$revision:generated/observatory.json" |
            OBSERVATORY_IMPORT_URL="$writer_url" go -C go run ./cmd/import-history -revision "$revision"
        ;;
    api) OBSERVATORY_HISTORY_URL="$reader_url" exec go -C go run ./cmd/api "$@" ;;
    test)
        trap 'compose stop db' 0
        trap 'exit 1' HUP INT TERM
        start_db
        OBSERVATORY_TEST_READER_URL="$reader_url" OBSERVATORY_TEST_WRITER_URL="$writer_url" \
            go -C go test -count=1 ./internal/history
        ;;
    stop) compose stop db ;;
esac

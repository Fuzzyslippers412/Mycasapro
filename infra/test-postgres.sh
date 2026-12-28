#!/bin/sh
# Runs the Go tests against a throwaway Postgres server, then removes it.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
PG_BIN="${PG_BIN:-}"
if [ -z "$PG_BIN" ]; then
  if command -v initdb >/dev/null 2>&1; then PG_BIN=$(dirname "$(command -v initdb)")
  elif [ -x /opt/homebrew/opt/postgresql@16/bin/initdb ]; then PG_BIN=/opt/homebrew/opt/postgresql@16/bin
  else echo "initdb not found. Install postgresql@16 or set PG_BIN." >&2; exit 1; fi
fi
# Unix socket paths are length-limited, so keep this directory short.
WORK=$(mktemp -d /tmp/mcp-pg.XXXXXX)
cleanup() { "$PG_BIN/pg_ctl" -D "$WORK/data" -m immediate stop >/dev/null 2>&1 || true; rm -rf "$WORK"; }
trap cleanup EXIT
trap 'exit 130' INT TERM
"$PG_BIN/initdb" -D "$WORK/data" -U tester -A trust --no-sync -E UTF8 --locale=C >"$WORK/init.log"
PORT="${MYCASAPRO_TEST_PG_PORT:-$((20000 + $$ % 20000))}"
"$PG_BIN/pg_ctl" -D "$WORK/data" -w -l "$WORK/server.log" -o "-p $PORT -k $WORK -c listen_addresses=127.0.0.1 -c fsync=off -c max_connections=300" start >/dev/null || { cat "$WORK/server.log" >&2; exit 1; }
"$PG_BIN/createdb" -h 127.0.0.1 -p "$PORT" -U tester mycasapro_test
export MYCASAPRO_TEST_DATABASE_URL="postgres://tester@127.0.0.1:$PORT/mycasapro_test?sslmode=disable"
cd "$ROOT/app"
if [ "$#" -eq 0 ]; then set -- -count=1 ./...; fi
go test "$@"

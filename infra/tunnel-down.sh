#!/usr/bin/env sh
set -eu

ROOT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
STATE_DIR=${MYCASAPRO_TUNNEL_STATE_DIR:-$ROOT_DIR/.local-run}
STATE_FILE="$STATE_DIR/tunnel.env"
DEFAULT_COMPOSE_FILE="$ROOT_DIR/infra/docker-compose.local-build.yml"

COMPOSE_FILE="$DEFAULT_COMPOSE_FILE"
PORT=${MYCASAPRO_PORT:-3210}
TUNNEL_PID=""

if [ -f "$STATE_FILE" ]; then
  COMPOSE_FILE=$(awk -F= '$1=="MYCASAPRO_TUNNEL_COMPOSE_FILE" {print $2}' "$STATE_FILE" | tail -n 1)
  if [ -z "$COMPOSE_FILE" ]; then
    COMPOSE_FILE="$DEFAULT_COMPOSE_FILE"
  fi
  loaded_port=$(awk -F= '$1=="MYCASAPRO_PORT" {print $2}' "$STATE_FILE" | tail -n 1)
  if [ -n "$loaded_port" ]; then
    PORT="$loaded_port"
  fi
  TUNNEL_PID=$(awk -F= '$1=="MYCASAPRO_TUNNEL_PID" {print $2}' "$STATE_FILE" | tail -n 1)
fi

stop_tunnel_process() {
  if [ -n "$TUNNEL_PID" ] && kill -0 "$TUNNEL_PID" >/dev/null 2>&1; then
    kill "$TUNNEL_PID" >/dev/null 2>&1 || true
    tries=0
    while [ "$tries" -lt 10 ] && kill -0 "$TUNNEL_PID" >/dev/null 2>&1; do
      sleep 1
      tries=$((tries + 1))
    done
    if kill -0 "$TUNNEL_PID" >/dev/null 2>&1; then
      kill -9 "$TUNNEL_PID" >/dev/null 2>&1 || true
    fi
  fi
  rm -f "$STATE_FILE"
}

cleanup() {
  exit_code=$?
  trap - EXIT HUP INT TERM
  stop_tunnel_process
  exit "$exit_code"
}
trap 'exit 130' HUP INT TERM
trap cleanup EXIT

if [ -f "$COMPOSE_FILE" ] && command -v docker >/dev/null 2>&1; then
  MYCASAPRO_PORT="$PORT" docker compose -f "$COMPOSE_FILE" down >/dev/null 2>&1 || true
fi

stop_tunnel_process
TUNNEL_PID=""

echo "MyCasaPro tunnel and local stack stopped."

#!/usr/bin/env sh
set -eu

ROOT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
PORT=${MYCASAPRO_PORT:-3210}
COMPOSE_FILE=${MYCASAPRO_TUNNEL_COMPOSE_FILE:-$ROOT_DIR/infra/docker-compose.local-build.yml}
STATE_DIR=${MYCASAPRO_TUNNEL_STATE_DIR:-$ROOT_DIR/.local-run}
STATE_FILE="$STATE_DIR/tunnel.env"
LOG_FILE=${MYCASAPRO_TUNNEL_LOG:-$STATE_DIR/cloudflared.log}

case "$PORT" in
  ''|*[!0-9]*)
    echo "invalid port: $PORT" >&2
    exit 1
    ;;
esac
if [ "$PORT" -lt 1 ] || [ "$PORT" -gt 65535 ]; then
  echo "port out of range (1-65535): $PORT" >&2
  exit 1
fi

if [ ! -f "$COMPOSE_FILE" ]; then
  echo "compose file not found: $COMPOSE_FILE" >&2
  exit 1
fi

port_is_busy() {
  target_port="$1"
  if command -v lsof >/dev/null 2>&1; then
    if lsof -nP -iTCP:"$target_port" -sTCP:LISTEN >/dev/null 2>&1; then
      return 0
    fi
  fi
  if command -v ss >/dev/null 2>&1; then
    if ss -H -ltn "sport = :$target_port" 2>/dev/null | grep -q .; then
      return 0
    fi
  fi
  if command -v nc >/dev/null 2>&1; then
    if nc -z 127.0.0.1 "$target_port" >/dev/null 2>&1; then
      return 0
    fi
  fi
  if command -v python3 >/dev/null 2>&1; then
    if python3 - "$target_port" <<'PY' >/dev/null 2>&1
import socket, sys
port = int(sys.argv[1])
for family, host in ((socket.AF_INET, "127.0.0.1"), (socket.AF_INET6, "::1")):
    try:
        sock = socket.socket(family, socket.SOCK_STREAM)
        sock.settimeout(0.25)
        try:
            if sock.connect_ex((host, port)) == 0:
                sys.exit(0)
        finally:
            sock.close()
    except OSError:
        pass
sys.exit(1)
PY
    then
      return 0
    fi
  fi
  return 1
}

if port_is_busy "$PORT"; then
  cat >&2 <<EOF
port ${PORT} is already in use.
Stop the process listening on port ${PORT} (or run ./infra/tunnel-down.sh), or choose another port with MYCASAPRO_PORT.
EOF
  exit 1
fi

if ! command -v cloudflared >/dev/null 2>&1; then
  cat >&2 <<'EOF'
cloudflared is required for public tunnel mode.
Install it first:
  macOS:  brew install cloudflare/cloudflare/cloudflared
  Linux:  https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/downloads/
Then run this script again.
EOF
  exit 1
fi

mkdir -p "$STATE_DIR"

TUNNEL_PID=""
COMPOSE_STARTED=0
TUNNEL_READY=0

cleanup() {
  exit_code=$?
  trap - EXIT HUP INT TERM
  if [ "$TUNNEL_READY" -ne 1 ]; then
    if [ -n "$TUNNEL_PID" ] && kill -0 "$TUNNEL_PID" >/dev/null 2>&1; then
      kill "$TUNNEL_PID" >/dev/null 2>&1 || true
      wait "$TUNNEL_PID" 2>/dev/null || true
    fi
    if [ "$COMPOSE_STARTED" -eq 1 ]; then
      MYCASAPRO_PORT="$PORT" docker compose -f "$COMPOSE_FILE" down >/dev/null 2>&1 || true
    fi
    rm -f "$STATE_FILE"
  fi
  exit "$exit_code"
}
trap 'exit 130' HUP INT TERM
trap cleanup EXIT

existing_pid=""
if [ -f "$STATE_FILE" ]; then
  existing_pid=$(awk -F= '$1=="MYCASAPRO_TUNNEL_PID" {print $2}' "$STATE_FILE" | tail -n 1)
fi
if [ -n "$existing_pid" ] && kill -0 "$existing_pid" >/dev/null 2>&1; then
  kill "$existing_pid" >/dev/null 2>&1 || true
  sleep 1
fi

cloudflared tunnel --url "http://127.0.0.1:${PORT}" --protocol http2 --no-autoupdate >"$LOG_FILE" 2>&1 &
TUNNEL_PID=$!

PUBLIC_URL=""
attempt=0
while [ "$attempt" -lt 90 ]; do
  if [ -f "$LOG_FILE" ]; then
    PUBLIC_URL=$(grep -Eo 'https://[-a-z0-9]+\.trycloudflare\.com' "$LOG_FILE" | head -n 1 || true)
    if [ -n "$PUBLIC_URL" ]; then
      break
    fi
  fi

  if ! kill -0 "$TUNNEL_PID" >/dev/null 2>&1; then
    echo "cloudflared exited before issuing a URL. Check $LOG_FILE" >&2
    exit 1
  fi

  attempt=$((attempt + 1))
  sleep 1
done

if [ -z "$PUBLIC_URL" ]; then
  echo "timed out waiting for tunnel URL. Check $LOG_FILE" >&2
  exit 1
fi

ALLOWED_ORIGINS="${PUBLIC_URL},http://127.0.0.1:${PORT},http://localhost:${PORT}"

COMPOSE_STARTED=1
MYCASAPRO_PORT="$PORT" \
MYCASAPRO_PUBLIC_URL="$PUBLIC_URL" \
MYCASAPRO_WEB_URL="$PUBLIC_URL" \
MYCASAPRO_ALLOWED_ORIGINS="$ALLOWED_ORIGINS" \
docker compose -f "$COMPOSE_FILE" up --build -d

health_ok=0
check=0
while [ "$check" -lt 60 ]; do
  if curl -fsS "http://127.0.0.1:${PORT}/healthz" >/dev/null 2>&1; then
    health_ok=1
    break
  fi
  check=$((check + 1))
  sleep 1
done

if [ "$health_ok" -ne 1 ]; then
  echo "stack did not become healthy on local port ${PORT}" >&2
  exit 1
fi

public_health_ok=0
probe=0
while [ "$probe" -lt 30 ]; do
  if curl -fsS "${PUBLIC_URL}/healthz" >/dev/null 2>&1; then
    public_health_ok=1
    break
  fi
  probe=$((probe + 1))
  sleep 1
done

if [ "$public_health_ok" -ne 1 ]; then
  echo "warning: public tunnel is not yet passing /healthz. Check tunnel logs: $LOG_FILE" >&2
fi

cat > "$STATE_FILE" <<EOF
MYCASAPRO_PORT=$PORT
MYCASAPRO_PUBLIC_URL=$PUBLIC_URL
MYCASAPRO_WEB_URL=$PUBLIC_URL
MYCASAPRO_ALLOWED_ORIGINS=$ALLOWED_ORIGINS
MYCASAPRO_TUNNEL_PID=$TUNNEL_PID
MYCASAPRO_TUNNEL_LOG=$LOG_FILE
MYCASAPRO_TUNNEL_COMPOSE_FILE=$COMPOSE_FILE
EOF
chmod 600 "$STATE_FILE"
TUNNEL_READY=1

cat <<EOF
MyCasaPro public tunnel is live.
Local app:   http://127.0.0.1:${PORT}
Public URL:  ${PUBLIC_URL}
Tunnel logs: $LOG_FILE

Invite links now use: ${PUBLIC_URL}
To stop: ./infra/tunnel-down.sh
EOF

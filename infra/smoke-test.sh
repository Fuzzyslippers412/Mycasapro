#!/bin/sh
set -eu

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
MYCASAPRO_SMOKE_BUILD="${MYCASAPRO_SMOKE_BUILD:-0}"
if [ "$MYCASAPRO_SMOKE_BUILD" = "1" ]; then
  COMPOSE_FILE="$ROOT/infra/docker-compose.local-build.yml"
else
  COMPOSE_FILE="$ROOT/infra/docker-compose.local.yml"
fi
MYCASAPRO_PORT="${MYCASAPRO_PORT:-33210}"
MYCASAPRO_VERSION="${MYCASAPRO_VERSION:-latest}"
MYCASAPRO_DB_PASSWORD="${MYCASAPRO_DB_PASSWORD:-smoke-test-0123456789-ABCDEFGHIJKLMNOPQRSTUVWXYZ}"
export MYCASAPRO_PORT MYCASAPRO_VERSION MYCASAPRO_DB_PASSWORD

compose() {
  docker compose --project-name mycasapro-smoke -f "$COMPOSE_FILE" "$@"
}

cleanup() {
  exit_code=$?
  trap - EXIT HUP INT TERM
  if [ "$exit_code" -ne 0 ]; then
    echo "MyCasaPro smoke test failed. Container logs:" >&2
    compose logs --no-color --tail 300 >&2 || true
  fi
  compose down --volumes --remove-orphans >/dev/null 2>&1 || true
  exit "$exit_code"
}
trap cleanup EXIT HUP INT TERM

wait_for_health() {
  attempts=0
  while [ "$attempts" -lt 90 ]; do
    if curl -fsS "http://127.0.0.1:$MYCASAPRO_PORT/healthz" >/tmp/mycasapro-smoke-health.json 2>/dev/null; then
      return 0
    fi
    attempts=$((attempts + 1))
    sleep 2
  done
  echo "MyCasaPro did not become healthy within 180 seconds." >&2
  return 1
}

if [ "$MYCASAPRO_SMOKE_BUILD" = "1" ]; then
  echo "Building the current MyCasaPro source for the smoke test..."
  compose up --build -d --remove-orphans
else
  echo "Pulling MyCasaPro $MYCASAPRO_VERSION images..."
  compose pull
  compose up -d --remove-orphans
fi
wait_for_health

python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-health.json', encoding='utf-8') as handle:
    health = json.load(handle)
assert health['ok'] is True
assert health['database'] is True
assert health['store_backend'] == 'postgres'
PY

curl -fsS "http://127.0.0.1:$MYCASAPRO_PORT/" >/tmp/mycasapro-smoke-home.html
email="smoke-$(date +%s)-$$@example.test"
curl -fsS \
  -c /tmp/mycasapro-smoke-cookies.txt \
  -H 'Content-Type: application/json' \
  --data "{\"email\":\"$email\",\"password\":\"reliable-smoke-password\",\"display_name\":\"Smoke Homeowner\",\"role\":\"homeowner\"}" \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/auth/register" \
  >/tmp/mycasapro-smoke-register.json

python3 - "$email" <<'PY'
import json
import sys
with open('/tmp/mycasapro-smoke-register.json', encoding='utf-8') as handle:
    payload = json.load(handle)
assert payload['user']['email'] == sys.argv[1]
assert payload['user']['role'] == 'homeowner'
PY

echo "Restarting the appliance to verify durable database and session state..."
compose restart
wait_for_health
curl -fsS \
  -b /tmp/mycasapro-smoke-cookies.txt \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/auth/me" \
  >/tmp/mycasapro-smoke-session.json

python3 - "$email" <<'PY'
import json
import sys
with open('/tmp/mycasapro-smoke-session.json', encoding='utf-8') as handle:
    payload = json.load(handle)
assert payload['user']['email'] == sys.argv[1]
PY

homeowner_id="$(python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-session.json', encoding='utf-8') as handle:
    print(json.load(handle)['user']['id'])
PY
)"
contractor_email="contractor-$(date +%s)-$$@example.test"
curl -fsS \
  -c /tmp/mycasapro-smoke-contractor-cookies.txt \
  -H 'Content-Type: application/json' \
  --data "{\"email\":\"$contractor_email\",\"password\":\"reliable-smoke-password\",\"display_name\":\"Smoke Contractor\",\"role\":\"contractor\"}" \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/auth/register" \
  >/tmp/mycasapro-smoke-contractor.json
contractor_id="$(python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-contractor.json', encoding='utf-8') as handle:
    print(json.load(handle)['user']['id'])
PY
)"

curl -fsS \
  -b /tmp/mycasapro-smoke-cookies.txt \
  -H 'Content-Type: application/json' \
  --data '{"label":"Smoke Home","address_line_1":"123 Private Test Lane","city":"Seattle","region":"WA","postal_code":"98101","country_code":"US"}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/homeowners/$homeowner_id/properties" \
  >/tmp/mycasapro-smoke-property.json
property_id="$(python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-property.json', encoding='utf-8') as handle:
    print(json.load(handle)['id'])
PY
)"

curl -fsS \
  -b /tmp/mycasapro-smoke-cookies.txt \
  -H 'Content-Type: application/json' \
  --data "{\"property_id\":\"$property_id\",\"title\":\"Repair entry steps\",\"category\":\"carpentry\",\"area\":\"entry\",\"urgency\":\"medium\",\"description\":\"Two boards are loose.\"}" \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/homeowners/$homeowner_id/work-requests" \
  >/tmp/mycasapro-smoke-request.json
request_id="$(python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-request.json', encoding='utf-8') as handle:
    request = json.load(handle)
assert request['visibility'] == 'private'
print(request['id'])
PY
)"

curl -fsS \
  -b /tmp/mycasapro-smoke-contractor-cookies.txt \
  -H 'Content-Type: application/json' \
  --data '{"name":"Smoke Repair Company"}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/contractors/$contractor_id/organizations" \
  >/tmp/mycasapro-smoke-organization.json
organization_id="$(python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-organization.json', encoding='utf-8') as handle:
    print(json.load(handle)['id'])
PY
)"

curl -fsS \
  -b /tmp/mycasapro-smoke-contractor-cookies.txt \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/contractors/$contractor_id/dashboard" \
  >/tmp/mycasapro-smoke-private-dashboard.json
python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-private-dashboard.json', encoding='utf-8') as handle:
    dashboard = json.load(handle)
assert dashboard['summary']['available_request_count'] == 0
PY

curl -fsS -X PATCH \
  -b /tmp/mycasapro-smoke-cookies.txt \
  -H 'Content-Type: application/json' \
  --data '{"visibility":"qualified_marketplace"}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/homeowners/$homeowner_id/work-requests/$request_id/visibility" \
  >/tmp/mycasapro-smoke-published-request.json
curl -fsS \
  -b /tmp/mycasapro-smoke-contractor-cookies.txt \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/contractors/$contractor_id/dashboard" \
  >/tmp/mycasapro-smoke-marketplace-dashboard.json
python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-marketplace-dashboard.json', encoding='utf-8') as handle:
    raw = handle.read()
dashboard = json.loads(raw)
assert dashboard['summary']['available_request_count'] == 1
assert '123 Private Test Lane' not in raw
assert 'postal_code' not in raw
assert dashboard['available_requests'][0]['work_request']['attachments'] == []
PY

curl -fsS \
  -b /tmp/mycasapro-smoke-contractor-cookies.txt \
  -H 'Content-Type: application/json' \
  --data '{"message":"Available to inspect this week."}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/contractors/$contractor_id/organizations/$organization_id/opportunities/$request_id/interest" \
  >/tmp/mycasapro-smoke-interest.json
interest_id="$(python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-interest.json', encoding='utf-8') as handle:
    print(json.load(handle)['id'])
PY
)"

curl -fsS \
  -b /tmp/mycasapro-smoke-cookies.txt \
  -H 'Content-Type: application/json' \
  --data "{\"interest_id\":\"$interest_id\"}" \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/homeowners/$homeowner_id/work-requests/$request_id/awards" \
  >/tmp/mycasapro-smoke-project.json
curl -fsS \
  -b /tmp/mycasapro-smoke-contractor-cookies.txt \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/contractors/$contractor_id/dashboard" \
  >/tmp/mycasapro-smoke-awarded-dashboard.json
python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-awarded-dashboard.json', encoding='utf-8') as handle:
    dashboard = json.load(handle)
assert dashboard['summary']['available_request_count'] == 0
assert dashboard['summary']['active_project_count'] == 1
PY

curl -fsS \
  -b /tmp/mycasapro-smoke-cookies.txt \
  -H 'Content-Type: application/json' \
  --data "{\"property_id\":\"$property_id\",\"title\":\"Replace seven locks\",\"category\":\"security\",\"area\":\"doors\",\"urgency\":\"high\",\"description\":\"Replace seven worn locks.\",\"preferred_timing\":\"Before Friday\"}" \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/homeowners/$homeowner_id/work-requests" \
  >/tmp/mycasapro-smoke-guest-request.json
guest_request_id="$(python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-guest-request.json', encoding='utf-8') as handle:
    print(json.load(handle)['id'])
PY
)"

curl -fsS \
  -b /tmp/mycasapro-smoke-cookies.txt \
  -X POST \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/homeowners/$homeowner_id/work-requests/$guest_request_id/invites" \
  >/tmp/mycasapro-smoke-guest-invite.json
guest_token="$(python3 - <<'PY'
import json
from urllib.parse import urlparse
with open('/tmp/mycasapro-smoke-guest-invite.json', encoding='utf-8') as handle:
    payload = json.load(handle)
print(urlparse(payload['share_url']).path.rsplit('/', 1)[-1])
PY
)"

curl -fsS \
  -H 'Content-Type: application/json' \
  --data '{"contractor_name":"Bodhan","business_name":"Bodhan Handyman","email":"bodhan@example.test","summary":"Supply and install seven locks.","available_timing":"Thursday","line_items":[{"label":"Locks","amount_cents":52500},{"label":"Installation","amount_cents":35000}]}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/invites/$guest_token/estimates" \
  >/tmp/mycasapro-smoke-guest-estimate.json
guest_estimate_id="$(python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-guest-estimate.json', encoding='utf-8') as handle:
    estimate = json.load(handle)
assert estimate['status'] == 'submitted'
print(estimate['id'])
PY
)"

curl -fsS \
  -b /tmp/mycasapro-smoke-cookies.txt \
  -H 'Content-Type: application/json' \
  --data '{"note":"Approved for Thursday."}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/homeowners/$homeowner_id/work-requests/$guest_request_id/guest-estimates/$guest_estimate_id/approve" \
  >/tmp/mycasapro-smoke-guest-decision.json
guest_project_id="$(python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-guest-decision.json', encoding='utf-8') as handle:
    decision = json.load(handle)
assert decision['estimate']['status'] == 'approved'
assert decision['project']['status'] == 'approved'
print(decision['project']['id'])
PY
)"

curl -fsS \
  -b /tmp/mycasapro-smoke-cookies.txt \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/homeowners/$homeowner_id/projects/$guest_project_id" \
  >/tmp/mycasapro-smoke-guest-project.json
curl -fsS \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/invites/$guest_token" \
  >/tmp/mycasapro-smoke-guest-status.json
python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-guest-project.json', encoding='utf-8') as handle:
    project = json.load(handle)
with open('/tmp/mycasapro-smoke-guest-status.json', encoding='utf-8') as handle:
    status = json.load(handle)
assert project['item']['project']['status'] == 'approved'
assert project['estimates'][0]['status'] == 'approved'
assert project['estimates'][0]['total_amount_cents'] == 87500
assert status['response']['status'] == 'approved'
PY
approved_estimate_id="$(python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-guest-project.json', encoding='utf-8') as handle:
    project = json.load(handle)
print(project['estimates'][0]['id'])
PY
)"

curl -fsS \
  -b /tmp/mycasapro-smoke-cookies.txt \
  -H 'Content-Type: application/json' \
  --data '{"body":"Please use the side entrance for the lock installation."}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/homeowners/$homeowner_id/projects/$guest_project_id/messages" \
  >/tmp/mycasapro-smoke-homeowner-guest-message.json
curl -fsS \
  -H 'Content-Type: application/json' \
  --data '{"body":"Understood. I will send an update before arrival."}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/invites/$guest_token/messages" \
  >/tmp/mycasapro-smoke-guest-message.json
curl -fsS \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/invites/$guest_token" \
  >/tmp/mycasapro-smoke-guest-messages.json
python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-guest-message.json', encoding='utf-8') as handle:
    created = json.load(handle)
with open('/tmp/mycasapro-smoke-guest-messages.json', encoding='utf-8') as handle:
    task = json.load(handle)
assert created['author_label'] == 'Bodhan Handyman'
assert created['author_role'] == 'contractor'
assert 'author_user_id' not in created
assert 'project_id' not in created
assert len(task['messages']) == 2
assert task['messages'][0]['author_role'] == 'homeowner'
assert task['messages'][1]['author_label'] == 'Bodhan Handyman'
assert all('author_user_id' not in message and 'project_id' not in message for message in task['messages'])
PY

curl -fsS \
  -b /tmp/mycasapro-smoke-contractor-cookies.txt \
  -X POST \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/contractors/$contractor_id/invites/$guest_token/claim" \
  >/tmp/mycasapro-smoke-guest-claim.json
curl -fsS \
  -b /tmp/mycasapro-smoke-contractor-cookies.txt \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/contractors/$contractor_id/dashboard" \
  >/tmp/mycasapro-smoke-claimed-dashboard.json
python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-guest-claim.json', encoding='utf-8') as handle:
    claim = json.load(handle)
with open('/tmp/mycasapro-smoke-claimed-dashboard.json', encoding='utf-8') as handle:
    dashboard = json.load(handle)
assert claim['organization']['kind'] == 'contractor'
assert claim['project']['status'] == 'approved'
assert dashboard['summary']['active_project_count'] == 2
PY

curl -fsS \
  -b /tmp/mycasapro-smoke-contractor-cookies.txt \
  -H 'Content-Type: application/json' \
  --data '{"title":"Install seven locks","notes":"Allow a two-hour arrival window.","starts_at":"2030-08-01T17:00:00Z","ends_at":"2030-08-01T19:00:00Z"}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/contractors/$contractor_id/projects/$guest_project_id/appointments" \
  >/tmp/mycasapro-smoke-appointment.json
appointment_id="$(python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-appointment.json', encoding='utf-8') as handle:
    appointment = json.load(handle)
assert appointment['status'] == 'proposed'
print(appointment['id'])
PY
)"

curl -fsS \
  -b /tmp/mycasapro-smoke-cookies.txt \
  -H 'Content-Type: application/json' \
  --data '{"note":"Gate code shared privately."}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/homeowners/$homeowner_id/projects/$guest_project_id/appointments/$appointment_id/approve" \
  >/tmp/mycasapro-smoke-appointment-decision.json
python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-appointment-decision.json', encoding='utf-8') as handle:
    appointment = json.load(handle)
assert appointment['status'] == 'scheduled'
assert appointment['decision_note'] == 'Gate code shared privately.'
assert appointment['decided_at']
PY

curl -fsS \
  -H 'Content-Type: application/json' \
  --data '{"note":"Replacement hardware was delayed."}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/invites/$guest_token/appointments/$appointment_id/cancel" \
  >/tmp/mycasapro-smoke-appointment-cancel.json
python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-appointment-cancel.json', encoding='utf-8') as handle:
    appointment = json.load(handle)
assert appointment['status'] == 'cancelled'
assert appointment['cancellation_note'] == 'Replacement hardware was delayed.'
assert appointment['cancelled_at']
PY

curl -fsS \
  -H 'Content-Type: application/json' \
  --data '{"title":"Install seven locks","notes":"Replacement visit.","starts_at":"2030-08-03T17:00:00Z","ends_at":"2030-08-03T19:00:00Z"}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/invites/$guest_token/appointments" \
  >/tmp/mycasapro-smoke-replacement-appointment.json
replacement_appointment_id="$(python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-replacement-appointment.json', encoding='utf-8') as handle:
    appointment = json.load(handle)
assert appointment['status'] == 'proposed'
print(appointment['id'])
PY
)"

curl -fsS \
  -b /tmp/mycasapro-smoke-cookies.txt \
  -H 'Content-Type: application/json' \
  --data '{}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/homeowners/$homeowner_id/projects/$guest_project_id/appointments/$replacement_appointment_id/approve" \
  >/tmp/mycasapro-smoke-replacement-decision.json
python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-replacement-decision.json', encoding='utf-8') as handle:
    appointment = json.load(handle)
assert appointment['status'] == 'scheduled'
PY

curl -fsS -X POST \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/invites/$guest_token/project/start" \
  >/tmp/mycasapro-smoke-project-start.json
python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-project-start.json', encoding='utf-8') as handle:
    project = json.load(handle)
assert project['status'] == 'in_progress'
assert project['started_at']
PY

curl -fsS \
  -H 'Content-Type: application/json' \
  --data '{"kind":"progress","summary":"Removed the old locksets and confirmed all replacement dimensions."}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/invites/$guest_token/project/work-updates" \
  >/tmp/mycasapro-smoke-progress-update.json
curl -fsS \
  -H 'Content-Type: application/json' \
  --data '{"kind":"blocked","summary":"One replacement through-bolt is too short for the garage door."}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/invites/$guest_token/project/work-updates" \
  >/tmp/mycasapro-smoke-blocked-update.json
blocked_completion_status="$(curl -sS -o /tmp/mycasapro-smoke-blocked-completion.json -w '%{http_code}' \
  -H 'Content-Type: application/json' \
  --data '{"summary":"This handoff must not be accepted while the project is blocked."}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/invites/$guest_token/completion-claims")"
test "$blocked_completion_status" = "409"
curl -fsS \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/invites/$guest_token" \
  >/tmp/mycasapro-smoke-blocked-status.json
python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-blocked-status.json', encoding='utf-8') as handle:
    task = json.load(handle)
assert task['project']['status'] == 'blocked'
assert task['project']['started_at']
assert [update['kind'] for update in task['work_updates']] == ['blocked', 'progress']
assert 'contractor_org_id' not in task['work_updates'][0]
PY
curl -fsS \
  -H 'Content-Type: application/json' \
  --data '{"kind":"resumed","summary":"The correct through-bolt arrived and installation resumed."}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/invites/$guest_token/project/work-updates" \
  >/tmp/mycasapro-smoke-resumed-update.json

curl -fsS \
  -H 'Content-Type: application/json' \
  --data '{"summary":"Reinforce the damaged garage-door jamb","reason":"Hidden wood damage was found after the old lockset was removed.","line_items":[{"label":"Additional labor","amount_cents":12500},{"label":"Reinforcement plate","amount_cents":3500}]}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/invites/$guest_token/project/change-orders" \
  >/tmp/mycasapro-smoke-change-order.json
change_order_id="$(python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-change-order.json', encoding='utf-8') as handle:
    change_order = json.load(handle)
assert change_order['status'] == 'proposed'
assert change_order['total_delta_cents'] == 16000
assert len(change_order['line_items']) == 2
print(change_order['id'])
PY
)"
pending_change_completion_status="$(curl -sS -o /tmp/mycasapro-smoke-pending-change-completion.json -w '%{http_code}' \
  -H 'Content-Type: application/json' \
  --data '{"summary":"This handoff must wait for change-order approval."}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/invites/$guest_token/completion-claims")"
test "$pending_change_completion_status" = "409"
curl -fsS \
  -b /tmp/mycasapro-smoke-cookies.txt \
  -H 'Content-Type: application/json' \
  --data '{"note":"Approved after reviewing the damaged jamb."}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/homeowners/$homeowner_id/projects/$guest_project_id/change-orders/$change_order_id/approve" \
  >/tmp/mycasapro-smoke-change-order-decision.json
python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-change-order-decision.json', encoding='utf-8') as handle:
    change_order = json.load(handle)
assert change_order['status'] == 'approved'
assert change_order['decided_at']
PY

curl -fsS \
  -b /tmp/mycasapro-smoke-contractor-cookies.txt \
  -H 'Content-Type: application/json' \
  --data "{\"summary\":\"Materials and approved jamb repair\",\"notes\":\"Linked only to homeowner-approved scope.\",\"amount_cents\":26000,\"due_at\":\"2030-08-05T17:00:00Z\",\"allocations\":[{\"source_type\":\"estimate\",\"source_id\":\"$approved_estimate_id\",\"amount_cents\":10000},{\"source_type\":\"change_order\",\"source_id\":\"$change_order_id\",\"amount_cents\":16000}]}" \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/contractors/$contractor_id/projects/$guest_project_id/invoices" \
  >/tmp/mycasapro-smoke-invoice.json
invoice_id="$(python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-invoice.json', encoding='utf-8') as handle:
    invoice = json.load(handle)
assert invoice['amount_cents'] == 26000
assert sum(item['amount_cents'] for item in invoice['allocations']) == 26000
assert {item['source_type'] for item in invoice['allocations']} == {'estimate', 'change_order'}
print(invoice['id'])
PY
)"
overbill_status="$(curl -sS -o /tmp/mycasapro-smoke-overbill.json -w '%{http_code}' \
  -b /tmp/mycasapro-smoke-contractor-cookies.txt \
  -H 'Content-Type: application/json' \
  --data "{\"summary\":\"Over approved scope\",\"amount_cents\":78000,\"due_at\":\"2030-08-05T17:00:00Z\",\"allocations\":[{\"source_type\":\"estimate\",\"source_id\":\"$approved_estimate_id\",\"amount_cents\":78000}]}" \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/contractors/$contractor_id/projects/$guest_project_id/invoices")"
test "$overbill_status" = "409"
curl -fsS \
  -b /tmp/mycasapro-smoke-cookies.txt \
  -H 'Content-Type: application/json' \
  --data '{"amount_cents":26000,"method":"bank_transfer","reference":"SMOKE-BANK-001","note":"Paid after checking approved scope."}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/homeowners/$homeowner_id/projects/$guest_project_id/invoices/$invoice_id/payments" \
  >/tmp/mycasapro-smoke-invoice-payment.json
python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-invoice-payment.json', encoding='utf-8') as handle:
    invoice = json.load(handle)
assert invoice['status'] == 'paid'
assert invoice['outstanding_amount_cents'] == 0
assert len(invoice['payments']) == 1
assert invoice['payments'][0]['source'] == 'manual'
assert invoice['payments'][0]['method'] == 'bank_transfer'
assert invoice['payments'][0]['reference'] == 'SMOKE-BANK-001'
PY

curl -fsS \
  -H 'Content-Type: application/json' \
  --data '{"summary":"Installed the locks and completed an initial function check."}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/invites/$guest_token/completion-claims" \
  >/tmp/mycasapro-smoke-guest-completion.json
guest_completion_claim_id="$(python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-guest-completion.json', encoding='utf-8') as handle:
    claim = json.load(handle)
assert claim['status'] == 'submitted'
print(claim['id'])
PY
)"
python3 - <<'PY'
from pathlib import Path
Path('/tmp/mycasapro-smoke-guest-completion.png').write_bytes(b'\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDRguest')
PY
curl -fsS \
  -F 'file=@/tmp/mycasapro-smoke-guest-completion.png;type=image/png' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/invites/$guest_token/completion-claims/$guest_completion_claim_id/attachments" \
  >/tmp/mycasapro-smoke-guest-completion-attachment.json
guest_completion_attachment_path="$(python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-guest-completion-attachment.json', encoding='utf-8') as handle:
    attachment = json.load(handle)
assert attachment['content_type'] == 'image/png'
assert attachment['sha256']
assert 'uploaded_by_user_id' not in attachment
assert 'project_id' not in attachment
print(attachment['content_path'])
PY
)"
curl -fsS \
  "http://127.0.0.1:$MYCASAPRO_PORT$guest_completion_attachment_path" \
  >/tmp/mycasapro-smoke-guest-completion-download.png
cmp /tmp/mycasapro-smoke-guest-completion.png /tmp/mycasapro-smoke-guest-completion-download.png
curl -fsS \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/invites/$guest_token" \
  >/tmp/mycasapro-smoke-guest-completion-status.json
python3 - "$guest_completion_claim_id" <<'PY'
import json
import sys
with open('/tmp/mycasapro-smoke-guest-completion-status.json', encoding='utf-8') as handle:
    task = json.load(handle)
assert task['project']['status'] == 'completion_review'
assert task['completion_claims'][0]['id'] == sys.argv[1]
assert task['completion_claims'][0]['evidence_count'] == 1
assert len(task['completion_claims'][0]['attachments']) == 1
assert 'uploaded_by_user_id' not in task['completion_claims'][0]['attachments'][0]
assert 'project_id' not in task['completion_claims'][0]
PY
curl -fsS \
  -b /tmp/mycasapro-smoke-cookies.txt \
  -H 'Content-Type: application/json' \
  --data '{"note":"Please retest the side-door latch before final approval."}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/homeowners/$homeowner_id/projects/$guest_project_id/completion-claims/$guest_completion_claim_id/reject" \
  >/tmp/mycasapro-smoke-guest-completion-rejection.json
python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-guest-completion-rejection.json', encoding='utf-8') as handle:
    claim = json.load(handle)
assert claim['status'] == 'rejected'
PY

curl -fsS \
  -b /tmp/mycasapro-smoke-contractor-cookies.txt \
  -H 'Content-Type: application/json' \
  --data '{"summary":"Installed all seven locks, tested every key, and cleaned the work area."}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/contractors/$contractor_id/projects/$guest_project_id/completion-claims" \
  >/tmp/mycasapro-smoke-completion-claim.json
completion_claim_id="$(python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-completion-claim.json', encoding='utf-8') as handle:
    claim = json.load(handle)
assert claim['status'] == 'submitted'
print(claim['id'])
PY
)"

python3 - <<'PY'
from pathlib import Path
Path('/tmp/mycasapro-smoke-completion.png').write_bytes(b'\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR')
PY
curl -fsS \
  -b /tmp/mycasapro-smoke-contractor-cookies.txt \
  -F 'file=@/tmp/mycasapro-smoke-completion.png;type=image/png' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/contractors/$contractor_id/projects/$guest_project_id/completion-claims/$completion_claim_id/attachments" \
  >/tmp/mycasapro-smoke-completion-attachment.json
completion_attachment_id="$(python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-completion-attachment.json', encoding='utf-8') as handle:
    attachment = json.load(handle)
assert attachment['completion_claim_id']
assert attachment['content_type'] == 'image/png'
assert attachment['sha256']
print(attachment['id'])
PY
)"
curl -fsS \
  -b /tmp/mycasapro-smoke-cookies.txt \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/homeowners/$homeowner_id/projects/$guest_project_id/completion-claims/$completion_claim_id/attachments/$completion_attachment_id" \
  >/tmp/mycasapro-smoke-completion-download.png
cmp /tmp/mycasapro-smoke-completion.png /tmp/mycasapro-smoke-completion-download.png

curl -fsS \
  -b /tmp/mycasapro-smoke-cookies.txt \
  -H 'Content-Type: application/json' \
  --data '{"note":"Verified all seven locks and accepted the handoff."}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/homeowners/$homeowner_id/projects/$guest_project_id/completion-claims/$completion_claim_id/accept" \
  >/tmp/mycasapro-smoke-completion-decision.json
python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-completion-decision.json', encoding='utf-8') as handle:
    claim = json.load(handle)
assert claim['status'] == 'accepted'
assert claim['decided_at']
PY

curl -fsS \
  -H 'Content-Type: application/json' \
  --data '{"title":"One-year installation warranty","terms":"Covers installation workmanship and lock alignment for one year."}' \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/invites/$guest_token/project/warranties" \
  >/tmp/mycasapro-smoke-warranty.json
python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-warranty.json', encoding='utf-8') as handle:
    warranty = json.load(handle)
assert warranty['title'] == 'One-year installation warranty'
assert warranty['starts_at']
assert 'project_id' not in warranty
assert 'contractor_org_id' not in warranty
PY

curl -fsS \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/invites/$guest_token" \
  >/tmp/mycasapro-smoke-warranty-status.json
python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-warranty-status.json', encoding='utf-8') as handle:
    task = json.load(handle)
assert len(task['warranties']) == 1
assert task['warranties'][0]['title'] == 'One-year installation warranty'
assert 'project_id' not in task['warranties'][0]
assert 'contractor_org_id' not in task['warranties'][0]
PY

curl -fsS \
  -b /tmp/mycasapro-smoke-cookies.txt \
  "http://127.0.0.1:$MYCASAPRO_PORT/api/v1/homeowners/$homeowner_id/projects/$guest_project_id" \
  >/tmp/mycasapro-smoke-completed-project.json
python3 - <<'PY'
import json
with open('/tmp/mycasapro-smoke-completed-project.json', encoding='utf-8') as handle:
    detail = json.load(handle)
assert detail['item']['project']['status'] == 'completed'
assert detail['item']['project']['started_at']
assert detail['completion_claims'][0]['status'] == 'accepted'
assert len(detail['completion_claims'][0]['attachments']) == 1
assert detail['completion_claims'][0]['attachments'][0]['content_type'] == 'image/png'
assert detail['completion_claims'][1]['status'] == 'rejected'
assert len(detail['completion_claims'][1]['attachments']) == 1
assert [update['kind'] for update in detail['work_updates']] == ['resumed', 'blocked', 'progress']
assert len(detail['change_orders']) == 1
assert detail['change_orders'][0]['status'] == 'approved'
assert detail['change_orders'][0]['total_delta_cents'] == 16000
assert len(detail['invoices']) == 1
assert detail['invoices'][0]['status'] == 'paid'
assert len(detail['invoices'][0]['allocations']) == 2
assert sum(item['amount_cents'] for item in detail['invoices'][0]['allocations']) == detail['invoices'][0]['amount_cents']
assert len(detail['warranties']) == 1
assert detail['warranties'][0]['title'] == 'One-year installation warranty'
assert any(event['event_type'] == 'completion_accepted' for event in detail['timeline'])
assert any(event['event_type'] == 'work_started' for event in detail['timeline'])
assert any(event['event_type'] == 'work_blocked' for event in detail['timeline'])
assert any(event['event_type'] == 'work_resumed' for event in detail['timeline'])
assert any(event['event_type'] == 'change_order_proposed' for event in detail['timeline'])
assert any(event['event_type'] == 'change_order_approved' for event in detail['timeline'])
assert any(event['event_type'] == 'warranty_issued' for event in detail['timeline'])
PY

echo "MyCasaPro appliance smoke test passed, including marketplace, guest award, contractor claim, private-link messaging, visit rescheduling, explicit work start, blocker recovery, signed-off change orders, approved-scope invoicing, payment history, progress history, evidence-backed completion, and durable warranty records."

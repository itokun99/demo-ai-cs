#!/bin/sh
set -eu

: "${WAHA_WEBHOOK_SECRET:?Load your local .env first}"
if [ "${WAHA_SEND_ENABLED:-true}" != false ]; then
  echo 'Set WAHA_SEND_ENABLED=false and recreate the bridge before running a synthetic demo.' >&2
  exit 1
fi

question=${1:-'SSD Kingston NV3 1TB berapa harganya?'}
event_id="demo-$(openssl rand -hex 12)"
body=$(jq -cn --arg id "$event_id" --arg text "$question" '{
  event:"message", session:"default",
  payload:{id:$id, from:"0@lid", fromMe:false, hasMedia:false, body:$text}
}')
signature=$(printf '%s' "$body" | openssl dgst -sha512 -hmac "$WAHA_WEBHOOK_SECRET" -r)
curl -fsS -i "http://127.0.0.1:${BRIDGE_PORT:-8080}/webhooks/waha" \
  -H 'Content-Type: application/json' \
  -H 'X-Webhook-Hmac-Algorithm: sha512' \
  -H "X-Webhook-Hmac: ${signature%% *}" \
  --data-binary "$body"

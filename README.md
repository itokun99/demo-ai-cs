# ByteKomputer: WhatsApp AI customer-service demo

This local demo records chats in Chatwoot Community Edition and replies to direct WhatsApp messages via [WAHA Core](https://waha.devlike.pro/). A Go bridge stores webhook jobs and conversation mappings in PostgreSQL. **Inference runs only at your cloud AI provider.** Docker Compose does not run an AI model or CMS.

The cloud model selects a FAQ ID. The bridge sends the corresponding answer verbatim from [`data/knowledge.csv`](data/knowledge.csv), not text invented by the model. If the ID is unknown or the provider fails, the bridge opens the conversation for a human and sends a handoff message. Prices, stock, address, and policies in the CSV are fictional.

## 1. Start Chatwoot

Use the running Colima Docker context with Docker Compose. The default WAHA image targets Apple Silicon; on x86-64, set `WAHA_IMAGE=devlikeapro/waha:noweb` in `.env`. The setup examples use `curl`, `jq`, and `openssl`.

```sh
test -e .env || cp .env.example .env
```

In `.env`, replace every `REPLACE_ME` value with its own random string. `openssl rand -hex 64` is suitable for `CHATWOOT_SECRET_KEY_BASE`; use `openssl rand -hex 32` for the other secrets. Do not commit `.env`.

```sh
docker compose up -d chatwoot sidekiq waha
```

Open [Chatwoot](http://127.0.0.1:3000), create an administrator on the first-run screen, and log in. Complete the onboarding profile if prompted. For a fictional demo company website, click the edit control and enter `www.example.test`. Find the account ID in the URL (`/app/accounts/<id>/…`) and the access token in **Profile Settings → Access Token**. Put them into `CHATWOOT_ACCOUNT_ID` and `CHATWOOT_API_TOKEN`. Set `CHATWOOT_ENABLE_ACCOUNT_SIGNUP=false` and reapply `docker compose up -d chatwoot sidekiq`.

## 2. Create the API inbox

Run this **once** from the project directory. The subshell loads your trusted local `.env` without leaving exported values that would override later Compose changes.

```sh
(
  set -a
  . ./.env
  set +a

  curl -fsS "http://127.0.0.1:${CHATWOOT_PORT}/api/v1/accounts/${CHATWOOT_ACCOUNT_ID}/inboxes" \
  -H "api_access_token: ${CHATWOOT_API_TOKEN}" \
  -H 'Content-Type: application/json' \
  --data '{
    "name": "WhatsApp ByteKomputer",
    "enable_auto_assignment": false,
    "greeting_enabled": false,
    "lock_to_single_conversation": true,
    "channel": {
      "type": "api",
      "webhook_url": "http://bridge:8080/webhooks/chatwoot",
      "hmac_mandatory": true
    }
  }' | jq '{id, secret}'
)
```

Set `CHATWOOT_INBOX_ID` to `id` and `CHATWOOT_WEBHOOK_SECRET` to `secret` in `.env`. This is the **API inbox** secret, not the Chatwoot access token or the WAHA secret. Give any additional human operators access to the inbox in Chatwoot.

Set `AI_BASE_URL`, `AI_MODEL`, and `AI_API_KEY` from your cloud provider. The provider must implement OpenAI-compatible `POST /chat/completions` with bearer authentication and a non-streaming response under `choices[0].message.content`. Set the base URL with its version prefix (for example `https://api.openai.com/v1` for OpenAI), **without** `/chat/completions`. Use the exact model ID offered by your provider; choose an instruction-following model that supports Indonesian. The current question and FAQ question index are sent to the cloud provider. The stored answers, keys, phone IDs, and chat history are not sent as separate fields; avoid sensitive text in demo chats.

```sh
docker compose up -d --build bridge
curl -i http://127.0.0.1:8080/healthz  # Use BRIDGE_PORT if changed.
```

The bridge returns `204 No Content` when it and PostgreSQL are reachable. If Colima's Docker CLI has no Buildx plugin, use `DOCKER_BUILDKIT=0 docker compose build bridge` followed by `docker compose up -d bridge`. Health does not validate your cloud API credentials; test a known FAQ to do that.

## 3. Connect a WhatsApp test number

Create WAHA's `default` session before starting it:

```sh
(
  set -a
  . ./.env
  set +a
  jq -nc --arg key "$WAHA_WEBHOOK_SECRET" '{
  name:"default", start:false,
  config:{
    ignore:{groups:true, status:true, channels:true},
    webhooks:[{
      url:"http://bridge:8080/webhooks/waha", events:["message"],
      hmac:{key:$key}, retries:{policy:"constant", delaySeconds:2, attempts:5}
    }]
  }
}' | curl -fsS "http://127.0.0.1:${WAHA_PORT}/api/sessions" \
  -H "X-Api-Key: ${WAHA_API_KEY}" -H 'Content-Type: application/json' --data-binary @- \
  | jq '{name, status}'

  curl -fsS -X POST "http://127.0.0.1:${WAHA_PORT}/api/sessions/default/start" \
    -H "X-Api-Key: ${WAHA_API_KEY}" | jq '{name, status}'
)
```

If `default` already exists, stop it and edit its webhook configuration in the [WAHA dashboard](http://127.0.0.1:3001/dashboard) rather than creating a second session. Log in to the dashboard with `WAHA_USERNAME` and `WAHA_PASSWORD` and provide `WAHA_API_KEY` when prompted. Use the `default` session's QR action, then on the test phone open **WhatsApp → Linked devices → Link a device** and scan. Wait for `WORKING`.

From a **different** WhatsApp number, send:

| Message | Expected result |
|---|---|
| `SSD Kingston NV3 1TB berapa harganya?` | Reply from the CSV with `Rp899.000`; both messages appear in Chatwoot. |
| `Apa stoknya masih tersedia untuk Kingston NV3 1TB?` | Reply about sample SSD stock, while the conversation is still Pending. |
| `Berapa kurs USD hari ini?` | A handoff reply; the conversation moves to Open. |

In Chatwoot, select **All Conversations → All**, then filter **Pending** for bot chats or **Open** for handoffs. Reply from Chatwoot in the Open conversation to send a message as a human. Private notes stay in Chatwoot. Move a Pending conversation to Open to take it over; set it back to Pending to resume AI replies. AI replies are posted as the Chatwoot user who supplied the integration token. The bridge handles one direct text message at a time; it does not read media or infer context from earlier messages.

**WAHA is an unofficial WhatsApp Web integration**, not the Meta WhatsApp Business Platform. Use a disposable demo number with consent, not a production or personal account. Behavior may change when WhatsApp changes its protocol, and WhatsApp may restrict accounts using unofficial clients.

## Demo without a phone

After steps 1–2 and cloud configuration, set `WAHA_SEND_ENABLED=false` and recreate the bridge (`docker compose up -d bridge`). The bridge still writes the chat and reply in Chatwoot but does not send anything to WAHA.

```sh
(set -a; . ./.env; set +a; sh scripts/replay.sh 'SSD Kingston NV3 1TB berapa harganya?')
```

`202 Accepted` means the signed event was queued, not that the provider succeeded. Look for `WhatsApp 0@lid` in Chatwoot. A replay uses the same simulated chat; if it is Open from a previous test, move it back to Pending to see an AI reply. Set `WAHA_SEND_ENABLED=true` and recreate the bridge when switching to real WhatsApp.

## Edit knowledge or stop

- Edit UTF-8 `data/knowledge.csv` with columns `id,question,answer`. Keep IDs unique and stable; `unknown` is reserved. Include product names and likely phrasings in `question`, and definitive text in `answer`. Restart the bridge after saving: `docker compose restart bridge`.
- Use `docker compose logs -f bridge chatwoot sidekiq waha` to inspect errors. Duplicate delivery IDs are ignored across bridge restarts. Failed or interrupted jobs are not resent automatically because the upstream may already have accepted the send. After checking delivery, ask the customer to resend or send a manual reply.
- `docker compose down` stops the demo while keeping volumes. `docker compose down -v` **deletes** local conversations, database records, and the WhatsApp session.
- Keep this stack local. Chatwoot is configured to allow fetching private network URLs for the bridge callback. The host ports are bound to loopback; do not expose them or give untrusted users access to this instance.

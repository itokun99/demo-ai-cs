# ByteKomputer: WhatsApp, Telegram, and web AI customer-service demo

This local demo records WhatsApp and Telegram chats in separate Chatwoot Community Edition inboxes. It uses [WAHA Core](https://waha.devlike.pro/) for WhatsApp and Telegram Bot API long polling for Telegram. The small Vite + React + TypeScript storefront offers a browser-only AI chat and direct links to human operators. A Go bridge stores channel jobs and conversation mappings in PostgreSQL. **Inference runs only at your cloud AI provider.** Docker Compose does not run an AI model or CMS.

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

## Add Telegram as a CS channel

1. Create a dedicated test bot with [@BotFather](https://t.me/BotFather). Put its token into `TELEGRAM_BOT_TOKEN` in `.env`. Do not share it. The bridge polls Telegram outbound from Colima, so no public webhook or tunnel is needed.
2. Create **a second** Chatwoot API inbox. Repeat the inbox command in step 2 with the name `Telegram ByteKomputer` and the callback `http://bridge:8080/webhooks/chatwoot/telegram`. Use type `api`, not Chatwoot's native Telegram channel. Put the returned ID and secret in `TELEGRAM_CHATWOOT_INBOX_ID` and `TELEGRAM_CHATWOOT_WEBHOOK_SECRET`.
3. Grant agents access to the new inbox and apply `docker compose up -d --build bridge`. Open the bot's private chat and try `/start`, then send a product question and an unsupported question. The latter should move the conversation to Open. A public Chatwoot operator reply returns to the same Telegram chat; private notes do not.

Use a fresh bot with no existing webhook or other polling process. An existing webhook must be removed intentionally before polling can work; the bridge does not delete it. Group messages, media, and messages from bots are ignored. If Telegram is not needed, leave all three Telegram channel settings blank. To run Telegram without WhatsApp, leave `CHATWOOT_INBOX_ID` and `CHATWOOT_WEBHOOK_SECRET` blank; continue to set `CHATWOOT_ACCOUNT_ID` and `CHATWOOT_API_TOKEN`.

## Try the web chat widget

Set `CS_WHATSAPP_NUMBER` (international digits, e.g. `62…`, no spaces) and `CS_TELEGRAM_USERNAME` (public username, optionally with `@`) to the **human** contacts who should receive escalations. Use accounts that reach a real operator, not the AI bot destinations. Keep a field empty to hide that channel's link. No placeholder destination is provided.

```sh
docker compose up -d --build bridge
```

Open [http://127.0.0.1:8080/](http://127.0.0.1:8080/) (or your `BRIDGE_PORT`) and click **Chat dengan CS**. Pick **Harga SSD Kingston** for a CSV answer, then ask `Berapa kurs USD hari ini?`. On handoff or AI provider failure, the widget offers the configured operator links. Clicking a link opens the relevant chat without sending or copying the transcript. The widget does not create Chatwoot tickets; its transcript is kept in the opened page only.

For a web-only demo, set the AI and operator fields, leave both inboxes blank, and start `bridge` as above. No Telegram or WhatsApp pairing is required. The widget API is intended for localhost, not anonymous public deployment. Do not expose it without authentication and rate limiting.

For frontend development with the bridge running:

```sh
cd web
bun install --frozen-lockfile
bun --bun run dev
```

Open `http://127.0.0.1:5173/`. Set `WIDGET_PROXY_TARGET=http://127.0.0.1:<BRIDGE_PORT>` when using a non-default bridge port. The Vite production bundle is built into the Go image; no separate frontend service is needed.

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

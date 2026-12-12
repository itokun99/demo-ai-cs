# Verification

The demo was verified on Colima `aarch64` with real Chatwoot CE, Sidekiq, Redis, PostgreSQL, WAHA Core NOWEB, and the built Go bridge. A local HTTP test fixture represented the cloud provider and recorded `sendText` calls instead of sending to a phone. It ran outside the delivered Compose stack and did not perform inference.

| Scenario | Observed result |
|---|---|
| `docker compose --env-file .env.example config --quiet` and isolated `docker compose up -d chatwoot sidekiq waha` | Exit `0`. `chatwoot-init` exited `0`; Chatwoot, Sidekiq, PostgreSQL, Redis and WAHA started. Bridge `GET /healthz` returned `204`. No model service was configured. |
| Real WAHA `POST /api/sessions`, `POST /api/sessions/default/start`, and `GET /api/default/auth/qr` | Session creation returned `201 STOPPED`, startup returned `201 STARTING`, the status became `SCAN_QR_CODE`, and the QR endpoint returned `200 image/png`. No phone was paired. |
| Signed `POST /webhooks/waha`: `SSD Kingston NV3 1TB berapa harganya?` | `202`; Chatwoot conversation `#2` showed the incoming text and `Harga contoh SSD Kingston NV3 1TB adalah Rp899.000.`. The fixture received one `POST /api/sendText` with that exact answer, `session: default`, and the same synthetic `chatId: 111222333445@lid`. The cloud fixture validated the model, bearer authentication, and FAQ index before returning `nv3_price`. |
| Duplicate, spoofed, group, and self-sent webhooks | Identical replay returned `202` but produced no additional messages. Wrong WAHA HMAC and unsigned Chatwoot callback returned `401`. Valid group and self-sent messages returned `204` and were ignored. |
| Signed `Berapa kurs USD hari ini?` then `Ada lanjutannya?` | Conversation `#2` moved to Open. It contained exactly one fallback reply. The follow-up was visible in Chatwoot without calling the classifier or sending another reply. |
| Operator reply plus private note via real Chatwoot Application API | The operator's `Saya Rina dari ByteKomputer, ada yang bisa dibantu?` reached the wire fixture. The private note was visible in Chatwoot but did not reach the fixture. The real Chatwoot conversation also rendered the price, handoff, and operator reply in an isolated browser. |
| `WAHA_SEND_ENABLED=false` and `sh scripts/replay.sh 'SSD Kingston NV3 1TB berapa harganya?'` | The replay's Chatwoot conversation `#3` had the question and the exact CSV reply; the `sendText` request count stayed unchanged. |

`go test -race -shuffle=on -count=1 -v ./...`, `go vet ./...`, `golangci-lint run ./...` (0 issues), `sh -n scripts/replay.sh`, and `DOCKER_BUILDKIT=0 docker compose build bridge` exited `0`. The synthetic project, database volumes, network, temporary bridge image, browser, fixture server, and bound test ports were removed. Downloaded shared base images were retained as cache.

What remains for a live demo: set credentials and model for an actual OpenAI-compatible provider, run the replay to confirm that model's classification, and pair a WhatsApp test phone to verify handset delivery. The tests do not establish the behavior of a specific cloud model or a live WhatsApp account.

## Telegram and web widget

The extension was exercised in a separate Colima project with the production Vite bundle served by the Go image, live Chatwoot and PostgreSQL, and contract fixtures for Telegram, WAHA outbound, and the cloud provider. No test contacted a real operator.

| Surface | Observed result |
| --- | --- |
| Telegram Bot API polling | The bridge took a duplicated direct update once, ignored group and bot updates, and sent the CSV price to the original Telegram chat ID. Queue tests confirmed that a failed durable enqueue does not advance past the failed update. |
| Telegram handoff | The unsupported question opened the Telegram conversation. A follow-up did not call the model; a public operator reply went back to Telegram and a private note stayed in Chatwoot. |
| WhatsApp regression | The signed WAHA event still generated a price reply with the original `@lid`, using a different Chatwoot inbox from Telegram. |
| Widget | The browser showed the CSV answer without handoff buttons. Unsupported questions and a provider `503` exposed the configured human destinations. With destinations unset, the widget reported that no contacts were configured and showed no links. |
| Build and display | `go test -race -shuffle=on -count=1 ./...`, `go vet ./...`, `golangci-lint run ./...`, `bun --bun run build`, and the ARM64 image build exited `0`. The Vite development proxy returned `200`. Browser captures covered 1440px and 390px in light and dark, plus 320px reflow. Escape restored launcher focus; measured targets were at least 44px high. |

Local, ignored evidence is under `.omo/evidence/telegram-widget/`. The bundled automated render detector failed in its instrumentation; layout, focus and contrast were checked in the browser independently. Live Telegram delivery, the actual cloud model, and real human destinations still require the operator's credentials and accounts.

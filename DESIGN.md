# ByteKomputer web demo

## Intent and reference

The page is a small storefront that gives the support widget a believable place to live. Follow the familiar Chatwoot website widget pattern: bottom-corner launcher, named support panel, vertical transcript, and composer. Use the warm, untextured surfaces of an editorial product page, not a dashboard. No account, shopping cart, remote fonts, or marketing metrics.

## Visual system

- Canvas: warm cream in light mode and charcoal in dark mode. The panel and product sample use a separate neutral surface. Use deep teal for the primary action, a quiet tinted surface for customer messages, and neutral borders. Pair colors with text labels.
- Typography: system sans for controls and text; Georgia for the storefront heading only. Use compact bold labels, readable body text, and a clear visual step from heading to body.
- Spacing: multiples of 4px. Use 44px minimum interactive targets, 12–16px radii on panels and controls, and a single offset shadow on the floating widget. No animation is needed.

## Layout

Layout: document-scrolling storefront with a two-column hero on desktop and a single column on small screens; bottom-right floating support panel, nearly full width on phones, with the transcript as its only internal scroll owner. Respect the bottom safe area. Do not scroll the composer or overlap horizontal content.

The single primary action before opening the widget is **Chat dengan CS**. Inside the widget it is **Kirim**. Priorities are the storefront identity, the purpose of the support demo, and a sample product. In the widget they are the assistant name, the latest exchange, and the next action. Human links have equal weight and appear only when escalation is indicated.

## States

| State | User sees | Next action or transition |
| --- | --- | --- |
| Closed | Floating launcher | Open; preserve this page's transcript |
| Empty | Indonesian greeting and sample prompts | Pick a prompt or type a question |
| Sending | Current question and visible pending status | Wait for one request, bounded by a deadline |
| Answer | Exact CSV response in the transcript | Send another question |
| Handoff | Honest explanation and configured operator links, or an explicit missing-contact message | Open WhatsApp/Telegram; messages are not sent automatically |
| Network error | Inline failure, with draft restored | Edit or retry the question |

The panel is non-modal, supports Escape, and returns focus to its launcher. The transcript is not persisted or copied into either human chat. Use the visitor's light/dark preference and maintain keyboard focus visibility.

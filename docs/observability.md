# Desktop and backend observability

A self-hosted OpenPanel at `https://op.notlify.app` is the single place for errors, product usage, performance and AI usage. Umami counts website visits. Axiom keeps backend request logs.

## What is collected

- **Errors:** app exceptions and backend exceptions arrive as `exception` events with a `support_ref` that matches the local diagnostic record, plus `message` and `frames` as text.
- **Performance and reliability:** every instrumented operation (`command.execute`, `view.load`, `ai.stream`, `auth.signin`, `update.*`, ...) emits one `operation_completed` event with `operation`, `label`, `outcome`, `stage`, `duration_ms`, `journey_id`, and `action_id`. Successful `job.run` background ticks are skipped; failures are kept. Backend requests emit `backend_request` with `route`, `method`, `status`, and `duration_ms`.
- **Usage:** `feature.used` is the one canonical "someone used the app" event. It is emitted only for operations a person starts (`command.run`, `view.action`, `ai.chat`, `extension.generate`, `extension.install`, `auth.signin`, `update.install`), with a `variant` from a closed set: action kinds and built-in command ids from this repository, or the diagnostic component. User extensions collapse to the single bucket `user-extension`, so their names, ids and text never leave the machine. `app.launched` marks each start.
- **Views and sessions:** `screen_view` records one settled, visible navigation: opening the palette, an extension view or AI chat, going back, a shortcut's resolved view, or reopening the window. Loading placeholders, refreshes (a view replaced by itself) and hiding never count, and neither does a view retained from before a shortcut revealed the window. The renderer names only a host-defined `view` (`palette`, `extension`, `ai-chat`), which becomes the screen path (`/palette`, ...); the ingest route drops anything else the client sent. The host keeps its own `$session_id` (UUIDv7) and sends it as `session_id`: pageviews and person-initiated operations keep it alive, it restarts after 30 idle minutes or 24 hours, and consent withdrawal discards it for good. OpenPanel also builds its own sessions per install from the same activity, which is what its flows and session views use. Anything running under a background job (periodic AI reviews, extension jobs) is never activity: it neither keeps a session alive nor emits `feature.used`.
- **AI usage:** every model call the backend proxies emits one OpenPanel AI generation: model, provider, route slot, plan, tokens, cost, latency, time to first token and failure. Prompts and outputs are never sent (`privacyMode`).
- **Alerts:** failed cron checks and exhausted provider chains emit `backend_alert` with an `alert` property.
- **Identity:** every host event is sent under one stable random install id, which is both the OpenPanel profile and device, so a device's history does not split at sign-in. Whose install it is travels separately as `install.owner_observed` with a SHA-256 hash of the account id; AI usage is recorded under that same hash, so the two line up without either holding an email or raw account id. Every desktop event carries `source: desktop` (backend events carry `source: backend`), `channel` (`stable` or `prerelease`, from the build version), `app_version`, `os_type`, `os_release` and `arch`. No event carries a location.
- **Not collected on purpose:** prompts, model output, clipboard content, and screen content are never attached to events. Exception messages and stack traces are sent as the app produced them, so errors that embed user content (for example a provider error echoing a prompt) can carry it; fix such errors at the source.

The `Send Technical Diagnostics` setting is the single switch. It gates the analytics client. Development builds never send.

The client drops queued batches at send time once the setting turns off.

## First-party ingest route

The desktop host process does not talk to the analytics vendor directly. It posts PostHog-format batches to `https://api.nvm.fyi/api/ingest/batch/` (`src/backend/src/pages/api/ingest/batch.ts`), which:

- keeps the OpenPanel write client server-side, so the vendor can change without shipping an app,
- accepts a fixed set of event names from a real install id and drops everything else, rejects client-supplied person properties, location and ip,
- accepts `$pageview` only with a fixed `view` and a UUIDv7 `$session_id` and rebuilds it from those parts plus the host's common context,
- rate-limits per IP, caps batch and event size, and accepts gzip,
- translates accepted events to OpenPanel (`src/backend/src/lib/telemetry-openpanel.ts`) and answers 503 when OpenPanel is unavailable (or the client is not configured) so the app retries a few times; after that it drops the batch, so a long outage loses events instead of queueing them. A retried batch may repeat events that already landed,
- trims oversized exceptions (message to 2,000 characters, stack to the 50 frames nearest the throw) instead of dropping them,
- logs a per-batch summary (counts by event name) to Axiom,
- stops everything with `TELEMETRY_INGEST_ENABLED=false` in the Vercel environment (it answers success so installed apps stop retrying).

Backend events and AI usage are sent from the server and do not pass through this route.

## Website analytics

The public pages (`Layout.astro`: landing, pricing, legal) load the self-hosted Umami script, restricted to the production domains. The signed-in console (`ConsoleLayout.astro`, profile and admin) and `/invite` are not instrumented.

## Interpreting events

- Count active installs with `feature.used`, never with `operation_completed`: the latter includes extension loads, update polling and other housekeeping.
- Event counts are not call counts: an operation can emit both `operation_completed` and `feature.used`. `feature.used` is emitted once per feature per journey, so a wrapped operation (the sign-in IPC around the sign-in itself) counts once.
- `screen_view` measures exposure and `feature.used` measures action. Analyze paths with screen views and activity with `feature.used`.
- Compare `channel` before comparing releases; dev and nightly builds are `prerelease` and include the maintainers' own installs.
- Unknown values stay absent. Do not backfill a missing property from another event.

## Where it lives

- `src/native/internal/diag/analytics` owns the client, identity, consent, the closed event schema and the sender.
- `src/native/internal/diag` plugs into the operation seam and keeps the local support index.
- `src/native/internal/diag/timing` measures operations, command use and view actions.
- `src/backend/src/lib/error-tracking.ts` owns backend capture and per-request context; `src/backend/src/lib/ai-observability.ts` owns AI usage. Both send in the background and never delay a response.

## Local support lookup

Use **Show Recent Errors** in Command-K. Each row can copy an error reference or safe diagnostics. **Report a Problem** emits a `support_report` event. The index is `nevermind-diagnostics.json` in the app's logs directory: at most 100 records for seven days, written asynchronously.

An event ID or a flush is not delivery proof. Only finding the `support_ref` in OpenPanel proves remote availability.

## Configuration

- Backend: `OPENPANEL_API_URL`, `OPENPANEL_CLIENT_ID` and `OPENPANEL_CLIENT_SECRET` (a write client) in the Vercel environment. Without them the ingest route answers 503 and backend events are not sent.
- The OpenPanel instance runs in the Coolify `nvm` project on notlify; its dashboard is behind Cloudflare Access and its `/api` is public.

## Verification

The backend tests assert the translation of each desktop event shape, AI usage payloads, and the delivery and retry outcome of the OpenPanel client. Delivery to the real instance is validated against that instance.

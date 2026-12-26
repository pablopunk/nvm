import type { APIRoute } from 'astro';
import { log } from '../../../lib/log';
import { openPanelConfigFromEnv, sendToOpenPanel } from '../../../lib/openpanel';
import { clientIp, rateLimitIp, tooManyRequests } from '../../../lib/ratelimit';
import { countByEvent, readIngestBody, sanitizeBatch } from '../../../lib/telemetry-ingest';
import { toOpenPanelMessage } from '../../../lib/telemetry-openpanel';

const JSON_HEADERS = { 'Content-Type': 'application/json' };

// PostHog-compatible `/batch/` endpoint for the desktop app's host process.
// Accepted events are translated and forwarded to OpenPanel under the
// server-held client; everything else is dropped. `TELEMETRY_INGEST_ENABLED=false`
// is the emergency kill switch: it answers success so installed apps stop retrying.
export const POST: APIRoute = async ({ request }) => {
  if (process.env.TELEMETRY_INGEST_ENABLED === 'false') {
    return new Response(null, { status: 204 });
  }
  const decision = await rateLimitIp('ingest', clientIp(request), 120, '1 m');
  if (!decision.ok) return tooManyRequests(decision);
  const body = await readIngestBody(request);
  if (!body.ok) return new Response(null, { status: body.status });
  const batch = sanitizeBatch(body.value, Date.now());
  if (!batch) return new Response(null, { status: 400 });
  const config = openPanelConfigFromEnv();
  if (batch.events.length > 0 && !config) {
    // Answering success would make every app discard its events silently.
    log.error('telemetry_ingest_misconfigured', { reason: 'OPENPANEL_* is not set' });
    return new Response(null, { status: 503 });
  }
  if (batch.events.length > 0 && config) {
    const delivered = await sendToOpenPanel(batch.events.map(toOpenPanelMessage), config);
    // A 503 makes the app retry a few times; after that it drops the batch, so
    // a long OpenPanel outage loses events rather than queueing them forever.
    if (!delivered) {
      log.warn('telemetry_ingest_forward_failed', { events: batch.events.length });
      return new Response(null, { status: 503 });
    }
  }
  log.info('telemetry_ingest', {
    accepted: batch.events.length,
    dropped: batch.dropped,
    events: countByEvent(batch.events),
  });
  return new Response(JSON.stringify({ status: 1 }), { headers: JSON_HEADERS });
};

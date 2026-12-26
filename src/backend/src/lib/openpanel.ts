import { waitUntil } from '@vercel/functions';

// The self-hosted OpenPanel (op.notlify.app) is the single place for product
// usage, errors and AI usage. Its `/track` endpoint takes one message per
// request, authenticated by a write client that stays server-side.

export type OpenPanelConfig = {
  apiUrl: string;
  clientId: string;
  clientSecret: string;
  fetchImpl?: typeof fetch;
};

export type OpenPanelProperties = Record<string, unknown>;

export type OpenPanelMessage =
  | {
      type: 'track';
      payload: { name: string; profileId?: string; properties: OpenPanelProperties };
    }
  | { type: 'ai'; payload: Record<string, unknown> };

const SEND_TIMEOUT_MS = 8_000;
const SEND_CONCURRENCY = 8;
// Every request is server-to-server; naming the sender keeps it out of
// OpenPanel's bot filter and makes its own logs readable.
const USER_AGENT = 'nvm-backend/1.0';

export function openPanelConfigFromEnv(): OpenPanelConfig | null {
  const apiUrl = process.env.OPENPANEL_API_URL;
  const clientId = process.env.OPENPANEL_CLIENT_ID;
  const clientSecret = process.env.OPENPANEL_CLIENT_SECRET;
  if (!apiUrl || !clientId || !clientSecret) return null;
  return { apiUrl, clientId, clientSecret };
}

type SendOutcome = 'sent' | 'refused' | 'unavailable';

async function sendOne(message: OpenPanelMessage, config: OpenPanelConfig): Promise<SendOutcome> {
  const send = config.fetchImpl ?? fetch;
  try {
    const response = await send(`${config.apiUrl.replace(/\/+$/, '')}/track`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'User-Agent': USER_AGENT,
        'openpanel-client-id': config.clientId,
        'openpanel-client-secret': config.clientSecret,
      },
      body: JSON.stringify(message),
      signal: AbortSignal.timeout(SEND_TIMEOUT_MS),
    });
    if (response.ok) return 'sent';
    return response.status === 429 || response.status >= 500 ? 'unavailable' : 'refused';
  } catch {
    return 'unavailable';
  }
}

// True when nothing is left that a retry could still deliver. A message the
// server refuses (4xx) is never retried, so it does not count against delivery;
// a retried batch may repeat messages that already landed.
export async function sendToOpenPanel(
  messages: ReadonlyArray<OpenPanelMessage>,
  config: OpenPanelConfig,
): Promise<boolean> {
  let next = 0;
  let unavailable = 0;
  async function drainQueue() {
    while (next < messages.length) {
      const message = messages[next++]!;
      if ((await sendOne(message, config)) === 'unavailable') unavailable++;
    }
  }
  const workers = Array.from({ length: Math.min(SEND_CONCURRENCY, messages.length) }, drainQueue);
  await Promise.all(workers);
  return unavailable === 0;
}

const pending = new Set<Promise<unknown>>();

// Backend telemetry never blocks a response: each send is kept alive past the
// response with waitUntil, including sends that start after the response
// (a streamed completion settles its usage only when the stream ends).
export function sendInBackground(message: OpenPanelMessage) {
  const config = openPanelConfigFromEnv();
  if (!config) return;
  const delivery = sendToOpenPanel([message], config).finally(function forgetDelivery() {
    pending.delete(delivery);
  });
  pending.add(delivery);
  try {
    waitUntil(delivery);
  } catch {
    // Outside a Vercel request (tests, scripts) there is nothing to extend.
  }
}

export async function flushOpenPanel() {
  await Promise.allSettled([...pending]);
}

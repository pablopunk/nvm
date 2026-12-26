import assert from 'node:assert/strict';
import test from 'node:test';
import { sendToOpenPanel, type OpenPanelMessage } from './openpanel';
import { sanitizeBatch } from './telemetry-ingest';
import { toOpenPanelMessage } from './telemetry-openpanel';

const NOW = Date.parse('2026-10-30T12:00:00.000Z');
const INSTALL = '3f2b8c1e-9d4a-4e6b-8a1c-5d7e9f0a1b2c';
const SESSION = '0198a1b2-c3d4-7e5f-8a6b-7c8d9e0f1a2b';

function translate(input: Record<string, unknown>) {
  const events = sanitizeBatch({ batch: [{ distinct_id: INSTALL, timestamp: '2026-10-30T11:59:00.000Z', ...input }] }, NOW)!.events;
  assert.equal(events.length, 1);
  const message = toOpenPanelMessage(events[0]!);
  assert.equal(message.type, 'track');
  return message.payload as { name: string; profileId?: string; properties: Record<string, unknown> };
}

test('desktop events become app events of the install, without location', () => {
  const payload = translate({
    event: 'feature.used',
    properties: {
      feature: 'command.run',
      variant: 'app',
      app_version: '1.2.0',
      os_type: 'Darwin',
      os_release: '25.1.0',
      $session_id: SESSION,
    },
  });
  assert.equal(payload.name, 'feature.used');
  assert.equal(payload.profileId, INSTALL);
  assert.deepEqual(payload.properties, {
    feature: 'command.run',
    variant: 'app',
    app_version: '1.2.0',
    os_type: 'Darwin',
    os_release: '25.1.0',
    source: 'desktop',
    session_id: SESSION,
    __device: 'desktop',
    __deviceId: INSTALL,
    __os: 'macOS',
    __osVersion: '25.1.0',
    __geo: false,
    __timestamp: '2026-10-30T11:59:00.000Z',
  });
});

test('pageviews become screen views of the host-defined view', () => {
  const payload = translate({
    event: '$pageview',
    properties: { view: 'ai-chat', $session_id: SESSION },
  });
  assert.equal(payload.name, 'screen_view');
  assert.equal(payload.properties.__path, '/ai-chat');
  assert.equal(payload.properties.__title, 'ai-chat');
  assert.equal(payload.properties.$current_url, undefined);
});

test('exceptions keep their support reference, message and frames as flat text', () => {
  const current = translate({
    event: '$exception',
    properties: { support_ref: 'NVM-ABC123', component: 'ai.stream', message: 'boom', frames: ['a.go:1', 'b.go:2'] },
  });
  assert.equal(current.name, 'exception');
  assert.equal(current.properties.support_ref, 'NVM-ABC123');
  assert.equal(current.properties.message, 'boom');
  assert.equal(current.properties.frames, '["a.go:1","b.go:2"]');

  const legacy = translate({
    event: '$exception',
    properties: {
      support_ref: 'NVM-DEF456',
      $exception_list: [{ type: 'TypeError', value: 'bad', stacktrace: { frames: [{ filename: 'x.js' }] } }],
    },
  });
  assert.equal(legacy.properties.exception_type, 'TypeError');
  assert.equal(legacy.properties.message, 'bad');
  assert.equal(legacy.properties.frames, '[{"filename":"x.js"}]');
  assert.equal(legacy.properties.$exception_list, undefined);
});

test('sending uses the server-held client and reports what a retry could still deliver', async () => {
  const calls: Array<{ url: string; headers: Headers; body: OpenPanelMessage }> = [];
  const statuses = [200, 400, 503];
  const fetchImpl = (async (url: string, init: RequestInit) => {
    calls.push({ url, headers: new Headers(init.headers), body: JSON.parse(String(init.body)) });
    return new Response(null, { status: statuses[calls.length - 1] ?? 200 });
  }) as unknown as typeof fetch;
  const message: OpenPanelMessage = { type: 'track', payload: { name: 'app.launched', properties: {} } };
  const config = { apiUrl: 'https://op.example/api/', clientId: 'id', clientSecret: 'secret', fetchImpl };

  assert.equal(await sendToOpenPanel([message], config), true);
  assert.equal(calls[0]?.url, 'https://op.example/api/track');
  assert.equal(calls[0]?.headers.get('openpanel-client-id'), 'id');
  assert.equal(calls[0]?.headers.get('openpanel-client-secret'), 'secret');
  assert.equal(calls[0]?.body.type, 'track');
  // A refused message is dropped, not retried.
  assert.equal(await sendToOpenPanel([message], config), true);
  // An unavailable server asks the app to retry.
  assert.equal(await sendToOpenPanel([message], config), false);
});

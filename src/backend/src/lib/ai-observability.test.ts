import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import test from 'node:test';
import { aiGenerationPayload, type AiGeneration } from './ai-observability';

function generation(overrides: Partial<AiGeneration> = {}): AiGeneration {
  return {
    requestId: 'req_123',
    userId: 'user_01HX',
    model: 'anthropic/claude-sonnet-5.5',
    provider: 'openrouter',
    routeSlot: 'chat',
    plan: 'paid',
    client: { name: 'nevermind', version: '2.4.0', apiVersion: 3, platform: 'darwin', arch: 'arm64' },
    inputTokens: 812,
    outputTokens: 140,
    cachedInputTokens: 100,
    costUsd: 0.0123,
    status: 200,
    latencyMs: 1840,
    ttftMs: 320,
    ...overrides,
  };
}

test('an AI call is sent without content, under the hashed account', () => {
  const payload = aiGenerationPayload(generation());
  assert.equal(payload.kind, 'generation');
  assert.equal(payload.traceId, 'req_123');
  assert.equal(payload.privacyMode, true);
  assert.equal(payload.input, undefined);
  assert.equal(payload.output, undefined);
  assert.equal(payload.profileId, createHash('sha256').update('user_01HX').digest('hex'));
  assert.deepEqual(payload.usage, { inputTokens: 812, outputTokens: 140, cacheReadTokens: 100 });
  assert.equal(payload.cost, 0.0123);
  assert.equal(payload.timeToFirstTokenMs, 320);
  assert.equal(payload.error, undefined);
  assert.deepEqual(payload.properties, {
    plan: 'paid',
    route_slot: 'chat',
    app_version: '2.4.0',
    os_type: 'darwin',
    __geo: false,
  });
});

test('a failed upstream call is marked as an error', () => {
  const payload = aiGenerationPayload(generation({ status: 502, outputTokens: 0 }));
  assert.deepEqual(payload.error, { message: 'upstream status 502', httpStatus: 502 });
});

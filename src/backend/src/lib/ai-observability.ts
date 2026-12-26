import { createHash } from 'node:crypto';
import type { DesktopClient } from './compatibility';
import { sendInBackground } from './openpanel';

// One OpenPanel `ai` event per proxied model call: model, tokens, cost,
// latency and failure. Prompts and completions are never sent (`privacyMode`),
// and the account appears only as the SHA-256 hash the desktop's
// `install.owner_observed` already uses, so AI usage and installs line up.

export type AiGeneration = {
  requestId: string;
  userId: string;
  model: string;
  provider: string;
  routeSlot: string;
  plan: 'free' | 'paid';
  client: DesktopClient;
  inputTokens: number;
  outputTokens: number;
  cachedInputTokens?: number;
  cacheWriteInputTokens?: number;
  reasoningTokens?: number;
  costUsd: number;
  status: number;
  latencyMs: number;
  ttftMs?: number;
};

export function accountHash(userId: string) {
  return createHash('sha256').update(userId).digest('hex');
}

export function aiGenerationPayload(generation: AiGeneration): Record<string, unknown> {
  const failed = generation.status < 200 || generation.status >= 300;
  return {
    kind: 'generation',
    traceId: generation.requestId,
    name: generation.routeSlot,
    model: generation.model,
    provider: generation.provider,
    usage: {
      inputTokens: generation.inputTokens,
      outputTokens: generation.outputTokens,
      ...(generation.cachedInputTokens ? { cacheReadTokens: generation.cachedInputTokens } : {}),
      ...(generation.cacheWriteInputTokens ? { cacheWriteTokens: generation.cacheWriteInputTokens } : {}),
      ...(generation.reasoningTokens ? { reasoningTokens: generation.reasoningTokens } : {}),
    },
    cost: generation.costUsd,
    latencyMs: generation.latencyMs,
    ...(generation.ttftMs != null ? { timeToFirstTokenMs: generation.ttftMs } : {}),
    ...(failed ? { error: { message: `upstream status ${generation.status}`, httpStatus: generation.status } } : {}),
    privacyMode: true,
    profileId: accountHash(generation.userId),
    properties: {
      plan: generation.plan,
      route_slot: generation.routeSlot,
      ...(generation.client.version ? { app_version: generation.client.version } : {}),
      ...(generation.client.platform ? { os_type: generation.client.platform } : {}),
      __geo: false,
    },
  };
}

export function captureAiGeneration(generation: AiGeneration) {
  sendInBackground({ type: 'ai', payload: aiGenerationPayload(generation) });
}

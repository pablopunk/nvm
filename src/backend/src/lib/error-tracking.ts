import { AsyncLocalStorage } from 'node:async_hooks';
import { backendCommitSha } from './deployment-identity';
import { flushOpenPanel, sendInBackground } from './openpanel';

type RequestContext = Record<string, string | undefined>;
type EventProperties = Record<string, unknown>;

const BACKEND_PROFILE_ID = 'nvm-backend';
const MAX_MESSAGE_LENGTH = 2_000;
const MAX_STACK_LINES = 50;
const requestContext = new AsyncLocalStorage<RequestContext>();

function baseProperties(properties?: EventProperties): EventProperties {
  return {
    release: backendCommitSha() ?? process.env.VERCEL_GIT_COMMIT_SHA,
    environment: process.env.VERCEL_ENV ?? 'development',
    source: 'backend',
    ...requestContext.getStore(),
    ...properties,
    // The server's own location says nothing about anyone.
    __geo: false,
  };
}

function trackBackendEvent(name: string, properties?: EventProperties) {
  sendInBackground({
    type: 'track',
    payload: { name, profileId: BACKEND_PROFILE_ID, properties: baseProperties(properties) },
  });
}

export function runWithRequestContext<T>(
  context: RequestContext,
  task: () => T,
): T {
  return requestContext.run({ ...context }, task);
}

export function setRequestContext(values: RequestContext) {
  const store = requestContext.getStore();
  if (store) Object.assign(store, values);
}

function describeError(error: unknown) {
  if (!(error instanceof Error)) {
    return { exception_type: 'NonError', message: String(error).slice(0, MAX_MESSAGE_LENGTH) };
  }
  const frames = error.stack?.split("\n").slice(1, MAX_STACK_LINES + 1).map(function trimFrame(line) { return line.trim(); });
  return {
    exception_type: error.name,
    message: error.message.slice(0, MAX_MESSAGE_LENGTH),
    ...(frames?.length ? { frames: frames.join('\n') } : {}),
  };
}

// Backend exceptions share the desktop's `exception` event so one view shows both.
export function captureBackendException(
  error: unknown,
  properties?: EventProperties,
) {
  trackBackendEvent('exception', { ...describeError(error), ...properties });
}

// Operational alerts (failed cron checks, exhausted provider chains) are plain
// events so dashboards and notifications can filter on `alert`.
export function captureBackendAlert(
  alert: string,
  properties?: EventProperties,
) {
  trackBackendEvent('backend_alert', { alert, ...properties });
}

export function captureBackendRequest({
  durationMs,
  ...request
}: {
  route: string;
  method: string;
  status: number;
  durationMs: number;
}) {
  trackBackendEvent('backend_request', { ...request, duration_ms: durationMs });
}

export async function flushErrorTracking() {
  await flushOpenPanel();
}

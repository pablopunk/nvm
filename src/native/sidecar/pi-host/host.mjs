// The pi host: the agent runtime Nevermind starts as a child process. It speaks JSON lines on stdio with the app.
//
// The app owns the user, the tools that touch the computer and every approval. This process owns the conversation:
// the model, its reasoning, compaction, and the web tools of pi-web-access. A session lives as long as the process, so
// a chat keeps its context between turns ("durable"); the app starts one process per chat.
//
// App -> host, one JSON object per line:
//   {type:"prompt", id, baseUrl, token, headers, role, system, text, images, history, tools, workspaceDir, agentDir}
//   {type:"tool_result", callId, text, status, images, turnPrivate}   status: ran | failed | refused | cancelled
//     turnPrivate: the turn has read private data; the web tools are refused from then to the turn's end
//   {type:"abort"}
//   {type:"shutdown"}
// Host -> app:
//   {type:"ready"}
//   {type:"delta", text} {type:"reasoning", text}
//   {type:"step"}
//   {type:"native_tool", phase:"start"|"end", callId, name, args, isError}   a tool this process runs itself
//   {type:"tool_call", callId, name, arguments}                              a tool the app runs and judges
//   {type:"done", usage} {type:"error", message, code, status, retryAfter, body} {type:"aborted"}
//     code "backend_response": the backend refused the last model request; status, retryAfter and body are its answer
//     code "model_failed": the model's last step ended in a provider error, or empty after its resends

import readline from 'node:readline';
import path from 'node:path';
import fs from 'node:fs/promises';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);

const PROVIDER_ID = 'nevermind';
const COMPACTION_RESERVE_TOKENS = 16_384;
// NEVERMIND_PI_WEB=off loads no web extension and offers no web tools, for an evaluation that must reach nothing but
// the backend.
const WEB_OFF = process.env.NEVERMIND_PI_WEB === 'off';
const WEB_TOOLS = WEB_OFF ? [] : ['web_search', 'fetch_content'];
// FETCH_HOOK_APIS are the adapters that accept a custom fetch; the Google adapters refuse one.
// REFUSAL_STATUS finds a 4xx status in a provider error, as pi-ai writes it ("429: ..." or "(429)"), for the adapters
// whose requests the host cannot see.
const REFUSAL_STATUS = /(?:^|\()4\d\d(?:\)|:)/;
const TIMEOUT = /timed? ?out|timeout/i;
const FETCH_HOOK_APIS = new Set([
  'openai-completions', 'openai-responses', 'azure-openai-responses', 'openai-codex-responses', 'anthropic-messages',
  'mistral-conversations',
]);
const THINKING_LEVELS = new Set(['off', 'minimal', 'low', 'medium', 'high', 'xhigh', 'max']);
const ACTIVE_MODEL_TIMEOUT_MS = 15_000;
// EMPTY_STEP_RESENDS bounds how often a model step is sent again after the provider ended it without sending anything,
// as the app's own loop does (agent.EmptyStepResends). It is the only resend of a step: pi's own session retry is off,
// because it also resends a step after text or a tool call reached the app.
const EMPTY_STEP_RESENDS = 2;
const EMPTY_FINISH_MESSAGE = 'The model sent an empty response.';
const MAX_FAILURE_BODY_CHARS = 4096;

function send(message) {
  process.stdout.write(`${JSON.stringify(message)}\n`);
}

function fail(code, error) {
  send({ type: 'error', code, message: error instanceof Error ? error.message : String(error) });
}

let pi = null;
let piAi = null;
let session = null;
let sessionKey = '';
let turn = null; // the prompt in flight: { id, aborted, private }
const pendingCalls = new Map(); // callId -> resolve
const streamingArguments = new Map(); // contentIndex -> the arguments text the model has streamed so far
const argumentTexts = new Map(); // toolCallId -> the whole arguments text the model sent

const PRIVATE_TURN_WEB_REFUSAL =
  'This chat read private data in this turn, so web search and page fetches are off until the turn ends.';

async function libraries() {
  if (!pi) pi = await import('@earendil-works/pi-coding-agent');
  if (!piAi) piAi = await import('@earendil-works/pi-ai');
  return { pi, piAi };
}

function normalizeThinkingLevel(value) {
  return THINKING_LEVELS.has(value) ? value : 'off';
}

// The backend reads the role from `model` and the prompt size from `chars`, as the desktop app sends them.
async function fetchActiveModel(baseUrl, token, headers, role, chars) {
  const trimmed = baseUrl.replace(/\/$/, '');
  const query = new URLSearchParams();
  if (role) query.set('model', role);
  if (Number.isFinite(chars) && chars > 0) query.set('chars', String(Math.floor(chars)));
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), ACTIVE_MODEL_TIMEOUT_MS);
  try {
    const response = await fetch(`${trimmed}/api/v1/active-model${query.size ? `?${query}` : ''}`, {
      headers: { ...headers, Authorization: `Bearer ${token}` },
      signal: controller.signal,
    });
    if (response.status === 401) {
      const error = new Error('Sign in to Nevermind to use the assistant.');
      error.code = 'auth_required';
      throw error;
    }
    if (!response.ok) throw new Error(`The model request failed (${response.status}).`);
    return refuseBlockedRoute(await response.json());
  } finally {
    clearTimeout(timeout);
  }
}

// A route the backend marks as blocked by the free spend cap is refused before any request, as the app's own chat does.
function refuseBlockedRoute(descriptor) {
  if (descriptor?.notice === 'blocked' && descriptor?.noticeReason === 'free_spend_cap_reached') {
    const error = new Error('The route is paused by the free spend cap.');
    error.code = 'free_spend_cap_reached';
    throw error;
  }
  return descriptor;
}

function modelFor(descriptor, headers, role) {
  const window = descriptor.maxInputTokens
    ? Math.min(descriptor.contextWindow, descriptor.maxInputTokens)
    : descriptor.contextWindow;
  return {
    id: descriptor.id,
    name: descriptor.name,
    api: descriptor.api,
    provider: descriptor.provider,
    baseUrl: descriptor.baseUrl,
    reasoning: descriptor.reasoning,
    input: descriptor.input,
    cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 },
    contextWindow: window,
    maxTokens: descriptor.maxTokens,
    headers: {
      ...headers,
      ...(role ? { 'X-Nevermind-AI-Model': role } : {}),
      ...(descriptor.modelTier ? { 'X-Nevermind-AI-Model-Tier': descriptor.modelTier } : {}),
      ...(descriptor.creditKind ? { 'X-Nevermind-AI-Credit-Kind': descriptor.creditKind } : {}),
    },
  };
}

// registerProvider makes the app's backend a pi provider. A model whose API the provider does not speak natively goes
// through pi-ai's compatibility adapters, as it does in 1.x.
async function registerBackend(modelRuntime, descriptor, model) {
  const compatibility = await import('@earendil-works/pi-ai/compat');
  const native = modelRuntime.getRegisteredNativeProvider(PROVIDER_ID);
  const nativeApis = new Set(native?.getModels().map((m) => m.api) ?? []);
  modelRuntime.registerProvider(PROVIDER_ID, {
    name: 'Nevermind',
    api: descriptor.api,
    baseUrl: descriptor.baseUrl,
    models: [model],
    streamSimple(m, context, options) {
      const owner = turn;
      const recorded = FETCH_HOOK_APIS.has(m.api) ? { ...options, fetch: recordRefusals(options?.fetch, owner) } : options;
      const openStep = () => {
        if (owner) owner.refusal = null;
        if (native && nativeApis.has(m.api)) return native.streamSimple(m, context, recorded);
        const adapter = compatibility.getApiProvider(m.api);
        if (!adapter) throw new Error(`No pi API adapter is registered for "${m.api}".`);
        return adapter.streamSimple(m, context, recorded);
      };
      return resendEmptySteps(openStep, {
        stopped: () => Boolean(options?.signal?.aborted || owner?.aborted),
        refused: (event) => Boolean(owner?.refusal) || REFUSAL_STATUS.test(event.error?.errorMessage ?? ''),
      });
    },
  });
}

// recordRefusals wraps the fetch of a model request so the turn keeps the backend's answer when it refuses one: its
// status, Retry-After and error body. The app then shows the same notice as for its own requests.
function recordRefusals(baseFetch, owner) {
  return async (input, init) => {
    const response = await (baseFetch ?? globalThis.fetch)(input, init);
    if (!owner) return response;
    owner.refusal = response.ok ? null : await refusalOf(response);
    return response;
  };
}

// refusalOf is what the app needs of a refused model request to show its notice.
async function refusalOf(response) {
  const body = await response.clone().text().catch(() => '');
  return { status: response.status, retryAfter: response.headers.get('retry-after') ?? '', body: body.slice(0, MAX_FAILURE_BODY_CHARS) };
}

// sendsOutput reports whether a step's event carries what the model sent: a piece of text or reasoning that is not
// empty, or a tool call. An opened block with nothing in it, such as an empty message item, is no output.
function sendsOutput(event) {
  if (event.type === 'text_delta' || event.type === 'thinking_delta') return event.delta !== '';
  return event.type.startsWith('toolcall_');
}

// isEmptyStepEnd reports whether the last event of a step that sent nothing ends it in a way worth sending again: a
// clean finish with nothing, or a failure of the stream itself, such as the provider's empty response, a stream that
// ended without a finish or a dropped connection. A request the backend refused (refused(event)), a timeout, which
// would only make the user wait again, and a stop are final.
function isEmptyStepEnd(event, refused) {
  if (event.type === 'done') return true;
  const message = event.error?.errorMessage ?? '';
  return event.type === 'error' && event.error?.stopReason === 'error' && !refused(event) && !TIMEOUT.test(message);
}

// emptyStepFailure is the error event of a step that stayed empty after its resends.
function emptyStepFailure(event) {
  if (event.type === 'error') return event;
  return { type: 'error', reason: 'error', error: { ...event.message, stopReason: 'error', errorMessage: EMPTY_FINISH_MESSAGE } };
}

// resendEmptySteps streams the step openStep opens. A step that ends empty or fails, before it sent any text, reasoning
// or tool call, is opened again, up to EMPTY_STEP_RESENDS times, unless stopped() says the turn was stopped or
// refused() says the backend refused the request; a step that stays empty ends with an error. Nothing of such a step
// reached the model's history or the app.
function resendEmptySteps(openStep, { stopped, refused }) {
  const out = piAi.createAssistantMessageEventStream();
  (async () => {
    for (let resends = 0; ; resends++) {
      const held = [];
      let sent = false;
      let resend = false;
      for await (const event of openStep()) {
        sent ||= sendsOutput(event);
        if (!sent && isEmptyStepEnd(event, refused)) {
          resend = resends < EMPTY_STEP_RESENDS && !stopped();
          if (!resend) out.push(emptyStepFailure(event));
          break;
        }
        if (!sent && event.type === 'start') {
          held.push(event);
          continue;
        }
        for (const early of held.splice(0)) out.push(early);
        out.push(event);
      }
      if (!resend) {
        out.end();
        return;
      }
    }
  })().catch((error) => {
    out.push({ type: 'error', reason: 'error', error: failedMessage(error) });
    out.end();
  });
  return out;
}

// failedMessage is the assistant message of a step whose stream threw instead of reporting its error.
function failedMessage(error) {
  return {
    role: 'assistant',
    content: [],
    stopReason: 'error',
    errorMessage: error instanceof Error ? error.message : String(error),
    timestamp: Date.now(),
  };
}

// lastStepFailure is the provider error the reply's last step ended with, after pi's own retries, or null.
function lastStepFailure(active) {
  const last = active.agent?.state?.messages?.at(-1);
  return last?.role === 'assistant' && last.stopReason === 'error' ? last.errorMessage || 'The model failed.' : null;
}

function compactionSettings(model) {
  return {
    enabled: true,
    reserveTokens: COMPACTION_RESERVE_TOKENS,
    keepRecentTokens: Math.min(
      pi.DEFAULT_COMPACTION_SETTINGS.keepRecentTokens,
      Math.max(1, Math.floor(model.contextWindow - COMPACTION_RESERVE_TOKENS - 1)),
    ),
  };
}

// hostTools are the app's tools as pi tools: a call is sent to the app, which checks its policy, asks the user when the
// tool needs it, runs it, and answers with the text the model reads.
function hostTools(definitions) {
  return definitions.map((definition) =>
    pi.defineTool({
      name: definition.name,
      label: definition.label || definition.name,
      description: definition.description,
      parameters: piAi.Type.Unsafe(definition.parameters),
      async execute(toolCallId, params, signal) {
        const result = await new Promise((resolve) => {
          pendingCalls.set(toolCallId, resolve);
          signal?.addEventListener('abort', () => resolve({ text: 'Stopped before it ran.', status: 'cancelled' }), {
            once: true,
          });
          send({ type: 'tool_call', callId: toolCallId, name: definition.name, arguments: params });
        });
        pendingCalls.delete(toolCallId);
        // A call that did not run is an error to the model, with the reason the app gave it.
        if (result.status !== 'ran') throw new Error(result.text);
        // Pictures come only when the model's route takes images; they follow the text the model always reads.
        return { content: [{ type: 'text', text: result.text }, ...images(result.images)], details: { status: 'ran' } };
      },
    }),
  );
}

// ambiguousArgumentKeys reads the arguments text the model sent and returns why it reads two ways: an object, at any
// depth, with a key twice or two keys that differ only by case, which a parser resolves by keeping one. It returns
// null for unambiguous text, and leaves text that is not JSON to the parser.
function ambiguousArgumentKeys(text) {
  let at = 0;
  const skipSpace = () => {
    while (at < text.length && ' \t\n\r'.includes(text[at])) at++;
  };
  const readString = () => {
    if (text[at] !== '"') throw new Error('not a string');
    const start = at++;
    while (at < text.length && text[at] !== '"') at += text[at] === '\\' ? 2 : 1;
    at++;
    return JSON.parse(text.slice(start, at));
  };
  const readObject = () => {
    at++;
    const seen = new Map();
    for (;;) {
      skipSpace();
      if (at >= text.length) return null;
      if (text[at] === '}') return (at++, null);
      const key = readString();
      const folded = key.toUpperCase().toLowerCase();
      if (seen.has(folded)) return `the keys "${seen.get(folded)}" and "${key}" name one field`;
      seen.set(folded, key);
      skipSpace();
      at++;
      const problem = readValue();
      if (problem) return problem;
      skipSpace();
      if (text[at] === ',') at++;
    }
  };
  const readArray = () => {
    at++;
    for (;;) {
      skipSpace();
      if (at >= text.length) return null;
      if (text[at] === ']') return (at++, null);
      const problem = readValue();
      if (problem) return problem;
      skipSpace();
      if (text[at] === ',') at++;
    }
  };
  const readValue = () => {
    skipSpace();
    if (text[at] === '{') return readObject();
    if (text[at] === '[') return readArray();
    if (text[at] === '"') return (readString(), null);
    while (at < text.length && !',]} \t\n\r'.includes(text[at])) at++;
    return null;
  };
  try {
    return readValue();
  } catch {
    return null;
  }
}

// guardToolCalls is the host's own pi extension. Before any tool runs it refuses arguments that read two ways, and,
// once the app said the turn read private data, the web tools, which would send what the model read off the device.
function guardToolCalls(api) {
  api.on('tool_call', (event) => {
    const ambiguity = ambiguousArgumentKeys(argumentTexts.get(event.toolCallId) ?? '');
    if (ambiguity) return { block: true, reason: `Tool arguments must be one unambiguous JSON object: ${ambiguity}.` };
    if (turn?.private && WEB_TOOLS.includes(event.toolName)) return { block: true, reason: PRIVATE_TURN_WEB_REFUSAL };
    return undefined;
  });
}

// recordArgumentsText keeps the arguments text of each tool call as the model streamed it, before pi parses it.
function recordArgumentsText(update) {
  if (update.type === 'toolcall_start') streamingArguments.set(update.contentIndex, '');
  else if (update.type === 'toolcall_delta') {
    streamingArguments.set(update.contentIndex, (streamingArguments.get(update.contentIndex) ?? '') + update.delta);
  } else if (update.type === 'toolcall_end') {
    argumentTexts.set(update.toolCall.id, streamingArguments.get(update.contentIndex) ?? '');
    streamingArguments.delete(update.contentIndex);
  }
}

async function resourceLoader({ agentDir, workspaceDir, settingsManager, system }) {
  const webAccess = WEB_OFF ? [] : [path.dirname(require.resolve('pi-web-access/package.json'))];
  const loader = new pi.DefaultResourceLoader({
    agentDir,
    cwd: workspaceDir,
    settingsManager,
    additionalExtensionPaths: webAccess,
    extensionFactories: [{ name: 'nevermind-tool-guard', factory: guardToolCalls, hidden: true }],
    disabledBuiltinExtensions: ['codemode', 'mcp', 'tool-search'],
    noExtensions: true,
    noSkills: true,
    noPromptTemplates: true,
    noThemes: true,
    noContextFiles: true,
    systemPrompt: system,
  });
  await loader.reload();
  const errors = loader.getExtensions().errors;
  if (errors.length > 0) throw new Error(`The web tools failed to load: ${errors[0].error}`);
  return loader;
}

async function createSession(prompt) {
  await libraries();
  const { agentDir, workspaceDir } = prompt;
  await fs.mkdir(agentDir, { recursive: true });
  await fs.mkdir(workspaceDir, { recursive: true });
  const descriptor = await fetchActiveModel(prompt.baseUrl, prompt.token, prompt.headers, prompt.role, prompt.chars);
  const model = modelFor(descriptor, prompt.headers, prompt.role);
  const modelRuntime = await pi.ModelRuntime.create({
    authPath: path.join(agentDir, 'auth.json'),
    modelsPath: null,
    allowModelNetwork: false,
  });
  await registerBackend(modelRuntime, descriptor, model);
  await modelRuntime.setRuntimeApiKey(PROVIDER_ID, prompt.token);
  const settingsManager = pi.SettingsManager.inMemory({
    compaction: compactionSettings(model),
    // resendEmptySteps is the one resend of a step; pi's retry would also resend after output reached the app.
    retry: { enabled: false },
  });
  const loader = await resourceLoader({ agentDir, workspaceDir, settingsManager, system: prompt.system });
  const customTools = hostTools(prompt.tools || []);
  const allowed = [...customTools.map((tool) => tool.name), ...WEB_TOOLS];
  const created = await pi.createAgentSession({
    cwd: workspaceDir,
    agentDir,
    model,
    thinkingLevel: normalizeThinkingLevel(descriptor.thinkingLevel),
    modelRuntime,
    resourceLoader: loader,
    noTools: 'builtin',
    tools: allowed,
    customTools,
    sessionManager: pi.SessionManager.inMemory(workspaceDir),
    settingsManager,
  });
  const missing = WEB_TOOLS.filter((name) => !created.session.agent.state.tools.some((tool) => tool.name === name));
  if (missing.length > 0) {
    created.session.dispose?.();
    throw new Error(`The web tools failed to load: ${missing.join(', ')}`);
  }
  created.session.subscribe(onSessionEvent);
  return { session: created.session, modelRuntime };
}

let runtime = null;

function onSessionEvent(event) {
  if (!turn) return;
  if (event.type === 'message_update' && event.assistantMessageEvent) recordArgumentsText(event.assistantMessageEvent);
  if (event.type === 'message_update' && event.assistantMessageEvent?.type === 'text_delta') {
    send({ type: 'delta', text: event.assistantMessageEvent.delta });
  } else if (event.type === 'message_update' && event.assistantMessageEvent?.type === 'thinking_delta') {
    send({ type: 'reasoning', text: event.assistantMessageEvent.delta });
  } else if (event.type === 'turn_start') {
    send({ type: 'step' });
  } else if (event.type === 'tool_execution_start' && WEB_TOOLS.includes(event.toolName)) {
    send({ type: 'native_tool', phase: 'start', callId: event.toolCallId, name: event.toolName, args: event.args });
  } else if (event.type === 'tool_execution_end' && WEB_TOOLS.includes(event.toolName)) {
    send({ type: 'native_tool', phase: 'end', callId: event.toolCallId, name: event.toolName, isError: Boolean(event.isError) });
  }
}

function sessionKeyOf(prompt) {
  return JSON.stringify([prompt.baseUrl, prompt.role, prompt.system, (prompt.tools || []).map((t) => t.name)]);
}

function images(list) {
  return (list || []).map((image) => ({ type: 'image', data: image.data, mimeType: image.mimeType }));
}

// ensureSession makes the session of a request ready. A session that already exists is kept, after the route of this
// request's size is checked, so a blocked route is refused on every turn.
async function ensureSession(prompt) {
  const key = sessionKeyOf(prompt);
  if (!session || sessionKey !== key) {
    session?.dispose?.();
    session = null;
    runtime = await createSession(prompt);
    session = runtime.session;
    sessionKey = key;
    return;
  }
  await fetchActiveModel(prompt.baseUrl, prompt.token, prompt.headers, prompt.role, prompt.chars);
  await runtime.modelRuntime.setRuntimeApiKey(PROVIDER_ID, prompt.token);
}

// handlePrepare readies the session without a prompt, so the first reply does not pay for it.
async function handlePrepare(request) {
  if (turn) return fail('busy', 'A reply is already running.');
  turn = { id: request.id, aborted: false };
  try {
    await ensureSession(request);
    send({ type: 'prepared', id: request.id });
  } catch (error) {
    fail(error?.code || 'failed', error);
  } finally {
    turn = null;
  }
}

async function handlePrompt(prompt) {
  if (turn) return fail('busy', 'A reply is already running.');
  turn = { id: prompt.id, aborted: false, private: false };
  try {
    await ensureSession(prompt);
    if (turn.aborted) return send({ type: 'aborted' });
    const text = prompt.history ? `${prompt.history}\n\n${prompt.text}` : prompt.text;
    await session.prompt(text, { images: images(prompt.images) });
    const failure = lastStepFailure(session);
    if (turn.aborted) send({ type: 'aborted' });
    else if (failure) reportStepFailure(failure, turn.refusal);
    else send({ type: 'done', usage: usageOf(session) });
  } catch (error) {
    if (turn?.aborted || /abort/i.test(String(error?.name || error?.message))) send({ type: 'aborted' });
    else fail(error?.code || 'failed', error);
  } finally {
    turn = null;
    streamingArguments.clear();
    argumentTexts.clear();
  }
}

// reportStepFailure ends a reply whose last step failed: with the backend's answer when it refused the request, so the
// app shows its notice, and as model_failed when the provider failed.
function reportStepFailure(message, refusal) {
  if (refusal) send({ type: 'error', code: 'backend_response', message, ...refusal });
  else fail('model_failed', message);
}

function usageOf(active) {
  try {
    const stats = active.getSessionStats?.();
    return { inputTokens: stats?.tokens?.input ?? 0, outputTokens: stats?.tokens?.output ?? 0 };
  } catch {
    return { inputTokens: 0, outputTokens: 0 };
  }
}

async function abort() {
  if (!turn) return;
  turn.aborted = true;
  for (const resolve of pendingCalls.values()) resolve({ text: 'Stopped before it ran.', status: 'cancelled' });
  await session?.abort?.();
}

// answerToolCall hands the app's answer to the waiting tool. A turn the answer marks private stays private to its end.
function answerToolCall(message) {
  if (message.turnPrivate && turn) turn.private = true;
  pendingCalls.get(message.callId)?.({ text: message.text, status: message.status, images: message.images });
}

const lines = readline.createInterface({ input: process.stdin });
lines.on('line', (line) => {
  let message;
  try {
    message = JSON.parse(line);
  } catch {
    return fail('protocol', 'A line was not JSON.');
  }
  if (message.type === 'prompt') void handlePrompt(message);
  else if (message.type === 'prepare') void handlePrepare(message);
  else if (message.type === 'tool_result') answerToolCall(message);
  else if (message.type === 'abort') void abort();
  else if (message.type === 'shutdown') {
    session?.dispose?.();
    process.exit(0);
  }
});
lines.on('close', () => {
  session?.dispose?.();
  process.exit(0);
});
process.on('uncaughtException', (error) => fail('crashed', error));
process.on('unhandledRejection', (error) => fail('crashed', error));

send({ type: 'ready' });

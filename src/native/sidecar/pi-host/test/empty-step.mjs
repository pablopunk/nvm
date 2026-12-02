// Empty-step test of the pi host against a fake backend. A step the provider ends empty, before any output, is sent
// again at most twice, whether it ends with the provider's empty response or a clean finish with nothing; a step that
// stays empty ends the reply with model_failed. A stream that fails before any output is sent again too. A step that
// sent output is never sent again, a refused request ends with the backend's answer, and a Stop while the session gets
// ready sends no model request. A Responses message item with no text is no output, a Google route works without the
// fetch hook, and NEVERMIND_PI_WEB=off offers no web tool.
// Run by hand: node test/empty-step.mjs (after npm ci). It needs no network and no account.
import { spawn } from 'node:child_process';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import readline from 'node:readline';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const failures = [];
const expect = (ok, what) => ok || failures.push(what);

const chunk = (delta, finish = null) => ({
  id: 'c1', object: 'chat.completion.chunk', created: 1, model: 'fake', choices: [{ index: 0, delta, finish_reason: finish }],
});
const toolCall = (id, name, args) => [
  chunk({ role: 'assistant', tool_calls: [{ index: 0, id, type: 'function', function: { name, arguments: args } }] }),
  chunk({}, 'tool_calls'),
];
const answer = (text) => [chunk({ role: 'assistant', content: text }), chunk({}, 'stop')];
// EMPTY is the frame the production Fast route sends for an empty step, recorded on 2026-12-02. It ends the stream.
const EMPTY = {
  id: 'gen-1', object: 'chat.completion.chunk', created: 1, model: 'google/gemini-2.5-flash-lite', provider: 'Google AI Studio', choices: [],
  error: { code: 502, message: 'Provider returned an empty response', metadata: { error_type: 'provider_unavailable' } },
};
// EMPTY_FINISH is a step that finishes cleanly with nothing.
const EMPTY_FINISH = [chunk({ role: 'assistant', content: '' }, 'stop')];
// partialThenEmpty sends text, then the provider's empty response: output reached the app, so it is never sent again.
const partialThenEmpty = { frames: [chunk({ role: 'assistant', content: 'Your clip' })], end: EMPTY };
// partialThenServerError sends text, then an error pi's own session retry would resend after.
const partialThenServerError = { frames: [chunk({ role: 'assistant', content: 'Your clip' })], end: { error: { code: 502, message: 'Internal server error' } } };
// cutBeforeOutput opens a reply and ends the stream without a finish.
const cutBeforeOutput = { frames: [chunk({ role: 'assistant' })], end: null };
const refused = (status, type) => ({ status, body: { error: { type, message: 'refused' } }, retryAfter: status === 429 ? '7' : undefined });

// respond answers one model request with reply: frames, the empty frame, a refusal, or a function that writes the
// answer itself in another wire format.
function respond(response, reply) {
  if (typeof reply === 'function') return reply(response);
  if (reply?.status) {
    response.writeHead(reply.status, { 'Content-Type': 'application/json', ...(reply.retryAfter ? { 'Retry-After': reply.retryAfter } : {}) });
    return response.end(JSON.stringify(reply.body));
  }
  response.writeHead(200, { 'Content-Type': 'text/event-stream' });
  if (reply === EMPTY) return response.end(`data: ${JSON.stringify(EMPTY)}\n\n`);
  const frames = reply?.frames ?? reply ?? answer('done');
  for (const piece of frames) response.write(`data: ${JSON.stringify(piece)}\n\n`);
  if (reply?.end) return response.end(`data: ${JSON.stringify(reply.end)}\n\n`);
  if (reply?.end === null) return response.end();
  response.end('data: [DONE]\n\n');
}

// runTurn plays replies, one per model request, answers the host's tool calls with the clipboard, and returns the
// bodies of the model requests and the host's events. With stopWhileReady, the app stops the reply while the active
// model lookup is still answering.
async function runTurn(replies, { stopWhileReady = false, api = 'openai-completions', env = {} } = {}) {
  const bodies = [];
  let release = () => {};
  const server = http.createServer(async (request, response) => {
    if (request.url.startsWith('/api/v1/active-model')) {
      if (stopWhileReady) {
        child.stdin.write('{"type":"abort"}\n');
        await new Promise((resolve) => (release = resolve));
      }
      const { port } = server.address();
      response.setHeader('Content-Type', 'application/json');
      return response.end(JSON.stringify({
        id: 'fake', name: 'Fake', api, provider: 'nevermind',
        baseUrl: `http://127.0.0.1:${port}/v1`, reasoning: false, input: ['text'], contextWindow: 32000, maxTokens: 2000,
      }));
    }
    let body = '';
    request.on('data', (part) => (body += part));
    request.on('end', () => {
      bodies.push(body);
      respond(response, replies[bodies.length - 1]);
    });
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const { port } = server.address();
  const child = spawn(process.env.PI_NODE || 'node', [process.env.PI_HOST || path.join(here, '..', 'host.mjs')], {
    stdio: ['pipe', 'pipe', 'inherit'],
    env: { ...process.env, ...env },
  });
  const events = [];
  const lines = readline.createInterface({ input: child.stdout });
  const settled = new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error('timed out; events: ' + JSON.stringify(events))), 60000);
    lines.on('line', (line) => {
      const event = JSON.parse(line);
      events.push(event);
      if (event.type === 'ready') {
        child.stdin.write(JSON.stringify({
          type: 'prompt', id: 't1', baseUrl: `http://127.0.0.1:${port}`, token: 'test-token', headers: {}, role: '', system: 'Be brief.',
          text: 'what is on my clipboard', images: [],
          tools: [{ name: 'read_clipboard', label: 'Reading the clipboard', description: 'Reads the clipboard.', parameters: { type: 'object', additionalProperties: true } }],
          workspaceDir: path.join(os.tmpdir(), 'pi-host-empty', 'work'), agentDir: path.join(os.tmpdir(), 'pi-host-empty', 'agent'),
        }) + '\n');
        if (stopWhileReady) setTimeout(() => release(), 500);
      }
      if (event.type === 'tool_call') {
        child.stdin.write(JSON.stringify({ type: 'tool_result', callId: event.callId, text: 'Violet Kangaroo 2398', status: 'ran' }) + '\n');
      }
      if (event.type === 'done' || event.type === 'error' || event.type === 'aborted') {
        clearTimeout(timer);
        resolve();
      }
    });
  });
  try {
    await settled;
  } finally {
    child.stdin.write('{"type":"shutdown"}\n');
    server.close();
  }
  return { bodies, events };
}

const read = toolCall('call_1', 'read_clipboard', '{}');
const replyText = (events) => events.filter((event) => event.type === 'delta').map((event) => event.text).join('');
const many = (reply) => Array.from({ length: 9 }, () => reply);

for (const [name, empty] of [['empty response', EMPTY], ['empty finish', EMPTY_FINISH]]) {
  const resent = await runTurn([read, empty, empty, answer('It says Violet Kangaroo 2398.')]);
  expect(resent.bodies.length === 4, `${name} resent: the model was asked ${resent.bodies.length} times, want 4`);
  expect(resent.bodies[3] === resent.bodies[1], `${name} resent: the step is sent again as it was`);
  expect(resent.events.at(-1)?.type === 'done', `${name} resent: the reply ended with ${JSON.stringify(resent.events.at(-1))}`);
  expect(replyText(resent.events).includes('Violet Kangaroo 2398'), `${name} resent: the reply uses the tool result`);

  const stayed = await runTurn([read, ...many(empty)]);
  const last = stayed.events.at(-1);
  expect(stayed.bodies.length === 4, `${name} stayed: the model was asked ${stayed.bodies.length} times, want 4 (two resends at most)`);
  expect(last?.type === 'error' && last.code === 'model_failed', `${name} stayed: the reply ended with ${JSON.stringify(last)}`);
}

for (const [name, reply] of [['partial empty', partialThenEmpty], ['partial server error', partialThenServerError]]) {
  const partial = await runTurn([read, reply, ...many(answer('again'))]);
  expect(partial.bodies.length === 2, `${name}: the model was asked ${partial.bodies.length} times, want 2: output already reached the app`);
  expect(replyText(partial.events) === 'Your clip', `${name}: the app got ${JSON.stringify(replyText(partial.events))} once`);
  expect(partial.events.at(-1)?.code === 'model_failed', `${name}: the reply ended with ${JSON.stringify(partial.events.at(-1))}`);
}

for (const [status, type] of [[402, 'insufficient_credits'], [429, 'rate_limited']]) {
  const refusal = await runTurn([read, refused(status, type), ...many(answer('again'))]);
  const last = refusal.events.at(-1);
  expect(refusal.bodies.length === 2, `${status}: the model was asked ${refusal.bodies.length} times, want 2`);
  expect(last?.code === 'backend_response' && last.status === status && last.body.includes(type),
    `${status}: the reply ended with ${JSON.stringify(last)}`);
  expect(status !== 429 || last?.retryAfter === '7', `${status}: the Retry-After reached the app: ${JSON.stringify(last)}`);
}

const stopped = await runTurn([answer('never')], { stopWhileReady: true });
expect(stopped.bodies.length === 0, `stopped: the model was asked ${stopped.bodies.length} times after Stop, want 0`);
expect(stopped.events.at(-1)?.type === 'aborted', `stopped: the reply ended with ${JSON.stringify(stopped.events.at(-1))}`);

for (const [name, failure] of [['cut before output', cutBeforeOutput], ['server error before output', { frames: [], end: { error: { code: 502, message: 'Internal server error' } } }]]) {
  const recovered = await runTurn([read, failure, answer('It says Violet Kangaroo 2398.')]);
  expect(recovered.bodies.length === 3, `${name}: the model was asked ${recovered.bodies.length} times, want 3`);
  expect(replyText(recovered.events).includes('Violet Kangaroo 2398'), `${name}: the reply uses the tool result`);
}

// The Responses wire: a message item with no text is no output, so the step is sent again.
const responsesEvents = (text) => [
  { type: 'response.created', response: { id: 'r1', object: 'response', status: 'in_progress', output: [] } },
  { type: 'response.output_item.added', output_index: 0, item: { id: 'm1', type: 'message', role: 'assistant', status: 'in_progress', content: [] } },
  { type: 'response.content_part.added', item_id: 'm1', output_index: 0, content_index: 0, part: { type: 'output_text', text: '', annotations: [] } },
  ...(text ? [{ type: 'response.output_text.delta', item_id: 'm1', output_index: 0, content_index: 0, delta: text }] : []),
  { type: 'response.output_text.done', item_id: 'm1', output_index: 0, content_index: 0, text },
  { type: 'response.output_item.done', output_index: 0, item: { id: 'm1', type: 'message', role: 'assistant', status: 'completed', content: [{ type: 'output_text', text, annotations: [] }] } },
  { type: 'response.completed', response: { id: 'r1', object: 'response', status: 'completed', output: [{ id: 'm1', type: 'message', role: 'assistant', status: 'completed', content: [{ type: 'output_text', text, annotations: [] }] }], usage: { input_tokens: 1, output_tokens: 1, total_tokens: 2 } } },
];
const responsesReply = (text) => (response) => {
  response.writeHead(200, { 'Content-Type': 'text/event-stream' });
  for (const event of responsesEvents(text)) response.write(`event: ${event.type}\ndata: ${JSON.stringify(event)}\n\n`);
  response.end();
};
const responses = await runTurn([responsesReply(''), responsesReply('Hello there.')], { api: 'openai-responses' });
expect(responses.bodies.length === 2, `responses: the model was asked ${responses.bodies.length} times, want 2`);
expect(replyText(responses.events) === 'Hello there.', `responses: the reply was ${JSON.stringify(replyText(responses.events))}`);

// A Google route takes no custom fetch: its request still reaches the backend and its reply streams.
const googleReply = (response) => {
  response.writeHead(200, { 'Content-Type': 'text/event-stream' });
  response.end(`data: ${JSON.stringify({ candidates: [{ content: { role: 'model', parts: [{ text: 'Hello from Gemini.' }] }, finishReason: 'STOP', index: 0 }], usageMetadata: { promptTokenCount: 1, candidatesTokenCount: 1, totalTokenCount: 2 } })}\r\n\r\n`);
};
const google = await runTurn([googleReply], { api: 'google-generative-ai' });
expect(google.bodies.length === 1, `google: the model was asked ${google.bodies.length} times, want 1: ${JSON.stringify(google.events.at(-1))}`);
expect(replyText(google.events) === 'Hello from Gemini.', `google: the reply was ${JSON.stringify(google.events.at(-1))}`);

// The evaluation's switch: no web extension, and no web tool offered to the model.
const offline = await runTurn([answer('done')], { env: { NEVERMIND_PI_WEB: 'off' } });
expect(offline.events.at(-1)?.type === 'done', `web off: the reply ended with ${JSON.stringify(offline.events.at(-1))}`);
expect(!/web_search|fetch_content/.test(offline.bodies[0] ?? ''), 'web off: the model was offered a web tool');
const online = await runTurn([answer('done')]);
expect(/fetch_content/.test(online.bodies[0] ?? ''), 'web on: the model was not offered fetch_content');

console.log(JSON.stringify({ failures }));
if (failures.length > 0) process.exitCode = 1;

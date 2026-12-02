// Empty-step test of the pi host against a fake backend. The step after a tool result that the provider ends with an
// empty response, as the production Fast route does now and then, is sent again; a step that stays empty ends the reply
// with the model_failed error, never with a reply that has no text.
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
// EMPTY is the frame the production Fast route sends for an empty step, recorded on 2026-12-02.
const EMPTY = {
  id: 'gen-1', object: 'chat.completion.chunk', created: 1, model: 'google/gemini-2.5-flash-lite', provider: 'Google AI Studio', choices: [],
  error: { code: 502, message: 'Provider returned an empty response', metadata: { error_type: 'provider_unavailable' } },
};

// runTurn plays replies, one per model request, answers the host's tool calls with answerCall, and returns the bodies
// of the model requests and the host's events.
async function runTurn(replies, answerCall) {
  const bodies = [];
  const server = http.createServer((request, response) => {
    if (request.url.startsWith('/api/v1/active-model')) {
      const { port } = server.address();
      response.setHeader('Content-Type', 'application/json');
      return response.end(JSON.stringify({
        id: 'fake', name: 'Fake', api: 'openai-completions', provider: 'nevermind',
        baseUrl: `http://127.0.0.1:${port}/v1`, reasoning: false, input: ['text'], contextWindow: 32000, maxTokens: 2000,
      }));
    }
    let body = '';
    request.on('data', (part) => (body += part));
    request.on('end', () => {
      bodies.push(body);
      response.writeHead(200, { 'Content-Type': 'text/event-stream' });
      const reply = replies[bodies.length - 1] ?? answer('done');
      if (reply === EMPTY) return response.end(`data: ${JSON.stringify(EMPTY)}\n\n`);
      for (const piece of reply) response.write(`data: ${JSON.stringify(piece)}\n\n`);
      response.end('data: [DONE]\n\n');
    });
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const { port } = server.address();
  const child = spawn(process.env.PI_NODE || 'node', [process.env.PI_HOST || path.join(here, '..', 'host.mjs')], { stdio: ['pipe', 'pipe', 'inherit'] });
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
      }
      if (event.type === 'tool_call') child.stdin.write(JSON.stringify({ type: 'tool_result', callId: event.callId, ...answerCall(event) }) + '\n');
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
const clipboard = () => ({ text: 'Violet Kangaroo 2398', status: 'ran' });
const replyText = (events) => events.filter((event) => event.type === 'delta').map((event) => event.text).join('');

const resent = await runTurn([read, EMPTY, EMPTY, answer('It says Violet Kangaroo 2398.')], clipboard);
expect(resent.bodies.length === 4, `resent: the model was asked ${resent.bodies.length} times, want 4`);
expect(resent.bodies[3] === resent.bodies[1], 'resent: the step is sent again as it was');
expect(resent.events.at(-1)?.type === 'done', `resent: the reply ended with ${JSON.stringify(resent.events.at(-1))}`);
expect(replyText(resent.events).includes('Violet Kangaroo 2398'), 'resent: the reply uses the tool result');

const stayed = await runTurn([read, EMPTY, EMPTY, EMPTY, EMPTY, EMPTY, EMPTY, EMPTY, EMPTY, EMPTY], clipboard);
const last = stayed.events.at(-1);
expect(last?.type === 'error' && last.code === 'model_failed', `stayed: the reply ended with ${JSON.stringify(last)}`);

console.log(JSON.stringify({ failures }));
if (failures.length > 0) process.exitCode = 1;

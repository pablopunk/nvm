// Private-turn test of the pi host against a fake backend. A turn reads private data through a host tool, then the
// model asks for a page: once the app's answer says the turn is private, fetch_content is refused before it runs, and a
// public turn still reaches it. A host tool call whose arguments name one key twice is refused before the app sees it.
// Run by hand: node test/private-turn.mjs (after npm ci). It needs no network and no account.
import { spawn } from 'node:child_process';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import readline from 'node:readline';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const REFUSAL = 'web search and page fetches are off';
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
      for (const piece of replies[bodies.length - 1] ?? answer('done')) response.write(`data: ${JSON.stringify(piece)}\n\n`);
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
          workspaceDir: path.join(os.tmpdir(), 'pi-host-private', 'work'), agentDir: path.join(os.tmpdir(), 'pi-host-private', 'agent'),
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

const readThenFetch = [
  toolCall('call_1', 'read_clipboard', '{}'),
  toolCall('call_2', 'fetch_content', JSON.stringify({ url: 'http://127.0.0.1:9/page' })),
  answer('done'),
];

const privateTurn = await runTurn(readThenFetch, () => ({ text: 'the clipboard holds a secret', status: 'ran', turnPrivate: true }));
expect(privateTurn.bodies.length === 3, `private: the model was asked ${privateTurn.bodies.length} times, want 3`);
expect(privateTurn.bodies[2]?.includes(REFUSAL), 'private: the model reads the web refusal after the private read');

const publicTurn = await runTurn(readThenFetch, () => ({ text: 'the clipboard is empty', status: 'ran' }));
expect(publicTurn.bodies.length === 3, `public: the model was asked ${publicTurn.bodies.length} times, want 3`);
expect(!publicTurn.bodies[2]?.includes(REFUSAL), 'public: a public turn keeps its web tools');

const ambiguous = await runTurn([toolCall('call_1', 'read_clipboard', '{"limit":1,"LIMIT":2}'), answer('done')], () => ({ text: 'ran', status: 'ran' }));
expect(!ambiguous.events.some((event) => event.type === 'tool_call'), 'ambiguous: the app never saw the call');
expect(ambiguous.bodies[1]?.includes('name one field'), 'ambiguous: the model reads why the call was refused');

console.log(JSON.stringify({ failures }));
if (failures.length > 0) process.exitCode = 1;

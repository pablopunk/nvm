import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { runInNewContext } from 'node:vm';

const source = readFileSync(new URL('./invite.astro', import.meta.url), 'utf8');
const script = source.split('<script is:inline>')[1].split('</script>')[0];

test('invite keeps the fragment out of history and can retry without reloading', async () => {
  const calls: string[] = [];
  let retry!: () => Promise<void>;
  const button = {
    style: { display: 'none' },
    addEventListener(_name: string, handler: typeof retry) {
      retry = handler;
    },
  };
  const request = { style: { display: 'none' } };
  const responses = [
    new Response(null, { status: 503 }),
    new Response(null, {
      status: 204,
      headers: { Location: '/api/auth/signin' },
    }),
    new Response(null, { status: 404 }),
  ];
  await runInNewContext(script, {
    location: {
      hash: '#example',
      assign(url: string) {
        calls.push(url);
      },
    },
    history: {
      replaceState(_state: null, _title: string, url: string) {
        calls.push(url);
      },
    },
    document: {
      getElementById(id: string) {
        return id === 'retry' ? button : id === 'request-invite' ? request : {};
      },
    },
    async fetch(url: string, options: RequestInit) {
      assert.equal(url, '/api/invite/intents?response=status');
      calls.push(JSON.parse(String(options.body)).token);
      return responses.shift();
    },
  });
  assert.deepEqual(calls, ['/invite', 'example']);
  assert.equal(button.style.display, '');
  await retry();
  assert.deepEqual(calls, [
    '/invite',
    'example',
    'example',
    '/api/auth/signin',
  ]);
  await retry();
  assert.equal(request.style.display, '');
  assert.equal(button.style.display, 'none');
});

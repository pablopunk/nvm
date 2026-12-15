import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { runInNewContext } from 'node:vm';

const source = readFileSync(new URL('./device.astro', import.meta.url), 'utf8');
const script = source
  .split('<script is:inline define:vars={{ code }}>')[1]
  .split('</script>')[0];

test('device approval handles clipboard refusal, duplicate submits and a network retry', async () => {
  let focused = '';
  let attempts = 0;
  const handlers = new Map<string, (event?: unknown) => Promise<void>>();
  const elements = new Map<string, ReturnType<typeof element>>();
  function element(id: string) {
    return {
      disabled: false,
      textContent: '',
      elements: { label: { value: 'Laptop' } },
      focus() {
        focused = id;
      },
      addEventListener(name: string, fn: () => Promise<void>) {
        handlers.set(id + name, fn);
      },
    };
  }
  function getElementById(id: string) {
    if (!elements.has(id)) elements.set(id, element(id));
    return elements.get(id)!;
  }
  runInNewContext(script, {
    code: 'example',
    document: { getElementById },
    navigator: {
      clipboard: {
        async writeText() {
          throw new Error('denied');
        },
      },
    },
    async fetch() {
      if (++attempts === 1) throw new Error('offline');
      return new Response();
    },
  });
  await handlers.get('copy-code-btnclick')!();
  assert.match(getElementById('copy-status').textContent, /Select and copy/);
  const submit = handlers.get('approve-formsubmit')!;
  const event = {
    currentTarget: getElementById('approve-form'),
    preventDefault() {},
  };
  await Promise.all([submit(event), submit(event)]);
  assert.equal(attempts, 1);
  assert.equal(getElementById('approve-button').disabled, false);
  await submit(event);
  assert.equal(attempts, 2);
  assert.equal(focused, 'approval-complete');
});

import assert from 'node:assert/strict';
import { afterEach, test } from 'node:test';

process.env.NVM_ENV = 'development';
process.env.NVM_DATABASE_ENV = 'development';
process.env.VERCEL_ENV = 'development';
const { resetDbForTests, setDbForTests } = await import('../../../db/client');
const { POST } = await import('./intents');

afterEach(() => resetDbForTests());

test('invite redirects remain the default and status-only requests retain the cookie', async () => {
  for (const valid of [false, true]) {
    const rows = valid
      ? [
          {
            id: 'invite',
            expiresAt: new Date(Date.now() + 60000),
            status: 'sent',
          },
        ]
      : [];
    const chain = {
      from: () => chain,
      where: () => chain,
      limit: () => rows,
      values: () => chain,
      returning: () => [{ id: 'intent' }],
    };
    setDbForTests({
      select: () => chain,
      insert: () => chain,
    } as unknown as Parameters<typeof setDbForTests>[0]);
    for (const statusOnly of [false, true]) {
      const url = new URL('/api/invite/intents', 'https://example.test');
      if (statusOnly) url.searchParams.set('response', 'status');
      const request = new Request(url, {
        method: 'POST',
        body: JSON.stringify({ token: 'a'.repeat(32) }),
      });
      const response = await POST({ request, url } as Parameters<
        typeof POST
      >[0]);
      assert.equal(response.status, statusOnly ? (valid ? 204 : 404) : 303);
      assert.equal(response.headers.has('set-cookie'), valid);
      if (valid)
        assert.equal(
          response.headers.get('location'),
          '/api/auth/signin?return_to=/invite/complete',
        );
      else if (!statusOnly)
        assert.equal(
          response.headers.get('location'),
          'https://example.test/?invite=invalid',
        );
    }
  }
});

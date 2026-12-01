import assert from 'node:assert/strict';
import test from 'node:test';
import { selfHostedProxyHost, selfHostedProxyUrl } from './neon-socket';

test('connects to Neon hosts directly', function () {
  assert.equal(
    selfHostedProxyHost(
      'postgres://user:pass@ep-plain-sun-aqp2d3w4.c-8.us-east-1.aws.neon.tech/neondb?sslmode=require',
    ),
    undefined,
  );
});

test('routes other hosts through their own wsproxy', function () {
  assert.equal(
    selfHostedProxyHost('postgres://nvm:pass@nvmdb.notflix.us:5432/nvm'),
    'nvmdb.notflix.us',
  );
  assert.equal(
    selfHostedProxyUrl('nvmdb.notflix.us', 5432),
    'nvmdb.notflix.us/v1?address=nvmdb.notflix.us:5432',
  );
});

test('ignores a missing or unparseable connection string', function () {
  assert.equal(selfHostedProxyHost(undefined), undefined);
  assert.equal(selfHostedProxyHost('not a url'), undefined);
});

import { test, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import consumer from './log-consumer.mjs';
const originalFetch = globalThis.fetch;
afterEach(() => { globalThis.fetch = originalFetch; });
const env = { BACKEND_ORIGIN: 'https://api.example.com', EDGE_LOG_SOURCE_ID: '7', EDGE_LOG_TOKEN: 'test-token-'.repeat(4) };

test('consumer batches events and acknowledges only a committed backend response', async () => {
  const event = { event_id: 'stable-request-id' };
  let acked = false;
  globalThis.fetch = async (url, init) => {
    assert.equal(url.href, 'https://api.example.com/api/ingest/edge-access');
    assert.equal(init.headers.Authorization, `Bearer ${env.EDGE_LOG_TOKEN}`);
    assert.equal(init.redirect, 'manual');
    assert.deepEqual(JSON.parse(init.body), { source_id: 7, events: [event] });
    assert.equal(acked, false);
    return Response.json({ code: 0, data: { crawlers: 1 } });
  };
  await consumer.queue({ messages: [{ body: event }], ackAll: () => { acked = true; } }, env);
  assert.equal(acked, true);
});

test('consumer never acknowledges failures, allowing queue retries and dead-letter delivery', async () => {
  const batch = { messages: [{ body: { event_id: 'stable' } }], ackAll: () => assert.fail('acknowledged failure') };
  for (const status of [302, 401, 409, 500]) {
    globalThis.fetch = async () => new Response('', { status });
    await assert.rejects(consumer.queue(batch, env), /Edge ingestion failed/);
  }
  globalThis.fetch = async () => { throw new Error('timeout after commit'); };
  await assert.rejects(consumer.queue(batch, env), /timeout/);
  await assert.rejects(consumer.queue(batch, { ...env, EDGE_LOG_SOURCE_ID: '0' }), /Configure/);
});

test('one malformed event cannot send healthy events to the dead-letter queue', async () => {
  const acked = [], retried = [];
  const messages = ['good', 'bad'].map(id => ({ id, body: { event_id: id }, ack: () => acked.push(id), retry: () => retried.push(id) }));
  const originalError = console.error;
  console.error = () => {};
  try {
    globalThis.fetch = async (_, init) => {
      const { events } = JSON.parse(init.body);
      return events.some(event => event.event_id === 'bad') ? new Response('', { status: 400 }) : Response.json({ code: 0 });
    };
    await consumer.queue({ messages, ackAll: () => assert.fail('invalid batch acknowledged') }, env);
    assert.deepEqual(acked, ['good']);
    assert.deepEqual(retried, ['bad']);
  } finally { console.error = originalError; }
});

test('consumer uses a fixed source name without a database ID', async () => {
  const { EDGE_LOG_SOURCE_ID, ...namedEnv } = env;
  let acked = 0;
  globalThis.fetch = async (_, init) => {
    const payload = JSON.parse(init.body);
    assert.equal(payload.source_name, 'cloudflare-cmclothes');
    assert.equal('source_id' in payload, false);
    return Response.json({ code: 0 });
  };
  await consumer.queue({ messages: [{ body: { event_id: 'fixed-name' } }], ackAll: () => acked++ }, namedEnv);
  assert.equal(acked, 1);
  globalThis.fetch = async (_, init) => {
    assert.equal(JSON.parse(init.body).source_name, 'another-site');
    return Response.json({ code: 0 });
  };
  await consumer.queue({ messages: [], ackAll() {} }, { ...namedEnv, EDGE_LOG_SOURCE_NAME: 'another-site' });
  for (const sourceName of ['', 'a'.repeat(65)]) {
    await assert.rejects(consumer.queue({ messages: [] }, { ...namedEnv, EDGE_LOG_SOURCE_NAME: sourceName }), /Configure/);
  }
});

test('a proxy batch-size rejection is split into individual deliveries', async () => {
  const acked = [];
  globalThis.fetch = async (_, init) => JSON.parse(init.body).events.length > 1
    ? new Response('', { status: 413 }) : Response.json({ code: 0 });
  const messages = ['one', 'two'].map(id => ({ id, body: { event_id: id }, ack: () => acked.push(id), retry: () => assert.fail('healthy event retried') }));
  await consumer.queue({ messages, ackAll: () => assert.fail('oversized batch acknowledged') }, env);
  assert.deepEqual(acked, ['one', 'two']);
});

test('consumer rejects unsafe origins before sending its backend token', async () => {
  globalThis.fetch = () => assert.fail('invalid origin received credentials');
  for (const origin of ['http://api.example.com', 'https://user:password@api.example.com', 'https://api.example.com/path', 'https://api.example.com/?key=secret']) {
    await assert.rejects(consumer.queue({ messages: [] }, { ...env, BACKEND_ORIGIN: origin }), /HTTPS origin/);
  }
});

test('HTTP success with an invalid application response does not acknowledge events', async () => {
  const batch = { messages: [{ body: { event_id: 'stable' } }], ackAll: () => assert.fail('false success acknowledged') };
  for (const body of ['<html>proxy error</html>', '{"code":500}', '{}']) {
    globalThis.fetch = async () => new Response(body, { status: 200 });
    await assert.rejects(consumer.queue(batch, env));
  }
});

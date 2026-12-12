import { test, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import config from '../astro.config.mjs';

const source = (await readFile(new URL('./worker.mjs', import.meta.url), 'utf8'))
  .replace("'__STARPLEATS_BACKEND_ORIGIN__'", "'https://backend.example.com'")
  .replace('/*__STARPLEATS_REDIRECTS__*/ {}', JSON.stringify(Object.fromEntries(
    Object.entries(config.redirects).map(([path, redirect]) => [path, typeof redirect === 'string' ? {destination:redirect,status:301} : redirect]),
  )));
const { default: worker, deliverAccessEvent } = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`);
const originalFetch = globalThis.fetch;
afterEach(() => { globalThis.fetch = originalFetch; });

test('the unlocalized homepage redirects directly to English without rendering an intermediate page', async () => {
  const response = await worker.fetch(new Request('https://cmclothes.pages.dev/?utm_source=buyer'), {
    ASSETS: { fetch: () => { throw new Error('The redirect page must not be served'); } },
  });
  assert.equal(response.status, 301);
  assert.equal(response.headers.get('Location'), 'https://cmclothes.pages.dev/en/?utm_source=buyer');
  assert.equal(await response.text(), '');
});

test('streams inquiries with body, query, origin and trusted client IP; never caches API results', async () => {
  let forwarded;
  globalThis.fetch = async request => {
    forwarded = request;
    assert.equal(await request.text(), '{"email":"buyer@example.com"}');
    return new Response('{"code":0}', { status: 201, headers: { 'Cache-Control': 'public, max-age=600' } });
  };
  const response = await worker.fetch(new Request('https://www.starpleats.com/api/public/inquiries?locale=de', {
    method: 'POST', body: '{"email":"buyer@example.com"}',
    headers: { Origin: 'https://www.starpleats.com', 'CF-Connecting-IP': '192.0.2.1', 'X-Forwarded-For': 'fake', 'Content-Type': 'application/json' },
  }), {});
  assert.equal(forwarded.url, 'https://backend.example.com/api/public/inquiries?locale=de');
  assert.equal(forwarded.headers.get('X-Forwarded-For'), '192.0.2.1');
  assert.equal(forwarded.headers.get('Origin'), 'https://www.starpleats.com');
  assert.equal(forwarded.redirect, 'manual');
  assert.equal(response.status, 201);
  assert.equal(response.headers.get('Cache-Control'), 'no-store');
});

test('image range requests retain status, bytes, cache policy and headers', async () => {
  globalThis.fetch = async request => {
    assert.equal(request.headers.get('Range'), 'bytes=0-2');
    return new Response('abc', { status: 206, headers: { 'Content-Range': 'bytes 0-2/20', 'Cache-Control': 'public, max-age=3600' } });
  };
  const response = await worker.fetch(new Request('https://www.starpleats.com/static/files/phone.webp', { headers: { Range: 'bytes=0-2' } }), {});
  assert.equal(response.status, 206);
  assert.equal(await response.text(), 'abc');
  assert.equal(response.headers.get('Content-Range'), 'bytes 0-2/20');
  assert.equal(response.headers.get('Cache-Control'), 'public, max-age=3600');
});

test('admin APIs and image writes are blocked; pages use static assets', async () => {
  globalThis.fetch = () => { throw new Error('Must not contact backend'); };
  assert.equal((await worker.fetch(new Request('https://www.starpleats.com/api/build/records'), {})).status, 404);
  assert.equal((await worker.fetch(new Request('https://www.starpleats.com/static/files/a', { method: 'POST' }), {})).status, 405);
  const response = await worker.fetch(new Request('https://www.starpleats.com/de/'), { ASSETS: { fetch: () => new Response('static') } });
  assert.equal(await response.text(), 'static');
});

test('backend failures return an uncached 502 and redirects stay on the website origin', async () => {
  globalThis.fetch = async () => { throw new Error('offline'); };
  let response = await worker.fetch(new Request('https://www.starpleats.com/api/public/site'), {});
  assert.equal(response.status, 502);
  assert.equal(response.headers.get('Cache-Control'), 'no-store');
  globalThis.fetch = async () => new Response(null, { status: 302, headers: { Location: 'https://backend.example.com/en/?key=a' } });
  response = await worker.fetch(new Request('https://www.starpleats.com/api/public/site'), {});
  assert.equal(response.headers.get('Location'), 'https://www.starpleats.com/en/?key=a');
});

test('Pages records discovery, error and human landing events with sanitized metadata', async () => {
  const events = [], pending = [];
  const env = {
    PUBLIC_SITE_URL: 'https://www.starpleats.com',
    ASSETS: { fetch: () => new Response('missing', { status: 404 }) },
    ACCESS_LOG_QUEUE: { send: async event => events.push(event) },
  };
  const request = new Request('https://www.starpleats.com/en/missing?key=secret&utm_source=chatgpt&gclid=private', {
    headers: { 'CF-Connecting-IP': '203.0.113.1', 'User-Agent': 'GPTBot', Referer: 'https://chatgpt.com/c/private?token=secret' },
  });
  const response = await worker.fetch(request, env, { waitUntil: p => pending.push(p) });
  await Promise.all(pending);
  assert.equal(response.status, 404);
  assert.equal(events.length, 1);
  assert.equal(events[0].status, 404);
  assert.equal(events[0].path, '/en/missing?utm_source=chatgpt&gclid=1');
  assert.equal(events[0].referrer, 'https://chatgpt.com');
  assert.ok(events[0].event_id);
  assert.ok(!JSON.stringify(events).includes('secret'));
  for (const path of ['/robots.txt', '/sitemap.xml', '/sitemap-0.xml']) {
    await worker.fetch(new Request(`https://www.starpleats.com${path}`), env, { waitUntil: p => pending.push(p) });
  }
  await Promise.all(pending);
  assert.equal(events.length, 4);
});

test('preview hosts and static assets are excluded and queue failure preserves the response', async () => {
  const pending = [], errors = [];
  const oldError = console.error;
  console.error = message => errors.push(message);
  try {
    const env = {
      PUBLIC_SITE_URL: 'https://www.starpleats.com',
      ASSETS: { fetch: () => new Response('page', { status: 200 }) },
      ACCESS_LOG_QUEUE: { send: async () => { throw new Error('offline'); } },
    };
    for (const url of ['https://preview.pages.dev/en/', 'https://www.starpleats.com/_astro/a.js', 'https://www.starpleats.com/photo.webp']) {
      await worker.fetch(new Request(url), env, { waitUntil: p => pending.push(p) });
    }
    assert.equal(pending.length, 0);
    const response = await worker.fetch(new Request('https://www.starpleats.com/en/'), env, { waitUntil: p => pending.push(p) });
    assert.equal(await response.text(), 'page');
    await Promise.all(pending);
    assert.deepEqual(errors, ['edge_access_enqueue_failed']);
  } finally { console.error = oldError; }
});

const directEnv = {
  PUBLIC_SITE_URL: 'https://www.starpleats.com',
  CLOUDFLARE_ACCESS_LOGGING: 'true',
  EDGE_LOG_TOKEN: 'test-only-token-'.repeat(3),
  ASSETS: { fetch: () => new Response('page') },
};

test('direct delivery runs in waitUntil and leaves the page available before acknowledgment', async () => {
  const pending = [];
  let acknowledge, payload;
  globalThis.fetch = async (url, options) => {
    assert.equal(url.href, 'https://backend.example.com/api/ingest/edge-access');
    assert.equal(options.headers.Authorization, `Bearer ${directEnv.EDGE_LOG_TOKEN}`);
    assert.equal(options.redirect, 'manual');
    assert.ok(options.signal instanceof AbortSignal);
    payload = JSON.parse(options.body);
    return new Promise(resolve => { acknowledge = resolve; });
  };
  const response = await worker.fetch(new Request('https://www.starpleats.com/en/?key=private&utm_source=chatgpt'), directEnv, { waitUntil: p => pending.push(p) });
  assert.equal(await response.text(), 'page');
  assert.equal(pending.length, 1);
  assert.equal(payload.source_name, 'cloudflare-cmclothes');
  assert.equal(payload.events[0].path, '/en/?utm_source=chatgpt');
  assert.ok(!JSON.stringify(payload).includes(directEnv.EDGE_LOG_TOKEN));
  acknowledge(new Response('{"code":0}'));
  await Promise.all(pending);
});

test('direct delivery retries transient failures with the same event ID and caps attempts', async () => {
  const bodies = [];
  globalThis.fetch = async (url, options) => {
    bodies.push(options.body);
    if (bodies.length === 1) throw new TypeError('network failure');
    return new Response('{"code":0}', { status: bodies.length === 2 ? 503 : 200 });
  };
  await deliverAccessEvent({ event_id: 'stable-id' }, directEnv);
  assert.equal(bodies.length, 3);
  assert.equal(new Set(bodies).size, 1);
  let attempts = 0;
  globalThis.fetch = async () => { attempts++; return new Response(null, { status: 429 }); };
  await assert.rejects(deliverAccessEvent({ event_id: 'stable-id' }, directEnv), /three attempts/);
  assert.equal(attempts, 3);
});

test('direct delivery rejects missing credentials and permanent or application errors without retries', async () => {
  let attempts = 0;
  globalThis.fetch = async () => { attempts++; return new Response(null, { status: 401 }); };
  await assert.rejects(deliverAccessEvent({}, { ...directEnv, EDGE_LOG_TOKEN: '' }), /EDGE_LOG_TOKEN/);
  assert.equal(attempts, 0);
  await assert.rejects(deliverAccessEvent({}, directEnv), /rejected request/);
  assert.equal(attempts, 1);
  globalThis.fetch = async () => { attempts++; return new Response('{"code":1}'); };
  await assert.rejects(deliverAccessEvent({}, directEnv), /rejected event/);
  assert.equal(attempts, 2);
});

test('direct delivery uses Workers-supported redirect handling and never follows an ingestion redirect', async () => {
  let attempts = 0;
  globalThis.fetch = async (url, options) => {
    if (!['manual', 'follow'].includes(options.redirect)) throw new TypeError('Unsupported redirect mode');
    assert.equal(options.redirect, 'manual');
    attempts++;
    return new Response(null, { status: 302, headers: { Location: 'https://other.example.com/' } });
  };
  await assert.rejects(deliverAccessEvent({}, directEnv), /rejected request/);
  assert.equal(attempts, 1);
});

test('direct delivery failure preserves pages and does not log credentials; explicit disable stops delivery', async () => {
  const pending = [], errors = [];
  const oldError = console.error;
  console.error = message => errors.push(message);
  globalThis.fetch = async () => { throw new Error(directEnv.EDGE_LOG_TOKEN); };
  try {
    const response = await worker.fetch(new Request('https://www.starpleats.com/en/'), directEnv, { waitUntil: p => pending.push(p) });
    await Promise.all(pending);
    assert.equal(await response.text(), 'page');
    assert.deepEqual(errors, ['edge_access_delivery_failed']);
    const disabled = { ...directEnv, CLOUDFLARE_ACCESS_LOGGING: 'false', ACCESS_LOG_QUEUE: { send: () => assert.fail('Disabled') } };
    await worker.fetch(new Request('https://www.starpleats.com/en/'), disabled, { waitUntil: () => assert.fail('Disabled') });
  } finally { console.error = oldError; }
});


test('only POST deployment callbacks are relayed, preserving authentication', async () => {
 let calls = 0;
 globalThis.fetch = async request => {
  calls++;
  assert.equal(request.url, 'https://backend.example.com/api/build/cloudflare/webhook');
  assert.equal(request.headers.get('cf-webhook-auth'), 'callback-secret');
  assert.equal(await request.text(), '{"alert_type":"pages_event_alert"}');
  return new Response('{"ignored":true}');
 };
 const url='https://cmclothes.pages.dev/api/build/cloudflare/webhook';
 const response=await worker.fetch(new Request(url,{method:'POST',headers:{'cf-webhook-auth':'callback-secret'},body:'{"alert_type":"pages_event_alert"}'}),{});
 assert.equal(response.status,200);
 assert.equal(response.headers.get('Cache-Control'),'no-store');
 assert.equal((await worker.fetch(new Request(url),{})).status,405);
 assert.equal((await worker.fetch(new Request(url+'/admin',{method:'POST'}),{})).status,404);
 assert.equal(calls,1);
});

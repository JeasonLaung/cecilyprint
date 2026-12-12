// Replaced during packaging; the backend must have its own public HTTPS origin.
const backendOrigin = '__STARPLEATS_BACKEND_ORIGIN__';
const redirects = /*__STARPLEATS_REDIRECTS__*/ {};

export default {
  async fetch(request, env, ctx) {
    const url = new URL(request.url);
    const publicAPI = url.pathname.startsWith('/api/public/');
    const upload = url.pathname.startsWith('/static/files/');
    const deploymentCallback = url.pathname === '/api/build/cloudflare/webhook';
    if (!publicAPI && !upload && !deploymentCallback) {
      if (url.pathname === '/api' || url.pathname.startsWith('/api/')) {
        return new Response('Not found', { status: 404 });
      }
      const occurredAt = Math.floor(Date.now() / 1000);
      const redirect = redirects[url.pathname];
      let response;
      if (redirect) {
        const destination = new URL(redirect.destination, url);
        if (!destination.search) destination.search = url.search;
        response = Response.redirect(destination.href, redirect.status);
      } else {
        response = await env.ASSETS.fetch(request);
      }
      if (ctx && env.CLOUDFLARE_ACCESS_LOGGING !== 'false' && shouldLogAccess(request, env)
        && (env.ACCESS_LOG_QUEUE || env.CLOUDFLARE_ACCESS_LOGGING === 'true')) {
        const event = accessEvent(request, response, occurredAt);
        // waitUntil keeps delivery independent of the page response. An existing
        // queue binding remains supported; the trial sends directly without one.
        ctx.waitUntil((env.ACCESS_LOG_QUEUE ? env.ACCESS_LOG_QUEUE.send(event) : deliverAccessEvent(event, env))
          .catch(() => console.error(env.ACCESS_LOG_QUEUE ? 'edge_access_enqueue_failed' : 'edge_access_delivery_failed')));
      }
      return response;
    }
    const methods = deploymentCallback ? ['POST'] : upload ? ['GET', 'HEAD'] : ['GET', 'HEAD', 'POST', 'OPTIONS'];
    if (!methods.includes(request.method)) {
      return new Response('Method not allowed', { status: 405, headers: { Allow: methods.join(', ') } });
    }

    const headers = new Headers(request.headers);
    // Forward only the client address supplied by Cloudflare, never a visitor's proxy headers.
    headers.delete('Host');
    headers.delete('Forwarded');
    headers.delete('X-Real-IP');
    headers.delete('X-Forwarded-For');
    const clientIP = request.headers.get('CF-Connecting-IP');
    if (clientIP) headers.set('X-Forwarded-For', clientIP);
    headers.set('X-Forwarded-Host', url.host);
    headers.set('X-Forwarded-Proto', url.protocol.slice(0, -1));
    const upstream = new URL(backendOrigin);
    upstream.pathname = url.pathname;
    upstream.search = url.search;
    try {
      const response = await fetch(new Request(upstream, {
        method: request.method,
        headers,
        body: ['GET', 'HEAD'].includes(request.method) ? undefined : request.body,
        duplex: 'half',
        redirect: 'manual',
      }));
      const result = new Response(response.body, response);
      // Subscription preferences and live prices must never enter a shared cache.
      if (publicAPI || deploymentCallback) result.headers.set('Cache-Control', 'no-store');
      const location = result.headers.get('Location');
      if (location) {
        const destination = new URL(location, upstream);
        if (destination.origin === upstream.origin) {
          result.headers.set('Location', `${url.origin}${destination.pathname}${destination.search}${destination.hash}`);
        }
      }
      return result;
    } catch {
      return new Response('Backend temporarily unavailable', { status: 502, headers: { 'Cache-Control': 'no-store' } });
    }
  },
};

export async function deliverAccessEvent(event, env) {
  const origin = new URL(backendOrigin);
  const sourceName = (env.EDGE_LOG_SOURCE_NAME || 'cloudflare-cmclothes').trim();
  if (origin.protocol !== 'https:' || origin.username || origin.password || origin.pathname !== '/' || origin.search || origin.hash
    || !sourceName || new TextEncoder().encode(sourceName).length > 64 || !env.EDGE_LOG_TOKEN || env.EDGE_LOG_TOKEN.length < 32) {
    throw new Error('Configure the HTTPS backend, source name and EDGE_LOG_TOKEN');
  }
  const body = JSON.stringify({ source_name: sourceName, events: [event] });
  // Three 5-second attempts plus short backoff stay within waitUntil's 30 seconds.
  // Reuse the event ID: a timeout after commit must not create duplicate records.
  for (let attempt = 0; attempt < 3; attempt++) {
    try {
      const response = await fetch(new URL('/api/ingest/edge-access', origin), {
        // Workers supports manual/follow only; reject 3xx below without forwarding credentials.
        method: 'POST', redirect: 'manual', body,
        headers: { Authorization: `Bearer ${env.EDGE_LOG_TOKEN}`, 'Content-Type': 'application/json' },
        signal: AbortSignal.timeout(5000),
      });
      if (response.ok) {
        if ((await response.json()).code !== 0) throw new Error('Ingestion rejected event');
        return;
      }
      await response.body?.cancel();
      if (response.status !== 429 && response.status < 500) throw new Error('Ingestion rejected request');
    } catch (error) {
      if (!(error instanceof TypeError || ['AbortError', 'TimeoutError'].includes(error.name))) throw error;
    }
    if (attempt < 2) await new Promise(resolve => setTimeout(resolve, 250 * 2 ** attempt));
  }
  throw new Error('Ingestion unavailable after three attempts');
}

// Page visits include errors/redirects; discovery resources are useful for SEO.
// Asset and API requests are omitted to avoid counting one visit several times.
export function shouldLogAccess(request, env) {
  const url = new URL(request.url);
  if (!['GET', 'HEAD'].includes(request.method) || !env.PUBLIC_SITE_URL) return false;
  if (url.origin !== new URL(env.PUBLIC_SITE_URL).origin || url.pathname.length > 1500) return false;
  if (/^\/(api|admin|_astro|static)(\/|$)/i.test(url.pathname)) return false;
  return !/\.[^/]+$/.test(url.pathname) || /\.(html?|xml|txt)$/i.test(url.pathname);
}

export function accessEvent(request, response, occurredAt) {
  const url = new URL(request.url);
  const query = new URLSearchParams();
  // Store attribution only: subscription keys and arbitrary query tokens are private.
  for (const key of ['utm_source', 'utm_medium', 'utm_campaign']) {
    if (url.searchParams.has(key)) query.set(key, url.searchParams.get(key).slice(0, 100));
  }
  for (const key of ['gclid', 'wbraid', 'gbraid', 'msclkid', 'fbclid', 'ttclid', 'li_fat_id']) {
    if (url.searchParams.get(key)) query.set(key, '1');
  }
  let referrer = '';
  try { referrer = new URL(request.headers.get('Referer')).origin; } catch { /* Missing referrers are expected. */ }
  // Keep encoded URLs below the receiver's size limit, dropping attribution
  // rather than truncating a percent escape in a long URL.
  let path = `${url.pathname}${query.size ? `?${query}` : ''}`;
  if (path.length > 2048) path = url.pathname;
  return {
    event_id: crypto.randomUUID(), host: url.hostname, path, method: request.method,
    status: response.status, occurred_at: occurredAt,
    user_agent: (request.headers.get('User-Agent') || '').slice(0, 256),
    referrer: referrer.length <= 512 ? referrer : '',
    client_ip: request.headers.get('CF-Connecting-IP') || '',
  };
}

import { readFile, writeFile, stat, readdir } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { resolve, join } from 'node:path';
import { existsSync } from 'node:fs';

import config from '../astro.config.mjs';

const root = fileURLToPath(new URL('../', import.meta.url));
if (existsSync(join(root, '.env'))) process.loadEnvFile(join(root, '.env'));
// Pages build variables are configured in the build environment.
const buildValue = name => process.env[name];
const loggingFlag = buildValue('CLOUDFLARE_ACCESS_LOGGING') ?? 'false';
if (!['true', 'false'].includes(loggingFlag)) throw new Error('CLOUDFLARE_ACCESS_LOGGING must be true or false.');
const accessLogging = loggingFlag === 'true';
const dist = resolve(root, process.argv[2] || 'dist');
const origin = new URL(buildValue('CLOUDFLARE_BACKEND_ORIGIN') || 'https://missing.invalid');
if (origin.protocol !== 'https:' || origin.username || origin.password || origin.pathname !== '/' || origin.search || origin.hash || origin.hostname === 'missing.invalid') {
  throw new Error('Set CLOUDFLARE_BACKEND_ORIGIN to the backend HTTPS origin, without a path or credentials.');
}
const site = new URL(buildValue('PUBLIC_SITE_URL') || config.site);
if (origin.origin === site.origin) throw new Error('Backend origin must differ from the Pages website origin to prevent proxy loops.');
if (process.env.PUBLIC_API_BASE?.trim()) throw new Error('Leave PUBLIC_API_BASE empty for the Pages same-origin proxy.');

for (const name of ['index.html', 'en/index.html', 'robots.txt', 'sitemap-index.xml']) {
  const info = await stat(join(dist, name));
  if (!info.isFile() || !info.size) throw new Error(`Missing required static artifact: ${name}`);
}

// Check Pages limits before uploading; fail without replacing a working deployment.
let count = 0;
async function validateFiles(directory) {
  for (const entry of await readdir(directory, { withFileTypes: true })) {
    const path = join(directory, entry.name);
    if (entry.isDirectory()) await validateFiles(path);
    else {
      if (!entry.isFile()) throw new Error(`Unexpected non-file artifact: ${path}`);
      if (entry.name.startsWith('.') || ['build.log', 'upload.zip'].includes(entry.name)) throw new Error(`Private release file must not be published: ${path}`);
      if ((await stat(path)).size > 25 * 1024 * 1024) throw new Error(`Pages asset exceeds 25 MiB: ${path}`);
      count++;
    }
  }
}
await validateFiles(dist);
if (count + 4 > 20_000) throw new Error('Pages bundle exceeds the 20,000-file free-plan limit.');

const worker = await readFile(join(root, 'cloudflare/worker.mjs'), 'utf8');
const redirectMap = Object.fromEntries(Object.entries(config.redirects || {}).map(([from, redirect]) => [from,
  typeof redirect === 'string' ? { destination: redirect, status: 301 } : redirect,
]));
await writeFile(join(dist, '_worker.js'), worker
  .replace("'__STARPLEATS_BACKEND_ORIGIN__'", JSON.stringify(origin.origin))
  .replace('/*__STARPLEATS_REDIRECTS__*/ {}', JSON.stringify(redirectMap)));
// Opt in after receiver/Pages secrets are ready; otherwise keep static requests free of Functions.
await writeFile(join(dist, '_routes.json'), JSON.stringify({ version: 1, include: accessLogging ? ['/*'] : ['/api', '/api/*', '/static/files/*'], exclude: accessLogging ? ['/_astro/*', '/favicon*'] : [] }, null, 2));
// Derive HTTP redirects from Astro's source of truth, preserving permanent SEO redirects.
const redirects = Object.entries(config.redirects || {}).map(([from, redirect]) => {
  const destination = typeof redirect === 'string' ? redirect : redirect.destination;
  const status = typeof redirect === 'string' ? 301 : redirect.status;
  return `${from} ${destination} ${status}`;
});
await writeFile(join(dist, '_redirects'), `${redirects.join('\n')}\n`);
// Without a top-level 404, Pages returns the home page for unknown URLs as an SPA.
await writeFile(join(dist, '404.html'), '<!doctype html><html lang="en"><meta charset="utf-8"><meta name="robots" content="noindex"><title>Page not found | Starpleats</title><h1>Page not found</h1><a href="/en/">Starpleats</a></html>\n');
console.log(`Cloudflare Pages bundle ready: ${dist} (${count} static files)`);

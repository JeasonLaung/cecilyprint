import type { Locale } from './content';
import type { Entry } from './editorial';

const base = import.meta.env.BUILD_API_BASE || 'http://127.0.0.1:8070';
const cache = new Map<Locale, Promise<Entry | null>>();

export function getAboutPage(locale: Locale): Promise<Entry | null> {
  if (import.meta.env.DEV) cache.delete(locale);
  if (!cache.has(locale)) cache.set(locale, (async () => {
    const response = await fetch(`${base}/api/public/content/page/about?locale=${locale}`, { signal: AbortSignal.timeout(10000) });
    if (response.status === 404) return null;
    if (!response.ok) throw new Error(`About page ${locale} request failed: HTTP ${response.status}`);
    const body = await response.json();
    if (body.code !== 0 || !body.data?.body) throw new Error(`About page ${locale} has no published body`);
    return body.data as Entry;
  })());
  return cache.get(locale)!;
}

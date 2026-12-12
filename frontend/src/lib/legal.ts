import type { Locale } from './content';

export const legalSlugs = ['privacy-policy', 'refund-and-returns-policy', 'terms-and-conditions', 'copyright-notice'] as const;
export type LegalSlug = typeof legalSlugs[number];
export interface LegalEntry {
 locale: Locale; slug: LegalSlug; title: string; excerpt: string;
 body: string; seo_title: string; seo_description: string;
}
const base = import.meta.env.BUILD_API_BASE || 'http://127.0.0.1:8070';
const requests = new Map<Locale, { value: Promise<LegalEntry[]>; expires: number }>();
export function getLegalPages(locale: Locale): Promise<LegalEntry[]> {
 const cached = requests.get(locale);
 if (cached && cached.expires > Date.now()) return cached.value;
 const value = (async () => {
  const response = await fetch(`${base}/api/public/content/legal?locale=${locale}`, { signal: AbortSignal.timeout(10000) });
  if (!response.ok) throw new Error(`Legal pages ${locale} request failed: HTTP ${response.status}`);
  const body = await response.json();
  if (body.code !== 0 || !Array.isArray(body.data?.list)) throw new Error(`Legal pages ${locale} response is invalid`);
  const rows = body.data.list;
  if (!rows.some((entry: LegalEntry) => entry.slug === 'terms-and-conditions')) {
   const legacy = rows.find((entry: {slug: string}) => entry.slug === 'terms-of-service');
   if (legacy) rows.push({...legacy, slug: 'terms-and-conditions'});
  }
  return rows.filter((entry: LegalEntry) => legalSlugs.includes(entry.slug) && entry.body?.trim());
 })();
 requests.set(locale, { value, expires: import.meta.env.DEV ? Date.now() + 5000 : Infinity });
 value.catch(() => { if (requests.get(locale)?.value === value) requests.delete(locale); });
 return value;
}
export const legalPath = (locale: Locale, slug: LegalSlug) => `/${locale}/${slug}/`;

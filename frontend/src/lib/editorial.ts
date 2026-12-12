import type { Locale } from './content';
import { getPagePaths, pagePath } from './pagePaths';

export type EditorialType = 'blog' | 'knowledge';
export interface Entry {
  id: number;
  type: EditorialType;
  locale: Locale;
  slug: string;
  title: string;
  excerpt: string;
  body: string;
  cover_image: string;
  icon: string;
  author: string;
  seo_title: string;
  seo_description: string;
  published_at: string | null;
}

const base = import.meta.env.BUILD_API_BASE || 'http://127.0.0.1:8070';
const cache = new Map<string, Promise<Entry[]>>();

export function getEntries(type: EditorialType, locale: Locale): Promise<Entry[]> {
  const key = `${type}:${locale}`;
  if (import.meta.env.DEV) cache.delete(key);
  if (!cache.has(key)) cache.set(key, (async () => {
    await getPagePaths();
    const response = await fetch(`${base}/api/public/content/${type}?locale=${locale}`, { signal: AbortSignal.timeout(10000) });
    if (!response.ok) throw new Error(`Editorial ${type}/${locale} request failed: HTTP ${response.status}`);
    const body = await response.json();
    if (body.code !== 0 || !Array.isArray(body.data?.list)) throw new Error(`Editorial ${type}/${locale} response is invalid`);
    return body.data.list;
  })());
  return cache.get(key)!;
}

export const entryPath = (entry: Pick<Entry, 'id' | 'type' | 'locale' | 'slug'>) => pagePath(entry.type,entry.id,entry.locale,entry.slug);

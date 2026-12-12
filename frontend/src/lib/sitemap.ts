import { absolute, locales, pages, route, type Locale, type Page } from './content';
import { getCategories, getProducts } from './catalogue';
import { entryPath, getEntries } from './editorial';
import { getLegalPages, legalPath } from './legal';
import { getPagePaths, pagePath } from './pagePaths';

export const sitemapKinds = ['product', 'category', 'blog', 'knowledge', 'pages'] as const;
export type SitemapKind = typeof sitemapKinds[number];

interface LocalizedPath { locale: Locale; path: string }
interface SitemapURL { path: string; alternates: LocalizedPath[] }

const namespace = 'http://www.sitemaps.org/schemas/sitemap/0.9';
const declaration = '<?xml version="1.0" encoding="UTF-8"?>';
const xmlEntities: Record<string, string> = {
  '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&apos;',
};
const escapeXML = (value: string) => value.replace(/[&<>"']/g, character => xmlEntities[character]);
const xmlResponse = (body: string) => new Response(`${declaration}\n${body}\n`, {
  headers: { 'Content-Type': 'application/xml; charset=utf-8' },
});

function localizedURLs(alternates: LocalizedPath[]): SitemapURL[] {
  return alternates.map(({ path }) => ({ path, alternates }));
}

function pageURLs(page: Page): SitemapURL[] {
  return localizedURLs(locales.map(locale => ({ locale, path: route(locale, page) })));
}

// Editorial translations have separate IDs; the public pages pair them by slug.
function translatedURLs<T extends { slug: string; locale: Locale }>(entries: T[], path: (entry: T) => string): SitemapURL[] {
  const groups = new Map<string, LocalizedPath[]>();
  for (const entry of entries) {
    const group = groups.get(entry.slug) || [];
    group.push({ locale: entry.locale, path: path(entry) });
    groups.set(entry.slug, group);
  }
  return [...groups.values()].flatMap(localizedURLs);
}

async function getURLs(kind: SitemapKind): Promise<SitemapURL[]> {
  if (kind === 'pages') {
    const legal = (await Promise.all(locales.map(getLegalPages))).flat();
    return [
      ...pages.filter(page => page !== 'product' && page !== 'blog' && page !== 'knowledge').flatMap(pageURLs),
      ...translatedURLs(legal, entry => legalPath(entry.locale, entry.slug)),
    ];
  }

  await getPagePaths();
  if (kind === 'product' || kind === 'category') {
    const entries = await (kind === 'product' ? getProducts() : getCategories());
    return [
      ...(kind === 'product' ? pageURLs('product') : []),
      ...entries.flatMap(entry => localizedURLs(locales.map(locale => ({
        locale, path: pagePath(kind, entry.id, locale, entry.slug),
      })))),
    ];
  }

  const entries = (await Promise.all(locales.map(locale => getEntries(kind, locale)))).flat();
  return [...pageURLs(kind), ...translatedURLs(entries, entryPath)];
}

export function sitemapIndexResponse(): Response {
  const children = sitemapKinds.map(kind => [
    '  <sitemap>',
    `    <loc>${escapeXML(absolute(`/sitemap-${kind}.xml`))}</loc>`,
    '  </sitemap>',
  ].join('\n'));
  return xmlResponse(`<sitemapindex xmlns="${namespace}">\n${children.join('\n')}\n</sitemapindex>`);
}

export async function sitemapResponse(kind: SitemapKind): Promise<Response> {
  const seen = new Set<string>();
  const entries = (await getURLs(kind)).flatMap(entry => {
    const location = absolute(entry.path);
    if (seen.has(location)) return [];
    seen.add(location);
    const alternates = entry.alternates.map(alternate =>
      `    <xhtml:link rel="alternate" hreflang="${alternate.locale}" href="${escapeXML(absolute(alternate.path))}"/>`,
    );
    const fallback = entry.alternates.find(alternate => alternate.locale === 'en');
    if (fallback) alternates.push(`    <xhtml:link rel="alternate" hreflang="x-default" href="${escapeXML(absolute(fallback.path))}"/>`);
    return [['  <url>', `    <loc>${escapeXML(location)}</loc>`, ...alternates, '  </url>'].join('\n')];
  });
  return xmlResponse(`<urlset xmlns="${namespace}" xmlns:xhtml="http://www.w3.org/1999/xhtml">\n${entries.join('\n')}\n</urlset>`);
}

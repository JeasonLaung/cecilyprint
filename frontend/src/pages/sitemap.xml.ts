import type { APIRoute } from 'astro';
import { sitemapIndexResponse } from '../lib/sitemap';

// Static builds cannot preserve an HTTP redirect; publish XML at both entry URLs.
export const GET: APIRoute = () => sitemapIndexResponse();

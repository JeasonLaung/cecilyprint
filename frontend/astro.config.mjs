import { defineConfig } from 'astro/config';
const backendTarget = `http://127.0.0.1:${process.env.APP_PORT || '8070'}`;
export default defineConfig({
 site: process.env.PUBLIC_SITE_URL || 'https://cecilprint.pages.dev',
 redirects: { '/': '/en/', '/product/': '/en/product/', '/en/terms-of-service/': '/en/terms-and-conditions/', '/es/terms-of-service/': '/es/terms-and-conditions/' },
 trailingSlash: 'always',
 i18n: { defaultLocale: 'en', locales: ['en','es'], routing: { prefixDefaultLocale: true } },
 server: { host: '127.0.0.1', port: 4900 },
 vite: { cacheDir: '.vite', server: { proxy: { '/api': backendTarget, '/static/files': backendTarget } } }
});

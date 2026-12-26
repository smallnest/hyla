// Writes dist/client/sitemap.xml and robots.txt after the build: every page
// the site prerenders, in each locale, at the address pageHead gives it.
import { readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { loadEnv } from 'vite';

const websiteDir = fileURLToPath(new URL('..', import.meta.url));
const outDir = fileURLToPath(new URL('../dist/client/', import.meta.url));

// VITE_SITE_URL from the environment or a .env file, as the build sees it.
const env = loadEnv('production', websiteDir, 'VITE_');
const siteUrl = (env.VITE_SITE_URL ?? 'https://hyla.rpcx.io').replace(/\/$/, '');

const sidebar = JSON.parse(readFileSync(fileURLToPath(new URL('../../docs/sidebar.json', import.meta.url)), 'utf8'));

// The static pages, then the docs in sidebar order (index.md is /docs), then
// any other docs page the prerender wrote (one linked from a doc but not listed
// in the sidebar).
const staticPaths = ['/', '/download', '/docs'];
const sidebarDocs = sidebar.flatMap((section) => section.items);
const prerenderedDocs = readdirSync(`${outDir}docs`)
  .filter((file) => file.endsWith('.html'))
  .map((file) => file.slice(0, -'.html'.length));
const docPaths = [...new Set([...sidebarDocs, ...prerenderedDocs])]
  .filter((name) => name !== 'index')
  .map((name) => `/docs/${name}`);
const paths = [...new Set([...staticPaths, ...docPaths])];

// Same prefixes and language codes as localize() and htmlLang in src/lib/i18n.ts.
const localePrefixes = [
  { prefix: '', hreflang: 'en' },
  { prefix: '/ja', hreflang: 'ja' },
  { prefix: '/zh', hreflang: 'zh-CN' },
];

function urlOf(path, prefix) {
  const localized = prefix ? (path === '/' ? prefix : `${prefix}${path}`) : path;
  return `${siteUrl}${localized}`;
}

function escapeXml(text) {
  return text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

const alternates = (path) =>
  [
    ...localePrefixes.map(({ prefix, hreflang }) => ({ hreflang, href: urlOf(path, prefix) })),
    { hreflang: 'x-default', href: urlOf(path, '') },
  ]
    .map(({ hreflang, href }) => `    <xhtml:link rel="alternate" hreflang="${hreflang}" href="${escapeXml(href)}"/>`)
    .join('\n');

const urls = paths.flatMap((path) =>
  localePrefixes.map(({ prefix }) => `  <url>\n    <loc>${escapeXml(urlOf(path, prefix))}</loc>\n${alternates(path)}\n  </url>`),
);

const sitemap = `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">
${urls.join('\n')}
</urlset>
`;
writeFileSync(`${outDir}sitemap.xml`, sitemap);
writeFileSync(`${outDir}robots.txt`, `User-agent: *\nAllow: /\n\nSitemap: ${siteUrl}/sitemap.xml\n`);
console.log(`sitemap: ${urls.length} URLs -> dist/client/sitemap.xml, robots.txt`);

// Checks the built site in dist/client: every internal link and #anchor in the
// HTML resolves to a built page or file, and sitemap.xml + robots.txt list
// exactly the pages the build wrote.
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../dist/client/', import.meta.url));

if (!existsSync(root)) {
  console.error('check:docs: dist/client is missing; run `bun run build` first');
  process.exit(1);
}

function walk(dir, base = '') {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const rel = base ? `${base}/${entry.name}` : entry.name;
    return entry.isDirectory() ? walk(`${dir}/${entry.name}`, rel) : [rel];
  });
}

const files = new Set(walk(root));
const htmlFiles = [...files].filter((file) => file.endsWith('.html')).sort();
const idsByPage = new Map();

function decode(text) {
  return text.replace(/&amp;/g, '&').replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&quot;/g, '"').replace(/&#39;/g, "'");
}

function anchorKey(text) {
  try {
    return decodeURIComponent(text);
  } catch {
    return text;
  }
}

function htmlFor(path) {
  const clean = path.replace(/^\/+|\/+$/g, '');
  const candidates = clean === '' ? ['index.html'] : [clean, `${clean}.html`, `${clean}/index.html`];
  return candidates.find((candidate) => candidate.endsWith('.html') && files.has(candidate));
}

function resolve(path) {
  const html = htmlFor(path);
  if (html) return html;
  const clean = path.replace(/^\/+|\/+$/g, '');
  return files.has(clean) ? clean : undefined;
}

function idsOf(file) {
  if (!idsByPage.has(file)) {
    const html = readFileSync(`${root}${file}`, 'utf8');
    const ids = new Set();
    for (const match of html.matchAll(/\bid="([^"]+)"/g)) {
      ids.add(match[1]);
      ids.add(anchorKey(match[1]));
    }
    for (const match of html.matchAll(/<a\b[^>]*?\bname="([^"]+)"/g)) {
      ids.add(match[1]);
      ids.add(anchorKey(match[1]));
    }
    idsByPage.set(file, ids);
  }
  return idsByPage.get(file);
}

// The URL a built file answers, as the base a relative link resolves against.
const pageUrl = (file) =>
  file === 'index.html' ? '/' : file.endsWith('/index.html') ? `/${file.slice(0, -'index.html'.length)}` : `/${file}`;
const errors = [];
let links = 0;
let anchors = 0;

for (const file of htmlFiles) {
  const html = readFileSync(`${root}${file}`, 'utf8');
  for (const match of html.matchAll(/<a\b[^>]*?\bhref="([^"]*)"/gi)) {
    const raw = decode(match[1]);
    if (!raw || /^(?:[a-z][a-z0-9+.-]*:|\/\/)/i.test(raw)) continue;
    links++;
    const url = new URL(raw, `https://site.invalid${pageUrl(file)}`);
    let path;
    try {
      path = decodeURIComponent(url.pathname);
    } catch {
      path = url.pathname;
    }
    const fileTarget = resolve(path);
    if (!fileTarget) {
      errors.push(`${file}: link to missing target ${raw}`);
      continue;
    }
    if (url.hash.length > 1) {
      anchors++;
      const hash = url.hash.slice(1);
      if (fileTarget.endsWith('.html')) {
        const ids = idsOf(fileTarget);
        if (!ids.has(hash) && !ids.has(anchorKey(hash))) {
          errors.push(`${file}: link to missing anchor ${raw}`);
        }
      }
    }
  }
}

// A missing translation can silently fall back to English. Require the
// actual local sources as well as links from each prerendered homepage.
const workflows = new Map([
  ['universe', 'universe preview'],
  ['dream', 'dream start'],
  ['wormhole', 'wormhole pack'],
  ['swarm', 'swarm board'],
]);
for (const prefix of ['', '/zh', '/ja']) {
  const home = htmlFor(prefix || '/');
  if (!home) {
    errors.push(`Missing homepage for ${prefix || '/'}`);
    continue;
  }
  const html = readFileSync(`${root}${home}`, 'utf8');
  const folder = new URL(`../../docs${prefix}/`, import.meta.url);
  const cli = readFileSync(new URL('cli.md', folder), 'utf8');
  const agents = readFileSync(new URL('agents.md', folder), 'utf8');
  for (const [slug, command] of workflows) {
    const href = `${prefix}/docs/${slug}`;
    if (!html.includes(`href="${href}"`)) errors.push(`${home}: missing link to ${href}`);
    if (!existsSync(new URL(`${slug}.md`, folder))) errors.push(`${href}: missing local guide`);
    if (!cli.includes(`hyla ${command}`)) errors.push(`docs${prefix}/cli.md: missing hyla ${command}`);
    if (!agents.includes(`](./${slug}.md)`)) errors.push(`docs${prefix}/agents.md: missing ${slug} guide`);
  }
}

// sitemap.xml and robots.txt.
const sitemapFile = `${root}sitemap.xml`;
const robotsFile = `${root}robots.txt`;
if (!existsSync(sitemapFile)) errors.push('dist/client/sitemap.xml is missing');
if (!existsSync(robotsFile)) errors.push('dist/client/robots.txt is missing');

const sitemapPaths = new Set();
let sitemapCount = 0;
let origin = '';
if (existsSync(sitemapFile)) {
  const sitemap = readFileSync(sitemapFile, 'utf8');
  for (const match of sitemap.matchAll(/<loc>([^<]+)<\/loc>/g)) {
    sitemapCount++;
    let url;
    try {
      url = new URL(match[1]);
    } catch {
      errors.push(`sitemap.xml: invalid URL ${match[1]}`);
      continue;
    }
    origin ||= url.origin;
    const path = anchorKey(url.pathname).replace(/\/+$/, '') || '/';
    if (sitemapPaths.has(path)) errors.push(`sitemap.xml: duplicate URL ${match[1]}`);
    sitemapPaths.add(path);
    if (!htmlFor(path)) errors.push(`sitemap.xml: ${match[1]} has no built page`);
  }
  if (!sitemapCount) errors.push('sitemap.xml lists no URLs');
}

if (existsSync(robotsFile)) {
  const robots = readFileSync(robotsFile, 'utf8');
  if (!/^User-agent:\s*\*/m.test(robots)) errors.push('robots.txt: no User-agent rule');
  if (origin && !robots.includes(`Sitemap: ${origin}/sitemap.xml`)) {
    errors.push(`robots.txt: missing "Sitemap: ${origin}/sitemap.xml"`);
  }
}

// Every built HTML page, with /a.html and /a/index.html counting as /a.
const builtPaths = new Set();
for (const file of htmlFiles) {
  const path = `/${file.replace(/(?:^|\/)index\.html$/, '').replace(/\.html$/, '')}`;
  const normalized = path.replace(/\/+$/, '') || '/';
  builtPaths.add(normalized);
  if (!sitemapPaths.has(normalized)) errors.push(`sitemap.xml: missing built page ${normalized} (${file})`);
}

if (errors.length) {
  console.error(`check:docs: ${errors.length} problem(s):`);
  for (const error of errors.slice(0, 100)) console.error(`  ${error}`);
  if (errors.length > 100) console.error(`  …and ${errors.length - 100} more`);
  process.exit(1);
}
console.log(
  `check:docs: ${links} internal links (${anchors} anchors) across ${htmlFiles.length} pages OK; ` +
    `sitemap ${sitemapCount} URLs covers ${builtPaths.size} pages; robots.txt OK`,
);

import { readdirSync, readFileSync } from 'node:fs';
import { relative, sep } from 'node:path';
import { fileURLToPath } from 'node:url';
import type { Plugin } from 'vite';
import matter from 'gray-matter';
import MarkdownExit, { type PluginWithParams } from 'markdown-exit';
import anchor from 'markdown-it-anchor';
import container from 'markdown-it-container';
import { createHighlighter, bundledLanguages, isSpecialLang } from 'shiki';
import { createJavaScriptRegexEngine } from '@shikijs/engine-javascript';

const docsDir = fileURLToPath(new URL('../../docs/', import.meta.url));
const themes = { light: 'github-light', dark: 'github-dark-dimmed' };

export type Heading = { depth: number; slug: string; text: string };

// The language of the page being rendered, for the words the renderer adds:
// the directory of its translation in ../docs, or '' for English.
type Locale = '' | 'ja' | 'zh';
type Env = { locale?: Locale };

const copyCode: Record<Locale, string> = { '': 'Copy Code', ja: 'コードをコピー', zh: '复制代码' };

const META_ID = 'virtual:docs-meta';
const HEADINGS_ID = 'virtual:docs-headings';

// Compiles the Markdown in ../docs into modules of { html, frontmatter,
// headings }. A ?raw import is left alone. Two virtual modules carry what the
// site needs to render its navigation and search without the HTML:
// virtual:docs-meta has each page's title and description, and
// virtual:docs-headings its headings (for the lazy search index).
export function markdown(): Plugin {
  let md: Promise<MarkdownExit> | undefined;
  let parsed: Promise<Record<string, { title: string; description: string; headings: Heading[] }>> | undefined;
  const all = (watch?: (file: string) => void) => {
    parsed ??= readMeta(watch);
    return parsed;
  };
  return {
    name: 'hyla-markdown',
    enforce: 'pre',
    configureServer(server) {
      const reset = (file: string) => {
        if (file.startsWith(docsDir)) parsed = undefined;
      };
      server.watcher.add(docsDir);
      server.watcher.on('add', reset).on('change', reset).on('unlink', reset);
    },
    resolveId(id) {
      if (id === META_ID || id === HEADINGS_ID) return `\0${id}`;
    },
    async load(id) {
      if (id !== `\0${META_ID}` && id !== `\0${HEADINGS_ID}`) return;
      const pages = await all((file) => this.addWatchFile(file));
      if (id === `\0${META_ID}`) {
        const meta = Object.fromEntries(
          Object.entries(pages).map(([file, { title, description }]) => [file, { title, description }]),
        );
        return `export default ${JSON.stringify(meta)};`;
      }
      const headingsByPage = Object.fromEntries(Object.entries(pages).map(([file, { headings }]) => [file, headings]));
      return `export default ${JSON.stringify(headingsByPage)};`;
    },
    async transform(source, id) {
      if (!id.startsWith(docsDir) || !id.endsWith('.md')) return;
      md ??= createCompiler();
      const compiler = await md;
      const locale = (id.slice(docsDir.length).match(/^(ja|zh)\//)?.[1] ?? '') as Locale;
      const { data: frontmatter, content } = matter(docsLinks(source, locale && `/${locale}`));
      const env: Env = { locale };
      const tokens = compiler.parse(content, env);
      const html = await compiler.renderer.renderAsync(tokens, compiler.options, env);
      const out = { html, frontmatter, headings: headings(tokens) };
      return { code: `export default ${JSON.stringify(out)};`, map: null };
    },
  };
}

// Every doc's frontmatter and headings, parsed without highlighting or
// rendering its HTML, keyed the way import.meta.glob sees the file.
async function readMeta(watch?: (file: string) => void) {
  const parser = createParser();
  const out: Record<string, { title: string; description: string; headings: Heading[] }> = {};
  const walk = (dir: string): string[] =>
    readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
      const path = `${dir}${entry.name}`;
      return entry.isDirectory() ? walk(`${path}/`) : entry.name.endsWith('.md') ? [path] : [];
    });
  for (const file of walk(docsDir).sort()) {
    watch?.(file);
    const rel = relative(docsDir, file).split(sep).join('/');
    const [dir] = rel.split('/');
    const locale = (dir === 'ja' || dir === 'zh' ? dir : '') as Locale;
    const name = locale ? rel.slice(locale.length + 1) : rel;
    const source = readFileSync(file, 'utf8');
    const { data, content } = matter(docsLinks(source, locale && `/${locale}`));
    const headings = parsedHeadings(parser, content, { locale });
    const frontmatter = data as { title?: string; description?: string };
    out[`../../../docs/${rel}`] = {
      title: frontmatter.title ?? headings.find((h) => h.depth === 1)?.text ?? name.replace(/\.md$/, ''),
      description: frontmatter.description ?? '',
      headings,
    };
  }
  return out;
}

function parsedHeadings(parser: MarkdownExit, content: string, env: Env): Heading[] {
  return headings(parser.parse(content, env));
}

// The docs link to each other as ./page.md, and show pictures as
// ./images/name.jpg, which both read well on GitHub. Served at /docs/page,
// and /docs for index.md, such links would resolve against the wrong
// directory, so make them absolute, under /ja and /zh for the translations;
// the build copies docs/images to /img/docs for the pictures.
function docsLinks(source: string, prefix: string) {
  return source
    .replace(/\]\(\.\/([\w/-]+)\.md(#[\w-]+)?\)/g, (_, page: string, hash = '') => {
      const path = page === 'index' ? '/docs' : `/docs/${page.replace(/\/index$/, '')}`;
      return `](${prefix}${path}${hash})`;
    })
    .replace(/\]\(\.\/images\/([\w.-]+)\)/g, (_, name: string) => `](/img/docs/${name})`);
}

// The Markdown parser and its plugins, shared by the HTML renderer and the
// metadata pass so their heading slugs match.
function createParser() {
  const md = new MarkdownExit({ html: true, linkify: true });

  // ::: tip and friends, as VitePress renders them.
  for (const [kind, title, jaTitle, zhTitle] of [
    ['tip', 'TIP', 'ヒント', '提示'],
    ['info', 'INFO', '情報', '信息'],
    ['warning', 'WARNING', '注意', '警告'],
    ['danger', 'DANGER', '危険', '危险'],
  ] as const) {
    md.use(container, kind, {
      render(tokens: { nesting: number; info: string }[], idx: number, _options: unknown, env: Env) {
        const token = tokens[idx]!;
        if (token.nesting !== 1) return '</div>\n';
        const info = token.info.trim().slice(kind.length).trim();
        const cls = 'custom-block-title' + (info ? '' : ' custom-block-title-default');
        return `<div class="${kind} custom-block"><p class="${cls}">${md.renderInline(info || { '': title, ja: jaTitle, zh: zhTitle }[env.locale ?? ''])}</p>\n`;
      },
    });
  }

  // markdown-it-anchor is typed against markdown-it's Ruler; markdown-exit's
  // identical plugin protocol differs only in the private fields of its types.
  md.use(anchor as unknown as PluginWithParams, { permalink: anchor.permalink.ariaHidden({ placement: 'before' }) });
  return md;
}

async function createCompiler() {
  const md = createParser();
  const highlighter = await createHighlighter({
    engine: createJavaScriptRegexEngine(),
    themes: [themes.light, themes.dark],
    langs: [],
  });

  // Highlighted, in a wrapper with the language's name and a copy button,
  // which DocsView wires up.
  md.renderer.rules.fence = async (tokens, idx, _options, env) => {
    const token = tokens[idx]!;
    const label = token.info.trim().split(/\s+/)[0] ?? '';
    let lang = label || 'text';
    if (!isSpecialLang(lang) && !highlighter.getLoadedLanguages().includes(lang)) {
      if (lang in bundledLanguages) await highlighter.loadLanguage(lang as keyof typeof bundledLanguages);
      else lang = 'text';
    }
    const code = highlighter.codeToHtml(token.content, { lang, themes, defaultColor: 'light' });
    return `<div class="language-${label}"><button title="${copyCode[(env as Env).locale ?? '']}" class="copy"></button><span class="lang">${label}</span>${code}</div>`;
  };

  // External links open in a new tab.
  md.renderer.rules.link_open = (tokens, idx, options, _env, self) => {
    const token = tokens[idx]!;
    if (/^[a-z]+:/i.test(token.attrGet('href') ?? '')) {
      token.attrSet('target', '_blank');
      token.attrSet('rel', 'noreferrer');
    }
    return self.renderToken(tokens, idx, options);
  };

  return md;
}

function headings(tokens: ReturnType<MarkdownExit['parse']>): Heading[] {
  const out: Heading[] = [];
  tokens.forEach((token, i) => {
    if (token.type !== 'heading_open') return;
    const text = (tokens[i + 1]?.children ?? [])
      .filter((child) => child.type === 'text' || child.type === 'code_inline')
      .map((child) => child.content)
      .join('')
      .trim();
    out.push({ depth: Number(token.tag.slice(1)), slug: token.attrGet('id') ?? '', text });
  });
  return out;
}

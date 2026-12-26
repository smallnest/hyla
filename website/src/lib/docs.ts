import type { Heading } from '../../plugins/markdown';
import sidebarJson from '../../../docs/sidebar.json';
import meta from 'virtual:docs-meta';
import { localize, locales, t, type Locale } from './i18n';

// The docs live in ../docs, a workspace package of their own, in English,
// with the Japanese in ../docs/ja and the Chinese in ../docs/zh. plugins/markdown
// compiles each file into its HTML, frontmatter and headings; this module
// carries only each page's title, description and place in the sidebar, and
// fetches a page's HTML and headings on demand, so the docs route ships the
// reader's language and page rather than every doc.
type DocMeta = { title: string; description: string };
export type DocContent = { html: string; headings: Heading[] };

const modules = import.meta.glob<DocContent>('../../../docs/**/*.md', { import: 'default' });

export type Doc = {
  slug: string; // "" for the docs' index
  href: string;
  title: string;
  description: string;
};

// The docs of each locale by slug. A page not yet translated shows in English.
export const docs: Record<Locale, Map<string, Doc>> = { en: new Map(), ja: new Map(), zh: new Map() };
// The source file of each page, for loadDoc: its own translation, or English.
const sources: Record<Locale, Map<string, string>> = { en: new Map(), ja: new Map(), zh: new Map() };
for (const [file, mod] of Object.entries(meta as Record<string, DocMeta>)) {
  const { locale, name } = docPath(file);
  const slug = name === 'index' ? '' : name.replace(/\/index$/, '');
  docs[locale].set(slug, {
    slug,
    href: localize(slug ? `/docs/${slug}` : '/docs', locale),
    title: mod.title,
    description: mod.description,
  });
  sources[locale].set(slug, file);
}
for (const locale of locales.filter((l) => l !== 'en')) {
  for (const [slug, doc] of docs.en) {
    if (docs[locale].has(slug)) continue;
    docs[locale].set(slug, { ...doc, href: localize(doc.href, locale) });
    sources[locale].set(slug, sources.en.get(slug)!);
  }
}

// The page's compiled HTML and headings, loaded when its route visits it.
export async function loadDoc(locale: Locale, slug: string): Promise<DocContent> {
  const file = sources[locale].get(slug);
  const load = file && modules[file];
  if (!load) throw new Error(`docs page not found: ${locale}/${slug || 'index'}`);
  const { html, headings } = await load();
  return { html, headings };
}

// A file of ../docs to its locale and its name there: ja/cli.md is cli in ja.
export function docPath(file: string): { locale: Locale; name: string } {
  const path = file.replace(/^.*\/docs\//, '').replace(/\.md$/, '');
  const locale = locales.find((l) => l !== 'en' && path.startsWith(`${l}/`)) ?? 'en';
  return { locale, name: locale === 'en' ? path : path.slice(locale.length + 1) };
}

export type SidebarSection = { title: string; items: Doc[] };

export const sidebar = {} as Record<Locale, SidebarSection[]>;
for (const locale of locales) {
  sidebar[locale] = (sidebarJson as { title: string; items: string[] }[]).map((section) => ({
    title: t(locale).sections[section.title] ?? section.title,
    items: section.items.map((name) => {
      const doc = docs[locale].get(name === 'index' ? '' : name);
      if (!doc) throw new Error(`docs/sidebar.json lists "${name}", but docs/${name}.md is missing`);
      return doc;
    }),
  }));
}

// The docs in sidebar order, for previous and next links.
export const ordered = {} as Record<Locale, Doc[]>;
for (const locale of locales) ordered[locale] = sidebar[locale].flatMap((section) => section.items);

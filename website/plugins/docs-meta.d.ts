declare module 'virtual:docs-meta' {
  const meta: Record<string, { title: string; description: string }>;
  export default meta;
}

declare module 'virtual:docs-headings' {
  const headings: Record<string, { depth: number; slug: string; text: string }[]>;
  export default headings;
}

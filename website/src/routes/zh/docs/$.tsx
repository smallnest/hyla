import { createFileRoute, notFound } from '@tanstack/solid-router';
import DocsView, { docHead } from '../../../components/DocsView';
import { docs, loadDoc } from '../../../lib/docs';

export const Route = createFileRoute('/zh/docs/$')({
  loader: async ({ params }) => {
    const slug = params._splat ?? '';
    if (!docs.zh.has(slug)) throw notFound();
    return loadDoc('zh', slug);
  },
  head: ({ params }) => docHead('zh', params._splat ?? ''),
  component: DocPage,
});

function DocPage() {
  const params = Route.useParams();
  const data = Route.useLoaderData();
  return <DocsView locale="zh" slug={params()._splat ?? ''} html={data().html} headings={data().headings} />;
}

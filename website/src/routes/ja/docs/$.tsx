import { createFileRoute, notFound } from '@tanstack/solid-router';
import DocsView, { docHead } from '../../../components/DocsView';
import { docs, loadDoc } from '../../../lib/docs';

export const Route = createFileRoute('/ja/docs/$')({
  loader: async ({ params }) => {
    const slug = params._splat ?? '';
    if (!docs.ja.has(slug)) throw notFound();
    return loadDoc('ja', slug);
  },
  head: ({ params }) => docHead('ja', params._splat ?? ''),
  component: DocPage,
});

function DocPage() {
  const params = Route.useParams();
  const data = Route.useLoaderData();
  return <DocsView locale="ja" slug={params()._splat ?? ''} html={data().html} headings={data().headings} />;
}

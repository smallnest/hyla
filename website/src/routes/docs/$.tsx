import { createFileRoute, notFound } from '@tanstack/solid-router';
import DocsView, { docHead } from '../../components/DocsView';
import { docs, loadDoc } from '../../lib/docs';

export const Route = createFileRoute('/docs/$')({
  loader: async ({ params }) => {
    const slug = params._splat ?? '';
    if (!docs.en.has(slug)) throw notFound();
    return loadDoc('en', slug);
  },
  head: ({ params }) => docHead('en', params._splat ?? ''),
  component: DocPage,
});

function DocPage() {
  const params = Route.useParams();
  const data = Route.useLoaderData();
  return <DocsView locale="en" slug={params()._splat ?? ''} html={data().html} headings={data().headings} />;
}

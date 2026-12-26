import { createFileRoute } from '@tanstack/solid-router';
import DocsView, { docHead } from '../../components/DocsView';
import { loadDoc } from '../../lib/docs';

export const Route = createFileRoute('/docs/')({
  loader: () => loadDoc('en', ''),
  head: () => docHead('en', ''),
  component: DocPage,
});

function DocPage() {
  const data = Route.useLoaderData();
  return <DocsView locale="en" slug="" html={data().html} headings={data().headings} />;
}

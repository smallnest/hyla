import { createFileRoute } from '@tanstack/solid-router';
import DocsView, { docHead } from '../../../components/DocsView';
import { loadDoc } from '../../../lib/docs';

export const Route = createFileRoute('/ja/docs/')({
  loader: () => loadDoc('ja', ''),
  head: () => docHead('ja', ''),
  component: DocPage,
});

function DocPage() {
  const data = Route.useLoaderData();
  return <DocsView locale="ja" slug="" html={data().html} headings={data().headings} />;
}

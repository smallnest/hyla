import { createFileRoute } from '@tanstack/solid-router';
import DocsView, { docHead } from '../../../components/DocsView';
import { loadDoc } from '../../../lib/docs';

export const Route = createFileRoute('/zh/docs/')({
  loader: () => loadDoc('zh', ''),
  head: () => docHead('zh', ''),
  component: DocPage,
});

function DocPage() {
  const data = Route.useLoaderData();
  return <DocsView locale="zh" slug="" html={data().html} headings={data().headings} />;
}

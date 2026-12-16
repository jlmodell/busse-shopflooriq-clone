import { DocView } from "@/components/docs/doc-view";

export default async function Page({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <DocView id={id} />;
}

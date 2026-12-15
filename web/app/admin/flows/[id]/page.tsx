import { FlowEditor } from "@/components/flows/flow-editor";

export default async function FlowPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <FlowEditor id={id === "new" ? undefined : id} />;
}

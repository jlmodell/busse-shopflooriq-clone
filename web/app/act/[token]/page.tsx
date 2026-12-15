import { ActScreen } from "@/components/act/act-screen";

export default async function ActPage({
  params,
}: {
  params: Promise<{ token: string }>;
}) {
  const { token } = await params;
  return <ActScreen token={token} />;
}

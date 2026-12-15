import { SiteHeader } from "@/components/site-header";

export function PlaceholderScreen({
  current,
  title,
  task,
  detail,
}: {
  current: string;
  title: string;
  task: string;
  detail: string;
}) {
  return (
    <div className="min-h-svh">
      <SiteHeader current={current} />
      <main className="mx-auto flex w-full max-w-3xl flex-col gap-3 px-4 py-10">
        <h1 className="text-2xl font-medium">{title}</h1>
        <p className="text-muted-foreground">{detail}</p>
        <p className="text-sm text-muted-foreground">Task {task}. Not built yet.</p>
      </main>
    </div>
  );
}

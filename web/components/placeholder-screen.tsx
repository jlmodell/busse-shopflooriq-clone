import { SiteChrome } from "@/components/site-chrome";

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
    <SiteChrome current={current}>
      <div className="page">
        <p className="eyebrow">{task}</p>
        <h1>{title}</h1>
        <p className="lede">{detail}</p>
        <p className="note" style={{ marginTop: 12 }}>
          Not built yet.
        </p>
      </div>
    </SiteChrome>
  );
}

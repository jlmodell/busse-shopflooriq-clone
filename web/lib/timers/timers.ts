import type { TimerRun } from "@/lib/api/client";

const LOT_RE = /^\s*(.+?)-([A-Za-z]?\d{5,})-(\d+)\s*([A-Za-z]*)\s*$/;

export type LotPreview = {
  item: string;
  lot: string;
  qty: number;
  unit: string;
} | null;

/** Mirrors server ParseLot: ITEM-LOT-QTY[UNIT], e.g. 9589R1-2330614-20CS. */
export function previewLot(raw: string): LotPreview {
  const m = LOT_RE.exec(raw);
  if (!m) return null;
  return {
    item: m[1]!.toUpperCase(),
    lot: m[2]!.toUpperCase(),
    qty: Number(m[3]),
    unit: m[4]!.toUpperCase(),
  };
}

/**
 * Running time shown on the tablet: sum of running segments (pauses excluded).
 * Break/off-shift time is subtracted by the server when the lot completes.
 */
export function runningSeconds(
  run: Pick<TimerRun, "segments" | "startedAt">,
  now: Date,
): number {
  const segs = run.segments?.length ? run.segments : [{ start: run.startedAt }];
  let total = 0;
  for (const s of segs) {
    const a = Date.parse(s.start);
    const b = s.end ? Date.parse(s.end) : now.getTime();
    if (Number.isFinite(a) && Number.isFinite(b) && b > a) total += b - a;
  }
  return Math.floor(total / 1000);
}

/** 0:07, 12:05, 3:04:09 */
export function formatSeconds(total: number): string {
  const s = Math.max(0, Math.floor(total));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = s % 60;
  const pad = (n: number) => String(n).padStart(2, "0");
  return h > 0 ? `${h}:${pad(m)}:${pad(sec)}` : `${m}:${pad(sec)}`;
}

/** Fold an SSE timer.updated into the open-run list for one station. */
export function applyRun(
  runs: TimerRun[],
  run: TimerRun,
  stationId: string,
): TimerRun[] {
  const rest = runs.filter((r) => r.id !== run.id);
  if (
    run.stationId !== stationId ||
    (run.status !== "running" && run.status !== "paused")
  )
    return rest;
  return [...rest, run].sort((a, b) => a.startedAt.localeCompare(b.startedAt));
}

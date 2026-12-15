"use client";

import { useEffect, useState } from "react";
import { API_BASE } from "@/lib/api/client";
import { formatAge, type StatusItem } from "@/lib/status/status";
import { plantTime } from "@/lib/settings/settings";

type Status = { working: StatusItem[]; waiting: StatusItem[] };

/**
 * Who's working what, and what's still waiting (docs/COMMS.md §5).
 * Polls /status every 10 s; cheap, and works on every screen.
 */
export function StatusBar({ compact = false }: { compact?: boolean }) {
  const [data, setData] = useState<Status | null>(null);
  const [now, setNow] = useState(() => new Date());

  useEffect(() => {
    let alive = true;
    const load = () =>
      fetch(`${API_BASE}/status`, { credentials: "same-origin" })
        .then((r) => (r.ok ? r.json() : null))
        .then((j: Status | null) => alive && j && setData(j))
        .catch(() => undefined);
    void load();
    const poll = window.setInterval(load, 10_000);
    const tick = window.setInterval(() => setNow(new Date()), 30_000);
    return () => {
      alive = false;
      window.clearInterval(poll);
      window.clearInterval(tick);
    };
  }, []);

  if (!data) return null;
  const chip =
    "inline-flex items-center gap-2 rounded-full border px-3 py-1 " +
    (compact ? "text-sm" : "text-base");
  return (
    <section
      aria-label="Who's working"
      className="flex flex-wrap items-center gap-2"
    >
      {data.working.length === 0 && data.waiting.length === 0 ? (
        <span className="text-sm text-muted-foreground">
          All clear — nobody is waiting.
        </span>
      ) : null}
      {data.working.map((w) => (
        <span
          key={w.ticketId}
          className={chip}
          title={`${w.status} since ${plantTime(w.since)}`}
        >
          <Dot color={w.color} />
          <b>{w.person || "Someone"}</b>
          <span aria-hidden="true">→</span>
          <span>
            {w.station} · {w.queue}
          </span>
          <span className="tabular-nums text-muted-foreground">
            ({formatAge(w.since, now)})
          </span>
        </span>
      ))}
      {data.waiting.map((w) => (
        <span
          key={w.ticketId}
          className={
            chip +
            (w.level > 0
              ? " border-red-600 text-red-700 dark:text-red-400"
              : "")
          }
        >
          <Dot color={w.color} />
          <b>Waiting:</b>
          <span>
            {w.station} · {w.queue}
          </span>
          <span className="tabular-nums">
            ({formatAge(w.since, now)}
            {w.rung && w.level > 0 ? `, ${w.rung}` : ""})
          </span>
        </span>
      ))}
    </section>
  );
}

function Dot({ color }: { color: string }) {
  return (
    <span
      aria-hidden="true"
      className="inline-block size-3 rounded-full"
      style={{ background: color || "#FFB400" }}
    />
  );
}

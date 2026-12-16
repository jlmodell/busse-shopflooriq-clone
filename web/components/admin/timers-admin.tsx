"use client";

import { useEffect, useState } from "react";
import {
  adminList,
  adminSave,
  errorMessage,
  listCalendars,
  listLines,
  listStations,
  type Timer,
  type TimerRun,
} from "@/lib/api/client";
import type { BreakCalendar, Line, Station } from "@/lib/api/types";
import { API_BASE } from "@/lib/api/client";
import { plantTime } from "@/lib/settings/settings";

const field = "rounded-md border bg-background px-2 py-1.5 text-sm";

type Summary = {
  count: number;
  completed: number;
  good: number;
  notGood: number;
  avgWorkedSeconds: number;
  avgWallSeconds: number;
  medianWorkedSeconds: number;
  medianWallSeconds: number;
  goodPct: number;
};

export function mins(sec: number): string {
  if (!sec) return "—";
  const m = Math.round(sec / 60);
  return m < 60 ? `${m}m` : `${Math.floor(m / 60)}h ${m % 60}m`;
}

/** Job timers: setup (which stations, break calendar, not-good reasons) and lot history. */
export function TimersAdmin() {
  const [tab, setTab] = useState<"history" | "setup">("history");
  const [timers, setTimers] = useState<Timer[]>([]);
  const [stations, setStations] = useState<Station[]>([]);
  const [lines, setLines] = useState<Line[]>([]);
  const [cals, setCals] = useState<BreakCalendar[]>([]);
  const [err, setErr] = useState("");

  async function load() {
    const [ts, ss, ls, cs] = await Promise.all([
      adminList<Timer>("timers"),
      listStations(),
      listLines(),
      listCalendars(),
    ]);
    setTimers([...ts].sort((a, b) => a.name.localeCompare(b.name)));
    setStations([...ss].sort((a, b) => a.name.localeCompare(b.name)));
    setLines(ls);
    setCals(cs);
  }
  useEffect(() => {
    load().catch((e) => setErr(errorMessage(e, "Could not load timers.")));
  }, []);

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="mr-auto text-2xl font-medium">Job timers</h1>
        <div className="flex rounded-md border text-sm">
          {(["history", "setup"] as const).map((t) => (
            <button
              key={t}
              type="button"
              onClick={() => setTab(t)}
              className={`px-3 py-1.5 ${tab === t ? "bg-muted font-medium" : ""}`}
            >
              {t === "history" ? "Lot history" : "Setup"}
            </button>
          ))}
        </div>
      </div>
      {err ? <p className="text-red-700">{err}</p> : null}
      {tab === "history" ? (
        <LotHistory timers={timers} stations={stations} />
      ) : (
        <TimerSetup
          timers={timers}
          stations={stations}
          lines={lines}
          cals={cals}
          onSaved={load}
        />
      )}
    </div>
  );
}

function LotHistory({
  timers,
  stations,
}: {
  timers: Timer[];
  stations: Station[];
}) {
  const [f, setF] = useState({
    timer: "",
    station: "",
    q: "",
    from: "",
    to: "",
  });
  const [runs, setRuns] = useState<TimerRun[] | null>(null);
  const [sum, setSum] = useState<Summary | null>(null);
  const [err, setErr] = useState("");
  const qs = new URLSearchParams(
    Object.entries(f).filter(([, v]) => v) as [string, string][],
  ).toString();

  useEffect(() => {
    const t = window.setTimeout(() => {
      fetch(`${API_BASE}/timer-runs/history?${qs}&limit=300`, {
        credentials: "include",
      })
        .then(async (r) => {
          const j = await r.json();
          if (!r.ok) throw new Error(j.message ?? "Could not load");
          setRuns(j.runs);
          setSum(j.summary);
          setErr("");
        })
        .catch((e: Error) => setErr(e.message));
    }, 300);
    return () => window.clearTimeout(t);
  }, [qs]);

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-end gap-3 text-sm">
        <label className="flex flex-col gap-1">
          Search lot / item
          <input
            value={f.q}
            onChange={(e) => setF({ ...f, q: e.target.value })}
            className={`${field} w-56`}
            placeholder="9589R1 or 2330614"
          />
        </label>
        <label className="flex flex-col gap-1">
          Timer
          <select
            value={f.timer}
            onChange={(e) => setF({ ...f, timer: e.target.value })}
            className={field}
          >
            <option value="">All</option>
            {timers.map((t) => (
              <option key={t.id} value={t.id}>
                {t.name}
              </option>
            ))}
          </select>
        </label>
        <label className="flex flex-col gap-1">
          Station
          <select
            value={f.station}
            onChange={(e) => setF({ ...f, station: e.target.value })}
            className={field}
          >
            <option value="">All</option>
            {stations.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name}
              </option>
            ))}
          </select>
        </label>
        <label className="flex flex-col gap-1">
          From
          <input
            type="date"
            value={f.from}
            onChange={(e) => setF({ ...f, from: e.target.value })}
            className={field}
          />
        </label>
        <label className="flex flex-col gap-1">
          To
          <input
            type="date"
            value={f.to}
            onChange={(e) => setF({ ...f, to: e.target.value })}
            className={field}
          />
        </label>
        <a
          href={`${API_BASE}/timer-runs/history?${qs}&format=csv`}
          className="rounded-md border px-3 py-1.5"
        >
          Download CSV
        </a>
      </div>
      {err ? <p className="text-red-700">{err}</p> : null}
      {sum ? (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          {[
            ["Lots", sum.count.toLocaleString()],
            [
              "Typical worked time (median)",
              `${mins(sum.medianWorkedSeconds)} · avg ${mins(sum.avgWorkedSeconds)}`,
            ],
            [
              "Typical wall time (median)",
              `${mins(sum.medianWallSeconds)} · avg ${mins(sum.avgWallSeconds)}`,
            ],
            [
              "Good",
              sum.completed
                ? `${sum.goodPct.toFixed(1)}% (${sum.notGood} not good)`
                : "—",
            ],
          ].map(([k, v]) => (
            <div key={k} className="rounded-lg border p-3">
              <p className="text-xs text-muted-foreground">{k}</p>
              <p className="text-xl font-semibold">{v}</p>
            </div>
          ))}
        </div>
      ) : null}
      {runs === null ? (
        <p>Loading…</p>
      ) : (
        <div className="overflow-x-auto rounded-lg border">
          <table className="w-full text-sm">
            <thead className="bg-muted/50 text-left">
              <tr>
                <th className="p-2">Started</th>
                <th className="p-2">Lot</th>
                <th className="p-2">Item</th>
                <th className="p-2 text-right">Qty</th>
                <th className="p-2">Timer · station</th>
                <th className="p-2 text-right">Worked</th>
                <th className="p-2 text-right">Wall</th>
                <th className="p-2">Result</th>
              </tr>
            </thead>
            <tbody>
              {runs.map((r) => (
                <tr key={r.id} className="border-t">
                  <td className="whitespace-nowrap p-2">
                    {plantTime(r.startedAt, {
                      month: "short",
                      day: "numeric",
                      year: "2-digit",
                      hour: "numeric",
                      minute: "2-digit",
                    })}
                  </td>
                  <td className="p-2 font-mono">{r.lot}</td>
                  <td className="p-2">{r.item}</td>
                  <td className="p-2 text-right">
                    {r.qty ? `${r.qty} ${r.unit}` : ""}
                  </td>
                  <td className="p-2">
                    {r.timerName}
                    {r.stationName ? ` · ${r.stationName}` : ""}
                  </td>
                  <td className="p-2 text-right tabular-nums">
                    {mins(r.workedSeconds)}
                  </td>
                  <td className="p-2 text-right tabular-nums">
                    {mins(r.wallSeconds)}
                  </td>
                  <td className="p-2">
                    {r.status !== "completed" ? (
                      <span className="text-muted-foreground">{r.status}</span>
                    ) : r.good ? (
                      <span className="text-green-700">Good</span>
                    ) : (
                      <span className="text-red-700">
                        Not good{r.notGoodReason ? ` — ${r.notGoodReason}` : ""}
                      </span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {sum && runs.length < sum.count ? (
            <p className="border-t p-2 text-sm text-muted-foreground">
              Showing the newest {runs.length} of {sum.count.toLocaleString()}.
              Narrow the search or download the CSV for all.
            </p>
          ) : null}
        </div>
      )}
    </div>
  );
}

function TimerSetup({
  timers,
  stations,
  lines,
  cals,
  onSaved,
}: {
  timers: Timer[];
  stations: Station[];
  lines: Line[];
  cals: BreakCalendar[];
  onSaved: () => Promise<void>;
}) {
  const [draft, setDraft] = useState<Timer | null>(null);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const byLine = [
    ...lines.map((l) => ({
      name: l.name,
      stations: stations.filter((s) => s.lineId === l.id),
    })),
    {
      name: "Other",
      stations: stations.filter((s) => !lines.some((l) => l.id === s.lineId)),
    },
  ].filter((g) => g.stations.length);

  async function save() {
    if (!draft) return;
    try {
      await adminSave("timers", draft.id, {
        ...draft,
        name: draft.name.trim(),
        notGoodReasons: draft.notGoodReasons
          .map((x) => x.trim())
          .filter(Boolean),
      });
      await onSaved();
      setMsg({ ok: true, text: `Saved ${draft.name}.` });
      setDraft(null);
    } catch (e) {
      setMsg({ ok: false, text: errorMessage(e, "Could not save.") });
    }
  }

  return (
    <div className="grid gap-5 lg:grid-cols-[16rem_1fr]">
      <div className="flex flex-col gap-2">
        <button
          type="button"
          onClick={() =>
            setDraft({
              id: "",
              name: "",
              stationIds: [],
              calendarId: "",
              active: true,
              notGoodReasons: ["Machine problem", "Material problem", "Other"],
            } as Timer)
          }
          className="rounded-md bg-teal-700 px-3 py-1.5 text-sm font-medium text-white"
        >
          + New timer
        </button>
        <ul className="divide-y rounded-lg border">
          {timers.map((t) => (
            <li key={t.id}>
              <button
                type="button"
                onClick={() => setDraft(t)}
                className={`w-full p-2 text-left text-sm hover:bg-muted/50 ${draft?.id === t.id ? "bg-muted" : ""}`}
              >
                <span className="font-medium">{t.name}</span>
                <span className="block text-xs text-muted-foreground">
                  {t.stationIds.length} station
                  {t.stationIds.length === 1 ? "" : "s"}
                  {t.active ? "" : " · off"}
                </span>
              </button>
            </li>
          ))}
        </ul>
      </div>
      <div className="flex flex-col gap-3">
        {msg ? (
          <p
            className={`rounded-md p-2 text-sm ${msg.ok ? "bg-green-100 text-green-900" : "bg-red-50 text-red-900"}`}
          >
            {msg.text}
          </p>
        ) : null}
        {draft ? (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void save();
            }}
            className="flex flex-col gap-4 rounded-lg border p-4"
          >
            <div className="flex flex-wrap gap-3">
              <label className="flex flex-1 flex-col gap-1 text-sm">
                Name (shown on the station)
                <input
                  value={draft.name}
                  onChange={(e) => setDraft({ ...draft, name: e.target.value })}
                  className={field}
                  required
                />
              </label>
              <label className="flex items-center gap-2 self-end text-sm">
                <input
                  type="checkbox"
                  checked={draft.active}
                  onChange={(e) =>
                    setDraft({ ...draft, active: e.target.checked })
                  }
                />
                On
              </label>
            </div>
            <label className="flex flex-col gap-1 text-sm">
              Breaks don&apos;t count toward worked time
              <select
                value={draft.calendarId}
                onChange={(e) =>
                  setDraft({ ...draft, calendarId: e.target.value })
                }
                className={field}
              >
                <option value="">(no break calendar — shifts only)</option>
                {cals.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </select>
            </label>
            <fieldset className="flex flex-col gap-2 text-sm">
              <legend className="mb-1">Stations that show it</legend>
              {byLine.map((g) => (
                <div key={g.name}>
                  <p className="text-xs font-semibold text-muted-foreground">
                    {g.name}
                  </p>
                  <div className="flex flex-wrap gap-x-4 gap-y-1">
                    {g.stations.map((s) => (
                      <label key={s.id} className="flex items-center gap-1">
                        <input
                          type="checkbox"
                          checked={draft.stationIds.includes(s.id)}
                          onChange={(e) =>
                            setDraft({
                              ...draft,
                              stationIds: e.target.checked
                                ? [...draft.stationIds, s.id]
                                : draft.stationIds.filter((x) => x !== s.id),
                            })
                          }
                        />
                        {s.name}
                      </label>
                    ))}
                  </div>
                </div>
              ))}
            </fieldset>
            <label className="flex flex-col gap-1 text-sm">
              &quot;Not good&quot; reasons — quick picks when a lot is finished
              not good (one per line; &quot;Other&quot; lets them type)
              <textarea
                rows={4}
                value={draft.notGoodReasons.join("\n")}
                onChange={(e) =>
                  setDraft({
                    ...draft,
                    notGoodReasons: e.target.value.split("\n"),
                  })
                }
                className={field}
              />
            </label>
            <button
              type="submit"
              className="self-start rounded-md bg-teal-700 px-4 py-2 font-medium text-white"
            >
              Save
            </button>
          </form>
        ) : (
          <p className="text-sm text-muted-foreground">
            Pick a timer or add one.
          </p>
        )}
      </div>
    </div>
  );
}

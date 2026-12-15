"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import { BusseLogo } from "@/components/busse-logo";
import {
  adminList,
  listCalendars,
  listLines,
  listStations,
} from "@/lib/api/client";
import type { BreakCalendar, Line, Station } from "@/lib/api/types";
import {
  blankFlow,
  CHANNELS,
  getFlow,
  getYAML,
  ladderProblems,
  problemsOf,
  saveFlow,
  saveYAML,
  simulate,
  targetLabel,
  type Flow,
  type Rung,
  type Simulation,
} from "@/lib/flows/flows";
import { TargetPicker, type Directory } from "./target-picker";

type DirUser = {
  email: string;
  name: string;
  department?: string;
  title?: string;
  active: boolean;
};
type DirGroup = { name: string };

const box = "flex flex-col gap-3 rounded-lg border p-4";
const field = "rounded-md border bg-background px-2 py-1";
const lines = (xs?: string[]) => (xs ?? []).join("\n");
const unlines = (s: string) => s.split("\n");

/**
 * Ladder editor: who hears about a request, when, how, and what the lights do.
 * Same model as the YAML (docs/COMMS.md), so anything here round-trips there.
 * Kept general on purpose: a "request" can later be a document moving
 * through approvers (stop on complete, one rung per approver).
 */
export function FlowEditor({ id }: { id?: string }) {
  const router = useRouter();
  const [flow, setFlow] = useState<Flow | null>(id ? null : blankFlow());
  const [tab, setTab] = useState<"form" | "yaml">("form");
  const [yaml, setYaml] = useState("");
  const [dir, setDir] = useState<Directory>({
    groups: [],
    people: [],
    departments: [],
    titles: [],
  });
  const [stations, setStations] = useState<Station[]>([]);
  const [lineList, setLineList] = useState<Line[]>([]);
  const [cals, setCals] = useState<BreakCalendar[]>([]);
  const [previewStation, setPreviewStation] = useState("");
  const [sim, setSim] = useState<Simulation | null>(null);
  const [problems, setProblems] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState("");
  const [loadErr, setLoadErr] = useState("");

  useEffect(() => {
    if (id) getFlow(id).then(setFlow, (e) => setLoadErr(problemsOf(e)[0]));
    void Promise.all([
      adminList<DirUser>("users").catch(() => []),
      fetch("/api/v1/groups", { credentials: "include" })
        .then((r) => (r.ok ? (r.json() as Promise<DirGroup[]>) : []))
        .catch(() => [] as DirGroup[]),
      listStations().catch(() => []),
      listLines().catch(() => []),
      listCalendars().catch(() => []),
    ]).then(([us, gs, st, ls, cs]) => {
      const active = us.filter((u) => u.active !== false);
      const uniq = (xs: (string | undefined)[]) =>
        [...new Set(xs.filter((x): x is string => !!x))].sort();
      setDir({
        groups: gs.map((g) => g.name).sort(),
        people: active
          .map((u) => ({ email: u.email, name: u.name }))
          .sort((a, b) => a.name.localeCompare(b.name)),
        departments: uniq(active.map((u) => u.department)),
        titles: uniq(active.map((u) => u.title)),
      });
      setStations([...st].sort((a, b) => a.name.localeCompare(b.name)));
      setLineList(ls);
      setCals(cs);
    });
  }, [id]);

  const names = useMemo(
    () => new Map(dir.people.map((p) => [p.email.toLowerCase(), p.name])),
    [dir.people],
  );
  const localProblems = flow
    ? [
        ...(flow.name.trim() ? [] : ["Give it a name."]),
        ...ladderProblems(flow.ladder),
      ]
    : [];

  // live preview (debounced)
  useEffect(() => {
    if (!flow || tab !== "form") return;
    const t = window.setTimeout(() => {
      simulate(flow, previewStation || undefined).then(setSim, () =>
        setSim(null),
      );
    }, 500);
    return () => window.clearTimeout(t);
  }, [flow, previewStation, tab]);

  if (loadErr) return <p className="p-6 text-red-700">{loadErr}</p>;
  if (!flow) return <p className="p-6">Loading…</p>;

  const set = (p: Partial<Flow>) => {
    setFlow({ ...flow, ...p });
    setSaved("");
  };
  const setRung = (i: number, p: Partial<Rung>) =>
    set({ ladder: flow.ladder.map((r, j) => (j === i ? { ...r, ...p } : r)) });
  const move = (i: number, d: -1 | 1) => {
    const l = [...flow.ladder];
    [l[i], l[i + d]] = [l[i + d], l[i]];
    set({ ladder: l });
  };

  async function save() {
    if (!flow) return;
    setSaving(true);
    setProblems([]);
    try {
      const r =
        tab === "yaml" ? await saveYAML(yaml, id) : await saveFlow(flow, id);
      setFlow(r.flow);
      setSaved("Saved.");
      if (!id && r.id) router.replace(`/admin/flows/${r.id}`);
    } catch (e) {
      setProblems(problemsOf(e));
    } finally {
      setSaving(false);
    }
  }

  async function showYaml() {
    setProblems([]);
    if (id && !saved && flow) {
      // show what the form currently says, not the stored copy
      try {
        const r = await saveFlow(flow, id, true);
        void r;
      } catch {
        /* problems shown on save */
      }
    }
    setYaml(id ? await getYAML(id).catch(() => "") : "");
    setTab("yaml");
  }

  const stationChoices = [
    { v: "all", l: "All stations" },
    ...lineList.map((l) => ({ v: `line:${l.name}`, l: `Line: ${l.name}` })),
    ...stations.map((s) => ({ v: s.name, l: s.name })),
  ];

  return (
    <main className="mx-auto flex max-w-6xl flex-col gap-5 p-6">
      <header className="flex flex-wrap items-center gap-4">
        <BusseLogo />
        <div className="mr-auto">
          <Link href="/admin/flows" className="text-sm underline">
            ← All flows
          </Link>
          <h1 className="text-2xl font-medium">
            {id ? flow.name || "Flow" : "New flow"}
          </h1>
        </div>
        <div className="flex rounded-md border text-sm">
          <button
            type="button"
            className={`px-3 py-1 ${tab === "form" ? "bg-muted font-medium" : ""}`}
            onClick={() => setTab("form")}
          >
            Editor
          </button>
          <button
            type="button"
            className={`px-3 py-1 ${tab === "yaml" ? "bg-muted font-medium" : ""}`}
            onClick={() => void showYaml()}
            disabled={!id}
          >
            YAML
          </button>
        </div>
        <button
          type="button"
          onClick={() => void save()}
          disabled={saving || (tab === "form" && localProblems.length > 0)}
          className="rounded-md bg-teal-700 px-4 py-2 font-medium text-white disabled:opacity-50"
        >
          {saving ? "Saving…" : "Save"}
        </button>
      </header>

      {saved ? (
        <p role="status" className="rounded-md bg-green-100 p-2 text-green-900">
          {saved}
        </p>
      ) : null}
      {problems.length || (tab === "form" && localProblems.length) ? (
        <ul
          role="alert"
          className="list-disc rounded-md bg-red-50 p-3 pl-8 text-red-900"
        >
          {[...(tab === "form" ? localProblems : []), ...problems].map((p) => (
            <li key={p}>{p}</li>
          ))}
        </ul>
      ) : null}

      {tab === "yaml" ? (
        <section className={box}>
          <p className="text-sm text-muted-foreground">
            The same flow as text. Edit and Save, or keep a copy in git. Unknown
            keys are refused so typos don&apos;t slip through.
          </p>
          <textarea
            value={yaml}
            onChange={(e) => setYaml(e.target.value)}
            rows={28}
            spellCheck={false}
            className={`${field} font-mono text-sm`}
          />
        </section>
      ) : (
        <div className="grid gap-5 lg:grid-cols-[1fr_22rem]">
          <div className="flex flex-col gap-5">
            <section className={box}>
              <h2 className="font-medium">Basics</h2>
              <div className="flex flex-wrap gap-4">
                <label className="flex flex-1 flex-col gap-1 text-sm">
                  Name
                  <input
                    value={flow.name}
                    onChange={(e) => set({ name: e.target.value })}
                    className={field}
                  />
                </label>
                <label className="flex flex-col gap-1 text-sm">
                  Button color
                  <input
                    type="color"
                    value={flow.color || "#2F80ED"}
                    onChange={(e) =>
                      set({ color: e.target.value.toUpperCase() })
                    }
                    className="h-9 w-16"
                  />
                </label>
              </div>
              <label className="flex flex-col gap-1 text-sm">
                Message (shown to responders; optional)
                <input
                  value={flow.message ?? ""}
                  onChange={(e) => set({ message: e.target.value })}
                  className={field}
                />
              </label>
              <div className="flex flex-col gap-1 text-sm">
                Stations with this button
                <div className="flex flex-wrap gap-2">
                  {flow.stations.map((s) => (
                    <span
                      key={s}
                      className="flex items-center gap-1 rounded-full border px-2 py-0.5"
                    >
                      {s === "all" ? "All stations" : s}
                      <button
                        type="button"
                        aria-label={`Remove ${s}`}
                        onClick={() =>
                          set({
                            stations: flow.stations.filter((x) => x !== s),
                          })
                        }
                      >
                        ✕
                      </button>
                    </span>
                  ))}
                  <select
                    aria-label="Add station or line"
                    value=""
                    onChange={(e) =>
                      e.target.value &&
                      set({ stations: [...flow.stations, e.target.value] })
                    }
                    className={field}
                  >
                    <option value="">+ Add station or line…</option>
                    {stationChoices
                      .filter((c) => !flow.stations.includes(c.v))
                      .map((c) => (
                        <option key={c.v} value={c.v}>
                          {c.l}
                        </option>
                      ))}
                  </select>
                </div>
              </div>
            </section>

            <section className={box}>
              <h2 className="font-medium">What the floor fills in</h2>
              <div className="grid gap-4 sm:grid-cols-2">
                <label className="flex flex-col gap-1 text-sm">
                  Quick reasons (one per line)
                  <textarea
                    rows={4}
                    value={lines(flow.reasons)}
                    onChange={(e) => set({ reasons: unlines(e.target.value) })}
                    className={field}
                  />
                  <span className="flex items-center gap-2">
                    <input
                      type="checkbox"
                      checked={flow.require.reason}
                      onChange={(e) =>
                        set({
                          require: {
                            ...flow.require,
                            reason: e.target.checked,
                          },
                        })
                      }
                    />
                    Reason required
                  </span>
                </label>
                <label className="flex flex-col gap-1 text-sm">
                  Results to close with (one per line)
                  <textarea
                    rows={4}
                    value={lines(flow.results)}
                    onChange={(e) => set({ results: unlines(e.target.value) })}
                    className={field}
                  />
                  <span className="flex items-center gap-2">
                    <input
                      type="checkbox"
                      checked={flow.require.result}
                      onChange={(e) =>
                        set({
                          require: {
                            ...flow.require,
                            result: e.target.checked,
                          },
                        })
                      }
                    />
                    Result required
                  </span>
                </label>
              </div>
              <div className="flex flex-wrap gap-5 text-sm">
                <label className="flex items-center gap-2">
                  <input
                    type="checkbox"
                    checked={flow.allowMultiple}
                    onChange={(e) => set({ allowMultiple: e.target.checked })}
                  />
                  More than one open at a time
                </label>
                <label className="flex items-center gap-2">
                  <input
                    type="checkbox"
                    checked={flow.allowCancel}
                    onChange={(e) => set({ allowCancel: e.target.checked })}
                  />
                  Station can cancel
                </label>
              </div>
            </section>

            <section className={box}>
              <h2 className="font-medium">Ladder</h2>
              <p className="text-sm text-muted-foreground">
                Each rung adds people at a time after the request goes in.
                Everyone already reached stays on it. Times are working time
                (breaks and off-shift pause the clock when a calendar is set).
              </p>
              {flow.ladder.map((r, i) => (
                <div
                  key={i}
                  className="flex flex-col gap-3 rounded-md border-l-4 bg-muted/30 p-3"
                  style={{
                    borderLeftColor:
                      r.andon && r.andon !== "station"
                        ? r.andon
                        : flow.color || "#FFB400",
                  }}
                >
                  <div className="flex flex-wrap items-end gap-3">
                    <span className="text-lg font-semibold">{i + 1}</span>
                    <label className="flex flex-col gap-1 text-sm">
                      After
                      <input
                        value={r.at}
                        onChange={(e) => setRung(i, { at: e.target.value })}
                        className={`${field} w-24`}
                        placeholder="15m"
                      />
                    </label>
                    <label className="flex flex-1 flex-col gap-1 text-sm">
                      Label
                      <input
                        value={r.label ?? ""}
                        onChange={(e) => setRung(i, { label: e.target.value })}
                        className={field}
                        placeholder={i === 0 ? "New request" : "Overdue"}
                      />
                    </label>
                    <label className="flex flex-col gap-1 text-sm">
                      Responder light
                      <select
                        value={
                          !r.andon || r.andon === "station"
                            ? "station"
                            : r.andon === "red"
                              ? "red"
                              : "custom"
                        }
                        onChange={(e) =>
                          setRung(i, {
                            andon:
                              e.target.value === "custom"
                                ? "#FFB400"
                                : e.target.value,
                          })
                        }
                        className={field}
                      >
                        <option value="station">Station color</option>
                        <option value="red">Red</option>
                        <option value="custom">Custom…</option>
                      </select>
                    </label>
                    {r.andon?.startsWith("#") ? (
                      <input
                        type="color"
                        aria-label="Light color"
                        value={r.andon}
                        onChange={(e) =>
                          setRung(i, { andon: e.target.value.toUpperCase() })
                        }
                        className="h-9 w-12"
                      />
                    ) : null}
                    <div className="ml-auto flex gap-1 text-sm">
                      <button
                        type="button"
                        disabled={i === 0}
                        onClick={() => move(i, -1)}
                        className="rounded border px-2 disabled:opacity-40"
                        aria-label="Move up"
                      >
                        ↑
                      </button>
                      <button
                        type="button"
                        disabled={i === flow.ladder.length - 1}
                        onClick={() => move(i, 1)}
                        className="rounded border px-2 disabled:opacity-40"
                        aria-label="Move down"
                      >
                        ↓
                      </button>
                      <button
                        type="button"
                        disabled={flow.ladder.length === 1}
                        onClick={() =>
                          set({ ladder: flow.ladder.filter((_, j) => j !== i) })
                        }
                        className="rounded border px-2 disabled:opacity-40"
                        aria-label="Delete rung"
                      >
                        ✕
                      </button>
                    </div>
                  </div>
                  <div className="flex flex-wrap items-center gap-2 text-sm">
                    <span className="text-muted-foreground">Notify:</span>
                    {r.notify.map((t) => (
                      <span
                        key={t}
                        className="flex items-center gap-1 rounded-full border bg-background px-2 py-0.5"
                        title={t}
                      >
                        {targetLabel(t, names)}
                        <button
                          type="button"
                          aria-label={`Remove ${t}`}
                          onClick={() =>
                            setRung(i, {
                              notify: r.notify.filter((x) => x !== t),
                            })
                          }
                        >
                          ✕
                        </button>
                      </span>
                    ))}
                  </div>
                  <TargetPicker
                    dir={dir}
                    onAdd={(t) =>
                      !r.notify.includes(t) &&
                      setRung(i, { notify: [...r.notify, t] })
                    }
                  />
                  <div className="flex flex-wrap gap-3 text-sm">
                    <span className="text-muted-foreground">How:</span>
                    {CHANNELS.map((c) => (
                      <label
                        key={c}
                        className="flex items-center gap-1"
                        title={
                          c === "screen" || c === "email"
                            ? ""
                            : "Not connected yet; saved for later"
                        }
                      >
                        <input
                          type="checkbox"
                          checked={(
                            r.channels ?? ["screen", "email", "push"]
                          ).includes(c)}
                          onChange={(e) => {
                            const cur = r.channels ?? [
                              "screen",
                              "email",
                              "push",
                            ];
                            setRung(i, {
                              channels: e.target.checked
                                ? [...cur, c]
                                : cur.filter((x) => x !== c),
                            });
                          }}
                        />
                        {c === "push" ? "desktop pop-up" : c}
                        {c === "sms" || c === "call" || c === "teams" ? (
                          <span className="text-xs text-muted-foreground">
                            (later)
                          </span>
                        ) : null}
                      </label>
                    ))}
                  </div>
                </div>
              ))}
              <button
                type="button"
                onClick={() => {
                  const last = flow.ladder[flow.ladder.length - 1];
                  set({
                    ladder: [
                      ...flow.ladder,
                      {
                        at: nextAt(last?.at),
                        label: "",
                        notify: [],
                        channels: last?.channels ?? ["screen", "email", "push"],
                      },
                    ],
                  });
                }}
                className="self-start rounded-md border px-3 py-1.5 text-sm"
              >
                + Add rung
              </button>
            </section>

            <section className={box}>
              <h2 className="font-medium">Behavior</h2>
              <div className="flex flex-wrap gap-5 text-sm">
                <label className="flex flex-col gap-1">
                  Stop climbing when
                  <select
                    value={flow.stopOn ?? "accept"}
                    onChange={(e) => set({ stopOn: e.target.value })}
                    className={field}
                  >
                    <option value="accept">someone accepts</option>
                    <option value="complete">
                      it&apos;s completed (approvals, routing)
                    </option>
                  </select>
                </label>
                <label className="flex flex-col gap-1">
                  Re-ping the current rung every
                  <input
                    value={flow.repeat ?? ""}
                    onChange={(e) => set({ repeat: e.target.value })}
                    placeholder="off, e.g. 5m"
                    className={`${field} w-32`}
                  />
                </label>
                <label className="flex flex-col gap-1">
                  Clock pauses on
                  <select
                    value={flow.calendar ?? ""}
                    onChange={(e) =>
                      set({ calendar: e.target.value || undefined })
                    }
                    className={field}
                  >
                    <option value="">(never — wall clock)</option>
                    {cals.map((c) => (
                      <option key={c.id} value={c.name}>
                        {c.name}
                      </option>
                    ))}
                  </select>
                </label>
                <label className="flex items-center gap-2 self-end">
                  <input
                    type="checkbox"
                    checked={flow.skipBusy}
                    onChange={(e) => set({ skipBusy: e.target.checked })}
                  />
                  Jump the rung when everyone on it is busy
                </label>
              </div>
            </section>
          </div>

          <aside className={`${box} self-start lg:sticky lg:top-4`}>
            <h2 className="font-medium">Preview</h2>
            <label className="flex flex-col gap-1 text-sm">
              Raised at
              <select
                value={previewStation}
                onChange={(e) => setPreviewStation(e.target.value)}
                className={field}
              >
                <option value="">(first station)</option>
                {stations.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.name}
                  </option>
                ))}
              </select>
            </label>
            {sim ? (
              <ol className="flex flex-col gap-3 text-sm">
                {sim.timeline.map((s, i) => (
                  <li key={i} className="flex gap-3">
                    <span
                      className="mt-1 size-4 shrink-0 rounded-full border"
                      style={{ background: s.light }}
                      title={`Light: ${s.light}`}
                    />
                    <div>
                      <p className="font-medium">
                        {s.at} · {s.label}
                      </p>
                      <p className="text-muted-foreground">
                        {s.reaches?.length
                          ? `Reaches ${s.reaches.join(", ")}`
                          : "Nobody new"}{" "}
                        by {s.channels.join(" + ")}
                      </p>
                      {s.problems?.map((p) => (
                        <p key={p} className="text-red-700">
                          {p}
                        </p>
                      ))}
                      {s.note ? (
                        <p className="text-xs text-muted-foreground">
                          {s.note}
                        </p>
                      ) : null}
                    </div>
                  </li>
                ))}
              </ol>
            ) : (
              <p className="text-sm text-muted-foreground">
                Fill in the ladder to see who hears when.
              </p>
            )}
          </aside>
        </div>
      )}
    </main>
  );
}

function nextAt(prev?: string): string {
  const m = /^(\d+)m$/.exec(prev ?? "");
  return m ? `${Number(m[1]) + 15}m` : "15m";
}

"use client";

import { useEffect, useMemo, useState } from "react";
import { TargetPicker, type Directory } from "@/components/flows/target-picker";
import { adminList, errorMessage } from "@/lib/api/client";
import type { HuntGroup, User } from "@/lib/api/types";
import {
  blankStep,
  checkRoute,
  listAllRoutes,
  saveRoute,
  type DocRoute,
  type RouteStep,
} from "@/lib/docs/docs";
import { targetLabel } from "@/lib/flows/flows";
import { Card, maroon } from "./ui";

function blankRoute(): DocRoute {
  return {
    id: "",
    name: "",
    description: "",
    active: true,
    businessHours: true,
    defaultDueDays: 0,
    steps: [
      {
        ...blankStep(),
        label: "Review",
        remindMins: 24 * 60,
        repeatRemind: true,
      },
    ],
  };
}

/** Admin: approval routes. Steps use the same "who" picker as request ladders. */
export function RouteEditor() {
  const [routes, setRoutes] = useState<DocRoute[] | null>(null);
  const [draft, setDraft] = useState<DocRoute | null>(null);
  const [dir, setDir] = useState<Directory>({
    groups: [],
    people: [],
    departments: [],
    titles: [],
  });
  const [problems, setProblems] = useState<string[]>([]);
  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");

  async function load() {
    const [rs, us, gs] = await Promise.all([
      listAllRoutes(),
      adminList<User>("users"),
      adminList<HuntGroup>("groups"),
    ]);
    setRoutes([...rs].sort((a, b) => a.name.localeCompare(b.name)));
    const active = us.filter((u) => u.active);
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
  }
  useEffect(() => {
    load().catch((e) => setErr(errorMessage(e, "Admins only.")));
  }, []);
  const names = useMemo(
    () => new Map(dir.people.map((p) => [p.email.toLowerCase(), p.name])),
    [dir.people],
  );

  // live check
  useEffect(() => {
    if (!draft) return;
    const t = window.setTimeout(
      () =>
        checkRoute(draft).then(
          (r) => setProblems(r.problems),
          () => undefined,
        ),
      400,
    );
    return () => window.clearTimeout(t);
  }, [draft]);

  if (err) return <p className="text-red-700">{err}</p>;
  const set = (p: Partial<DocRoute>) => {
    if (draft) setDraft({ ...draft, ...p });
    setMsg("");
  };
  const setStep = (i: number, p: Partial<RouteStep>) =>
    draft &&
    set({ steps: draft.steps.map((s, j) => (j === i ? { ...s, ...p } : s)) });

  return (
    <div className="grid gap-5 lg:grid-cols-[16rem_1fr]">
      <div className="flex flex-col gap-3">
        <button
          type="button"
          onClick={() => setDraft(blankRoute())}
          className={maroon.btn}
        >
          + New route
        </button>
        <ul className="flex flex-col gap-2">
          {routes?.map((r) => (
            <li key={r.id}>
              <button
                type="button"
                onClick={() => {
                  setDraft(r);
                  setMsg("");
                }}
                className={`${maroon.card} w-full text-left ${draft?.id === r.id ? "border-[#7A1F2B]" : ""}`}
              >
                <span className="font-medium">{r.name}</span>
                <span className="block text-xs text-muted-foreground">
                  {r.steps.length} step{r.steps.length === 1 ? "" : "s"}
                  {r.active ? "" : " · off"}
                </span>
              </button>
            </li>
          ))}
        </ul>
      </div>

      {draft ? (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            saveRoute(draft).then(
              (r) => {
                setDraft(r);
                setMsg("Saved.");
                void load();
              },
              (e2) => setProblems([errorMessage(e2, "Could not save.")]),
            );
          }}
          className="flex flex-col gap-4"
        >
          <Card className="flex flex-col gap-3">
            <div className="flex flex-wrap gap-3">
              <label className="flex flex-1 flex-col gap-1 text-sm">
                Route name
                <input
                  value={draft.name}
                  onChange={(e) => set({ name: e.target.value })}
                  className={maroon.field}
                  placeholder="Deviation, Purchase over $5k, SOP change…"
                  required
                />
              </label>
              <label className="flex items-center gap-2 self-end text-sm">
                <input
                  type="checkbox"
                  checked={draft.active}
                  onChange={(e) => set({ active: e.target.checked })}
                />
                Available to send
              </label>
            </div>
            <div className="flex flex-wrap items-center gap-5 text-sm">
              <label className="flex items-center gap-2">
                <input
                  type="checkbox"
                  checked={!!draft.businessHours}
                  onChange={(e) => set({ businessHours: e.target.checked })}
                />
                Only nudge during business hours (Mon–Fri 7–5)
              </label>
              <label className="flex items-center gap-2">
                Default due date
                <input
                  type="number"
                  min={0}
                  value={draft.defaultDueDays || ""}
                  onChange={(e) =>
                    set({
                      defaultDueDays: Math.max(
                        0,
                        Math.round(Number(e.target.value)),
                      ),
                    })
                  }
                  className={`${maroon.field} w-20`}
                  placeholder="none"
                />
                days after sending
              </label>
            </div>
            <label className="flex flex-col gap-1 text-sm">
              What it&apos;s for (shown to people sending)
              <input
                value={draft.description}
                onChange={(e) => set({ description: e.target.value })}
                className={maroon.field}
              />
            </label>
          </Card>

          {draft.steps.map((s, i) => (
            <Card
              key={i}
              className="flex flex-col gap-3 border-l-4 border-l-[#7A1F2B]"
            >
              <div className="flex flex-wrap items-end gap-3">
                <span className="flex size-7 items-center justify-center rounded-full bg-[#7A1F2B] text-sm font-bold text-white">
                  {i + 1}
                </span>
                <label className="flex flex-1 flex-col gap-1 text-sm">
                  Step name
                  <input
                    value={s.label}
                    onChange={(e) => setStep(i, { label: e.target.value })}
                    className={maroon.field}
                    placeholder="Quality review"
                  />
                </label>
                <label className="flex flex-col gap-1 text-sm">
                  Needs
                  <select
                    value={s.mode}
                    onChange={(e) => setStep(i, { mode: e.target.value })}
                    className={maroon.field}
                  >
                    <option value="any">Any one approver</option>
                    <option value="all">Every approver</option>
                  </select>
                </label>
                <div className="flex gap-1 text-sm">
                  <button
                    type="button"
                    disabled={i === 0}
                    aria-label="Move up"
                    className="rounded border px-2 disabled:opacity-30"
                    onClick={() => {
                      const st = [...draft.steps];
                      [st[i - 1], st[i]] = [st[i], st[i - 1]];
                      set({ steps: st });
                    }}
                  >
                    ↑
                  </button>
                  <button
                    type="button"
                    disabled={draft.steps.length === 1}
                    aria-label="Delete step"
                    className="rounded border px-2 disabled:opacity-30"
                    onClick={() =>
                      set({ steps: draft.steps.filter((_, j) => j !== i) })
                    }
                  >
                    ✕
                  </button>
                </div>
              </div>
              <div className="flex flex-wrap items-center gap-2 text-sm">
                <span className="text-muted-foreground">Approvers:</span>
                {s.approvers.map((t) => (
                  <span
                    key={t}
                    className="flex items-center gap-1 rounded-full border border-[#E6C9CE] px-2 py-0.5"
                  >
                    {targetLabel(t, names)}
                    <button
                      type="button"
                      aria-label={`Remove ${t}`}
                      onClick={() =>
                        setStep(i, {
                          approvers: s.approvers.filter((x) => x !== t),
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
                  !s.approvers.includes(t) &&
                  setStep(i, { approvers: [...s.approvers, t] })
                }
              />
              <div className="flex flex-wrap items-center gap-3 text-sm">
                <label className="flex items-center gap-2">
                  Remind after
                  <input
                    type="number"
                    min={0}
                    value={s.remindMins / 60 || ""}
                    onChange={(e) =>
                      setStep(i, {
                        remindMins: Math.round(Number(e.target.value) * 60),
                      })
                    }
                    className={`${maroon.field} w-20`}
                    placeholder="—"
                  />
                  hours
                </label>
                <label className="flex items-center gap-2">
                  <input
                    type="checkbox"
                    checked={!!s.repeatRemind}
                    disabled={!s.remindMins}
                    onChange={(e) =>
                      setStep(i, { repeatRemind: e.target.checked })
                    }
                  />
                  and keep reminding at that interval
                </label>
                <label className="flex items-center gap-2">
                  Escalate after
                  <input
                    type="number"
                    min={0}
                    value={s.escalateMins / 60 || ""}
                    onChange={(e) =>
                      setStep(i, {
                        escalateMins: Math.round(Number(e.target.value) * 60),
                      })
                    }
                    className={`${maroon.field} w-20`}
                    placeholder="—"
                  />
                  hours to
                </label>
                {s.escalateTo.map((t) => (
                  <span
                    key={t}
                    className="flex items-center gap-1 rounded-full border border-[#E6C9CE] px-2 py-0.5"
                  >
                    {targetLabel(t, names)}
                    <button
                      type="button"
                      aria-label={`Remove ${t}`}
                      onClick={() =>
                        setStep(i, {
                          escalateTo: s.escalateTo.filter((x) => x !== t),
                        })
                      }
                    >
                      ✕
                    </button>
                  </span>
                ))}
              </div>
              {s.escalateMins > 0 ? (
                <TargetPicker
                  dir={dir}
                  onAdd={(t) =>
                    !s.escalateTo.includes(t) &&
                    setStep(i, { escalateTo: [...s.escalateTo, t] })
                  }
                />
              ) : null}
            </Card>
          ))}
          <button
            type="button"
            onClick={() => set({ steps: [...draft.steps, blankStep()] })}
            className={`${maroon.ghost} self-start`}
          >
            + Add step
          </button>

          {problems.length ? (
            <ul className="list-disc rounded-md bg-red-50 p-3 pl-8 text-sm text-red-900">
              {problems.map((p) => (
                <li key={p}>{p}</li>
              ))}
            </ul>
          ) : null}
          {msg ? (
            <p className="rounded-md bg-green-100 p-2 text-sm text-green-900">
              {msg}
            </p>
          ) : null}
          <button
            type="submit"
            disabled={problems.length > 0}
            className={`${maroon.btn} self-start`}
          >
            Save route
          </button>
        </form>
      ) : (
        <Card>
          <p className="text-muted-foreground">
            A route is the path a document takes: who approves at each step,
            whether one or all of them must approve, and when to remind or
            escalate. Pick one or start a new one.
          </p>
        </Card>
      )}
    </div>
  );
}

"use client";

import { useEffect, useMemo, useState } from "react";
import {
  API_BASE,
  adminList,
  adminSave,
  errorMessage,
  listShifts,
} from "@/lib/api/client";
import type { HuntGroup, Shift, User } from "@/lib/api/types";

const ROLES = [
  { r: "admin", l: "Admin", d: "everything, including this page" },
  { r: "supervisor", l: "Supervisor", d: "sees all requests and reports" },
  { r: "responder", l: "Responder", d: "accepts and closes requests" },
] as const;

const field = "rounded-md border bg-background px-2 py-1.5 text-sm";

type Draft = User & { groupIds: string[] };

function blank(): Draft {
  return {
    id: "",
    email: "",
    name: "",
    roles: ["responder"],
    active: true,
    queueIds: [],
    groupIds: [],
  };
}

/**
 * People: the directory every ladder resolves against. Email (sign-in and
 * alerts), roles, department/title/manager (for dept:, role:, manager-of:
 * targets), shift (hunt groups skip people off shift), away, hunt groups.
 */
export function PeopleAdmin() {
  const [users, setUsers] = useState<User[] | null>(null);
  const [groups, setGroups] = useState<HuntGroup[]>([]);
  const [shifts, setShifts] = useState<Shift[]>([]);
  const [q, setQ] = useState("");
  const [showInactive, setShowInactive] = useState(false);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const [sessions, setSessions] = useState<
    { id: string; kind: string; device: string; createdAt: string }[] | null
  >(null);

  async function load() {
    const [us, gs, ss] = await Promise.all([
      adminList<User>("users"),
      adminList<HuntGroup>("groups"),
      listShifts(),
    ]);
    setUsers([...us].sort((a, b) => a.name.localeCompare(b.name)));
    setGroups([...gs].sort((a, b) => a.name.localeCompare(b.name)));
    setShifts(ss);
  }
  useEffect(() => {
    load().catch((e) =>
      setMsg({ ok: false, text: errorMessage(e, "Could not load people.") }),
    );
  }, []);

  const byId = useMemo(
    () => new Map((users ?? []).map((u) => [u.id, u])),
    [users],
  );
  const shown = (users ?? []).filter(
    (u) =>
      (showInactive || u.active) &&
      `${u.name} ${u.email} ${u.department ?? ""} ${u.title ?? ""}`
        .toLowerCase()
        .includes(q.trim().toLowerCase()),
  );

  function open(u: User) {
    setMsg(null);
    setSessions(null);
    if (u.id) {
      fetch(`${API_BASE}/admin/users/${encodeURIComponent(u.id)}/sessions`, {
        credentials: "include",
      })
        .then((r) => (r.ok ? r.json() : []))
        .then(setSessions, () => setSessions([]));
    }
    setDraft({
      ...u,
      groupIds: groups
        .filter((g) => g.memberIds.includes(u.id))
        .map((g) => g.id),
    });
  }

  async function save() {
    if (!draft) return;
    const email = draft.email.trim().toLowerCase();
    if (!/^[^@\s]+@busseinc\.com$/.test(email)) {
      setMsg({
        ok: false,
        text: "Use a @busseinc.com email (it's how they sign in).",
      });
      return;
    }
    setBusy(true);
    setMsg(null);
    try {
      const { groupIds, ...user } = draft;
      const saved = await adminSave<User>("users", draft.id, {
        ...user,
        email,
        name: draft.name.trim() || email.split("@")[0],
      });
      // hunt-group membership lives on the groups
      for (const g of groups) {
        const has = g.memberIds.includes(saved.id);
        const want = groupIds.includes(g.id);
        if (has !== want) {
          await adminSave<HuntGroup>("groups", g.id, {
            ...g,
            memberIds: want
              ? [...g.memberIds, saved.id]
              : g.memberIds.filter((x) => x !== saved.id),
          });
        }
      }
      await load();
      setDraft(null);
      setMsg({ ok: true, text: `Saved ${saved.name}.` });
    } catch (e) {
      setMsg({ ok: false, text: errorMessage(e, "Could not save.") });
    } finally {
      setBusy(false);
    }
  }

  async function signOutEverywhere() {
    if (!draft?.id) return;
    const r = await fetch(
      `${API_BASE}/admin/users/${encodeURIComponent(draft.id)}/sign-out`,
      { method: "POST", credentials: "include" },
    );
    if (r.ok) {
      setSessions([]);
      setMsg({
        ok: true,
        text: `Signed ${draft.name} out of every browser and desktop app.`,
      });
    } else {
      setMsg({ ok: false, text: "Could not sign them out." });
    }
  }

  const shiftLabel = (id?: string) =>
    shifts.find((s) => s.id === id)?.name ?? "";

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="mr-auto text-2xl font-medium">People</h1>
        <a
          href="/api/v1/admin/people.csv"
          className="rounded-md border px-3 py-1.5 text-sm"
        >
          Download spreadsheet
        </a>
        <button
          type="button"
          onClick={() => open(blank())}
          className="rounded-md bg-teal-700 px-3 py-1.5 text-sm font-medium text-white"
        >
          + Add person
        </button>
      </div>
      <p className="text-sm text-muted-foreground">
        Hunt groups, departments and titles skip people who are away or outside
        their shift (unless nobody else is on). People with no shift are always
        on.
      </p>
      {msg ? (
        <p
          role={msg.ok ? "status" : "alert"}
          className={`rounded-md p-2 text-sm ${msg.ok ? "bg-green-100 text-green-900" : "bg-red-50 text-red-900"}`}
        >
          {msg.text}
        </p>
      ) : null}

      <div className="flex flex-wrap items-center gap-3">
        <input
          value={q}
          onChange={(e) => setQ(e.target.value)}
          placeholder="Search name, email, department…"
          className={`${field} w-72`}
        />
        <label className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            checked={showInactive}
            onChange={(e) => setShowInactive(e.target.checked)}
          />
          Show inactive
        </label>
        <span className="text-sm text-muted-foreground">
          {shown.length} shown
        </span>
      </div>

      {users === null ? (
        <p>Loading…</p>
      ) : (
        <div className="overflow-x-auto rounded-lg border">
          <table className="w-full text-sm">
            <thead className="bg-muted/50 text-left">
              <tr>
                <th className="p-2">Name</th>
                <th className="p-2">Email</th>
                <th className="p-2">Department / title</th>
                <th className="p-2">Manager</th>
                <th className="p-2">Shift</th>
                <th className="p-2">Roles</th>
              </tr>
            </thead>
            <tbody>
              {shown.map((u) => (
                <tr
                  key={u.id}
                  onClick={() => open(u)}
                  className="cursor-pointer border-t hover:bg-muted/40"
                >
                  <td className="p-2 font-medium">
                    {u.name}
                    {!u.active ? (
                      <span className="ml-2 text-xs text-muted-foreground">
                        (inactive)
                      </span>
                    ) : null}
                    {u.away ? (
                      <span className="ml-2 rounded bg-amber-100 px-1 text-xs text-amber-900">
                        away
                      </span>
                    ) : null}
                  </td>
                  <td className="p-2">{u.email}</td>
                  <td className="p-2">
                    {[u.department, u.title].filter(Boolean).join(" · ")}
                  </td>
                  <td className="p-2">
                    {u.managerId ? (byId.get(u.managerId)?.name ?? "?") : ""}
                  </td>
                  <td className="p-2">{shiftLabel(u.shiftId)}</td>
                  <td className="p-2">{u.roles.join(", ")}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {draft ? (
        <div
          className="fixed inset-0 z-40 flex justify-end bg-black/30"
          onClick={() => !busy && setDraft(null)}
        >
          <form
            onClick={(e) => e.stopPropagation()}
            onSubmit={(e) => {
              e.preventDefault();
              void save();
            }}
            className="flex h-full w-full max-w-lg flex-col gap-4 overflow-y-auto bg-background p-5 shadow-xl"
          >
            <div className="flex items-center">
              <h2 className="mr-auto text-xl font-medium">
                {draft.id ? draft.name : "New person"}
              </h2>
              <button
                type="button"
                onClick={() => setDraft(null)}
                className="rounded-md border px-2 py-1 text-sm"
              >
                Close
              </button>
            </div>
            <label className="flex flex-col gap-1 text-sm">
              Name
              <input
                value={draft.name}
                onChange={(e) => setDraft({ ...draft, name: e.target.value })}
                className={field}
              />
            </label>
            <label className="flex flex-col gap-1 text-sm">
              Email (sign-in and alerts)
              <input
                type="email"
                value={draft.email}
                onChange={(e) => setDraft({ ...draft, email: e.target.value })}
                className={field}
                required
              />
            </label>
            <label className="flex flex-col gap-1 text-sm">
              Mobile (for texts/calls later)
              <input
                value={draft.phone ?? ""}
                onChange={(e) => setDraft({ ...draft, phone: e.target.value })}
                className={field}
                placeholder="631-555-0100"
              />
            </label>
            <div className="grid grid-cols-2 gap-3">
              <label className="flex flex-col gap-1 text-sm">
                Department
                <input
                  value={draft.department ?? ""}
                  onChange={(e) =>
                    setDraft({ ...draft, department: e.target.value })
                  }
                  className={field}
                  list="depts"
                />
              </label>
              <label className="flex flex-col gap-1 text-sm">
                Title
                <input
                  value={draft.title ?? ""}
                  onChange={(e) =>
                    setDraft({ ...draft, title: e.target.value })
                  }
                  className={field}
                  list="titles"
                />
              </label>
            </div>
            <datalist id="depts">
              {[
                ...new Set(
                  (users ?? []).map((u) => u.department).filter(Boolean),
                ),
              ].map((d) => (
                <option key={d} value={d} />
              ))}
            </datalist>
            <datalist id="titles">
              {[
                ...new Set((users ?? []).map((u) => u.title).filter(Boolean)),
              ].map((d) => (
                <option key={d} value={d} />
              ))}
            </datalist>
            <label className="flex flex-col gap-1 text-sm">
              Manager (for &quot;manager of&quot; rungs)
              <select
                value={draft.managerId ?? ""}
                onChange={(e) =>
                  setDraft({ ...draft, managerId: e.target.value })
                }
                className={field}
              >
                <option value="">(none)</option>
                {(users ?? [])
                  .filter((u) => u.active && u.id !== draft.id)
                  .map((u) => (
                    <option key={u.id} value={u.id}>
                      {u.name}
                    </option>
                  ))}
              </select>
            </label>
            <label className="flex flex-col gap-1 text-sm">
              Hours
              <select
                value={draft.shiftId ?? ""}
                onChange={(e) =>
                  setDraft({ ...draft, shiftId: e.target.value })
                }
                className={field}
              >
                <option value="">Always on (no shift)</option>
                {shifts.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.name} — {s.start}, {Math.round(s.minutes / 60)}h,{" "}
                    {s.days.map((d) => "SMTWTFS"[d]).join("")}
                  </option>
                ))}
              </select>
              <span className="text-xs text-muted-foreground">
                Add or change shifts under Shifts &amp; breaks.
              </span>
            </label>
            <div className="flex flex-col gap-2 text-sm">
              <label className="flex items-center gap-2">
                <input
                  type="checkbox"
                  checked={!!draft.away}
                  onChange={(e) =>
                    setDraft({ ...draft, away: e.target.checked })
                  }
                />
                Away (vacation, out sick) — skip in hunt groups
              </label>
              <label className="flex items-center gap-2">
                <input
                  type="checkbox"
                  checked={draft.active}
                  onChange={(e) =>
                    setDraft({ ...draft, active: e.target.checked })
                  }
                />
                Active (unchecked: can&apos;t sign in, gets nothing)
              </label>
            </div>
            <fieldset className="flex flex-col gap-1 text-sm">
              <legend className="mb-1">Roles</legend>
              {ROLES.map((r) => (
                <label key={r.r} className="flex items-center gap-2">
                  <input
                    type="checkbox"
                    checked={draft.roles.includes(r.r)}
                    onChange={(e) =>
                      setDraft({
                        ...draft,
                        roles: e.target.checked
                          ? [...draft.roles, r.r]
                          : draft.roles.filter((x) => x !== r.r),
                      })
                    }
                  />
                  {r.l} <span className="text-muted-foreground">— {r.d}</span>
                </label>
              ))}
            </fieldset>
            <fieldset className="flex flex-col gap-1 text-sm">
              <legend className="mb-1">Hunt groups</legend>
              {groups.length === 0 ? (
                <p className="text-muted-foreground">No hunt groups yet.</p>
              ) : null}
              <div className="grid grid-cols-2 gap-1">
                {groups.map((g) => (
                  <label key={g.id} className="flex items-center gap-2">
                    <input
                      type="checkbox"
                      checked={draft.groupIds.includes(g.id)}
                      onChange={(e) =>
                        setDraft({
                          ...draft,
                          groupIds: e.target.checked
                            ? [...draft.groupIds, g.id]
                            : draft.groupIds.filter((x) => x !== g.id),
                        })
                      }
                    />
                    {g.name}
                  </label>
                ))}
              </div>
            </fieldset>
            {draft.id ? (
              <fieldset className="flex flex-col gap-1 rounded-md border p-3 text-sm">
                <legend className="px-1">Signed in on</legend>
                {sessions === null ? (
                  <p className="text-muted-foreground">Loading…</p>
                ) : sessions.length === 0 ? (
                  <p className="text-muted-foreground">
                    Not signed in anywhere.
                  </p>
                ) : (
                  <>
                    <ul className="flex flex-col gap-1">
                      {sessions.map((x) => (
                        <li key={x.id + x.createdAt} className="truncate">
                          <b>
                            {x.kind === "desktop"
                              ? "Desktop app (alerts only)"
                              : "Browser"}
                          </b>{" "}
                          · since {new Date(x.createdAt).toLocaleDateString()}{" "}
                          <span className="text-muted-foreground">
                            · {x.device}
                          </span>
                        </li>
                      ))}
                    </ul>
                    <button
                      type="button"
                      onClick={() => void signOutEverywhere()}
                      className="mt-1 self-start rounded-md border px-3 py-1.5 text-red-700"
                    >
                      Sign out everywhere
                    </button>
                  </>
                )}
              </fieldset>
            ) : null}
            <button
              type="submit"
              disabled={busy}
              className="mt-auto rounded-md bg-teal-700 px-4 py-2 font-medium text-white disabled:opacity-50"
            >
              {busy ? "Saving…" : "Save"}
            </button>
          </form>
        </div>
      ) : null}
    </div>
  );
}

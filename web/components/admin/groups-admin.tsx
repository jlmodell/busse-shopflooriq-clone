"use client";

import { useEffect, useState } from "react";
import {
  adminDelete,
  adminList,
  adminSave,
  errorMessage,
} from "@/lib/api/client";
import type { HuntGroup, User } from "@/lib/api/types";

const field = "rounded-md border bg-background px-2 py-1.5 text-sm";

/** Hunt groups: named teams a ladder rung can call (group:Name). */
export function GroupsAdmin() {
  const [groups, setGroups] = useState<HuntGroup[] | null>(null);
  const [users, setUsers] = useState<User[]>([]);
  const [draft, setDraft] = useState<HuntGroup | null>(null);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  async function load() {
    const [gs, us] = await Promise.all([
      adminList<HuntGroup>("groups"),
      adminList<User>("users"),
    ]);
    setGroups([...gs].sort((a, b) => a.name.localeCompare(b.name)));
    setUsers(
      [...us]
        .filter((u) => u.active)
        .sort((a, b) => a.name.localeCompare(b.name)),
    );
  }
  useEffect(() => {
    load().catch((e) =>
      setMsg({ ok: false, text: errorMessage(e, "Could not load.") }),
    );
  }, []);
  const name = (id: string) =>
    users.find((u) => u.id === id)?.name ?? "(inactive)";

  async function save() {
    if (!draft) return;
    try {
      await adminSave("groups", draft.id, {
        ...draft,
        name: draft.name.trim(),
        emails: draft.emails.map((e) => e.trim().toLowerCase()).filter(Boolean),
      });
      await load();
      setMsg({ ok: true, text: `Saved ${draft.name}.` });
      setDraft(null);
    } catch (e) {
      setMsg({ ok: false, text: errorMessage(e, "Could not save.") });
    }
  }

  async function remove() {
    if (!draft?.id) return;
    try {
      await adminDelete("groups", draft.id);
      await load();
      setMsg({
        ok: true,
        text: `Deleted ${draft.name}. Flows that call it will show a problem until changed.`,
      });
      setDraft(null);
    } catch (e) {
      setMsg({ ok: false, text: errorMessage(e, "Could not delete.") });
    }
  }

  const move = (i: number, d: -1 | 1) => {
    if (!draft) return;
    const m = [...draft.memberIds];
    [m[i], m[i + d]] = [m[i + d], m[i]];
    setDraft({ ...draft, memberIds: m });
  };

  return (
    <div className="grid gap-5 lg:grid-cols-[18rem_1fr]">
      <div className="flex flex-col gap-3">
        <div className="flex items-center">
          <h1 className="mr-auto text-2xl font-medium">Hunt groups</h1>
          <button
            type="button"
            onClick={() =>
              setDraft({
                id: "",
                name: "",
                memberIds: [],
                emails: [],
                strategy: "all",
              })
            }
            className="rounded-md bg-teal-700 px-3 py-1.5 text-sm font-medium text-white"
          >
            + New
          </button>
        </div>
        <p className="text-sm text-muted-foreground">
          A team a ladder rung can call. Membership can also be set from each
          person.
        </p>
        <ul className="divide-y rounded-lg border">
          {groups?.map((g) => (
            <li key={g.id}>
              <button
                type="button"
                onClick={() => setDraft(g)}
                className={`w-full p-2 text-left hover:bg-muted/50 ${draft?.id === g.id ? "bg-muted" : ""}`}
              >
                <span className="font-medium">{g.name}</span>
                <span className="block text-xs text-muted-foreground">
                  {g.memberIds.length} people ·{" "}
                  {g.strategy === "first-available"
                    ? "next free person"
                    : "everyone"}
                </span>
              </button>
            </li>
          ))}
        </ul>
      </div>
      <div>
        {msg ? (
          <p
            role={msg.ok ? "status" : "alert"}
            className={`mb-3 rounded-md p-2 text-sm ${msg.ok ? "bg-green-100 text-green-900" : "bg-red-50 text-red-900"}`}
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
            <label className="flex flex-col gap-1 text-sm">
              Name
              <input
                value={draft.name}
                onChange={(e) => setDraft({ ...draft, name: e.target.value })}
                className={field}
                required
              />
            </label>
            <label className="flex flex-col gap-1 text-sm">
              Who gets called
              <select
                value={draft.strategy || "all"}
                onChange={(e) =>
                  setDraft({ ...draft, strategy: e.target.value })
                }
                className={field}
              >
                <option value="all">Everyone in the group</option>
                <option value="first-available">
                  The next free person, in this order (skips busy, off shift,
                  away)
                </option>
              </select>
            </label>
            <div className="flex flex-col gap-2 text-sm">
              Members (call order)
              <ol className="flex flex-col gap-1">
                {draft.memberIds.map((id, i) => (
                  <li
                    key={id}
                    className="flex items-center gap-2 rounded border px-2 py-1"
                  >
                    <span className="w-5 text-muted-foreground">{i + 1}</span>
                    <span className="mr-auto">{name(id)}</span>
                    <button
                      type="button"
                      disabled={i === 0}
                      onClick={() => move(i, -1)}
                      className="px-1 disabled:opacity-30"
                      aria-label="Up"
                    >
                      ↑
                    </button>
                    <button
                      type="button"
                      disabled={i === draft.memberIds.length - 1}
                      onClick={() => move(i, 1)}
                      className="px-1 disabled:opacity-30"
                      aria-label="Down"
                    >
                      ↓
                    </button>
                    <button
                      type="button"
                      onClick={() =>
                        setDraft({
                          ...draft,
                          memberIds: draft.memberIds.filter((x) => x !== id),
                        })
                      }
                      aria-label="Remove"
                    >
                      ✕
                    </button>
                  </li>
                ))}
              </ol>
              <select
                value=""
                onChange={(e) =>
                  e.target.value &&
                  setDraft({
                    ...draft,
                    memberIds: [...draft.memberIds, e.target.value],
                  })
                }
                className={field}
                aria-label="Add person"
              >
                <option value="">+ Add person…</option>
                {users
                  .filter((u) => !draft.memberIds.includes(u.id))
                  .map((u) => (
                    <option key={u.id} value={u.id}>
                      {u.name}
                    </option>
                  ))}
              </select>
            </div>
            <label className="flex flex-col gap-1 text-sm">
              Extra emails — shared mailboxes or lists, one per line (always
              emailed)
              <textarea
                rows={3}
                value={draft.emails.join("\n")}
                onChange={(e) =>
                  setDraft({ ...draft, emails: e.target.value.split("\n") })
                }
                className={field}
              />
            </label>
            <div className="flex gap-2">
              <button
                type="submit"
                className="rounded-md bg-teal-700 px-4 py-2 font-medium text-white"
              >
                Save
              </button>
              {draft.id ? (
                <button
                  type="button"
                  onClick={() => void remove()}
                  className="rounded-md border px-4 py-2 text-red-700"
                >
                  Delete
                </button>
              ) : null}
            </div>
          </form>
        ) : (
          <p className="text-sm text-muted-foreground">
            Pick a group, or add a new one.
          </p>
        )}
      </div>
    </div>
  );
}

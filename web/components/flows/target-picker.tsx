"use client";

import { useState } from "react";

export type Directory = {
  groups: string[];
  people: { email: string; name: string }[];
  departments: string[];
  titles: string[];
};

const KINDS = [
  { k: "group", label: "Hunt group (next free person)" },
  { k: "group-all", label: "Hunt group (everyone)" },
  { k: "user", label: "Person" },
  { k: "dept", label: "Department" },
  { k: "role", label: "Job title" },
  { k: "manager-group", label: "Manager of a group" },
  { k: "manager-user", label: "Manager of a person" },
] as const;
type Kind = (typeof KINDS)[number]["k"];

/** Builds one notify target (group:X, user:email, manager-of:…) from lists. */
export function TargetPicker({
  dir,
  onAdd,
}: {
  dir: Directory;
  onAdd: (t: string) => void;
}) {
  const [kind, setKind] = useState<Kind>("group");
  const [val, setVal] = useState("");
  const options: { v: string; l: string }[] =
    kind === "group" || kind === "group-all" || kind === "manager-group"
      ? dir.groups.map((g) => ({ v: g, l: g }))
      : kind === "user" || kind === "manager-user"
        ? dir.people.map((p) => ({ v: p.email, l: `${p.name} (${p.email})` }))
        : kind === "dept"
          ? dir.departments.map((d) => ({ v: d, l: d }))
          : dir.titles.map((d) => ({ v: d, l: d }));

  function add() {
    if (!val) return;
    const t = {
      group: `group:${val}`,
      "group-all": `group:${val}/all`,
      user: `user:${val}`,
      dept: `dept:${val}`,
      role: `role:${val}`,
      "manager-group": `manager-of:group:${val}`,
      "manager-user": `manager-of:user:${val}`,
    }[kind];
    onAdd(t);
    setVal("");
  }

  return (
    <div className="flex flex-wrap items-center gap-2 text-sm">
      <select
        aria-label="Who"
        value={kind}
        onChange={(e) => {
          setKind(e.target.value as Kind);
          setVal("");
        }}
        className="rounded-md border bg-background px-2 py-1"
      >
        {KINDS.map((x) => (
          <option key={x.k} value={x.k}>
            {x.label}
          </option>
        ))}
      </select>
      <select
        aria-label="Which"
        value={val}
        onChange={(e) => setVal(e.target.value)}
        className="max-w-[18rem] rounded-md border bg-background px-2 py-1"
      >
        <option value="">
          {options.length ? "Choose…" : "None set up yet"}
        </option>
        {options.map((o) => (
          <option key={o.v} value={o.v}>
            {o.l}
          </option>
        ))}
      </select>
      <button
        type="button"
        onClick={add}
        disabled={!val}
        className="rounded-md border px-2 py-1 disabled:opacity-50"
      >
        Add
      </button>
    </div>
  );
}

"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { BusseLogo } from "@/components/busse-logo";
import { listFlows, problemsOf, type FlowSummary } from "@/lib/flows/flows";

export function FlowList() {
  const [flows, setFlows] = useState<FlowSummary[] | null>(null);
  const [err, setErr] = useState("");
  useEffect(() => {
    listFlows().then(setFlows, (e) => setErr(problemsOf(e)[0]));
  }, []);
  return (
    <main className="mx-auto flex max-w-4xl flex-col gap-5 p-6">
      <header className="flex flex-wrap items-center gap-4">
        <BusseLogo />
        <div className="mr-auto">
          <Link href="/admin" className="text-sm underline">
            ← Admin
          </Link>
          <h1 className="text-2xl font-medium">Request flows</h1>
          <p className="text-sm text-muted-foreground">
            Who gets called, when it escalates, and what the lights do.
          </p>
        </div>
        <Link
          href="/admin/flows/new"
          className="rounded-md bg-teal-700 px-4 py-2 font-medium text-white"
        >
          + New flow
        </Link>
      </header>
      {err ? <p className="text-red-700">{err}</p> : null}
      {flows === null && !err ? <p>Loading…</p> : null}
      <ul className="flex flex-col divide-y rounded-lg border">
        {flows?.map((f) => (
          <li key={f.id}>
            <Link
              href={`/admin/flows/${f.id}`}
              className="flex items-center gap-3 p-3 hover:bg-muted/50"
            >
              <span
                className="size-4 shrink-0 rounded-full"
                style={{ background: f.color || "#FFB400" }}
              />
              <span className="font-medium">{f.name}</span>
              <span className="truncate text-sm text-muted-foreground">
                {f.stations.join(", ") || "no stations"}
              </span>
              <span className="ml-auto shrink-0 text-sm text-muted-foreground">
                {f.rungs} rung{f.rungs === 1 ? "" : "s"}
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </main>
  );
}

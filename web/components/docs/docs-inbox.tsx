"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { errorMessage } from "@/lib/api/client";
import {
  isOverdue,
  listDocs,
  progress,
  stepLabel,
  who,
  type Doc,
} from "@/lib/docs/docs";
import { plantTime } from "@/lib/settings/settings";
import { Card, OverdueBadge, StatusPill, maroon } from "./ui";

const BOXES = [
  { k: "waiting", l: "Waiting on me" },
  { k: "mine", l: "I sent" },
  { k: "all", l: "Everything I can see" },
] as const;

export function DocsInbox() {
  const [box, setBox] = useState<(typeof BOXES)[number]["k"]>("waiting");
  const [docs, setDocs] = useState<Doc[] | null>(null);
  const [err, setErr] = useState("");
  useEffect(() => {
    let alive = true;
    const load = () =>
      listDocs(box).then(
        (d) => alive && setDocs(d),
        (e) => alive && setErr(errorMessage(e, "Could not load documents.")),
      );
    setDocs(null);
    void load();
    const t = window.setInterval(load, 20_000);
    return () => {
      alive = false;
      window.clearInterval(t);
    };
  }, [box]);

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap gap-2" role="tablist">
        {BOXES.map((b) => (
          <button
            key={b.k}
            role="tab"
            aria-selected={box === b.k}
            onClick={() => setBox(b.k)}
            className={
              box === b.k
                ? "rounded-md bg-[#7A1F2B] px-3 py-1.5 text-sm font-medium text-white"
                : maroon.ghost
            }
          >
            {b.l}
          </button>
        ))}
      </div>
      {err ? <p className="text-red-700">{err}</p> : null}
      {docs === null && !err ? <p>Loading…</p> : null}
      {docs?.length === 0 ? (
        <Card>
          <p className="text-muted-foreground">
            {box === "waiting"
              ? "Nothing is waiting on you."
              : "No documents here yet."}
          </p>
        </Card>
      ) : null}
      <ul className="flex flex-col gap-3">
        {docs?.map((d) => (
          <li key={d.id}>
            <Link
              href={`/docs/${d.id}`}
              className={`${maroon.card} flex flex-col gap-2 hover:border-[#7A1F2B]`}
            >
              <div className="flex flex-wrap items-center gap-3">
                <StatusPill status={d.status} />
                {isOverdue(d) ? <OverdueBadge /> : null}
                <span className="text-lg font-semibold">{d.title}</span>
                {d.dueAt ? (
                  <span className="text-sm text-muted-foreground">
                    due{" "}
                    {plantTime(d.dueAt, {
                      weekday: "short",
                      month: "short",
                      day: "numeric",
                    })}
                  </span>
                ) : null}
                <span className="ml-auto text-sm text-muted-foreground">
                  {d.routeName} · from {d.createdName} ·{" "}
                  {plantTime(d.createdAt, {
                    month: "short",
                    day: "numeric",
                    hour: "numeric",
                    minute: "2-digit",
                  })}
                </span>
              </div>
              <div className="flex items-center gap-1">
                {progress(d).map((p, i) => (
                  <span
                    key={i}
                    title={stepLabel(d, i)}
                    className={`h-1.5 flex-1 rounded-full ${p === "done" ? "bg-[#7A1F2B]" : p === "current" ? "bg-amber-400" : p === "stopped" ? "bg-red-500" : "bg-[#E6C9CE]"}`}
                  />
                ))}
              </div>
              {d.status === "changes_requested" ? (
                <p className="text-sm text-sky-800 dark:text-sky-300">
                  Back with {d.createdName} for changes
                </p>
              ) : null}
              {d.status === "in_review" ? (
                <p className="text-sm text-muted-foreground">
                  {stepLabel(d, d.step)} — waiting on{" "}
                  {d.waiting.map(who).join(", ")}
                </p>
              ) : null}
            </Link>
          </li>
        ))}
      </ul>
    </div>
  );
}

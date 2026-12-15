"use client";

import { useEffect, useState } from "react";
import { auditWhat, auditWho } from "@/lib/admin/audit";
import { errorMessage, listAudit } from "@/lib/api/client";
import type { AuditEntry } from "@/lib/api/types";
import { plantTimeZone } from "@/lib/settings/settings";

export function RecordHistory({
  collection,
  id,
}: {
  collection: string;
  id: string;
}) {
  const [rows, setRows] = useState<AuditEntry[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    setRows(null);
    setError(null);
    listAudit(collection, id)
      .then((next) => {
        if (!cancelled) {
          setRows(next);
        }
      })
      .catch((err: unknown) => {
        if (!cancelled) {
          setError(errorMessage(err, "Could not load history."));
        }
      });
    return () => {
      cancelled = true;
    };
  }, [collection, id]);

  if (error) {
    return (
      <p role="alert" className="alert-bad text-base font-semibold">
        {error}
      </p>
    );
  }
  if (!rows) {
    return <p className="text-base text-ink-muted">Loading history…</p>;
  }
  if (rows.length === 0) {
    return <p className="text-base text-ink-muted">No changes yet.</p>;
  }
  return (
    <ol className="flex flex-col gap-3">
      {rows.map((row) => (
        <li
          key={row.id}
          className="rounded-2xl border border-line bg-paper px-4 py-3"
        >
          <p className="text-lg font-semibold text-navy">{auditWhat(row)}</p>
          <p className="text-base">{auditWho(row)}</p>
          <p className="text-base tabular-nums text-ink-muted">
            {Number.isNaN(Date.parse(row.at))
              ? row.at
              : new Date(row.at).toLocaleString(undefined, {
                  timeZone: plantTimeZone(),
                  dateStyle: "medium",
                  timeStyle: "short",
                })}
          </p>
        </li>
      ))}
    </ol>
  );
}

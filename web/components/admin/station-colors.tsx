"use client";

import { useEffect, useState } from "react";
import {
  adminSave,
  errorMessage,
  listLines,
  listStations,
} from "@/lib/api/client";
import type { Line, Station } from "@/lib/api/types";

// Distinct, easy-to-name colors that read well on Govee bulbs.
const SWATCHES = [
  "#E53935",
  "#FB8C00",
  "#FDD835",
  "#43A047",
  "#00ACC1",
  "#1E88E5",
  "#3949AB",
  "#8E24AA",
  "#D81B60",
  "#6D4C41",
  "#FFFFFF",
  "#00E676",
];

/**
 * Station colors: when a station raises a request, the lights in the
 * responder's area show that station's color, so they know at a glance who's
 * asking. (A ladder rung can still override with red/custom.)
 */
export function StationColors() {
  const [stations, setStations] = useState<Station[] | null>(null);
  const [lines, setLines] = useState<Line[]>([]);
  const [saving, setSaving] = useState("");
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  useEffect(() => {
    Promise.all([listStations(), listLines()]).then(
      ([s, l]) => {
        setStations(s);
        setLines(l);
      },
      (e) =>
        setMsg({
          ok: false,
          text: errorMessage(e, "Could not load stations."),
        }),
    );
  }, []);

  async function setColor(st: Station, color: string) {
    setSaving(st.id);
    setMsg(null);
    try {
      const saved = await adminSave<Station>("stations", st.id, {
        ...st,
        color: color.toUpperCase(),
      });
      setStations((xs) => xs?.map((x) => (x.id === st.id ? saved : x)) ?? null);
    } catch (e) {
      setMsg({ ok: false, text: errorMessage(e, "Could not save.") });
    } finally {
      setSaving("");
    }
  }

  if (!stations) return msg ? <p className="text-red-700">{msg.text}</p> : null;
  const groups = [
    ...lines.map((l) => ({
      name: l.name,
      items: stations.filter((s) => s.lineId === l.id),
    })),
    {
      name: "Other",
      items: stations.filter((s) => !lines.some((l) => l.id === s.lineId)),
    },
  ].filter((g) => g.items.length);
  const used = new Map<string, string[]>();
  stations.forEach(
    (s) =>
      s.color &&
      used.set(s.color.toUpperCase(), [
        ...(used.get(s.color.toUpperCase()) ?? []),
        s.name,
      ]),
  );

  return (
    <section className="flex flex-col gap-3 rounded-lg border p-4">
      <h2 className="text-lg font-medium">Station colors</h2>
      <p className="text-sm text-muted-foreground">
        When a station asks for help, the lights at the responder&apos;s area
        turn this color, so they know who&apos;s asking at a glance (e.g.
        Decorrugation = green → the Warehouse Parts light goes green). Escalated
        rungs can still turn it red. Changes apply to the next light update.
      </p>
      {msg ? <p className="text-sm text-red-700">{msg.text}</p> : null}
      {groups.map((g) => (
        <div key={g.name}>
          <p className="mb-1 text-xs font-semibold uppercase text-muted-foreground">
            {g.name}
          </p>
          <ul className="grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
            {g.items.map((s) => {
              const dup = s.color
                ? (used.get(s.color.toUpperCase()) ?? []).filter(
                    (n) => n !== s.name,
                  )
                : [];
              return (
                <li
                  key={s.id}
                  className="flex items-center gap-2 rounded-md border p-2"
                >
                  <input
                    type="color"
                    aria-label={`${s.name} color`}
                    value={s.color || "#FFB400"}
                    disabled={saving === s.id}
                    onChange={(e) => void setColor(s, e.target.value)}
                    className="h-8 w-10 shrink-0 cursor-pointer"
                  />
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-sm font-medium">{s.name}</p>
                    <p className="text-xs text-muted-foreground">
                      {s.color ? s.color.toUpperCase() : "no color (amber)"}
                      {dup.length ? (
                        <span className="text-amber-700">
                          {" "}
                          · same as {dup.join(", ")}
                        </span>
                      ) : null}
                    </p>
                  </div>
                  <div className="hidden gap-0.5 lg:flex">
                    {SWATCHES.slice(0, 6).map((c) => (
                      <button
                        key={c}
                        type="button"
                        aria-label={`Use ${c}`}
                        onClick={() => void setColor(s, c)}
                        className="size-4 rounded-sm border"
                        style={{ background: c }}
                      />
                    ))}
                  </div>
                </li>
              );
            })}
          </ul>
        </div>
      ))}
    </section>
  );
}

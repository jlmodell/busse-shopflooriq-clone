"use client";

import { useEffect, useState } from "react";
import { API_BASE, adminList, errorMessage } from "@/lib/api/client";
import type { User } from "@/lib/api/types";

const CHANNELS = [
  { c: "email", l: "Email" },
  { c: "desktop", l: "Desktop pop-up (tray app)" },
  { c: "screen", l: "On-screen banner (responder board)" },
  { c: "sms", l: "Text (not connected yet)" },
  { c: "call", l: "Phone call (not connected yet)" },
] as const;

type Result = { channel: string; ok: boolean; detail: string };

/** Send a test alert to one person over the channels a ladder can use. */
export function TestAlerts() {
  const [users, setUsers] = useState<User[]>([]);
  const [userId, setUserId] = useState("");
  const [chans, setChans] = useState<string[]>(["email", "desktop", "screen"]);
  const [message, setMessage] = useState("");
  const [results, setResults] = useState<Result[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");

  useEffect(() => {
    adminList<User>("users").then(
      (us) =>
        setUsers(
          us
            .filter((u) => u.active)
            .sort((a, b) => a.name.localeCompare(b.name)),
        ),
      (e) => setErr(errorMessage(e, "Admins only.")),
    );
  }, []);

  async function send() {
    setBusy(true);
    setErr("");
    setResults(null);
    try {
      const r = await fetch(`${API_BASE}/admin/test-notify`, {
        method: "POST",
        credentials: "include",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ userId, channels: chans, message }),
      });
      const j = await r.json();
      if (!r.ok) throw new Error(j.message ?? "Could not send");
      setResults(j.results);
    } catch (e) {
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="flex max-w-2xl flex-col gap-4">
      <h1 className="text-2xl font-medium">Test alerts</h1>
      <p className="text-sm text-muted-foreground">
        Check that a responder actually receives alerts. Nothing is logged as a
        request and no lights change. (Lights have their own Test button under
        Andon lights.)
      </p>
      {err ? <p className="text-red-700">{err}</p> : null}
      <label className="flex flex-col gap-1 text-sm">
        Send to
        <select
          value={userId}
          onChange={(e) => setUserId(e.target.value)}
          className="rounded-md border bg-background px-2 py-1.5"
        >
          <option value="">Choose a person…</option>
          {users.map((u) => (
            <option key={u.id} value={u.id}>
              {u.name} ({u.email})
            </option>
          ))}
        </select>
      </label>
      <fieldset className="flex flex-col gap-1 text-sm">
        <legend className="mb-1">How</legend>
        {CHANNELS.map((x) => (
          <label key={x.c} className="flex items-center gap-2">
            <input
              type="checkbox"
              checked={chans.includes(x.c)}
              onChange={(e) =>
                setChans(
                  e.target.checked
                    ? [...chans, x.c]
                    : chans.filter((c) => c !== x.c),
                )
              }
            />
            {x.l}
          </label>
        ))}
      </fieldset>
      <label className="flex flex-col gap-1 text-sm">
        Message (optional)
        <input
          value={message}
          onChange={(e) => setMessage(e.target.value)}
          placeholder="This is a test from Jeff. No action needed."
          className="rounded-md border bg-background px-2 py-1.5"
        />
      </label>
      <button
        type="button"
        disabled={busy || !userId || chans.length === 0}
        onClick={() => void send()}
        className="self-start rounded-md bg-teal-700 px-4 py-2 font-medium text-white disabled:opacity-50"
      >
        {busy ? "Sending…" : "Send test"}
      </button>
      {results ? (
        <ul className="flex flex-col gap-2">
          {results.map((r) => (
            <li
              key={r.channel}
              className={`rounded-md border p-3 text-sm ${r.ok ? "border-green-300 bg-green-50 text-green-950" : "border-amber-300 bg-amber-50 text-amber-950"}`}
            >
              <b className="mr-2">
                {r.ok ? "✓" : "!"}{" "}
                {CHANNELS.find((x) => x.c === r.channel)?.l ?? r.channel}
              </b>
              {r.detail}
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}

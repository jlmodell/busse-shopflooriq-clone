"use client";

import { useEffect, useRef, useState } from "react";
import { BusseLogo } from "@/components/busse-logo";
import { API_BASE } from "@/lib/api/client";
import { formatAge } from "@/lib/status/status";

type View = {
  ticketId: string;
  email: string;
  name: string;
  queue: string;
  station: string;
  reason: string;
  note: string;
  status: string;
  holder: string;
  createdAt: string;
  open: boolean;
  canPass: boolean;
};

/**
 * One-tap page opened from an alert email/text. No sign-in: the link is the
 * credential. Nothing happens until a button is pressed (POST), so email link
 * scanners can't accept requests by opening the link.
 */
export function ActScreen({ token }: { token: string }) {
  const [view, setView] = useState<View | null>(null);
  const [msg, setMsg] = useState<{ kind: "ok" | "bad"; text: string } | null>(
    null,
  );
  const [busy, setBusy] = useState(false);
  const autoAct = useRef<"accept" | "onmyway" | null>(null);
  const url = `${API_BASE}/act/${encodeURIComponent(token)}`;

  useEffect(() => {
    fetch(url)
      .then(async (r) => {
        const j = await r.json().catch(() => ({}));
        if (!r.ok) throw new Error(j.message || "This link doesn't work.");
        setView(j as View);
        // From a desktop pop-up button (never in emails): act right away.
        const d = new URLSearchParams(window.location.search).get("do");
        if (d === "accept" || d === "onmyway") autoAct.current = d;
      })
      .catch((e: Error) =>
        setMsg({
          kind: "bad",
          text: e.message.includes("expired")
            ? "This link has expired."
            : e.message,
        }),
      );
  }, [url]);

  async function act(action: "accept" | "onmyway" | "pass") {
    setBusy(true);
    setMsg(null);
    try {
      const r = await fetch(url, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ action }),
      });
      const j = await r.json().catch(() => ({}));
      if (r.status === 409 && j.view) {
        setView(j.view as View);
        setMsg({
          kind: "bad",
          text: j.message || "Someone already took this.",
        });
        return;
      }
      if (!r.ok) throw new Error(j.message || "That didn't work.");
      setView(j as View);
      setMsg({
        kind: "ok",
        text:
          action === "pass"
            ? "Passed on — the next people on the list have been notified."
            : `Got it — ${view?.station ?? "the station"} will see that you're ${action === "onmyway" ? "on your way" : "on it"}.`,
      });
    } catch (e) {
      setMsg({ kind: "bad", text: (e as Error).message });
    } finally {
      setBusy(false);
    }
  }

  const btn =
    "w-full rounded-xl px-5 py-4 text-xl font-semibold disabled:opacity-50";
  return (
    <main className="mx-auto flex min-h-svh max-w-md flex-col gap-5 px-5 py-8">
      <BusseLogo />
      {view ? (
        <>
          <div>
            <p className="text-sm uppercase tracking-wide text-muted-foreground">
              {view.queue}
            </p>
            <h1 className="text-4xl font-semibold">{view.station}</h1>
            {view.reason ? <p className="mt-2 text-xl">{view.reason}</p> : null}
            {view.note ? (
              <p className="text-lg text-muted-foreground">{view.note}</p>
            ) : null}
            <p className="mt-2 text-sm text-muted-foreground">
              Raised {formatAge(view.createdAt, new Date())} ago ·{" "}
              {view.open
                ? view.holder
                  ? `with ${view.holder}`
                  : "waiting for someone"
                : `closed (${view.status})`}
            </p>
          </div>
          {msg ? (
            <p
              role="status"
              className={
                msg.kind === "ok"
                  ? "rounded-lg bg-green-100 p-3 text-green-900"
                  : "rounded-lg bg-red-100 p-3 text-red-900"
              }
            >
              {msg.text}
            </p>
          ) : null}
          {view.open && view.status === "waiting" ? (
            <div className="flex flex-col gap-3">
              <button
                disabled={busy}
                className={btn + " bg-teal-700 text-white"}
                onClick={() => void act("onmyway")}
              >
                On my way
              </button>
              <button
                disabled={busy}
                className={
                  btn +
                  " border-2 border-teal-700 text-teal-800 dark:text-teal-200"
                }
                onClick={() => void act("accept")}
              >
                Accept
              </button>
              {view.canPass ? (
                <button
                  disabled={busy}
                  className={btn + " border text-muted-foreground"}
                  onClick={() => void act("pass")}
                >
                  Can&apos;t — pass it on
                </button>
              ) : null}
            </div>
          ) : null}
          <p className="text-xs text-muted-foreground">
            Signed in as {view.name || view.email} by this link.
          </p>
        </>
      ) : msg ? (
        <p role="alert" className="rounded-lg bg-red-100 p-3 text-red-900">
          {msg.text}
        </p>
      ) : (
        <p>Loading…</p>
      )}
    </main>
  );
}

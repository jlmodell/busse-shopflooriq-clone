"use client";

import { useCallback, useEffect, useState } from "react";
import {
  actOnRun,
  errorMessage,
  listOpenRuns,
  listTimers,
  startRun,
  streamUrl,
  type Timer,
  type TimerRun,
} from "@/lib/api/client";
import {
  applyRun,
  formatSeconds,
  previewLot,
  runningSeconds,
} from "@/lib/timers/timers";

/**
 * Per-lot job stopwatches on a station tablet (docs/TIMERS.md). One lot per
 * timer at a time; Decorrugation has four timers, so four lots side by side.
 * Self-contained so it can drop into the kiosk with one line.
 */
export function TimerPanel({ stationId }: { stationId: string }) {
  const [timers, setTimers] = useState<Timer[] | null>(null);
  const [runs, setRuns] = useState<TimerRun[]>([]);
  const [now, setNow] = useState(() => new Date());
  const [error, setError] = useState<string | null>(null);

  const refresh = useCallback(async () => {
    const [ts, rs] = await Promise.all([
      listTimers(stationId),
      listOpenRuns(stationId),
    ]);
    setTimers(ts);
    setRuns(rs);
  }, [stationId]);

  useEffect(() => {
    refresh().catch((err) =>
      setError(errorMessage(err, "Could not load timers.")),
    );
  }, [refresh]);

  useEffect(() => {
    const id = window.setInterval(() => setNow(new Date()), 1000);
    return () => window.clearInterval(id);
  }, []);

  // Live updates; fall back to polling if the stream drops.
  useEffect(() => {
    const source = new EventSource(streamUrl({ station: stationId }));
    source.addEventListener("timer.updated", (ev) => {
      try {
        const run = JSON.parse(String((ev as MessageEvent).data)) as TimerRun;
        if (typeof run?.id === "string")
          setRuns((cur) => applyRun(cur, run, stationId));
      } catch {
        /* ignore malformed frame */
      }
    });
    source.onopen = () => void refresh().catch(() => undefined);
    const poll = window.setInterval(() => {
      if (source.readyState !== EventSource.OPEN)
        void refresh().catch(() => undefined);
    }, 10_000);
    return () => {
      source.close();
      window.clearInterval(poll);
    };
  }, [stationId, refresh]);

  if (error)
    return (
      <p role="alert" className="alert-bad text-2xl font-semibold">
        {error}
      </p>
    );
  if (timers === null) return <p className="kiosk-quiet">Loading timers…</p>;
  if (timers.length === 0) return null;

  return (
    <section className="kiosk-stack" aria-label="Job timers">
      <h2 className="text-3xl">Job timers</h2>
      <div
        className="grid gap-3"
        style={{ gridTemplateColumns: "repeat(auto-fill, minmax(17rem, 1fr))" }}
      >
        {timers.map((t) => (
          <TimerCard
            key={t.id}
            timer={t}
            stationId={stationId}
            run={runs.find((r) => r.timerId === t.id)}
            now={now}
            onChange={(r) => setRuns((cur) => applyRun(cur, r, stationId))}
          />
        ))}
      </div>
    </section>
  );
}

type Step = "idle" | "entering" | "finishing" | "notGood";

function TimerCard({
  timer,
  stationId,
  run,
  now,
  onChange,
}: {
  timer: Timer;
  stationId: string;
  run: TimerRun | undefined;
  now: Date;
  onChange: (r: TimerRun) => void;
}) {
  const [step, setStep] = useState<Step>("idle");
  const [lot, setLot] = useState("");
  const [reason, setReason] = useState("");
  const [other, setOther] = useState("");
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);

  async function act(fn: () => Promise<TimerRun>) {
    setBusy(true);
    setMsg(null);
    try {
      onChange(await fn());
      setStep("idle");
      setLot("");
      setReason("");
      setOther("");
    } catch (err) {
      setMsg(errorMessage(err, "That didn't work. Try again."));
    } finally {
      setBusy(false);
    }
  }

  const preview = previewLot(lot);
  const reasons = timer.notGoodReasons.length
    ? timer.notGoodReasons
    : ["Other"];
  const finalReason = reason === "Other" ? other.trim() : reason;

  return (
    <article className="kiosk-queue-card" aria-label={timer.name}>
      <h3>{timer.name}</h3>
      {msg ? (
        <p role="alert" className="alert-bad text-xl font-semibold">
          {msg}
        </p>
      ) : null}

      {!run && step !== "entering" ? (
        <button
          type="button"
          className="kiosk-call"
          onClick={() => setStep("entering")}
        >
          Start a lot
        </button>
      ) : null}

      {!run && step === "entering" ? (
        <form
          className="kiosk-stack"
          onSubmit={(e) => {
            e.preventDefault();
            if (lot.trim())
              void act(() => startRun({ timerId: timer.id, stationId, lot }));
          }}
        >
          <label className="text-2xl font-semibold" htmlFor={`lot-${timer.id}`}>
            Lot (item-lot-qty)
          </label>
          <input
            id={`lot-${timer.id}`}
            className="kiosk-field font-mono uppercase"
            autoFocus
            autoComplete="off"
            placeholder="9589R1-2330614-20CS"
            value={lot}
            onChange={(e) => setLot(e.target.value)}
          />
          {lot.trim() ? (
            preview ? (
              <p className="text-xl">
                Item <b>{preview.item}</b> · Lot <b>{preview.lot}</b> · Qty{" "}
                <b>{preview.qty}</b> {preview.unit}
              </p>
            ) : (
              <p className="text-xl font-semibold text-amber-700">
                That doesn&apos;t look like item-lot-qty. You can still start it
                — double-check it first.
              </p>
            )
          ) : null}
          <div className="flex flex-wrap gap-3">
            <button
              type="submit"
              className="kiosk-call"
              disabled={busy || !lot.trim()}
            >
              Start timer
            </button>
            <button
              type="button"
              className="kiosk-secondary"
              onClick={() => setStep("idle")}
            >
              Back
            </button>
          </div>
        </form>
      ) : null}

      {run ? (
        <div className="kiosk-stack">
          <p className="font-mono text-2xl">{run.lot}</p>
          <p className="kiosk-clock tabular-nums" aria-live="off">
            {formatSeconds(runningSeconds(run, now))}
          </p>
          <p className="text-xl font-semibold">
            {run.status === "paused" ? "Paused" : "Running"} · breaks are taken
            off when the lot is finished
          </p>

          {step === "idle" ? (
            <div className="flex flex-wrap gap-3">
              {run.status === "running" ? (
                <button
                  type="button"
                  className="kiosk-secondary"
                  disabled={busy}
                  onClick={() =>
                    void act(() => actOnRun(run.id, { action: "pause" }))
                  }
                >
                  Pause
                </button>
              ) : (
                <button
                  type="button"
                  className="kiosk-secondary"
                  disabled={busy}
                  onClick={() =>
                    void act(() => actOnRun(run.id, { action: "resume" }))
                  }
                >
                  Resume
                </button>
              )}
              <button
                type="button"
                className="kiosk-call"
                disabled={busy}
                onClick={() => setStep("finishing")}
              >
                Finish lot
              </button>
            </div>
          ) : null}

          {step === "finishing" ? (
            <div className="flex flex-wrap gap-3">
              <button
                type="button"
                className="kiosk-call"
                disabled={busy}
                onClick={() =>
                  void act(() =>
                    actOnRun(run.id, { action: "complete", good: true }),
                  )
                }
              >
                ✓ Good
              </button>
              <button
                type="button"
                className="kiosk-secondary"
                disabled={busy}
                onClick={() => setStep("notGood")}
              >
                ✗ Not good
              </button>
              <button
                type="button"
                className="kiosk-secondary"
                disabled={busy}
                onClick={() => setStep("idle")}
              >
                Back
              </button>
            </div>
          ) : null}

          {step === "notGood" ? (
            <form
              className="kiosk-stack"
              onSubmit={(e) => {
                e.preventDefault();
                if (finalReason)
                  void act(() =>
                    actOnRun(run.id, {
                      action: "complete",
                      good: false,
                      reason: finalReason,
                    }),
                  );
              }}
            >
              <p className="text-2xl font-semibold">Why is it not good?</p>
              <div
                className="flex flex-wrap gap-2"
                role="group"
                aria-label="Reason"
              >
                {reasons.map((r) => (
                  <button
                    key={r}
                    type="button"
                    aria-pressed={reason === r}
                    className="kiosk-chip"
                    onClick={() => setReason(r)}
                  >
                    {r}
                  </button>
                ))}
              </div>
              {reason === "Other" ? (
                <input
                  className="kiosk-field"
                  autoFocus
                  aria-label="Other reason"
                  placeholder="Describe the problem"
                  value={other}
                  onChange={(e) => setOther(e.target.value)}
                />
              ) : null}
              <div className="flex flex-wrap gap-3">
                <button
                  type="submit"
                  className="kiosk-call"
                  disabled={busy || !finalReason}
                >
                  Finish as not good
                </button>
                <button
                  type="button"
                  className="kiosk-secondary"
                  onClick={() => setStep("finishing")}
                >
                  Back
                </button>
              </div>
            </form>
          ) : null}
        </div>
      ) : null}
    </article>
  );
}

"use client";

import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState, type ReactNode } from "react";
import {
  actOnTicket,
  createTicket,
  errorMessage,
  listQueues,
  listStations,
  listTickets,
  logout,
  me,
  redeemKiosk,
  streamUrl,
} from "@/lib/api/client";
import { ApiError, type Queue, type Station, type Ticket } from "@/lib/api/types";
import {
  applyTicketEvent,
  cancelShown,
  floorError,
  queueBlocked,
  queuesForStation,
  sortOpen,
  statusLabel,
  ticketAge,
} from "@/lib/kiosk/board";
import { RaiseTicket } from "./raise-ticket";

const POLL_MS = 5000;

type View =
  | { kind: "pairing" }
  | { kind: "loading" }
  | { kind: "unpaired" }
  | { kind: "person" }
  | { kind: "error"; message: string }
  | { kind: "ready"; station: Station; queues: Queue[]; tickets: Ticket[] };

type Link = "connecting" | "live" | "polling";

function isTicket(value: unknown): value is Ticket {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  const ticket = value as Record<string, unknown>;
  return (
    typeof ticket.id === "string" &&
    typeof ticket.queueId === "string" &&
    typeof ticket.stationId === "string" &&
    typeof ticket.status === "string" &&
    typeof ticket.createdAt === "string"
  );
}

export function KioskScreen() {
  const router = useRouter();
  const params = useSearchParams();
  const pair = params.get("pair");
  const [view, setView] = useState<View>(pair ? { kind: "pairing" } : { kind: "loading" });
  const [pairError, setPairError] = useState<string | null>(null);
  const [reload, setReload] = useState(0);
  const [link, setLink] = useState<Link>("connecting");
  const [now, setNow] = useState(() => new Date());
  const [raising, setRaising] = useState<Queue | null>(null);
  const [pending, setPending] = useState(false);
  const [banner, setBanner] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);

  useEffect(() => {
    const id = window.setInterval(() => setNow(new Date()), 15_000);
    return () => window.clearInterval(id);
  }, []);

  useEffect(() => {
    if (!pair) {
      return;
    }
    let cancelled = false;
    redeemKiosk(pair)
      .then(() => {
        if (!cancelled) {
          router.replace("/kiosk");
        }
      })
      .catch(async (err: unknown) => {
        try {
          const session = await me();
          if (session.stationId) {
            if (!cancelled) {
              router.replace("/kiosk");
            }
            return;
          }
        } catch {
          // Still signed out. Show the pairing error.
        }
        if (!cancelled) {
          setPairError(errorMessage(err, "That pairing code did not work."));
          setView({ kind: "unpaired" });
        }
      });
    return () => {
      cancelled = true;
    };
  }, [pair, router]);

  useEffect(() => {
    if (pair) {
      return;
    }
    let cancelled = false;
    setView({ kind: "loading" });
    me()
      .then(async (session) => {
        if (!session.stationId) {
          if (!cancelled) {
            setView(session.user ? { kind: "person" } : { kind: "unpaired" });
          }
          return;
        }
        const stationId = session.stationId;
        const [stations, queues, tickets] = await Promise.all([
          listStations(),
          listQueues(),
          listTickets({ station: stationId, status: "open" }),
        ]);
        if (cancelled) {
          return;
        }
        const station = stations.find((item) => item.id === stationId);
        if (!station) {
          setView({
            kind: "error",
            message: "This station is not in the station list.",
          });
          return;
        }
        setView({ kind: "ready", station, queues, tickets: sortOpen(tickets) });
      })
      .catch((err: unknown) => {
        if (cancelled) {
          return;
        }
        if (err instanceof ApiError && err.status === 401) {
          setView({ kind: "unpaired" });
          return;
        }
        setView({
          kind: "error",
          message: errorMessage(err, "Could not load the station."),
        });
      });
    return () => {
      cancelled = true;
    };
  }, [pair, reload]);

  const stationId = view.kind === "ready" ? view.station.id : null;

  useEffect(() => {
    if (!stationId) {
      return;
    }
    let closed = false;
    let opened = false;
    let poll: number | undefined;
    setLink("connecting");

    const refresh = () => {
      listTickets({ station: stationId, status: "open" })
        .then((tickets) => {
          if (closed) {
            return;
          }
          setView((current) =>
            current.kind === "ready" ? { ...current, tickets: sortOpen(tickets) } : current,
          );
        })
        .catch(() => {
          // Keep the last list. The next poll or SSE event will try again.
        });
    };

    const startPoll = () => {
      if (closed) {
        return;
      }
      setLink("polling");
      if (poll !== undefined) {
        return;
      }
      poll = window.setInterval(refresh, POLL_MS);
    };

    const source = new EventSource(streamUrl({ station: stationId }));
    const stopPoll = () => {
      if (poll !== undefined) {
        window.clearInterval(poll);
        poll = undefined;
      }
    };
    // A proxy that never opens the stream (or drops it) should not freeze the list.
    const giveUp = window.setTimeout(() => {
      if (!opened) {
        startPoll();
      }
    }, 3000);
    const onTicket = (eventName: string) => (ev: Event) => {
      opened = true;
      setLink("live");
      stopPoll();
      let parsed: unknown;
      try {
        parsed = JSON.parse(String((ev as MessageEvent).data));
      } catch {
        return;
      }
      if (!isTicket(parsed)) {
        return;
      }
      setView((current) =>
        current.kind === "ready"
          ? { ...current, tickets: applyTicketEvent(current.tickets, eventName, parsed, stationId) }
          : current,
      );
    };

    source.addEventListener("ticket.created", onTicket("ticket.created"));
    source.addEventListener("ticket.updated", onTicket("ticket.updated"));
    source.onopen = () => {
      opened = true;
      setLink("live");
      stopPoll();
    };
    source.onerror = () => {
      startPoll();
    };

    return () => {
      closed = true;
      window.clearTimeout(giveUp);
      source.close();
      stopPoll();
    };
  }, [stationId]);

  async function leave() {
    try {
      await logout();
    } catch {
      // The cookie clear is what matters. A network miss still leaves the screen.
    }
    setRaising(null);
    setView({ kind: "unpaired" });
  }

  async function raise(input: { reason: string; note: string }) {
    if (view.kind !== "ready" || !raising || pending) {
      return;
    }
    setPending(true);
    setBanner(null);
    try {
      const ticket = await createTicket({
        stationId: view.station.id,
        queueId: raising.id,
        reason: input.reason === "" ? undefined : input.reason,
        note: input.note === "" ? undefined : input.note,
      });
      setView((current) =>
        current.kind === "ready"
          ? {
              ...current,
              tickets: applyTicketEvent(current.tickets, "ticket.created", ticket, current.station.id),
            }
          : current,
      );
      setRaising(null);
    } catch (err) {
      const message = floorError(
        err instanceof ApiError ? err : null,
        errorMessage(err, "Could not call."),
      );
      setBanner(message);
    } finally {
      setPending(false);
    }
  }

  async function cancel(ticket: Ticket) {
    if (view.kind !== "ready" || busyId) {
      return;
    }
    setBusyId(ticket.id);
    setBanner(null);
    try {
      const updated = await actOnTicket(ticket.id, { action: "cancel" });
      setView((current) =>
        current.kind === "ready"
          ? {
              ...current,
              tickets: applyTicketEvent(current.tickets, "ticket.updated", updated, current.station.id),
            }
          : current,
      );
    } catch (err) {
      setBanner(
        floorError(err instanceof ApiError ? err : null, errorMessage(err, "Could not cancel.")),
      );
    } finally {
      setBusyId(null);
    }
  }

  if (view.kind === "pairing" || view.kind === "loading") {
    return <Shell title="Station">Loading station…</Shell>;
  }

  if (view.kind === "unpaired") {
    return (
      <Shell title="Not paired">
        <p className="text-2xl">Ask a supervisor to pair this tablet.</p>
        {pairError ? (
          <p role="alert" className="mt-4 bg-red-600 px-4 py-3 text-2xl font-semibold">
            {pairError}
          </p>
        ) : null}
      </Shell>
    );
  }

  if (view.kind === "person") {
    return (
      <Shell title="Not a station">
        <p className="text-2xl">This screen is for a paired station tablet.</p>
        <button
          type="button"
          onClick={() => void leave()}
          className="mt-6 min-h-16 rounded-xl border-4 border-white px-6 text-2xl font-bold"
        >
          Sign out
        </button>
      </Shell>
    );
  }

  if (view.kind === "error") {
    return (
      <Shell title="Station">
        <p role="alert" className="bg-red-600 px-4 py-3 text-2xl font-semibold">
          {view.message}
        </p>
        <button
          type="button"
          onClick={() => setReload((n) => n + 1)}
          className="mt-6 min-h-16 rounded-xl bg-amber-400 px-6 text-2xl font-bold text-black"
        >
          Try again
        </button>
      </Shell>
    );
  }

  const callable = queuesForStation(view.station, view.queues);
  const queueById = new Map(view.queues.map((queue) => [queue.id, queue]));

  return (
    <div className="flex min-h-svh flex-col bg-black text-white">
      <header className="flex items-end justify-between gap-4 border-b-4 border-white px-6 py-4">
        <div>
          <p className="text-lg font-semibold uppercase tracking-wide text-amber-300">Station</p>
          <h1 className="text-5xl font-bold leading-none">{view.station.name}</h1>
        </div>
        <div className="flex items-center gap-3">
          <p className="text-xl font-semibold" aria-live="polite">
            {link === "live" ? "Live" : link === "polling" ? "Updating every 5s" : "Connecting…"}
          </p>
          <button
            type="button"
            onClick={() => void leave()}
            className="min-h-14 rounded-xl border-4 border-white px-4 text-xl font-bold"
          >
            Leave
          </button>
        </div>
      </header>

      {banner && !raising ? (
        <p role="alert" className="bg-red-600 px-6 py-4 text-2xl font-semibold">
          {banner}
        </p>
      ) : null}

      <div className="grid flex-1 grid-cols-1 gap-6 p-6 lg:grid-cols-2">
        <section className="flex flex-col gap-4">
          <h2 className="text-2xl font-bold">Call a queue</h2>
          {callable.length === 0 ? (
            <p className="text-2xl">This station has no queues.</p>
          ) : (
            <div className="grid grid-cols-1 gap-4">
              {callable.map((queue) => {
                const blocked = queueBlocked(queue, view.tickets);
                return (
                  <button
                    key={queue.id}
                    type="button"
                    disabled={blocked}
                    onClick={() => {
                      setBanner(null);
                      setRaising(queue);
                    }}
                    className="flex min-h-24 items-center justify-between rounded-2xl bg-amber-400 px-6 text-left text-4xl font-bold text-black disabled:bg-neutral-700 disabled:text-neutral-300"
                  >
                    <span>{queue.name}</span>
                    {blocked ? <span className="text-2xl">Open</span> : null}
                  </button>
                );
              })}
            </div>
          )}
        </section>

        <section className="flex flex-col gap-4">
          <h2 className="text-2xl font-bold">Open calls</h2>
          {view.tickets.length === 0 ? (
            <p className="text-2xl">No open calls.</p>
          ) : (
            <ul className="flex flex-col gap-4">
              {view.tickets.map((ticket) => {
                const queue = queueById.get(ticket.queueId);
                const name = queue?.name ?? ticket.queueId;
                const canCancel = cancelShown(queue);
                return (
                  <li
                    key={ticket.id}
                    className="rounded-2xl border-4 border-white p-4"
                    style={{ borderLeftWidth: 12, borderLeftColor: statusColor(ticket.status) }}
                  >
                    <div className="flex items-start justify-between gap-4">
                      <div>
                        <p className="text-3xl font-bold">
                          {statusLabel(ticket.status)} · {ticketAge(ticket.createdAt, now)}
                        </p>
                        <p className="text-2xl">{name}</p>
                        {ticket.reason ? <p className="text-2xl">{ticket.reason}</p> : null}
                        {ticket.note ? <p className="text-2xl text-amber-200">{ticket.note}</p> : null}
                        {ticket.level > 0 ? (
                          <p className="mt-1 text-xl font-bold text-red-400">Escalated</p>
                        ) : null}
                      </div>
                      {canCancel ? (
                        <button
                          type="button"
                          disabled={busyId === ticket.id}
                          onClick={() => void cancel(ticket)}
                          className="min-h-16 shrink-0 rounded-xl border-4 border-white px-5 text-2xl font-bold disabled:opacity-50"
                        >
                          {busyId === ticket.id ? "Cancelling…" : "Cancel"}
                        </button>
                      ) : null}
                    </div>
                  </li>
                );
              })}
            </ul>
          )}
        </section>
      </div>

      {raising ? (
        <RaiseTicket
          queue={raising}
          requireConfirm={view.station.requireConfirm}
          pending={pending}
          error={banner}
          onSubmit={(input) => void raise(input)}
          onClose={() => {
            if (!pending) {
              setRaising(null);
              setBanner(null);
            }
          }}
        />
      ) : null}
    </div>
  );
}

function statusColor(status: Ticket["status"]): string {
  switch (status) {
    case "waiting":
      return "#f5c400";
    case "accepted":
      return "#60a5fa";
    case "started":
      return "#4ade80";
    default:
      return "#ffffff";
  }
}

function Shell({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="flex min-h-svh flex-col bg-black px-6 py-8 text-white">
      <h1 className="text-5xl font-bold">{title}</h1>
      <div className="mt-6">{children}</div>
    </div>
  );
}

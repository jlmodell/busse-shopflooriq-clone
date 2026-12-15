"use client";

import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useRef, useState, type ReactNode } from "react";
import {
  actOnTicket,
  createTicket,
  errorMessage,
  listAndons,
  listChannels,
  listQueueResponders,
  listQueues,
  listStations,
  listTickets,
  listUserNames,
  logout,
  me,
  redeemKiosk,
  streamUrl,
  type UserName,
} from "@/lib/api/client";
import {
  ApiError,
  type Andon,
  type Channel,
  type Queue,
  type Responder,
  type Station,
  type Ticket,
} from "@/lib/api/types";
import {
  andonWord,
  andonsForStation,
  applyAndonEvent,
  applyChannel,
  applyTicketEvent,
  channelsForStation,
  dutyRoster,
  cancelShown,
  floorError,
  openTicketsForQueue,
  queueBlocked,
  queuesForStation,
  sortOpen,
  statusLabel,
  ticketAge,
} from "@/lib/kiosk/board";
import { BusseLogo } from "@/components/busse-logo";
import { ThemeToggle } from "@/components/theme-toggle";
import { RaiseTicket } from "./raise-ticket";
import { TimerPanel } from "@/components/timers/timer-panel";
import { TicketFiles } from "@/components/files/ticket-files";
import { uploadFile } from "@/lib/files/files";
import { StatusBar } from "@/components/status/status-bar";
import { plantTimeZone } from "@/lib/settings/settings";

const POLL_MS = 5000;

type View =
  | { kind: "pairing" }
  | { kind: "loading" }
  | { kind: "unpaired" }
  | { kind: "person" }
  | { kind: "error"; message: string }
  | {
      kind: "ready";
      station: Station;
      queues: Queue[];
      tickets: Ticket[];
      andons: Andon[];
      names: UserName[];
      channels: Channel[];
      responders: Responder[];
    };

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

function isChannel(value: unknown): value is Channel {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  const channel = value as Record<string, unknown>;
  return (
    typeof channel.id === "string" &&
    typeof channel.name === "string" &&
    typeof channel.body === "string" &&
    Array.isArray(channel.stationIds)
  );
}

function isAndon(value: unknown): value is Andon {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  const andon = value as Record<string, unknown>;
  return (
    typeof andon.id === "string" &&
    typeof andon.name === "string" &&
    typeof andon.state === "string" &&
    Array.isArray(andon.stationIds) &&
    Array.isArray(andon.queueIds)
  );
}

function clockFace(now: Date): { time: string; date: string } {
  return {
    time: new Intl.DateTimeFormat(undefined, {
      hour: "numeric",
      minute: "2-digit",
      timeZone: plantTimeZone(),
    }).format(now),
    date: new Intl.DateTimeFormat(undefined, {
      weekday: "long",
      month: "long",
      day: "numeric",
      timeZone: plantTimeZone(),
    }).format(now),
  };
}

/**
 * routeStationId comes from /kiosk/[stationId]. A paired station PC always
 * shows its own station (and is redirected there); a signed-in person
 * (admin/supervisor/responder) can open any station's screen.
 */
export function KioskScreen({
  routeStationId,
}: { routeStationId?: string } = {}) {
  const router = useRouter();
  const params = useSearchParams();
  const pair = params.get("pair");
  const [view, setView] = useState<View>(
    pair ? { kind: "pairing" } : { kind: "loading" },
  );
  const [pairError, setPairError] = useState<string | null>(null);
  const [reload, setReload] = useState(0);
  const [link, setLink] = useState<Link>("connecting");
  const [now, setNow] = useState(() => new Date());
  const [raising, setRaising] = useState<Queue | null>(null);
  const [pending, setPending] = useState(false);
  const [banner, setBanner] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [isPerson, setIsPerson] = useState(false);

  useEffect(() => {
    const id = window.setInterval(() => setNow(new Date()), 1000);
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
          void me().then((s) =>
            router.replace(
              s.stationId
                ? `/kiosk/${encodeURIComponent(s.stationId)}`
                : "/kiosk",
            ),
          );
        }
      })
      .catch(async (err: unknown) => {
        try {
          const session = await me();
          if (session.stationId) {
            if (!cancelled) {
              router.replace(`/kiosk/${encodeURIComponent(session.stationId)}`);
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
        if (session.stationId && routeStationId !== session.stationId) {
          // A paired PC only ever shows its own station.
          if (!cancelled)
            router.replace(`/kiosk/${encodeURIComponent(session.stationId)}`);
          return;
        }
        if (!session.stationId && !(session.user && routeStationId)) {
          if (!cancelled) {
            setView(session.user ? { kind: "person" } : { kind: "unpaired" });
          }
          return;
        }
        if (!cancelled) setIsPerson(!session.stationId);
        const stationId = session.stationId ?? routeStationId!;
        const [stations, queues, tickets, andons, names, channels] =
          await Promise.all([
            listStations(),
            listQueues(),
            listTickets({ station: stationId, status: "open" }),
            listAndons(),
            listUserNames().catch(() => [] as UserName[]),
            listChannels(stationId).catch(() => [] as Channel[]),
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
        const responders = (
          await Promise.all(
            queuesForStation(station, queues).map((queue) =>
              listQueueResponders(queue.id).catch(() => [] as Responder[]),
            ),
          )
        ).flat();
        setView({
          kind: "ready",
          station,
          queues,
          tickets: sortOpen(tickets),
          andons,
          names,
          channels,
          responders,
        });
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
  }, [pair, reload, routeStationId, router]);

  const stationId = view.kind === "ready" ? view.station.id : null;
  const personView = isPerson && view.kind === "ready";
  const stationRef = useRef<Station | null>(
    view.kind === "ready" ? view.station : null,
  );
  if (view.kind === "ready") {
    stationRef.current = view.station;
  }

  // Presence is not on the stream. Refresh who is on duty while the page is open.
  useEffect(() => {
    if (!stationId) {
      return;
    }
    const id = window.setInterval(() => {
      Promise.all([
        listQueues(),
        listChannels(stationId).catch(() => [] as Channel[]),
      ])
        .then(async ([queues, channels]) => {
          const station = stationRef.current;
          const mine = station ? queuesForStation(station, queues) : [];
          const responders = (
            await Promise.all(
              mine.map((queue) =>
                listQueueResponders(queue.id).catch(() => [] as Responder[]),
              ),
            )
          ).flat();
          setView((current) =>
            current.kind === "ready"
              ? { ...current, queues, channels, responders }
              : current,
          );
        })
        .catch(() => {
          // Keep the last list.
        });
    }, 15000);
    return () => window.clearInterval(id);
  }, [stationId]);

  useEffect(() => {
    if (!stationId) {
      return;
    }
    let closed = false;
    let opened = false;
    let poll: number | undefined;
    setLink("connecting");

    const refresh = () => {
      Promise.all([
        listTickets({ station: stationId, status: "open" }),
        listAndons(),
        listQueues(),
        listChannels(stationId).catch(() => [] as Channel[]),
      ])
        .then(async ([tickets, andons, queues, channels]) => {
          if (closed) {
            return;
          }
          const station = stationRef.current;
          const mine = station ? queuesForStation(station, queues) : [];
          const responders = (
            await Promise.all(
              mine.map((queue) =>
                listQueueResponders(queue.id).catch(() => [] as Responder[]),
              ),
            )
          ).flat();
          if (closed) {
            return;
          }
          setView((current) =>
            current.kind === "ready"
              ? {
                  ...current,
                  tickets: sortOpen(tickets),
                  andons,
                  queues,
                  channels,
                  responders,
                }
              : current,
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
          ? {
              ...current,
              tickets: applyTicketEvent(
                current.tickets,
                eventName,
                parsed,
                stationId,
              ),
            }
          : current,
      );
    };

    source.addEventListener("ticket.created", onTicket("ticket.created"));
    source.addEventListener("ticket.updated", onTicket("ticket.updated"));
    source.addEventListener("channel.changed", (ev) => {
      opened = true;
      setLink("live");
      stopPoll();
      let parsed: unknown;
      try {
        parsed = JSON.parse(String((ev as MessageEvent).data));
      } catch {
        return;
      }
      if (!isChannel(parsed)) {
        return;
      }
      setView((current) =>
        current.kind === "ready"
          ? { ...current, channels: applyChannel(current.channels, parsed) }
          : current,
      );
    });
    source.addEventListener("andon.changed", (ev) => {
      opened = true;
      setLink("live");
      stopPoll();
      let parsed: unknown;
      try {
        parsed = JSON.parse(String((ev as MessageEvent).data));
      } catch {
        return;
      }
      if (!isAndon(parsed)) {
        return;
      }
      setView((current) =>
        current.kind === "ready"
          ? { ...current, andons: applyAndonEvent(current.andons, parsed) }
          : current,
      );
    });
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
    if (personView) {
      router.push("/kiosk"); // people viewing a station go back to the picker
      return;
    }
    try {
      await logout();
    } catch {
      // The cookie clear is what matters. A network miss still leaves the screen.
    }
    setRaising(null);
    setView({ kind: "unpaired" });
  }

  async function raise(input: { reason: string; note: string; files: File[] }) {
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
              tickets: applyTicketEvent(
                current.tickets,
                "ticket.created",
                ticket,
                current.station.id,
              ),
            }
          : current,
      );
      setRaising(null);
      if (input.files.length > 0) void attach(ticket, input.files);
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

  // Uploads after the call goes out, so a slow photo never delays the request.
  async function attach(ticket: Ticket, files: File[]) {
    let failed = 0;
    for (const f of files) {
      try {
        const updated = await uploadFile(ticket.id, f);
        setView((current) =>
          current.kind === "ready"
            ? {
                ...current,
                tickets: applyTicketEvent(
                  current.tickets,
                  "ticket.updated",
                  updated,
                  current.station.id,
                ),
              }
            : current,
        );
      } catch {
        failed++;
      }
    }
    if (failed > 0)
      setBanner(
        `Request sent, but ${failed} file${failed > 1 ? "s" : ""} didn't upload. Try "Add" on the request.`,
      );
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
              tickets: applyTicketEvent(
                current.tickets,
                "ticket.updated",
                updated,
                current.station.id,
              ),
            }
          : current,
      );
    } catch (err) {
      setBanner(
        floorError(
          err instanceof ApiError ? err : null,
          errorMessage(err, "Could not cancel."),
        ),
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
          <p role="alert" className="alert-bad mt-4 text-2xl font-semibold">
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
          className="kiosk-secondary mt-6"
        >
          Sign out
        </button>
      </Shell>
    );
  }

  if (view.kind === "error") {
    return (
      <Shell title="Station">
        <p role="alert" className="alert-bad text-2xl font-semibold">
          {view.message}
        </p>
        <button
          type="button"
          onClick={() => setReload((n) => n + 1)}
          className="kiosk-primary mt-6"
        >
          Try again
        </button>
      </Shell>
    );
  }

  const callable = queuesForStation(view.station, view.queues);
  const linked = andonsForStation(view.station, view.andons);
  const onDuty = dutyRoster(
    view.responders,
    callable.flatMap((queue) => queue.onlineUserIds),
    view.names,
  );
  const messages = channelsForStation(view.channels, view.station.id);
  const face = clockFace(now);
  const nameById = new Map(
    view.names.map((person) => [person.id, person.name.trim()]),
  );

  return (
    <div className="kiosk-shell">
      <header className="kiosk-header">
        <div className="flex items-center gap-4">
          <BusseLogo href="/kiosk" />
          <div>
            <p className="eyebrow">Station</p>
            <h1 className="text-5xl">{view.station.name}</h1>
          </div>
        </div>
        <div className="flex items-center gap-3">
          <p
            className="text-xl font-semibold text-teal-deep"
            aria-live="polite"
          >
            {link === "live"
              ? "Live"
              : link === "polling"
                ? "Updating every 5s"
                : "Connecting…"}
          </p>
          <ThemeToggle />
          <button
            type="button"
            onClick={() => void leave()}
            className="kiosk-secondary"
          >
            {personView ? "All stations" : "Leave"}
          </button>
        </div>
      </header>

      {banner && !raising ? (
        <p role="alert" className="alert-bad mx-6 mt-4 text-2xl font-semibold">
          {banner}
        </p>
      ) : null}

      <div className="kiosk-board">
        <section className="kiosk-stack" aria-label="Clock and andons">
          <div>
            <p className="kiosk-clock" aria-label="Clock">
              {face.time}
            </p>
            <p className="kiosk-date">{face.date}</p>
          </div>
          {messages.map((channel) => (
            <article key={channel.id}>
              <h2 className="text-3xl">{channel.name}</h2>
              {channel.body.trim() ? (
                <p className="text-2xl font-semibold">{channel.body}</p>
              ) : null}
            </article>
          ))}
          <h2 className="text-3xl">Andons</h2>
          {linked.length === 0 ? (
            <p className="kiosk-quiet">No andon is linked to this station.</p>
          ) : (
            <ul className="kiosk-stack">
              {linked.map((andon) => (
                <li key={andon.id} className="kiosk-andon">
                  <span
                    className="kiosk-lamp"
                    data-state={andon.state}
                    aria-hidden="true"
                  />
                  <span>
                    {andon.name}
                    <span className="mt-1 block text-xl font-semibold text-teal-deep">
                      {andonWord(andon.state)}
                    </span>
                  </span>
                </li>
              ))}
            </ul>
          )}
          <h2 className="text-3xl">Responders</h2>
          {onDuty.length === 0 ? (
            <p className="kiosk-quiet">Nobody is assigned.</p>
          ) : (
            <ul className="kiosk-stack">
              {onDuty.map((person) => (
                <li key={person.id} className="text-2xl font-semibold">
                  {person.name}
                  <span className="mt-1 block text-xl font-medium text-ink-muted">
                    {person.online ? "On duty" : "Off duty"}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </section>

        <div className="kiosk-stack">
          <StatusBar compact />
          {/* Job timers sit above the queues (Jeff) */}
          <TimerPanel stationId={view.station.id} />
          <section className="kiosk-stack" aria-label="Queues">
            <h2 className="text-3xl">Queues</h2>
            {callable.length === 0 ? (
              <p className="text-2xl">This station has no queues.</p>
            ) : (
              callable.map((queue) => {
                const open = openTicketsForQueue(view.tickets, queue.id);
                const blocked = queueBlocked(queue, view.tickets);
                return (
                  <article key={queue.id} className="kiosk-queue-card">
                    <h3>{queue.name}</h3>
                    {open.length === 0 ? (
                      <p className="kiosk-quiet">No open request</p>
                    ) : (
                      <ul className="kiosk-stack">
                        {open.map((ticket) => {
                          const holder = ticket.assigneeId
                            ? nameById.get(ticket.assigneeId)
                            : "";
                          return (
                            <li
                              key={ticket.id}
                              className="kiosk-ticket"
                              data-status={ticket.status}
                            >
                              <div className="flex items-start justify-between gap-4">
                                <div>
                                  <p className="flex flex-wrap items-center gap-3 text-3xl font-bold text-navy">
                                    <span
                                      className="status-pill"
                                      data-status={ticket.status}
                                    >
                                      {statusLabel(ticket.status)}
                                    </span>
                                    <span className="tabular-nums">
                                      {ticketAge(ticket.createdAt, now)}
                                    </span>
                                  </p>
                                  {ticket.reason ? (
                                    <p className="text-2xl">{ticket.reason}</p>
                                  ) : null}
                                  {ticket.note ? (
                                    <p className="text-2xl text-teal-deep">
                                      {ticket.note}
                                    </p>
                                  ) : null}
                                  {holder ? (
                                    <p className="text-2xl">With {holder}</p>
                                  ) : null}
                                  <TicketFiles ticket={ticket} big />
                                  {ticket.level > 0 ? (
                                    <p
                                      className="status-pill mt-2"
                                      data-status="escalated"
                                    >
                                      Escalated
                                    </p>
                                  ) : null}
                                </div>
                                {cancelShown(queue) ? (
                                  <button
                                    type="button"
                                    disabled={busyId === ticket.id}
                                    onClick={() => void cancel(ticket)}
                                    className="kiosk-secondary shrink-0"
                                  >
                                    {busyId === ticket.id
                                      ? "Cancelling…"
                                      : "Cancel"}
                                  </button>
                                ) : null}
                              </div>
                            </li>
                          );
                        })}
                      </ul>
                    )}
                    <button
                      type="button"
                      disabled={blocked}
                      onClick={() => {
                        setBanner(null);
                        setRaising(queue);
                      }}
                      className="kiosk-call"
                    >
                      <span>Request</span>
                      {blocked ? <span className="text-2xl">Open</span> : null}
                    </button>
                  </article>
                );
              })
            )}
          </section>
        </div>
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

function Shell({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="kiosk-shell px-6 py-8">
      <BusseLogo href="/kiosk" />
      <h1 className="mt-6 text-5xl">{title}</h1>
      <div className="mt-6">{children}</div>
    </div>
  );
}

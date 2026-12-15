"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { BusseLogo } from "@/components/busse-logo";
import { ThemeToggle } from "@/components/theme-toggle";
import {
  errorMessage,
  listAndons,
  listLines,
  listQueues,
  listStations,
  listTickets,
  logout,
  me,
  streamUrl,
} from "@/lib/api/client";
import {
  ApiError,
  type Andon,
  type Line,
  type Queue,
  type Station,
  type Ticket,
} from "@/lib/api/types";
import { statusLabel, ticketAge } from "@/lib/kiosk/board";
import {
  applyTvTicket,
  lampWord,
  lineHeading,
  openForStation,
  stationGroups,
  stationLamp,
} from "@/lib/tv/board";
import { plantTimeZone } from "@/lib/settings/settings";

const POLL_MS = 5000;

type View =
  | { kind: "loading" }
  | { kind: "signedOut" }
  | { kind: "kiosk" }
  | { kind: "error"; message: string }
  | {
      kind: "ready";
      stations: Station[];
      queues: Queue[];
      tickets: Ticket[];
      andons: Andon[];
      lines: Line[];
    };

type LinkState = "connecting" | "live" | "polling";

function isTicket(value: unknown): value is Ticket {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  const ticket = value as Record<string, unknown>;
  return (
    typeof ticket.id === "string" &&
    typeof ticket.stationId === "string" &&
    typeof ticket.queueId === "string" &&
    typeof ticket.status === "string" &&
    typeof ticket.createdAt === "string" &&
    typeof ticket.level === "number"
  );
}

function isAndon(value: unknown): value is Andon {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  const andon = value as Record<string, unknown>;
  return (
    typeof andon.id === "string" &&
    typeof andon.state === "string" &&
    Array.isArray(andon.stationIds)
  );
}

function clockFace(now: Date): string {
  return new Intl.DateTimeFormat(undefined, {
    hour: "numeric",
    minute: "2-digit",
    timeZone: plantTimeZone(),
  }).format(now);
}

export function TvScreen() {
  const [view, setView] = useState<View>({ kind: "loading" });
  const [reload, setReload] = useState(0);
  const [link, setLink] = useState<LinkState>("connecting");
  const [now, setNow] = useState(() => new Date());

  useEffect(() => {
    const id = window.setInterval(() => setNow(new Date()), 1000);
    return () => window.clearInterval(id);
  }, []);

  useEffect(() => {
    let cancelled = false;
    setView({ kind: "loading" });
    me()
      .then(async (session) => {
        if (!session.user) {
          if (!cancelled) {
            setView(
              session.stationId ? { kind: "kiosk" } : { kind: "signedOut" },
            );
          }
          return;
        }
        const [stations, queues, tickets, andons, lines] = await Promise.all([
          listStations(),
          listQueues(),
          listTickets({ status: "open" }),
          listAndons(),
          listLines().catch(() => [] as Line[]),
        ]);
        if (!cancelled) {
          setView({ kind: "ready", stations, queues, tickets, andons, lines });
        }
      })
      .catch((err: unknown) => {
        if (cancelled) {
          return;
        }
        if (err instanceof ApiError && err.status === 401) {
          setView({ kind: "signedOut" });
          return;
        }
        setView({
          kind: "error",
          message: errorMessage(err, "Could not load the floor."),
        });
      });
    return () => {
      cancelled = true;
    };
  }, [reload]);

  const ready = view.kind === "ready";

  useEffect(() => {
    if (!ready) {
      return;
    }
    let closed = false;
    let opened = false;
    let poll: number | undefined;
    setLink("connecting");

    const refresh = () => {
      Promise.all([
        listTickets({ status: "open" }),
        listAndons(),
        listStations(),
        listLines().catch(() => [] as Line[]),
      ])
        .then(([tickets, andons, stations, lines]) => {
          if (closed) {
            return;
          }
          setView((current) =>
            current.kind === "ready"
              ? { ...current, tickets, andons, stations, lines }
              : current,
          );
        })
        .catch(() => {
          // Keep the last board.
        });
    };

    const startPoll = () => {
      if (closed || poll !== undefined) {
        return;
      }
      setLink("polling");
      poll = window.setInterval(refresh, POLL_MS);
    };
    const stopPoll = () => {
      if (poll !== undefined) {
        window.clearInterval(poll);
        poll = undefined;
      }
    };

    const source = new EventSource(streamUrl());
    const giveUp = window.setTimeout(() => {
      if (!opened) {
        startPoll();
      }
    }, 3000);

    const onTicket = (ev: Event) => {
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
          ? { ...current, tickets: applyTvTicket(current.tickets, parsed) }
          : current,
      );
    };

    source.addEventListener("ticket.created", onTicket);
    source.addEventListener("ticket.updated", onTicket);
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
      setView((current) => {
        if (current.kind !== "ready") {
          return current;
        }
        const rest = current.andons.filter((andon) => andon.id !== parsed.id);
        const previous = current.andons.find((andon) => andon.id === parsed.id);
        const next = previous ? { ...previous, ...parsed } : parsed;
        return { ...current, andons: [...rest, next] };
      });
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
  }, [ready]);

  async function leave() {
    try {
      await logout();
    } catch {
      // The next load shows the signed-out screen either way.
    }
    setView({ kind: "signedOut" });
  }

  if (view.kind === "loading") {
    return (
      <Shell>
        <h1 className="tv-title">Floor</h1>
        <p className="tv-line">Loading the floor…</p>
      </Shell>
    );
  }

  if (view.kind === "signedOut") {
    return (
      <Shell>
        <h1 className="tv-title">Floor</h1>
        <p className="tv-line">Sign in to show the floor.</p>
        <Link
          href="/login"
          className="kiosk-primary mt-6 inline-flex items-center"
        >
          Sign in
        </Link>
      </Shell>
    );
  }

  if (view.kind === "kiosk") {
    return (
      <Shell>
        <h1 className="tv-title">Floor</h1>
        <p className="tv-line">
          This screen needs a person sign-in. A station tablet only sees itself.
        </p>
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
      <Shell>
        <h1 className="tv-title">Floor</h1>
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

  const queues = new Map(view.queues.map((queue) => [queue.id, queue.name]));
  const groups = stationGroups(view.stations, view.lines);
  const linkWord =
    link === "live" ? "Live" : link === "polling" ? "Updating" : "Connecting";

  return (
    <div className="tv-shell">
      <header className="tv-bar">
        <BusseLogo />
        <h1 className="tv-title">Floor</h1>
        <p className="tv-clock" aria-label="Clock">
          {clockFace(now)}
        </p>
        <p className="tv-live" aria-live="polite">
          {linkWord}
        </p>
        <ThemeToggle />
      </header>
      <main className="tv-grid">
        {groups.map((group) => (
          <section key={group.lineId || "stations"} className="tv-group">
            {lineHeading(group.lineId, view.lines) ? (
              <h2 className="tv-line">
                {lineHeading(group.lineId, view.lines)}
              </h2>
            ) : null}
            <div className="tv-cards">
              {group.stations.map((station) => {
                const lamp = stationLamp(station, view.andons, view.tickets);
                const open = openForStation(view.tickets, station.id);
                return (
                  <article
                    key={station.id}
                    className="tv-station"
                    data-lamp={lamp}
                  >
                    <p className="tv-lamp" data-lamp={lamp}>
                      <i aria-hidden="true" />
                      {lampWord(lamp)}
                    </p>
                    <h2>{station.name}</h2>
                    {open.length === 0 ? (
                      <p className="tv-clear">Clear</p>
                    ) : (
                      open.map((ticket) => (
                        <div key={ticket.id} className="tv-ticket">
                          <p>{queues.get(ticket.queueId) ?? "Queue"}</p>
                          <p>{ticket.reason.trim() || "No reason"}</p>
                          {ticket.status !== "waiting" ? (
                            <p>{statusLabel(ticket.status)}</p>
                          ) : null}
                          {ticket.level >= 2 ? <p>Escalated</p> : null}
                          {ticket.level === 1 ? <p>Overdue</p> : null}
                          <p className="tv-age">
                            {ticketAge(ticket.createdAt, now)}
                          </p>
                        </div>
                      ))
                    )}
                  </article>
                );
              })}
            </div>
          </section>
        ))}
        {view.stations.length === 0 ? (
          <p className="tv-line">No stations yet.</p>
        ) : null}
      </main>
    </div>
  );
}

function Shell({ children }: { children: React.ReactNode }) {
  return (
    <div className="tv-shell">
      <header className="tv-bar">
        <BusseLogo />
        <ThemeToggle />
      </header>
      <main className="tv-empty">{children}</main>
    </div>
  );
}

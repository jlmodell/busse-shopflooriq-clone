"use client";

import Link from "next/link";
import { useEffect, useMemo, useRef, useState } from "react";
import { SiteChrome } from "@/components/site-chrome";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { StatusBar } from "@/components/status/status-bar";
import { TicketFiles } from "@/components/files/ticket-files";
import {
  actOnTicket,
  errorMessage,
  listQueues,
  listStations,
  listTickets,
  listUserNames,
  me,
  setPresence,
  streamUrl,
  type UserName,
} from "@/lib/api/client";
import {
  ApiError,
  type Queue,
  type Station,
  type Ticket,
  type TicketAction,
  type User,
} from "@/lib/api/types";
import {
  ACTION_LABEL,
  actionsFor,
  applyBoardEvent,
  isOnline,
  levelTone,
  needsInput,
  queueIdsFor,
  sortBoard,
  type BoardFilter,
} from "@/lib/board/board";
import { statusLabel, ticketAge } from "@/lib/kiosk/board";

const POLL_MS = 5000;

type Loaded = {
  user: User;
  queues: Queue[];
  stations: Station[];
  users: UserName[];
  tickets: Ticket[];
};

type Pending = {
  ticket: Ticket;
  action: TicketAction;
  input: "result" | "reason" | "queue";
};

const TONE: Record<ReturnType<typeof levelTone>, string> = {
  normal: "border-line bg-card text-ink",
  overdue: "border-lamp-amber bg-check text-ink",
  escalated: "border-bad-line bg-bad text-bad-ink",
};

export function BoardScreen() {
  const [data, setData] = useState<Loaded | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [signedOut, setSignedOut] = useState(false);
  const [filter, setFilter] = useState<BoardFilter>("mine");
  const [testNote, setTestNote] = useState("");
  const myIdRef = useRef("");
  useEffect(() => {
    myIdRef.current = data?.user.id ?? "";
  }, [data?.user.id]);
  const [now, setNow] = useState(() => new Date());
  const [link, setLink] = useState<"connecting" | "live" | "polling">(
    "connecting",
  );
  const [busy, setBusy] = useState<string | null>(null);
  const [pending, setPending] = useState<Pending | null>(null);
  const [text, setText] = useState("");
  const [banner, setBanner] = useState<string | null>(null);

  useEffect(() => {
    const id = window.setInterval(() => setNow(new Date()), 15_000);
    return () => window.clearInterval(id);
  }, []);

  // Initial load.
  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const session = await me();
        if (!session.user) {
          if (!cancelled)
            setError("The board needs a person sign-in, not a station tablet.");
          return;
        }
        const [queues, stations, users, tickets] = await Promise.all([
          listQueues(),
          listStations(),
          listUserNames(),
          listTickets({ status: "open" }),
        ]);
        if (cancelled) return;
        const user = session.user;
        if (user.queueIds.length === 0) setFilter("all");
        setData({ user, queues, stations, users, tickets });
      } catch (err) {
        if (cancelled) return;
        if (err instanceof ApiError && err.status === 401) {
          setSignedOut(true);
          return;
        }
        setError(errorMessage(err, "Could not load the board."));
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  const visible = useMemo(
    () =>
      data
        ? queueIdsFor(filter, data.user.queueIds, data.queues)
        : new Set<string>(),
    [data, filter],
  );

  // Live updates (all queues; filtered on the client so switching tabs is instant).
  const ready = data !== null;
  useEffect(() => {
    if (!ready) return;
    let closed = false;
    let opened = false;
    let poll: number | undefined;
    const refresh = () =>
      listTickets({ status: "open" })
        .then(
          (tickets) => !closed && setData((d) => (d ? { ...d, tickets } : d)),
        )
        .catch(() => undefined);
    const startPoll = () => {
      if (closed) return;
      setLink("polling");
      if (poll === undefined) poll = window.setInterval(refresh, POLL_MS);
    };
    const stopPoll = () => {
      if (poll !== undefined) window.clearInterval(poll);
      poll = undefined;
    };
    const source = new EventSource(streamUrl());
    const onTicket = (ev: Event) => {
      opened = true;
      setLink("live");
      stopPoll();
      let t: Ticket;
      try {
        t = JSON.parse(String((ev as MessageEvent).data)) as Ticket;
      } catch {
        return;
      }
      if (typeof t?.id !== "string") return;
      setData((d) =>
        d
          ? {
              ...d,
              tickets: applyBoardEvent(
                d.tickets,
                t,
                new Set(d.queues.map((q) => q.id)),
              ),
            }
          : d,
      );
    };
    source.addEventListener("ticket.created", onTicket);
    source.addEventListener("ticket.updated", onTicket);
    // admin test (Admin → Test alerts): banner only for the person it's for
    source.addEventListener("notify.test", (ev: Event) => {
      try {
        const n = JSON.parse(String((ev as MessageEvent).data)) as {
          userId: string;
          from: string;
          message: string;
        };
        if (n.userId === myIdRef.current)
          setTestNote(`${n.from}: ${n.message}`);
      } catch {
        /* ignore */
      }
    });
    source.onopen = () => {
      opened = true;
      setLink("live");
      stopPoll();
      void refresh(); // catch anything missed while disconnected
    };
    source.onerror = startPoll;
    const giveUp = window.setTimeout(() => {
      if (!opened) startPoll();
    }, 3000);
    return () => {
      closed = true;
      window.clearTimeout(giveUp);
      source.close();
      stopPoll();
    };
  }, [ready]);

  if (signedOut) {
    return (
      <Frame>
        <p>
          You are signed out.{" "}
          <Link className="underline" href="/login">
            Sign in
          </Link>{" "}
          to see the board.
        </p>
      </Frame>
    );
  }
  if (error) {
    return (
      <Frame>
        <p role="alert" className="text-destructive">
          {error}
        </p>
      </Frame>
    );
  }
  if (!data) {
    return (
      <Frame>
        <p className="text-muted-foreground">Loading board…</p>
      </Frame>
    );
  }

  const queueById = new Map(data.queues.map((q) => [q.id, q]));
  const stationName = (id: string) =>
    data.stations.find((s) => s.id === id)?.name ?? id;
  const userName = (id: string) =>
    id === data.user.id
      ? "you"
      : (data.users.find((u) => u.id === id)?.name ?? "someone");
  // "My queues" also shows anything a ladder has reached me on (escalations)
  const myEmail = data.user.email.toLowerCase();
  const shown = sortBoard(
    data.tickets.filter(
      (t) =>
        visible.has(t.queueId) ||
        (filter === "mine" && (t.reached ?? []).includes(myEmail)),
    ),
  );
  const myQueues = data.user.queueIds
    .map((id) => queueById.get(id))
    .filter((q): q is Queue => !!q);

  async function run(
    ticket: Ticket,
    action: TicketAction,
    extra: { result?: string; reason?: string; toQueueId?: string } = {},
  ) {
    setBusy(ticket.id);
    setBanner(null);
    try {
      const updated = await actOnTicket(ticket.id, { action, ...extra });
      setData((d) =>
        d
          ? {
              ...d,
              tickets: applyBoardEvent(
                d.tickets,
                updated,
                new Set(d.queues.map((q) => q.id)),
              ),
            }
          : d,
      );
      setPending(null);
      setText("");
    } catch (err) {
      setBanner(
        errorMessage(err, `Could not ${ACTION_LABEL[action].toLowerCase()}.`),
      );
    } finally {
      setBusy(null);
    }
  }

  function press(ticket: Ticket, action: TicketAction) {
    const input = needsInput(action, queueById.get(ticket.queueId));
    if (input) {
      setPending({ ticket, action, input });
      setText("");
      return;
    }
    void run(ticket, action);
  }

  async function togglePresence(q: Queue) {
    if (!data) return;
    const online = !isOnline(q, data.user.id);
    try {
      await setPresence(q.id, online);
      setData((d) =>
        d
          ? {
              ...d,
              queues: d.queues.map((x) =>
                x.id === q.id
                  ? {
                      ...x,
                      onlineUserIds: online
                        ? [
                            ...x.onlineUserIds.filter((id) => id !== d.user.id),
                            d.user.id,
                          ]
                        : x.onlineUserIds.filter((id) => id !== d.user.id),
                    }
                  : x,
              ),
            }
          : d,
      );
    } catch (err) {
      setBanner(errorMessage(err, "Could not change availability."));
    }
  }

  return (
    <Frame>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-medium">Responder board</h1>
        <span className="text-xs text-muted-foreground" aria-live="polite">
          {link === "live"
            ? "● Live"
            : link === "polling"
              ? "Refreshing every 5 s"
              : "Connecting…"}
        </span>
      </div>

      {testNote ? (
        <div
          role="status"
          className="flex items-center gap-3 rounded-lg border-2 border-sky-500 bg-sky-50 p-3 text-sky-950 dark:bg-sky-950 dark:text-sky-50"
        >
          <b>Test notification</b>
          <span>{testNote}</span>
          <span className="text-sm opacity-70">
            — if you see this, on-screen alerts work.
          </span>
          <button
            type="button"
            className="ml-auto rounded border px-2 py-1 text-sm"
            onClick={() => setTestNote("")}
          >
            Dismiss
          </button>
        </div>
      ) : null}
      <StatusBar />

      <nav aria-label="Queue filter" className="flex flex-wrap gap-1">
        {myQueues.length > 0 && (
          <FilterChip
            active={filter === "mine"}
            onClick={() => setFilter("mine")}
          >
            My queues
          </FilterChip>
        )}
        <FilterChip active={filter === "all"} onClick={() => setFilter("all")}>
          All
        </FilterChip>
        {data.queues
          .slice()
          .sort((a, b) => a.name.localeCompare(b.name))
          .map((q) => {
            const n = data.tickets.filter((t) => t.queueId === q.id).length;
            return (
              <FilterChip
                key={q.id}
                active={filter === q.id}
                onClick={() => setFilter(q.id)}
              >
                {q.name}
                {n > 0 ? ` (${n})` : ""}
              </FilterChip>
            );
          })}
      </nav>

      {myQueues.length > 0 && (
        <section
          aria-label="My availability"
          className="flex flex-wrap items-center gap-2 text-sm"
        >
          <span className="text-muted-foreground">Available for:</span>
          {myQueues.map((q) => {
            const on = isOnline(q, data.user.id);
            return (
              <Button
                key={q.id}
                size="sm"
                variant={on ? "default" : "outline"}
                onClick={() => void togglePresence(q)}
                aria-pressed={on}
              >
                {on ? "✓ " : ""}
                {q.name}
              </Button>
            );
          })}
        </section>
      )}

      {banner && (
        <p
          role="alert"
          className="rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive"
        >
          {banner}
        </p>
      )}

      {shown.length === 0 ? (
        <p className="py-10 text-center text-muted-foreground">
          No open requests. 🎉
        </p>
      ) : (
        <ul className="flex flex-col gap-2">
          {shown.map((t) => {
            const q = queueById.get(t.queueId);
            const tone = levelTone(t.level);
            const actions = actionsFor(
              t,
              data.user.id,
              q?.cancelAllowed === true,
            );
            const isPending = pending?.ticket.id === t.id;
            return (
              <li
                key={t.id}
                className={`rounded-lg border-2 p-3 ${TONE[tone]}`}
              >
                <div className="flex flex-wrap items-baseline justify-between gap-2">
                  <div className="min-w-0">
                    <p className="text-lg font-semibold">
                      {stationName(t.stationId)}{" "}
                      <span className="font-normal text-muted-foreground">
                        → {q?.name ?? t.queueId}
                      </span>
                    </p>
                    {t.reason && <p className="text-base">{t.reason}</p>}
                    {t.note && (
                      <p className="text-sm text-muted-foreground">{t.note}</p>
                    )}
                    <TicketFiles ticket={t} />
                  </div>
                  <div className="text-right text-sm">
                    <p className="font-mono text-base">
                      {ticketAge(t.createdAt, now)}
                    </p>
                    <p>
                      {statusLabel(t.status)}
                      {t.assigneeId ? ` · ${userName(t.assigneeId)}` : ""}
                    </p>
                    {tone !== "normal" && (
                      <p className="font-semibold">
                        {tone === "escalated" ? "ESCALATED" : "Overdue"}
                      </p>
                    )}
                  </div>
                </div>

                {isPending ? (
                  <form
                    className="mt-3 flex flex-wrap items-center gap-2"
                    onSubmit={(e) => {
                      e.preventDefault();
                      if (!pending || text.trim() === "") return;
                      const extra =
                        pending.input === "result"
                          ? { result: text.trim() }
                          : pending.input === "reason"
                            ? { reason: text.trim() }
                            : { toQueueId: text };
                      void run(t, pending.action, extra);
                    }}
                  >
                    {pending.input === "queue" ? (
                      <select
                        aria-label="Transfer to queue"
                        className="h-8 rounded-lg border border-input bg-background px-2 text-sm"
                        value={text}
                        onChange={(e) => setText(e.target.value)}
                      >
                        <option value="">Transfer to…</option>
                        {data.queues
                          .filter((x) => x.id !== t.queueId)
                          .map((x) => (
                            <option key={x.id} value={x.id}>
                              {x.name}
                            </option>
                          ))}
                      </select>
                    ) : (
                      <Input
                        autoFocus
                        className="max-w-sm"
                        aria-label={
                          pending.input === "result" ? "Result" : "Reason"
                        }
                        placeholder={
                          pending.input === "result"
                            ? "What was done?"
                            : "Why reject?"
                        }
                        list={
                          pending.input === "result" &&
                          (q?.results.length ?? 0) > 0
                            ? `results-${q?.id}`
                            : undefined
                        }
                        value={text}
                        onChange={(e) => setText(e.target.value)}
                      />
                    )}
                    {q && q.results.length > 0 && (
                      <datalist id={`results-${q.id}`}>
                        {q.results.map((r) => (
                          <option key={r} value={r} />
                        ))}
                      </datalist>
                    )}
                    <Button
                      type="submit"
                      size="sm"
                      disabled={busy === t.id || text.trim() === ""}
                    >
                      {ACTION_LABEL[pending.action]}
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      onClick={() => setPending(null)}
                    >
                      Back
                    </Button>
                  </form>
                ) : (
                  actions.length > 0 && (
                    <div className="mt-3 flex flex-wrap gap-2">
                      {actions.map((a) => (
                        <Button
                          key={a}
                          size="lg"
                          variant={
                            a === "accept" || a === "complete" || a === "start"
                              ? "default"
                              : a === "reject" || a === "cancel"
                                ? "destructive"
                                : "outline"
                          }
                          disabled={busy === t.id}
                          onClick={() => press(t, a)}
                        >
                          {ACTION_LABEL[a]}
                        </Button>
                      ))}
                    </div>
                  )
                )}
              </li>
            );
          })}
        </ul>
      )}
    </Frame>
  );
}

function Frame({ children }: { children: React.ReactNode }) {
  return (
    <SiteChrome current="/board">
      <div className="mx-auto flex w-full max-w-5xl flex-col gap-4 px-4 py-6">
        {children}
      </div>
    </SiteChrome>
  );
}

function FilterChip({
  active,
  onClick,
  children,
}: {
  active: boolean;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={active}
      className={
        active
          ? "rounded-md bg-foreground px-2.5 py-1 text-sm text-background"
          : "rounded-md border px-2.5 py-1 text-sm text-muted-foreground hover:bg-muted"
      }
    >
      {children}
    </button>
  );
}

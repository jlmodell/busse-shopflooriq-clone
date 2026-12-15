import type { Queue, Station, Ticket, TicketStatus } from "@/lib/api/types";

/** Statuses the kiosk list shows. Matches `status=open` on GET /tickets. */
export const OPEN_STATUSES: ReadonlySet<TicketStatus> = new Set([
  "waiting",
  "accepted",
  "started",
]);

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

/**
 * How long a ticket has been open, as a short floor label.
 * `now` is injected so tests don't depend on the clock.
 */
export function ticketAge(createdAt: string, now: Date): string {
  const start = Date.parse(createdAt);
  if (Number.isNaN(start)) {
    return "—";
  }
  const elapsed = now.getTime() - start;
  if (elapsed < MINUTE) {
    return "<1m";
  }
  const minutes = Math.floor(elapsed / MINUTE);
  if (minutes < 60) {
    return `${minutes}m`;
  }
  const hours = Math.floor(elapsed / HOUR);
  const remMinutes = minutes - hours * 60;
  if (hours < 24) {
    return remMinutes === 0 ? `${hours}h` : `${hours}h ${remMinutes}m`;
  }
  const days = Math.floor(elapsed / DAY);
  const remHours = hours - days * 24;
  return remHours === 0 ? `${days}d` : `${days}d ${remHours}h`;
}

export function statusLabel(status: TicketStatus): string {
  switch (status) {
    case "waiting":
      return "Waiting";
    case "accepted":
      return "Accepted";
    case "started":
      return "Started";
    case "completed":
      return "Completed";
    case "rejected":
      return "Rejected";
    case "cancelled":
      return "Cancelled";
  }
}

/**
 * Queues this station may call.
 * An empty `queueIds` means every queue, matching CreateTicket.
 * Otherwise the station's order is kept and unknown ids are dropped.
 */
export function queuesForStation(station: Pick<Station, "queueIds">, queues: Queue[]): Queue[] {
  if (station.queueIds.length === 0) {
    return [...queues].sort((a, b) => a.name.localeCompare(b.name));
  }
  const byId = new Map(queues.map((queue) => [queue.id, queue]));
  const allowed: Queue[] = [];
  for (const id of station.queueIds) {
    const queue = byId.get(id);
    if (queue) {
      allowed.push(queue);
    }
  }
  return allowed;
}

/** True when this queue already has an open ticket and a second one is refused. */
export function queueBlocked(
  queue: Pick<Queue, "id" | "multipleAllowed">,
  tickets: Pick<Ticket, "queueId" | "status">[],
): boolean {
  if (queue.multipleAllowed) {
    return false;
  }
  return tickets.some(
    (ticket) => ticket.queueId === queue.id && OPEN_STATUSES.has(ticket.status),
  );
}

export function reasonReady(reasonRequired: boolean, reason: string): boolean {
  if (!reasonRequired) {
    return true;
  }
  return reason.trim() !== "";
}

export function cancelShown(queue: Pick<Queue, "cancelAllowed"> | undefined): boolean {
  return queue?.cancelAllowed === true;
}

export function sortOpen(tickets: Ticket[]): Ticket[] {
  return [...tickets].sort((a, b) => a.createdAt.localeCompare(b.createdAt));
}

/**
 * Fold one SSE ticket event into the open list.
 * Other stations are ignored. A terminal status drops the row.
 */
export function applyTicketEvent(
  tickets: Ticket[],
  event: string,
  ticket: Ticket,
  stationId: string,
): Ticket[] {
  if (event !== "ticket.created" && event !== "ticket.updated") {
    return tickets;
  }
  if (ticket.stationId !== stationId) {
    return tickets;
  }
  const rest = tickets.filter((item) => item.id !== ticket.id);
  if (!OPEN_STATUSES.has(ticket.status)) {
    return rest;
  }
  return sortOpen([...rest, ticket]);
}

/** One SSE frame from the hub: `event: <type>\\ndata: <json>`. Comments are null. */
export function parseSseFrame(frame: string): { event: string; data: string } | null {
  let event = "";
  const data: string[] = [];
  for (const line of frame.split(/\r?\n/)) {
    if (line.startsWith(":")) {
      continue;
    }
    if (line.startsWith("event:")) {
      event = line.slice("event:".length).trim();
    } else if (line.startsWith("data:")) {
      data.push(line.slice("data:".length).trimStart());
    }
  }
  if (event === "" && data.length === 0) {
    return null;
  }
  return { event: event === "" ? "message" : event, data: data.join("\n") };
}

/** Prefix 409 and 422 so a floor tablet shows the status, not only the sentence. */
export function floorError(
  err: { status: number; message: string } | null,
  fallback: string,
): string {
  if (!err || err.message === "") {
    return fallback;
  }
  if (err.status === 409 || err.status === 422) {
    return `${err.status}: ${err.message}`;
  }
  return err.message;
}

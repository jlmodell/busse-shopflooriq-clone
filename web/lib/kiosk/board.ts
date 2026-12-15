import type {
  Andon,
  Channel,
  Queue,
  Responder,
  Station,
  Ticket,
  TicketStatus,
} from "@/lib/api/types";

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
export function queuesForStation(
  station: Pick<Station, "queueIds">,
  queues: Queue[],
): Queue[] {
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

export function cancelShown(
  queue: Pick<Queue, "cancelAllowed"> | undefined,
): boolean {
  return queue?.cancelAllowed === true;
}

export function sortOpen(tickets: Ticket[]): Ticket[] {
  return [...tickets].sort((a, b) => a.createdAt.localeCompare(b.createdAt));
}

/** This station's open tickets for one queue, oldest first. */
export function openTicketsForQueue(
  tickets: Ticket[],
  queueId: string,
): Ticket[] {
  return sortOpen(
    tickets.filter(
      (ticket) =>
        ticket.queueId === queueId && OPEN_STATUSES.has(ticket.status),
    ),
  );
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
export function parseSseFrame(
  frame: string,
): { event: string; data: string } | null {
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

/**
 * Andons tied to this station.
 * A link is `station.andonIds`, `andon.stationIds`, or an andon whose queues
 * overlap the station's own `queueIds`. An empty `queueIds` means the station
 * may call any queue; it does not pull in every queue's andon.
 */
export function andonsForStation(
  station: Pick<Station, "id" | "andonIds" | "queueIds">,
  andons: Andon[],
): Andon[] {
  const queues = new Set(station.queueIds);
  return andons
    .filter(
      (andon) =>
        station.andonIds.includes(andon.id) ||
        andon.stationIds.includes(station.id) ||
        andon.queueIds.some((id) => queues.has(id)),
    )
    .sort((a, b) => a.name.localeCompare(b.name) || a.id.localeCompare(b.id));
}

export function andonWord(state: string): string {
  switch (state) {
    case "green":
      return "Green";
    case "yellow":
      return "Yellow";
    case "red":
      return "Red";
    case "off":
      return "Off";
    default:
      return "Unknown";
  }
}

export type OnDuty = { id: string; name: string; queueNames: string[] };

/**
 * People currently online on these queues.
 * Names come from GET /users. An id with no name stays "On duty" — the names
 * route does not include emails.
 */
export function respondersOnline(
  queues: Pick<Queue, "name" | "onlineUserIds">[],
  names: { id: string; name: string }[],
): OnDuty[] {
  const byId = new Map(names.map((person) => [person.id, person.name.trim()]));
  const acc = new Map<string, OnDuty>();
  for (const queue of queues) {
    for (const id of queue.onlineUserIds) {
      if (id === "") {
        continue;
      }
      const row = acc.get(id) ?? {
        id,
        name: byId.get(id) || "On duty",
        queueNames: [],
      };
      if (!row.queueNames.includes(queue.name)) {
        row.queueNames.push(queue.name);
      }
      acc.set(id, row);
    }
  }
  return [...acc.values()].sort(
    (a, b) => a.name.localeCompare(b.name) || a.id.localeCompare(b.id),
  );
}

export type DutyPerson = { id: string; name: string; online: boolean };

/**
 * Assigned responders, plus anyone online who is not on that list.
 * On duty sorts first. Names with no email come from the responders route.
 */
export function dutyRoster(
  responders: Responder[],
  onlineIds: string[],
  names: { id: string; name: string }[],
): DutyPerson[] {
  const byId = new Map(names.map((person) => [person.id, person.name.trim()]));
  const acc = new Map<string, DutyPerson>();
  for (const person of responders) {
    if (person.id === "") {
      continue;
    }
    acc.set(person.id, {
      id: person.id,
      name: person.name.trim() || byId.get(person.id) || "Responder",
      online: person.online,
    });
  }
  for (const id of onlineIds) {
    if (id === "") {
      continue;
    }
    const row = acc.get(id);
    if (row) {
      row.online = true;
    } else {
      acc.set(id, { id, name: byId.get(id) || "On duty", online: true });
    }
  }
  return [...acc.values()].sort(
    (a, b) =>
      Number(b.online) - Number(a.online) ||
      a.name.localeCompare(b.name) ||
      a.id.localeCompare(b.id),
  );
}

/** Channels whose station list includes this station. */
export function channelsForStation(
  channels: Channel[],
  stationId: string,
): Channel[] {
  return channels
    .filter((channel) => channel.stationIds.includes(stationId))
    .sort((a, b) => a.name.localeCompare(b.name) || a.id.localeCompare(b.id));
}

/** Replace one channel from a `channel.changed` frame. */
export function applyChannel(channels: Channel[], next: Channel): Channel[] {
  const rest = channels.filter((channel) => channel.id !== next.id);
  return [...rest, next].sort(
    (a, b) => a.name.localeCompare(b.name) || a.id.localeCompare(b.id),
  );
}

/** Replace one andon from an `andon.changed` frame. Unknown ids are added. */
export function applyAndonEvent(andons: Andon[], next: Andon): Andon[] {
  const rest = andons.filter((andon) => andon.id !== next.id);
  return [...rest, next].sort(
    (a, b) => a.name.localeCompare(b.name) || a.id.localeCompare(b.id),
  );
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

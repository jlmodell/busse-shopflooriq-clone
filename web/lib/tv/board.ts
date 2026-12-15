import type { Andon, Station, Ticket } from "@/lib/api/types";
import { OPEN_STATUSES } from "@/lib/kiosk/board";

/** Virtual andon on a screen. Clear is green, including a lamp the server calls off. */
export type Lamp = "green" | "yellow" | "red";

const RANK: Record<Lamp, number> = { green: 0, yellow: 1, red: 2 };

export function lampWord(lamp: Lamp): string {
  switch (lamp) {
    case "green":
      return "Green";
    case "yellow":
      return "Yellow";
    case "red":
      return "Red";
  }
}

/** Map a stored andon state onto the virtual lamp. Off and unknown are clear, so green. */
export function lampOf(state: string): Lamp {
  if (state === "red") {
    return "red";
  }
  if (state === "yellow") {
    return "yellow";
  }
  return "green";
}

export function worse(a: Lamp, b: Lamp): Lamp {
  return RANK[a] >= RANK[b] ? a : b;
}

/** Green when nothing here is open, yellow when work is open, red when any ticket is overdue. */
export function ticketsLamp(tickets: Pick<Ticket, "status" | "level">[]): Lamp {
  let lamp: Lamp = "green";
  for (const ticket of tickets) {
    if (!OPEN_STATUSES.has(ticket.status)) {
      continue;
    }
    if (ticket.level >= 1) {
      return "red";
    }
    lamp = "yellow";
  }
  return lamp;
}

/**
 * The color for one station on the TV.
 * Own open tickets count, and so does an andon linked by id. A queue-only
 * andon does not recolor a station that is not on it.
 */
export function stationLamp(
  station: Pick<Station, "id" | "andonIds">,
  andons: Pick<Andon, "id" | "state" | "stationIds">[],
  tickets: Pick<Ticket, "stationId" | "status" | "level">[],
): Lamp {
  const own = ticketsLamp(
    tickets.filter((ticket) => ticket.stationId === station.id),
  );
  return andons.reduce((lamp, andon) => {
    const linked =
      station.andonIds.includes(andon.id) ||
      andon.stationIds.includes(station.id);
    return linked ? worse(lamp, lampOf(andon.state)) : lamp;
  }, own);
}

export type StationGroup = { lineId: string; stations: Station[] };

export type FloorLine = { id: string; name: string; order: number };

/** Heading for a group. A known line uses its name. An unknown id is shown as-is. */
export function lineHeading(lineId: string, lines: FloorLine[]): string {
  const id = lineId.trim();
  if (id === "") {
    return "";
  }
  return lines.find((line) => line.id === id)?.name.trim() || id;
}

/** Stations in line order, then floor order. An empty lineId is one unlabeled group. */
export function stationGroups(
  stations: Station[],
  lines: FloorLine[] = [],
): StationGroup[] {
  const byId = new Map(lines.map((line) => [line.id, line]));
  const rank = (lineId: string): number => {
    const id = lineId.trim();
    if (id === "") {
      return Number.MAX_SAFE_INTEGER;
    }
    const line = byId.get(id);
    return line ? line.order : 1_000_000;
  };
  const sorted = [...stations].sort((a, b) => {
    const left = a.lineId.trim();
    const right = b.lineId.trim();
    const byRank = rank(left) - rank(right);
    if (byRank !== 0) {
      return byRank;
    }
    if (left !== right) {
      const leftName = byId.get(left)?.name ?? left;
      const rightName = byId.get(right)?.name ?? right;
      return leftName.localeCompare(rightName) || left.localeCompare(right);
    }
    return (
      a.order - b.order ||
      a.name.localeCompare(b.name) ||
      a.id.localeCompare(b.id)
    );
  });
  const groups: StationGroup[] = [];
  for (const station of sorted) {
    const lineId = station.lineId.trim();
    const last = groups[groups.length - 1];
    if (!last || last.lineId !== lineId) {
      groups.push({ lineId, stations: [station] });
    } else {
      last.stations.push(station);
    }
  }
  return groups;
}

/** Fold one ticket event into the open list for every station. Closed tickets drop. */
export function applyTvTicket(tickets: Ticket[], ticket: Ticket): Ticket[] {
  const rest = tickets.filter((item) => item.id !== ticket.id);
  if (!OPEN_STATUSES.has(ticket.status)) {
    return rest;
  }
  return [...rest, ticket].sort(
    (a, b) =>
      a.createdAt.localeCompare(b.createdAt) || a.id.localeCompare(b.id),
  );
}

export function openForStation(tickets: Ticket[], stationId: string): Ticket[] {
  return tickets.filter(
    (ticket) =>
      ticket.stationId === stationId && OPEN_STATUSES.has(ticket.status),
  );
}

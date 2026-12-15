import type { Queue, Ticket, TicketAction } from "@/lib/api/types";
import { OPEN_STATUSES } from "@/lib/kiosk/board";

/** "mine" = the signed-in user's queues; "all" = every queue; otherwise one queue id. */
export type BoardFilter = "mine" | "all" | string;

export function queueIdsFor(
  filter: BoardFilter,
  myQueueIds: string[],
  queues: Queue[],
): Set<string> {
  if (filter === "all") {
    return new Set(queues.map((q) => q.id));
  }
  if (filter === "mine") {
    return new Set(myQueueIds);
  }
  return new Set([filter]);
}

/** Overdue first (highest escalation level), then oldest first. */
export function sortBoard(tickets: Ticket[]): Ticket[] {
  return [...tickets].sort(
    (a, b) => b.level - a.level || a.createdAt.localeCompare(b.createdAt),
  );
}

/**
 * Fold one SSE ticket event into the open board list. Tickets in queues not on
 * the board, and tickets that closed, drop out.
 */
export function applyBoardEvent(
  tickets: Ticket[],
  ticket: Ticket,
  visible: Set<string>,
): Ticket[] {
  const rest = tickets.filter((t) => t.id !== ticket.id);
  if (!OPEN_STATUSES.has(ticket.status) || !visible.has(ticket.queueId)) {
    return rest;
  }
  return sortBoard([...rest, ticket]);
}

/**
 * Buttons a responder sees for a ticket. Mirrors server/internal/ticket allowed
 * transitions. `pickup` only when someone else holds it.
 */
export function actionsFor(
  t: Pick<Ticket, "status" | "assigneeId">,
  userId: string,
  cancelAllowed: boolean,
): TicketAction[] {
  const mine = t.assigneeId === userId;
  switch (t.status) {
    case "waiting":
      return [
        "accept",
        "reject",
        "transfer",
        ...(cancelAllowed ? (["cancel"] as const) : []),
      ];
    case "accepted":
      return mine
        ? [
            "start",
            "complete",
            "transfer",
            ...(cancelAllowed ? (["cancel"] as const) : []),
          ]
        : ["pickup", "transfer"];
    case "started":
      return mine ? ["complete", "transfer"] : ["pickup", "transfer"];
    default:
      return [];
  }
}

export const ACTION_LABEL: Record<TicketAction, string> = {
  accept: "Accept",
  start: "Start",
  complete: "Complete",
  reject: "Reject",
  cancel: "Cancel",
  transfer: "Transfer",
  pickup: "Take over",
};

/** Which extra input an action needs before it can be sent. */
export function needsInput(
  action: TicketAction,
  queue: Pick<Queue, "resultRequired"> | undefined,
): "result" | "reason" | "queue" | null {
  if (action === "complete" && queue?.resultRequired) {
    return "result";
  }
  if (action === "reject") {
    return "reason";
  }
  if (action === "transfer") {
    return "queue";
  }
  return null;
}

/** Row tone by escalation level: 0 normal, 1 overdue, 2 escalated. */
export function levelTone(level: number): "normal" | "overdue" | "escalated" {
  if (level >= 2) {
    return "escalated";
  }
  return level === 1 ? "overdue" : "normal";
}

export function isOnline(
  queue: Pick<Queue, "onlineUserIds">,
  userId: string,
): boolean {
  return (queue.onlineUserIds ?? []).includes(userId);
}

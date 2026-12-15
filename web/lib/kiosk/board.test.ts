import { describe, expect, test } from "vitest";
import type { Queue, Ticket } from "@/lib/api/types";
import {
  applyTicketEvent,
  cancelShown,
  floorError,
  parseSseFrame,
  queueBlocked,
  queuesForStation,
  reasonReady,
  sortOpen,
  statusLabel,
  ticketAge,
} from "./board";

function queue(over: Partial<Queue> = {}): Queue {
  return {
    id: "parts",
    name: "Parts",
    notify: {},
    reasons: ["Missing piece"],
    results: [],
    reasonRequired: true,
    resultRequired: false,
    multipleAllowed: false,
    cancelAllowed: true,
    waitingWarnAfter: 300,
    assignedWarnAfter: 300,
    autoEscalateAfter: 600,
    depthThreshold: 0,
    escalation: [],
    onlineUserIds: [],
    createdAt: "2026-12-15T15:00:00Z",
    updatedAt: "2026-12-15T15:00:00Z",
    ...over,
  };
}

function ticket(over: Partial<Ticket> = {}): Ticket {
  return {
    id: "t1",
    queueId: "parts",
    stationId: "st1",
    status: "waiting",
    reason: "Missing piece",
    note: "",
    result: "",
    assigneeId: "",
    createdBy: "st1",
    createdAt: "2026-12-15T15:00:00Z",
    updatedAt: "2026-12-15T15:00:00Z",
    level: 0,
    ...over,
  };
}

describe("ticketAge", () => {
  const now = new Date("2026-12-15T16:05:00Z");

  test.each([
    ["2026-12-15T16:04:30Z", "<1m"],
    ["2026-12-15T16:01:00Z", "4m"],
    ["2026-12-15T15:05:00Z", "1h"],
    ["2026-12-15T15:00:00Z", "1h 5m"],
    ["2026-12-14T16:05:00Z", "1d"],
    ["2026-12-14T14:05:00Z", "1d 2h"],
    ["not-a-time", "—"],
  ])("%s → %s", (createdAt, label) => {
    expect(ticketAge(createdAt, now)).toBe(label);
  });
});

describe("queuesForStation", () => {
  const parts = queue({ id: "parts", name: "Parts" });
  const quality = queue({ id: "quality", name: "Quality" });
  const tooling = queue({ id: "tooling", name: "Tooling" });

  test("an empty queue list means every queue, by name", () => {
    expect(queuesForStation({ queueIds: [] }, [tooling, parts, quality]).map((q) => q.id)).toEqual([
      "parts",
      "quality",
      "tooling",
    ]);
  });

  test("keeps the station order and drops unknown ids", () => {
    expect(
      queuesForStation({ queueIds: ["quality", "missing", "parts"] }, [parts, quality]).map(
        (q) => q.id,
      ),
    ).toEqual(["quality", "parts"]);
  });
});

describe("queueBlocked and reason", () => {
  test("blocks a second call when multipleAllowed is false", () => {
    const parts = queue({ multipleAllowed: false });
    expect(queueBlocked(parts, [ticket()])).toBe(true);
    expect(queueBlocked(parts, [ticket({ status: "completed" })])).toBe(false);
    expect(queueBlocked(queue({ multipleAllowed: true }), [ticket()])).toBe(false);
  });

  test("reasonRequired rejects a blank reason", () => {
    expect(reasonReady(true, "  ")).toBe(false);
    expect(reasonReady(true, "Missing piece")).toBe(true);
    expect(reasonReady(false, "")).toBe(true);
  });

  test("cancel follows the queue flag", () => {
    expect(cancelShown(queue({ cancelAllowed: true }))).toBe(true);
    expect(cancelShown(queue({ cancelAllowed: false }))).toBe(false);
    expect(cancelShown(undefined)).toBe(false);
  });
});

describe("applyTicketEvent", () => {
  test("adds, replaces, and drops terminal tickets for this station", () => {
    const created = ticket({ id: "t2", createdAt: "2026-12-15T15:05:00Z" });
    const added = applyTicketEvent([ticket()], "ticket.created", created, "st1");
    expect(added.map((item) => item.id)).toEqual(["t1", "t2"]);

    const started = applyTicketEvent(added, "ticket.updated", ticket({ status: "started" }), "st1");
    expect(started.find((item) => item.id === "t1")?.status).toBe("started");

    const cancelled = applyTicketEvent(
      started,
      "ticket.updated",
      ticket({ status: "cancelled" }),
      "st1",
    );
    expect(cancelled.map((item) => item.id)).toEqual(["t2"]);
  });

  test("ignores other stations and unknown events", () => {
    const open = [ticket()];
    expect(
      applyTicketEvent(open, "ticket.created", ticket({ id: "other", stationId: "st2" }), "st1"),
    ).toBe(open);
    expect(applyTicketEvent(open, "andon.changed", ticket({ id: "x" }), "st1")).toBe(open);
  });

  test("sorts oldest first", () => {
    const sorted = sortOpen([
      ticket({ id: "new", createdAt: "2026-12-15T15:10:00Z" }),
      ticket({ id: "old", createdAt: "2026-12-15T15:00:00Z" }),
    ]);
    expect(sorted.map((item) => item.id)).toEqual(["old", "new"]);
  });
});

describe("SSE frames and floor errors", () => {
  test("parses a hub frame and ignores comment pings", () => {
    const frame = parseSseFrame(
      'event: ticket.created\ndata: {"id":"t1","stationId":"st1"}\n\n',
    );
    expect(frame).toEqual({
      event: "ticket.created",
      data: '{"id":"t1","stationId":"st1"}',
    });
    expect(parseSseFrame(": ping\n\n")).toBeNull();
    expect(parseSseFrame(": connected\n\n")).toBeNull();
  });

  test("prefixes 409 and 422", () => {
    expect(floorError({ status: 409, message: "an open ticket already exists" }, "nope")).toBe(
      "409: an open ticket already exists",
    );
    expect(floorError({ status: 422, message: "reason required" }, "nope")).toBe(
      "422: reason required",
    );
    expect(floorError({ status: 403, message: "forbidden" }, "nope")).toBe("forbidden");
    expect(floorError(null, "Could not call.")).toBe("Could not call.");
    expect(statusLabel("waiting")).toBe("Waiting");
  });
});

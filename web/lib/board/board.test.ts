import { describe, expect, test } from "vitest";
import type { Queue, Ticket } from "@/lib/api/types";
import {
  actionsFor,
  applyBoardEvent,
  isOnline,
  levelTone,
  needsInput,
  queueIdsFor,
  sortBoard,
} from "./board";

function ticket(over: Partial<Ticket> = {}): Ticket {
  return {
    id: "t1",
    queueId: "parts",
    stationId: "cnv1",
    status: "waiting",
    reason: "",
    note: "",
    result: "",
    assigneeId: "",
    createdBy: "",
    createdAt: "2026-12-15T15:00:00Z",
    updatedAt: "2026-12-15T15:00:00Z",
    level: 0,
    ...over,
  };
}

const queues = [{ id: "parts" }, { id: "qc" }] as Queue[];

describe("queueIdsFor", () => {
  test("mine uses the user's queues", () => {
    expect([...queueIdsFor("mine", ["qc"], queues)]).toEqual(["qc"]);
  });
  test("all uses every queue", () => {
    expect(queueIdsFor("all", [], queues).size).toBe(2);
  });
  test("a queue id selects just that queue", () => {
    expect([...queueIdsFor("parts", [], queues)]).toEqual(["parts"]);
  });
});

describe("sortBoard", () => {
  test("escalated first, then oldest", () => {
    const out = sortBoard([
      ticket({ id: "new", createdAt: "2026-12-15T15:10:00Z" }),
      ticket({ id: "old", createdAt: "2026-12-15T15:00:00Z" }),
      ticket({ id: "hot", createdAt: "2026-12-15T15:20:00Z", level: 2 }),
    ]);
    expect(out.map((t) => t.id)).toEqual(["hot", "old", "new"]);
  });
});

describe("applyBoardEvent", () => {
  const visible = new Set(["parts"]);
  test("adds a new open ticket in a visible queue", () => {
    expect(applyBoardEvent([], ticket(), visible)).toHaveLength(1);
  });
  test("ignores tickets in other queues", () => {
    expect(
      applyBoardEvent([], ticket({ queueId: "qc" }), visible),
    ).toHaveLength(0);
  });
  test("drops a ticket when it closes", () => {
    expect(
      applyBoardEvent([ticket()], ticket({ status: "completed" }), visible),
    ).toHaveLength(0);
  });
  test("drops a ticket transferred to a hidden queue", () => {
    expect(
      applyBoardEvent([ticket()], ticket({ queueId: "qc" }), visible),
    ).toHaveLength(0);
  });
  test("replaces an updated ticket instead of duplicating it", () => {
    const out = applyBoardEvent(
      [ticket()],
      ticket({ status: "accepted", assigneeId: "u1" }),
      visible,
    );
    expect(out).toHaveLength(1);
    expect(out[0]?.status).toBe("accepted");
  });
});

describe("actionsFor", () => {
  test("waiting: accept, reject, transfer, cancel when allowed", () => {
    expect(actionsFor(ticket(), "u1", true)).toEqual([
      "accept",
      "reject",
      "transfer",
      "cancel",
    ]);
    expect(actionsFor(ticket(), "u1", false)).toEqual([
      "accept",
      "reject",
      "transfer",
    ]);
  });
  test("accepted by me: start and complete", () => {
    expect(
      actionsFor(ticket({ status: "accepted", assigneeId: "u1" }), "u1", false),
    ).toEqual(["start", "complete", "transfer"]);
  });
  test("held by someone else: take over", () => {
    expect(
      actionsFor(ticket({ status: "started", assigneeId: "u2" }), "u1", true),
    ).toEqual(["pickup", "transfer"]);
  });
  test("closed: nothing", () => {
    expect(actionsFor(ticket({ status: "completed" }), "u1", true)).toEqual([]);
  });
});

test("needsInput", () => {
  expect(needsInput("complete", { resultRequired: true })).toBe("result");
  expect(needsInput("complete", { resultRequired: false })).toBeNull();
  expect(needsInput("reject", undefined)).toBe("reason");
  expect(needsInput("transfer", undefined)).toBe("queue");
  expect(needsInput("accept", undefined)).toBeNull();
});

test("levelTone and isOnline", () => {
  expect([0, 1, 2, 3].map(levelTone)).toEqual([
    "normal",
    "overdue",
    "escalated",
    "escalated",
  ]);
  expect(isOnline({ onlineUserIds: ["u1"] }, "u1")).toBe(true);
  expect(isOnline({ onlineUserIds: [] }, "u1")).toBe(false);
});

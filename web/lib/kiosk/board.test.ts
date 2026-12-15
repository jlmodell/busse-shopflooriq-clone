import { describe, expect, test } from "vitest";
import type { Andon, Queue, Station, Ticket } from "@/lib/api/types";
import {
  andonWord,
  andonsForStation,
  applyChannel,
  channelsForStation,
  dutyRoster,
  applyAndonEvent,
  applyTicketEvent,
  cancelShown,
  floorError,
  openTicketsForQueue,
  parseSseFrame,
  queueBlocked,
  queuesForStation,
  reasonReady,
  respondersOnline,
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
    calendarId: "",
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
    expect(
      queuesForStation({ queueIds: [] }, [tooling, parts, quality]).map(
        (q) => q.id,
      ),
    ).toEqual(["parts", "quality", "tooling"]);
  });

  test("keeps the station order and drops unknown ids", () => {
    expect(
      queuesForStation({ queueIds: ["quality", "missing", "parts"] }, [
        parts,
        quality,
      ]).map((q) => q.id),
    ).toEqual(["quality", "parts"]);
  });
});

describe("queueBlocked and reason", () => {
  test("blocks a second call when multipleAllowed is false", () => {
    const parts = queue({ multipleAllowed: false });
    expect(queueBlocked(parts, [ticket()])).toBe(true);
    expect(queueBlocked(parts, [ticket({ status: "completed" })])).toBe(false);
    expect(queueBlocked(queue({ multipleAllowed: true }), [ticket()])).toBe(
      false,
    );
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
    const added = applyTicketEvent(
      [ticket()],
      "ticket.created",
      created,
      "st1",
    );
    expect(added.map((item) => item.id)).toEqual(["t1", "t2"]);

    const started = applyTicketEvent(
      added,
      "ticket.updated",
      ticket({ status: "started" }),
      "st1",
    );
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
      applyTicketEvent(
        open,
        "ticket.created",
        ticket({ id: "other", stationId: "st2" }),
        "st1",
      ),
    ).toBe(open);
    expect(
      applyTicketEvent(open, "andon.changed", ticket({ id: "x" }), "st1"),
    ).toBe(open);
  });

  test("open tickets for a queue stay on that card", () => {
    const rows = openTicketsForQueue(
      [
        ticket({ id: "other", queueId: "tooling" }),
        ticket({
          id: "new",
          queueId: "parts",
          createdAt: "2026-12-15T15:10:00Z",
        }),
        ticket({ id: "done", queueId: "parts", status: "completed" }),
        ticket({
          id: "old",
          queueId: "parts",
          createdAt: "2026-12-15T15:00:00Z",
        }),
      ],
      "parts",
    );
    expect(rows.map((item) => item.id)).toEqual(["old", "new"]);
  });

  test("sorts oldest first", () => {
    const sorted = sortOpen([
      ticket({ id: "new", createdAt: "2026-12-15T15:10:00Z" }),
      ticket({ id: "old", createdAt: "2026-12-15T15:00:00Z" }),
    ]);
    expect(sorted.map((item) => item.id)).toEqual(["old", "new"]);
  });
});

function station(over: Partial<Station> = {}): Station {
  return {
    id: "st1",
    name: "Pack",
    lineId: "",
    order: 1,
    queueIds: ["parts"],
    andonIds: [],
    requireConfirm: false,
    createdAt: "2026-12-15T15:00:00Z",
    updatedAt: "2026-12-15T15:00:00Z",
    ...over,
  };
}

function andon(over: Partial<Andon> = {}): Andon {
  return {
    id: "a1",
    name: "Parts light",
    goveeDevice: "",
    goveeModel: "",
    stationIds: [],
    queueIds: ["parts"],
    state: "yellow",
    createdAt: "2026-12-15T15:00:00Z",
    updatedAt: "2026-12-15T15:00:00Z",
    ...over,
  };
}

describe("station connections", () => {
  test("links andons by station id, andon id, or the station's queues", () => {
    const linked = andonsForStation(station({ andonIds: ["direct"] }), [
      andon({ id: "by-queue", name: "Queue light" }),
      andon({
        id: "by-station",
        name: "Station light",
        queueIds: [],
        stationIds: ["st1"],
      }),
      andon({ id: "direct", name: "Direct", queueIds: [], stationIds: [] }),
      andon({
        id: "other",
        name: "Other line",
        queueIds: ["tooling"],
        stationIds: ["st9"],
      }),
    ]);
    expect(linked.map((item) => item.id)).toEqual([
      "direct",
      "by-queue",
      "by-station",
    ]);
  });

  test("an empty queue list does not attach every queue andon", () => {
    const linked = andonsForStation(station({ queueIds: [] }), [
      andon({ id: "parts-light", queueIds: ["parts"] }),
    ]);
    expect(linked).toEqual([]);
  });

  test("names the andon color", () => {
    expect(andonWord("green")).toBe("Green");
    expect(andonWord("yellow")).toBe("Yellow");
    expect(andonWord("red")).toBe("Red");
    expect(andonWord("off")).toBe("Off");
    expect(andonWord("blue")).toBe("Unknown");
  });

  test("lists who is online on the station queues, without emails", () => {
    const people = respondersOnline(
      [
        queue({ name: "Parts", onlineUserIds: ["u1", "u2", ""] }),
        queue({ id: "quality", name: "Quality", onlineUserIds: ["u1"] }),
      ],
      [
        { id: "u2", name: "Bo" },
        { id: "u1", name: "Ada" },
      ],
    );
    expect(people).toEqual([
      { id: "u1", name: "Ada", queueNames: ["Parts", "Quality"] },
      { id: "u2", name: "Bo", queueNames: ["Parts"] },
    ]);
    expect(JSON.stringify(people)).not.toContain("@");
  });

  test("lists assigned people who are off duty, and keeps an online id the list missed", () => {
    expect(
      dutyRoster(
        [
          { id: "u1", name: "Pat", online: true },
          { id: "u2", name: "Quinn", online: false },
        ],
        ["u3"],
        [{ id: "u3", name: "Riley" }],
      ),
    ).toEqual([
      { id: "u1", name: "Pat", online: true },
      { id: "u3", name: "Riley", online: true },
      { id: "u2", name: "Quinn", online: false },
    ]);
  });

  test("shows a channel for this station and replaces it from the stream", () => {
    const first = channelsForStation(
      [
        { id: "c2", name: "Board", body: "Second", stationIds: ["st1"] },
        { id: "c1", name: "Other", body: "Away", stationIds: ["other"] },
      ],
      "st1",
    );
    expect(first.map((channel) => channel.id)).toEqual(["c2"]);
    const next = applyChannel(first, {
      id: "c2",
      name: "Board",
      body: "Updated",
      stationIds: ["st1"],
    });
    expect(next[0]?.body).toBe("Updated");
  });

  test("an online id with no name stays On duty", () => {
    expect(respondersOnline([queue({ onlineUserIds: ["u9"] })], [])).toEqual([
      { id: "u9", name: "On duty", queueNames: ["Parts"] },
    ]);
  });

  test("andon.changed replaces the light and keeps the name order", () => {
    const next = applyAndonEvent(
      [
        andon({ id: "a", name: "A", state: "green" }),
        andon({ id: "b", name: "B" }),
      ],
      andon({ id: "b", name: "B", state: "red" }),
    );
    expect(next.find((item) => item.id === "b")?.state).toBe("red");
    expect(next.map((item) => item.id)).toEqual(["a", "b"]);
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
    expect(
      floorError(
        { status: 409, message: "an open ticket already exists" },
        "nope",
      ),
    ).toBe("409: an open ticket already exists");
    expect(
      floorError({ status: 422, message: "reason required" }, "nope"),
    ).toBe("422: reason required");
    expect(floorError({ status: 403, message: "forbidden" }, "nope")).toBe(
      "forbidden",
    );
    expect(floorError(null, "Could not call.")).toBe("Could not call.");
    expect(statusLabel("waiting")).toBe("Waiting");
  });
});

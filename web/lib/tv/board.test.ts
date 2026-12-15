import { describe, expect, test } from "vitest";
import type { Andon, Station, Ticket } from "@/lib/api/types";
import {
  applyTvTicket,
  lampOf,
  lampWord,
  openForStation,
  lineHeading,
  stationGroups,
  stationLamp,
  ticketsLamp,
} from "./board";

function station(over: Partial<Station> = {}): Station {
  return {
    id: "st1",
    name: "Pack",
    lineId: "",
    order: 1,
    queueIds: [],
    andonIds: [],
    requireConfirm: false,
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

function andon(over: Partial<Andon> = {}): Andon {
  return {
    id: "a1",
    name: "Pack light",
    goveeDevice: "",
    goveeModel: "",
    stationIds: ["st1"],
    queueIds: [],
    state: "green",
    createdAt: "2026-12-15T15:00:00Z",
    updatedAt: "2026-12-15T15:00:00Z",
    ...over,
  };
}

describe("virtual andon color", () => {
  test("clear, off, and unknown are green on the screen", () => {
    expect(lampOf("green")).toBe("green");
    expect(lampOf("off")).toBe("green");
    expect(lampOf("")).toBe("green");
    expect(lampOf("yellow")).toBe("yellow");
    expect(lampOf("red")).toBe("red");
    expect(lampWord("green")).toBe("Green");
  });

  test("a station with no open work is green", () => {
    expect(ticketsLamp([])).toBe("green");
    expect(ticketsLamp([ticket({ status: "completed", level: 2 })])).toBe(
      "green",
    );
  });

  test("open work is yellow until a ticket is overdue, then red", () => {
    expect(ticketsLamp([ticket()])).toBe("yellow");
    expect(ticketsLamp([ticket(), ticket({ id: "t2", level: 1 })])).toBe("red");
  });

  test("a linked andon can raise the station color, a queue-only andon cannot", () => {
    const pack = station({ id: "pack", andonIds: [] });
    expect(
      stationLamp(pack, [andon({ state: "red", stationIds: ["pack"] })], []),
    ).toBe("red");
    expect(
      stationLamp(pack, [andon({ state: "off", stationIds: ["pack"] })], []),
    ).toBe("green");
    expect(
      stationLamp(
        pack,
        [andon({ state: "red", stationIds: [], queueIds: ["parts"] })],
        [],
      ),
    ).toBe("green");
    expect(
      stationLamp(pack, [], [ticket({ stationId: "pack", level: 2 })]),
    ).toBe("red");
  });
});

describe("station groups", () => {
  test("groups by line and keeps floor order inside a line", () => {
    const groups = stationGroups([
      station({ id: "c", name: "C", lineId: "west", order: 2 }),
      station({ id: "a", name: "A", lineId: "", order: 0 }),
      station({ id: "b", name: "B", lineId: "west", order: 1 }),
    ]);
    expect(groups.map((group) => group.lineId)).toEqual(["west", ""]);
    expect(groups[0].stations.map((item) => item.id)).toEqual(["b", "c"]);
    expect(groups[1].stations.map((item) => item.id)).toEqual(["a"]);
  });

  test("uses line order and the line's name for the heading", () => {
    const lines = [
      { id: "l2", name: "Second", order: 2 },
      { id: "l1", name: "First", order: 1 },
    ];
    const groups = stationGroups(
      [
        station({ id: "a", name: "A", lineId: "l2", order: 0 }),
        station({ id: "b", name: "B", lineId: "l1", order: 0 }),
        station({ id: "c", name: "C", lineId: "", order: 0 }),
      ],
      lines,
    );
    expect(groups.map((group) => group.lineId)).toEqual(["l1", "l2", ""]);
    expect(lineHeading("l1", lines)).toBe("First");
    expect(lineHeading("missing", lines)).toBe("missing");
    expect(lineHeading("", lines)).toBe("");
  });
});

describe("live tickets", () => {
  test("adds, replaces, and drops a closed ticket", () => {
    const added = applyTvTicket(
      [],
      ticket({ id: "new", createdAt: "2026-12-15T15:05:00Z" }),
    );
    const both = applyTvTicket(added, ticket());
    expect(both.map((item) => item.id)).toEqual(["t1", "new"]);
    const started = applyTvTicket(both, ticket({ status: "started" }));
    expect(started.find((item) => item.id === "t1")?.status).toBe("started");
    const closed = applyTvTicket(started, ticket({ status: "completed" }));
    expect(openForStation(closed, "st1").map((item) => item.id)).toEqual([
      "new",
    ]);
  });
});

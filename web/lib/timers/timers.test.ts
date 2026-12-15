import { describe, expect, test } from "vitest";
import type { TimerRun } from "@/lib/api/client";
import { applyRun, formatSeconds, previewLot, runningSeconds } from "./timers";

describe("previewLot", () => {
  test("parses ITEM-LOT-QTY[UNIT]", () => {
    expect(previewLot("9589r1-2330614-20cs")).toEqual({
      item: "9589R1",
      lot: "2330614",
      qty: 20,
      unit: "CS",
    });
    expect(previewLot("977-S230101-11CS")?.lot).toBe("S230101");
  });
  test("returns null for other formats", () => {
    expect(previewLot("714CR1-2210060")).toBeNull();
    expect(previewLot("")).toBeNull();
  });
});

test("runningSeconds excludes paused gaps and counts the open segment", () => {
  const run = {
    startedAt: "2026-12-15T14:00:00Z",
    segments: [
      { start: "2026-12-15T14:00:00Z", end: "2026-12-15T14:10:00Z" },
      { start: "2026-12-15T14:40:00Z" },
    ],
  };
  expect(runningSeconds(run, new Date("2026-12-15T14:45:00Z"))).toBe(15 * 60);
});

test("formatSeconds", () => {
  expect(formatSeconds(7)).toBe("0:07");
  expect(formatSeconds(725)).toBe("12:05");
  expect(formatSeconds(11049)).toBe("3:04:09");
});

describe("applyRun", () => {
  const base = {
    id: "r1",
    stationId: "cnv1",
    status: "running",
    startedAt: "2026-12-15T14:00:00Z",
  } as TimerRun;
  test("adds and replaces open runs for this station", () => {
    const one = applyRun([], base, "cnv1");
    expect(one).toHaveLength(1);
    expect(
      applyRun(one, { ...base, status: "paused" }, "cnv1")[0]?.status,
    ).toBe("paused");
  });
  test("drops completed runs and ignores other stations", () => {
    expect(
      applyRun([base], { ...base, status: "completed" }, "cnv1"),
    ).toHaveLength(0);
    expect(applyRun([], { ...base, stationId: "pad1" }, "cnv1")).toHaveLength(
      0,
    );
  });
});

import { describe, expect, test } from "vitest";
import {
  clock,
  dayNumbers,
  formatBreaks,
  lineOptions,
  lines,
  parseBreaks,
  seconds,
  toggleId,
  unlines,
} from "./forms";

describe("admin form fields", () => {
  test("splits lines and drops blanks", () => {
    expect(lines(" Hold \n\nMissing piece\r\n")).toEqual([
      "Hold",
      "Missing piece",
    ]);
    expect(unlines(["Hold", "Missing piece"])).toBe("Hold\nMissing piece");
    expect(unlines(null)).toBe("");
  });

  test("reads durations as whole seconds", () => {
    expect(seconds("")).toBe(0);
    expect(seconds(" 90 ")).toBe(90);
    expect(seconds("1.9")).toBe(1);
    expect(seconds("-5")).toBe(0);
    expect(seconds("nope")).toBe(0);
  });

  test("toggles an id without duplicating it", () => {
    expect(toggleId(["a"], "b")).toEqual(["a", "b"]);
    expect(toggleId(["a", "b"], "a")).toEqual(["b"]);
  });

  test("reads a shift clock and the days it runs", () => {
    expect(clock("06:30")).toBe(true);
    expect(clock("6:30")).toBe(false);
    expect(clock("24:00")).toBe(false);
    expect(dayNumbers(["6", "1", "1", "9", "sun"])).toEqual([1, 6]);
  });

  test("reads a break line whose name has spaces", () => {
    expect(parseBreaks("Lunch 11:45 12:15\nHand break 14:00 14:10")).toEqual({
      ok: true,
      breaks: [
        { name: "Lunch", start: "11:45", end: "12:15" },
        { name: "Hand break", start: "14:00", end: "14:10" },
      ],
    });
    expect(parseBreaks("no times")).toEqual({ ok: false, line: "no times" });
    expect(
      formatBreaks([{ name: "Lunch", start: "11:45", end: "12:15" }]),
    ).toBe("Lunch 11:45 12:15");
  });
});

describe("station line options", () => {
  const all = [
    { id: "sfiq-l-1", name: "Packaging" },
    { id: "sfiq-l-2", name: "Hand Labor" },
  ];

  test("lists line names with their ids as values", () => {
    expect(lineOptions(all, "sfiq-l-2")).toEqual([
      { id: "sfiq-l-1", label: "Packaging" },
      { id: "sfiq-l-2", label: "Hand Labor" },
    ]);
    expect(lineOptions(all, "")).toHaveLength(2);
  });

  test("keeps an unknown saved line id, labelled with the id", () => {
    expect(lineOptions(all, "gone-9")[0]).toEqual({
      id: "gone-9",
      label: "gone-9",
    });
  });
});

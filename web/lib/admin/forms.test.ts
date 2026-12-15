import { describe, expect, test } from "vitest";
import { lines, seconds, toggleId, unlines } from "./forms";

describe("admin form fields", () => {
  test("splits lines and drops blanks", () => {
    expect(lines(" Hold \n\nMissing piece\r\n")).toEqual(["Hold", "Missing piece"]);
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
});

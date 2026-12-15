import { expect, test } from "vitest";
import { formatAge } from "./status";

test("formatAge", () => {
  const now = new Date("2026-12-15T15:00:00Z");
  expect(formatAge("2026-12-15T14:59:30Z", now)).toBe("now");
  expect(formatAge("2026-12-15T14:56:00Z", now)).toBe("4m");
  expect(formatAge("2026-12-15T13:48:00Z", now)).toBe("1h 12m");
  expect(formatAge("garbage", now)).toBe("now");
});

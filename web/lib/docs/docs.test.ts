import { expect, test } from "vitest";
import {
  dueDateIn,
  isOverdue,
  isWaitingOn,
  progress,
  stepLabel,
  who,
  type Doc,
} from "./docs";

const base = {
  steps: [
    {
      label: "Quality",
      approvers: [],
      mode: "any",
      remindMins: 0,
      escalateMins: 0,
      escalateTo: [],
    },
    {
      label: "",
      approvers: [],
      mode: "all",
      remindMins: 0,
      escalateMins: 0,
      escalateTo: [],
    },
  ],
  waiting: ["qa@busseinc.com"],
} as unknown as Doc;

test("progress and labels", () => {
  expect(progress({ ...base, status: "in_review", step: 0 })).toEqual([
    "current",
    "todo",
  ]);
  expect(progress({ ...base, status: "in_review", step: 1 })).toEqual([
    "done",
    "current",
  ]);
  expect(progress({ ...base, status: "rejected", step: 1 })).toEqual([
    "done",
    "stopped",
  ]);
  expect(progress({ ...base, status: "approved", step: 2 })).toEqual([
    "done",
    "done",
  ]);
  expect(stepLabel(base, 0)).toBe("Quality");
  expect(stepLabel(base, 1)).toBe("Step 2");
  expect(who("jsmith@busseinc.com")).toBe("jsmith");
});

test("isWaitingOn", () => {
  expect(
    isWaitingOn({ ...base, status: "in_review", step: 0 }, "QA@busseinc.com"),
  ).toBe(true);
  expect(
    isWaitingOn({ ...base, status: "approved", step: 0 }, "qa@busseinc.com"),
  ).toBe(false);
  expect(
    isWaitingOn({ ...base, status: "in_review", step: 0 }, undefined),
  ).toBe(false);
});

test("isOverdue and dueDateIn", () => {
  const now = new Date("2026-12-16T15:00:00Z");
  expect(
    isOverdue(
      { ...base, status: "in_review", step: 0, dueAt: "2026-12-16T14:00:00Z" },
      now,
    ),
  ).toBe(true);
  expect(
    isOverdue(
      { ...base, status: "approved", step: 0, dueAt: "2026-12-16T14:00:00Z" },
      now,
    ),
  ).toBe(false);
  expect(isOverdue({ ...base, status: "in_review", step: 0 }, now)).toBe(false);
  // Fri + 1 day lands on Sat → Monday
  expect(dueDateIn(1, new Date(2026, 11, 18, 12))).toBe("2026-12-21");
  expect(dueDateIn(2, new Date(2026, 11, 14, 12))).toBe("2026-12-16");
});

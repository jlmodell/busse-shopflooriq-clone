import { expect, test } from "vitest";
import { isWaitingOn, progress, stepLabel, who, type Doc } from "./docs";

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

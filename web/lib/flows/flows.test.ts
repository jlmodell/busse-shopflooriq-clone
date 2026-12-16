import { expect, test } from "vitest";
import {
  blankFlow,
  ladderProblems,
  minutes,
  targetLabel,
  toBody,
} from "./flows";

test("minutes", () => {
  expect(minutes("0m")).toBe(0);
  expect(minutes("15m")).toBe(15);
  expect(minutes("1h30m")).toBe(90);
  expect(minutes("2h")).toBe(120);
  expect(minutes("soon")).toBeNull();
});

test("toBody uses the YAML key names and drops blanks", () => {
  const f = blankFlow();
  f.name = " Parts ";
  f.stations = ["line:MFG", ""];
  f.ladder[0].notify = ["group:Parts"];
  f.ladder.push({
    at: "15m",
    notify: ["manager-of:group:Parts"],
  }); // rung andon is dropped: lights always show the station color
  const b = JSON.parse(toBody(f));
  expect(b).toMatchObject({
    name: "Parts",
    stations: ["line:MFG"],
    allow_cancel: true,
    stop_on: "accept",
    skip_busy: false,
  });
  expect(b.allowCancel).toBeUndefined();
  expect(b.ladder[1]).toEqual({
    at: "15m",
    notify: ["manager-of:group:Parts"],
  }); // rung andon is dropped: lights always show the station color
  expect(b.reasons).toBeUndefined();
});

test("ladderProblems", () => {
  expect(
    ladderProblems([
      { at: "0m", notify: ["group:A"] },
      { at: "10m", notify: ["group:B"] },
    ]),
  ).toEqual([]);
  expect(
    ladderProblems([
      { at: "10m", notify: ["group:A"] },
      { at: "5m", notify: [] },
    ]),
  ).toEqual(["Rung 2 must come after rung 1.", "Rung 2: pick who to notify."]);
  expect(ladderProblems([{ at: "later", notify: ["x"] }])[0]).toMatch(
    /isn't a time/,
  );
});

test("targetLabel", () => {
  const names = new Map([["a@busseinc.com", "Ann"]]);
  expect(targetLabel("group:Maint")).toBe("Maint (group)");
  expect(targetLabel("group:Maint/all")).toBe("Maint (whole group)");
  expect(targetLabel("user:A@busseinc.com", names)).toBe("Ann");
  expect(targetLabel("manager-of:group:Maint")).toBe(
    "Manager of Maint (group)",
  );
  expect(targetLabel("dept:Quality")).toBe("Quality (department)");
});

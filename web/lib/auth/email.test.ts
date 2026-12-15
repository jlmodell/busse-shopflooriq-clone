import { describe, expect, test } from "vitest";
import { isSixDigitCode, normalizeEmail } from "./email";

describe("normalizeEmail", () => {
  test("matches the Go NormalizeEmail cases", () => {
    expect(normalizeEmail("JModell@BusseInc.com")).toEqual({
      ok: true,
      email: "jmodell@busseinc.com",
    });
    expect(normalizeEmail(" a@busseinc.com ")).toEqual({
      ok: true,
      email: "a@busseinc.com",
    });
    expect(normalizeEmail("a@gmail.com")).toMatchObject({
      ok: false,
      code: "domain",
    });
    expect(normalizeEmail("a@notbusseinc.com")).toMatchObject({
      ok: false,
      code: "domain",
    });
    expect(normalizeEmail("a@busseinc.com.evil.io")).toMatchObject({
      ok: false,
      code: "domain",
    });
    expect(normalizeEmail("not-an-email")).toMatchObject({
      ok: false,
      code: "bad_email",
    });
  });

  test("unwraps a display name the way net/mail does", () => {
    expect(normalizeEmail("Jeff Modell <JModell@BusseInc.com>")).toEqual({
      ok: true,
      email: "jmodell@busseinc.com",
    });
  });

  test("rejects a blank address", () => {
    expect(normalizeEmail("   ")).toMatchObject({
      ok: false,
      code: "bad_email",
    });
    expect(normalizeEmail("<>")).toMatchObject({
      ok: false,
      code: "bad_email",
    });
  });
});

describe("isSixDigitCode", () => {
  test("accepts exactly six digits, including leading zeros", () => {
    const cases: [string, boolean][] = [
      ["123456", true],
      ["012345", true],
      [" 123456 ", true],
      ["12345", false],
      ["1234567", false],
      ["12 456", false],
      ["abcdef", false],
      ["", false],
    ];
    for (const [raw, want] of cases) {
      expect(isSixDigitCode(raw), raw).toBe(want);
    }
  });
});

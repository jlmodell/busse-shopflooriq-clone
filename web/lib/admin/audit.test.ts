import { describe, expect, test } from "vitest";
import { auditWhat, auditWho } from "./audit";

describe("audit history lines", () => {
  test("uses the email, then the id", () => {
    expect(
      auditWho({ actorEmail: " smoke.test@busseinc.com ", actorId: "u1" }),
    ).toBe("smoke.test@busseinc.com");
    expect(auditWho({ actorEmail: "", actorId: "u1" })).toBe("u1");
    expect(auditWho({})).toBe("Unknown");
  });

  test("names the action and the fields that changed", () => {
    expect(auditWhat({ action: "create", changed: ["name"] })).toBe("Created");
    expect(auditWhat({ action: "delete", changed: [] })).toBe("Deleted");
    expect(auditWhat({ action: "update", changed: ["name", "order"] })).toBe(
      "Updated: name, order",
    );
    expect(auditWhat({ action: "update", changed: [] })).toBe("Updated");
  });
});

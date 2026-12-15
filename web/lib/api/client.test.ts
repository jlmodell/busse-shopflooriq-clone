import { afterEach, describe, expect, test, vi } from "vitest";
import {
  actOnTicket,
  adminDelete,
  adminPath,
  adminSave,
  createTicket,
  listTickets,
  me,
  redeemKiosk,
  requestCode,
  SESSION_COOKIE,
  streamUrl,
  verifyCode,
} from "./client";
import { ApiError, isUser } from "./types";

const user = {
  id: "u1",
  email: "a@busseinc.com",
  name: "Ada",
  roles: ["responder"],
  active: true,
  queueIds: ["parts"],
};

function jsonResponse(status: number, body?: unknown): Response {
  if (body === undefined) {
    return new Response("", { status });
  }
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function installFetch(handler: (url: string, init?: RequestInit) => Response): {
  calls: { url: string; init?: RequestInit }[];
} {
  const calls: { url: string; init?: RequestInit }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string, init?: RequestInit) => {
      calls.push({ url, init });
      return Promise.resolve(handler(url, init));
    }),
  );
  return { calls };
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("auth client", () => {
  test("session cookie name is sfiq_session", () => {
    expect(SESSION_COOKIE).toBe("sfiq_session");
  });

  test("requestCode posts the email and accepts only 202", async () => {
    const { calls } = installFetch(() => jsonResponse(202));
    await requestCode("a@busseinc.com");
    expect(calls).toHaveLength(1);
    expect(calls[0]?.url).toBe("/api/v1/auth/code");
    expect(calls[0]?.init?.method).toBe("POST");
    expect(calls[0]?.init?.credentials).toBe("include");
    expect(calls[0]?.init?.body).toBe(
      JSON.stringify({ email: "a@busseinc.com" }),
    );
  });

  test("requestCode rejects a 200 so a non-202 cannot look like success", async () => {
    installFetch(() => jsonResponse(200, { ok: true }));
    await expect(requestCode("a@busseinc.com")).rejects.toMatchObject({
      status: 200,
      code: "http_error",
    });
  });

  test("verifyCode returns the user and surfaces {error, message}", async () => {
    installFetch(() => jsonResponse(200, user));
    await expect(verifyCode("a@busseinc.com", "012345")).resolves.toEqual(user);

    installFetch(() =>
      jsonResponse(401, { error: "mismatch", message: "code does not match" }),
    );
    await expect(verifyCode("a@busseinc.com", "000000")).rejects.toEqual(
      expect.objectContaining({
        name: "ApiError",
        status: 401,
        code: "mismatch",
        message: "code does not match",
      }),
    );
  });

  test("verifyCode rejects Go default field names", async () => {
    installFetch(() =>
      jsonResponse(200, {
        ID: "u1",
        Email: "a@busseinc.com",
        Name: "Ada",
        Roles: ["responder"],
        Active: true,
        QueueIds: [],
      }),
    );
    await expect(verifyCode("a@busseinc.com", "012345")).rejects.toBeInstanceOf(
      ApiError,
    );
    expect(isUser({ ID: "u1" })).toBe(false);
  });

  test("me reads the user wrapper and sends the cookie via credentials", async () => {
    const { calls } = installFetch(() => jsonResponse(200, { user }));
    await expect(me()).resolves.toEqual({ user });
    expect(calls[0]?.url).toBe("/api/v1/me");
    expect(calls[0]?.init?.credentials).toBe("include");
  });

  test("me accepts a kiosk session", async () => {
    installFetch(() => jsonResponse(200, { stationId: "cnv1" }));
    await expect(me()).resolves.toEqual({ stationId: "cnv1" });
  });

  test("a non-JSON error still becomes ApiError", async () => {
    installFetch(() => new Response("nope", { status: 502 }));
    await expect(me()).rejects.toMatchObject({
      status: 502,
      code: "http_error",
      message: "nope",
    });
  });
});

describe("ticket client", () => {
  test("actOnTicket sends camelCase command JSON", async () => {
    const ticket = {
      id: "t1",
      queueId: "qc",
      stationId: "cnv1",
      status: "waiting",
      reason: "",
      note: "",
      result: "",
      assigneeId: "",
      createdAt: "2026-12-15T15:00:00Z",
      updatedAt: "2026-12-15T15:00:00Z",
      level: 0,
    };
    const { calls } = installFetch(() => jsonResponse(200, ticket));
    await actOnTicket("t/1", { action: "transfer", toQueueId: "qc" });
    expect(calls[0]?.url).toBe("/api/v1/tickets/t%2F1/actions");
    expect(JSON.parse(String(calls[0]?.init?.body))).toEqual({
      action: "transfer",
      toQueueId: "qc",
    });
  });

  test("createTicket accepts only 201", async () => {
    const ticket = {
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
    };
    const { calls } = installFetch(() => jsonResponse(201, ticket));
    await expect(
      createTicket({
        stationId: "st1",
        queueId: "parts",
        reason: "Missing piece",
      }),
    ).resolves.toEqual(ticket);
    expect(calls[0]?.url).toBe("/api/v1/tickets");
    expect(JSON.parse(String(calls[0]?.init?.body))).toEqual({
      stationId: "st1",
      queueId: "parts",
      reason: "Missing piece",
    });

    installFetch(() => jsonResponse(200, ticket));
    await expect(
      createTicket({ stationId: "st1", queueId: "parts" }),
    ).rejects.toMatchObject({ status: 200, code: "http_error" });
  });

  test("redeemKiosk posts the code and requires a stationId", async () => {
    const { calls } = installFetch(() =>
      jsonResponse(200, { stationId: "st1" }),
    );
    await expect(redeemKiosk("AB12CD34")).resolves.toEqual({
      stationId: "st1",
    });
    expect(calls[0]?.url).toBe("/api/v1/auth/kiosk");
    expect(JSON.parse(String(calls[0]?.init?.body))).toEqual({
      code: "AB12CD34",
    });

    installFetch(() => jsonResponse(200, {}));
    await expect(redeemKiosk("AB12CD34")).rejects.toMatchObject({
      code: "bad_response",
    });
  });

  test("listTickets puts open on the query string", async () => {
    const { calls } = installFetch(() => jsonResponse(200, []));
    await listTickets({ queue: "parts", status: "open" });
    expect(calls[0]?.url).toBe("/api/v1/tickets?queue=parts&status=open");
  });

  test("admin save posts a new record and puts an existing one", async () => {
    const created = installFetch(() => jsonResponse(201, { id: "new" }));
    await adminSave("queues", "", { name: "Parts" });
    expect(created.calls[0]?.url).toBe("/api/v1/admin/queues");
    expect(created.calls[0]?.init?.method).toBe("POST");

    const updated = installFetch(() => jsonResponse(200, { id: "q/1" }));
    await adminSave("queues", "q/1", { id: "q/1", name: "Parts" });
    expect(updated.calls[0]?.url).toBe("/api/v1/admin/queues/q%2F1");
    expect(updated.calls[0]?.init?.method).toBe("PUT");

    const removed = installFetch(() => new Response(null, { status: 204 }));
    await adminDelete("stations", "st 1");
    expect(removed.calls[0]?.url).toBe("/api/v1/admin/stations/st%201");
    expect(removed.calls[0]?.init?.method).toBe("DELETE");
  });

  test("stream and admin paths stay on /api/v1", () => {
    expect(streamUrl({ station: "cnv1", queue: "parts" })).toBe(
      "/api/v1/stream?station=cnv1&queue=parts",
    );
    expect(adminPath("queues", "q/1")).toBe("/api/v1/admin/queues/q%2F1");
  });
});

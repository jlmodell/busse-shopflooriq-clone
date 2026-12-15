import type { Page, Route } from "@playwright/test";

/** Fixture address. The sign-in form only accepts this domain. Not a mailbox. */
export const FIXTURE_EMAIL = "smoke.test@busseinc.com";

const stamp = "2026-12-15T15:00:00.000Z";

const person = {
  id: "u-smoke",
  email: FIXTURE_EMAIL,
  name: "Smoke",
  roles: ["responder"],
  active: true,
  queueIds: ["q-parts"],
};

const admin = { ...person, id: "u-admin", roles: ["admin"] };

const stations = [
  {
    id: "st-pack",
    name: "Pack line",
    lineId: "ln-west",
    order: 1,
    queueIds: ["q-parts"],
    andonIds: ["a-parts"],
    requireConfirm: false,
    createdAt: stamp,
    updatedAt: stamp,
  },
];

const queues = [
  {
    id: "q-parts",
    name: "Parts",
    notify: { "0": [], "1": [], "2": [] },
    reasons: ["Hold", "Missing piece"],
    results: ["Fixed"],
    reasonRequired: false,
    resultRequired: false,
    multipleAllowed: true,
    cancelAllowed: true,
    waitingWarnAfter: 300,
    assignedWarnAfter: 300,
    autoEscalateAfter: 600,
    depthThreshold: 0,
    escalation: [],
    onlineUserIds: ["u-smoke"],
    calendarId: "cal-hand",
    createdAt: stamp,
    updatedAt: stamp,
  },
];

const andons = [
  {
    id: "a-parts",
    name: "Parts light",
    goveeDevice: "",
    goveeModel: "",
    stationIds: ["st-pack"],
    queueIds: ["q-parts"],
    state: "yellow",
    createdAt: stamp,
    updatedAt: stamp,
  },
];

const lines = [
  {
    id: "ln-west",
    name: "West floor",
    stationIds: ["st-pack"],
    order: 1,
    createdAt: stamp,
    updatedAt: stamp,
  },
];

const channels = [
  {
    id: "ch-board",
    name: "Board",
    body: "Check the lot card.",
    stationIds: ["st-pack"],
  },
];

const responders = [
  { id: "u-smoke", name: "Smoke", online: true },
  { id: "u-night", name: "Night", online: false },
];

const shifts = [
  {
    id: "sh-first",
    name: "First",
    days: [1, 2, 3, 4, 5, 6],
    start: "06:30",
    minutes: 570,
    createdAt: stamp,
    updatedAt: stamp,
  },
];

const calendars = [
  {
    id: "cal-hand",
    name: "Hand Labor Breaks",
    days: [1, 2, 3, 4, 5, 6],
    breaks: [{ name: "Lunch", start: "11:45", end: "12:15" }],
    createdAt: stamp,
    updatedAt: stamp,
  },
];

const tickets = [
  {
    id: "t-pack",
    queueId: "q-parts",
    stationId: "st-pack",
    status: "waiting",
    reason: "Missing piece",
    note: "",
    result: "",
    assigneeId: "",
    createdBy: "st-pack",
    createdAt: stamp,
    updatedAt: stamp,
    level: 0,
  },
];

export type SessionMode = "out" | "person" | "admin" | "kiosk";

async function send(route: Route, status: number, body?: unknown): Promise<void> {
  if (body === undefined) {
    await route.fulfill({ status });
    return;
  }
  await route.fulfill({
    status,
    contentType: "application/json",
    body: JSON.stringify(body),
  });
}

/**
 * Answer every /api/v1 call from the page. Nothing here is a real person,
 * a real station, or a call to the Go server.
 */
export async function installApi(page: Page, start: SessionMode): Promise<void> {
  let mode = start;
  await page.route("**/api/v1/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    const method = request.method();

    if (method === "POST" && path === "/api/v1/auth/code") {
      await send(route, 202, {});
      return;
    }
    if (method === "POST" && path === "/api/v1/auth/verify") {
      mode = "person";
      await send(route, 200, person);
      return;
    }
    if (method === "POST" && path === "/api/v1/auth/logout") {
      mode = "out";
      await send(route, 204);
      return;
    }
    if (method === "GET" && path === "/api/v1/me") {
      if (mode === "out") {
        await send(route, 401, { error: "unauthorized", message: "Sign in." });
        return;
      }
      if (mode === "kiosk") {
        await send(route, 200, { stationId: "st-pack" });
        return;
      }
      await send(route, 200, { user: mode === "admin" ? admin : person });
      return;
    }
    if (method === "GET" && path === "/api/v1/stations") {
      await send(route, 200, stations);
      return;
    }
    if (method === "GET" && path === "/api/v1/queues") {
      await send(route, 200, queues);
      return;
    }
    if (method === "GET" && path === "/api/v1/andons") {
      await send(route, 200, andons);
      return;
    }
    if (method === "GET" && path === "/api/v1/tickets") {
      await send(route, 200, tickets);
      return;
    }
    if (method === "GET" && path === "/api/v1/lines") {
      await send(route, 200, lines);
      return;
    }
    if (method === "GET" && path === "/api/v1/channels") {
      await send(route, 200, channels);
      return;
    }
    if (method === "GET" && /^\/api\/v1\/queues\/[^/]+\/responders$/.test(path)) {
      await send(route, 200, responders);
      return;
    }
    if (method === "GET" && path === "/api/v1/shifts") {
      await send(route, 200, shifts);
      return;
    }
    if (method === "GET" && path === "/api/v1/calendars") {
      await send(route, 200, calendars);
      return;
    }
    if (method === "GET" && path === "/api/v1/users") {
      await send(route, 200, [{ id: person.id, name: person.name }]);
      return;
    }
    if (method === "GET" && path === "/api/v1/admin/users") {
      await send(route, 200, [admin]);
      return;
    }
    if (method === "GET" && path === "/api/v1/admin/lines") {
      await send(route, 200, lines);
      return;
    }
    if (method === "GET" && path === "/api/v1/admin/channels") {
      await send(route, 200, channels);
      return;
    }
    if (method === "GET" && path === "/api/v1/admin/audit") {
      const auditUrl = new URL(request.url());
      const collection = auditUrl.searchParams.get("collection");
      const id = auditUrl.searchParams.get("id");
      if (collection === "lines" && id === "ln-west") {
        await send(route, 200, [
          {
            id: "aud-1",
            actorId: "u-admin",
            actorEmail: "smoke.test@busseinc.com",
            collection: "lines",
            docId: "ln-west",
            action: "update",
            changed: ["name"],
            at: stamp,
          },
        ]);
        return;
      }
      await send(route, 200, []);
      return;
    }
    if (method === "GET" && path === "/api/v1/stream") {
      await route.fulfill({
        status: 200,
        contentType: "text/event-stream",
        body: ": connected\n\n",
      });
      return;
    }
    await send(route, 404, { error: "not_found", message: `${method} ${path}` });
  });
}

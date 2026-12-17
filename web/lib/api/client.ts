import {
  ApiError,
  isApiErrorBody,
  isUser,
  type AdminResource,
  type Andon,
  type AuditEntry,
  type BreakCalendar,
  type Channel,
  type CreateTicketBody,
  type Line,
  type Me,
  type Queue,
  type Responder,
  type Shift,
  type Station,
  type Ticket,
  type TicketCommand,
  type TicketListQuery,
  type User,
} from "./types";

/** Relative to the Next origin. `next.config.mjs` rewrites this to the Go server. */
export const API_BASE = "/api/v1";

/**
 * httpOnly session cookie. Requests send it with `credentials: "include"`.
 * Page script cannot read the value.
 */
export const SESSION_COOKIE = "sfiq_session";

export { ApiError } from "./types";

type Expectation = number | "2xx";

async function request<T>(
  path: string,
  options: {
    method?: string;
    body?: unknown;
    expect: Expectation;
  },
): Promise<T> {
  const method =
    options.method ?? (options.body === undefined ? "GET" : "POST");
  const headers = new Headers();
  let body: string | undefined;
  if (options.body !== undefined) {
    headers.set("Content-Type", "application/json");
    body = JSON.stringify(options.body);
  }

  let response: Response;
  try {
    response = await fetch(`${API_BASE}${path}`, {
      method,
      headers,
      body,
      credentials: "include",
    });
  } catch (err) {
    const message = err instanceof Error ? err.message : "Network error";
    throw new ApiError(0, "network", message);
  }

  const parsed = await readBody(response);
  if (!statusOk(response.status, options.expect)) {
    if (isApiErrorBody(parsed)) {
      throw new ApiError(response.status, parsed.error, parsed.message);
    }
    const message =
      typeof parsed === "string" && parsed !== ""
        ? parsed
        : response.statusText || "Request failed";
    throw new ApiError(response.status, "http_error", message);
  }
  return parsed as T;
}

function statusOk(status: number, expect: Expectation): boolean {
  if (expect === "2xx") {
    return status >= 200 && status < 300;
  }
  return status === expect;
}

async function readBody(response: Response): Promise<unknown> {
  const text = await response.text();
  if (text === "") {
    return undefined;
  }
  try {
    return JSON.parse(text) as unknown;
  } catch {
    return text;
  }
}

function badResponse(message: string): ApiError {
  return new ApiError(200, "bad_response", message);
}

function assertUser(value: unknown): User {
  if (!isUser(value)) {
    throw badResponse("Sign-in response was not a user.");
  }
  return value;
}

function assertMe(value: unknown): Me {
  if (typeof value !== "object" || value === null) {
    throw badResponse("Session response was empty.");
  }
  const body = value as Record<string, unknown>;
  const me: Me = {};
  if (body.user !== undefined) {
    me.user = assertUser(body.user);
  }
  if (body.stationId !== undefined) {
    if (typeof body.stationId !== "string" || body.stationId === "") {
      throw badResponse("Session stationId was not a string.");
    }
    me.stationId = body.stationId;
  }
  if (me.user === undefined && me.stationId === undefined) {
    throw badResponse("Session response had neither user nor stationId.");
  }
  return me;
}

function assertList<T>(value: unknown, what: string): T[] {
  if (!Array.isArray(value)) {
    throw badResponse(`${what} response was not a list.`);
  }
  return value as T[];
}

function queryString(query: Record<string, string | undefined>): string {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value) {
      params.set(key, value);
    }
  }
  const text = params.toString();
  return text === "" ? "" : `?${text}`;
}

export function errorMessage(err: unknown, fallback: string): string {
  return err instanceof ApiError && err.message !== "" ? err.message : fallback;
}

/** POST /auth/code — only 202 counts. The body is ignored. */
export async function requestCode(email: string): Promise<void> {
  await request<unknown>("/auth/code", {
    method: "POST",
    body: { email },
    expect: 202,
  });
}

/** POST /auth/verify — 200 and a user. The response sets `sfiq_session`. */
export async function verifyCode(email: string, code: string): Promise<User> {
  const body = await request<unknown>("/auth/verify", {
    method: "POST",
    body: { email, code },
    expect: 200,
  });
  return assertUser(body);
}

export async function logout(): Promise<void> {
  await request<unknown>("/auth/logout", { method: "POST", expect: "2xx" });
}

export async function me(): Promise<Me> {
  const body = await request<unknown>("/me", { expect: 200 });
  return assertMe(body);
}

export async function listQueues(): Promise<Queue[]> {
  return assertList(
    await request<unknown>("/queues", { expect: "2xx" }),
    "Queue",
  );
}

export async function listStations(): Promise<Station[]> {
  return assertList(
    await request<unknown>("/stations", { expect: "2xx" }),
    "Station",
  );
}

export async function listAndons(): Promise<Andon[]> {
  return assertList(
    await request<unknown>("/andons", { expect: "2xx" }),
    "Andon",
  );
}

/** GET /shifts — plant shifts. Any signed-in person. */
export async function listShifts(): Promise<Shift[]> {
  return assertList(
    await request<unknown>("/shifts", { expect: "2xx" }),
    "Shift",
  );
}

/** GET /calendars — break calendars. Any signed-in person. */
export async function listCalendars(): Promise<BreakCalendar[]> {
  return assertList(
    await request<unknown>("/calendars", { expect: "2xx" }),
    "Calendar",
  );
}

/** GET /lines — named groups for the TV. Any signed-in person or kiosk. */
export async function listLines(): Promise<Line[]> {
  return assertList(
    await request<unknown>("/lines", { expect: "2xx" }),
    "Line",
  );
}

/** GET /channels?station= — instruction text. A kiosk is forced to its own station. */
export async function listChannels(station?: string): Promise<Channel[]> {
  const query = station ? `?station=${encodeURIComponent(station)}` : "";
  return assertList(
    await request<unknown>(`/channels${query}`, { expect: "2xx" }),
    "Channel",
  );
}

/** GET /queues/:id/responders — assigned people and who is on duty. No email. */
export async function listQueueResponders(
  queueId: string,
): Promise<Responder[]> {
  return assertList(
    await request<unknown>(
      `/queues/${encodeURIComponent(queueId)}/responders`,
      { expect: "2xx" },
    ),
    "Responder",
  );
}

/** POST /auth/kiosk — redeems a one-time pairing code and sets `sfiq_session`. */
export async function redeemKiosk(
  code: string,
): Promise<{ stationId: string }> {
  const body = await request<unknown>("/auth/kiosk", {
    method: "POST",
    body: { code },
    expect: 200,
  });
  if (
    typeof body !== "object" ||
    body === null ||
    typeof (body as { stationId?: unknown }).stationId !== "string" ||
    (body as { stationId: string }).stationId === ""
  ) {
    throw new ApiError(
      200,
      "bad_response",
      "Pairing response had no stationId.",
    );
  }
  return { stationId: (body as { stationId: string }).stationId };
}

/** POST /tickets — 201 and the new ticket. 409 duplicate, 422 reason_required. */
export async function createTicket(body: CreateTicketBody): Promise<Ticket> {
  return request<Ticket>("/tickets", { method: "POST", body, expect: 201 });
}

export async function listTickets(
  query: TicketListQuery = {},
): Promise<Ticket[]> {
  const path = `/tickets${queryString({
    queue: query.queue,
    station: query.station,
    status: query.status,
  })}`;
  return assertList(await request<unknown>(path, { expect: "2xx" }), "Ticket");
}

/** POST /tickets/:id/actions — 200 ticket, 409 invalid transition, 422 missing fields. */
export function actOnTicket(
  id: string,
  command: TicketCommand,
): Promise<Ticket> {
  return request<Ticket>(`/tickets/${encodeURIComponent(id)}/actions`, {
    method: "POST",
    body: command,
    expect: 200,
  });
}

export function setPresence(queueId: string, online: boolean): Promise<void> {
  return request<void>(`/queues/${encodeURIComponent(queueId)}/presence`, {
    method: "POST",
    body: { online },
    expect: "2xx",
  });
}

export function testAndon(id: string): Promise<void> {
  return request<void>(`/andons/${encodeURIComponent(id)}/test`, {
    method: "POST",
    expect: "2xx",
  });
}

/** Same-origin SSE URL. EventSource sends the session cookie by itself. */
export function streamUrl(
  filter: { station?: string; queue?: string } = {},
): string {
  return `${API_BASE}/stream${queryString({
    station: filter.station,
    queue: filter.queue,
  })}`;
}

/**
 * Admin collection path. The server implements GET/POST on the collection and
 * GET/PUT/DELETE on `/:id` for users, queues, stations, andons, lines, channels, shifts, and calendars.
 */
export function adminPath(resource: AdminResource, id?: string): string {
  const base = `${API_BASE}/admin/${resource}`;
  return id ? `${base}/${encodeURIComponent(id)}` : base;
}

export type AdminRecord = AdminResource;

export async function adminList<T>(resource: AdminRecord): Promise<T[]> {
  return assertList(
    await request<unknown>(`/admin/${resource}`, { expect: "2xx" }),
    resource,
  );
}

/** POST a new document (201) or PUT the full document (200). The server sets id and updatedAt. */
export function adminSave<T>(
  resource: AdminRecord,
  id: string,
  body: unknown,
): Promise<T> {
  if (id === "") {
    return request<T>(`/admin/${resource}`, {
      method: "POST",
      body,
      expect: 201,
    });
  }
  return request<T>(`/admin/${resource}/${encodeURIComponent(id)}`, {
    method: "PUT",
    body,
    expect: 200,
  });
}

export async function adminDelete(
  resource: AdminRecord,
  id: string,
): Promise<void> {
  await request<unknown>(`/admin/${resource}/${encodeURIComponent(id)}`, {
    method: "DELETE",
    expect: "2xx",
  });
}

/** GET /admin/audit?collection=&id= — newest first. Admin only. */
export async function listAudit(
  collection: string,
  id: string,
): Promise<AuditEntry[]> {
  const query = new URLSearchParams({ collection, id });
  return assertList(
    await request<unknown>(`/admin/audit?${query.toString()}`, {
      expect: "2xx",
    }),
    "Audit",
  );
}

export type UserName = { id: string; name: string };

/** GET /users — id and name only (any signed-in person). Added by Claude for the board. */
export async function listUserNames(): Promise<UserName[]> {
  return assertList(
    await request<unknown>("/users", { expect: "2xx" }),
    "User",
  );
}

export type Pairing = { code: string; expiresAt: string; url: string };

/** POST /stations/:id/pair (admin) — one-time code, valid 15 minutes. Added by Claude for 2.5a. */
export function pairStation(stationId: string): Promise<Pairing> {
  return request<Pairing>(`/stations/${encodeURIComponent(stationId)}/pair`, {
    method: "POST",
    expect: 200,
  });
}

// ---- timers (added by Claude, 3.4) ----

export type Timer = {
  id: string;
  name: string;
  stationIds: string[];
  calendarId: string;
  active: boolean;
  notGoodReasons: string[];
};

export type TimerRunStatus =
  "running" | "paused" | "completed" | "cancelled" | "imported";

export type TimerRun = {
  id: string;
  timerId: string;
  timerName: string;
  stationId: string;
  stationName: string;
  lot: string;
  item: string;
  lotNumber: string;
  qty: number;
  unit: string;
  startedAt: string;
  completedAt?: string;
  status: TimerRunStatus;
  good: boolean;
  notGoodReason?: string;
  segments?: { start: string; end?: string }[];
  workedSeconds: number;
  wallSeconds: number;
};

export type TimerRunCommand = {
  action: "pause" | "resume" | "complete" | "cancel";
  good?: boolean;
  reason?: string;
};

/** GET /timers?station= — active timers usable at a station (kiosks: their own). */
export async function listTimers(station?: string): Promise<Timer[]> {
  return assertList(
    await request<unknown>(`/timers${queryString({ station })}`, {
      expect: "2xx",
    }),
    "Timer",
  );
}

/** GET /timer-runs?station= — running and paused runs. */
export async function listOpenRuns(station?: string): Promise<TimerRun[]> {
  return assertList(
    await request<unknown>(`/timer-runs${queryString({ station })}`, {
      expect: "2xx",
    }),
    "TimerRun",
  );
}

/** POST /timer-runs — 201; 409 timer_busy (that timer already runs a lot here); 422 lot_required. */
export function startRun(body: {
  timerId: string;
  stationId: string;
  lot: string;
}): Promise<TimerRun> {
  return request<TimerRun>("/timer-runs", {
    method: "POST",
    body,
    expect: 201,
  });
}

/** POST /timer-runs/:id/actions — 422 reason_required when completing "not good" without a reason. */
export function actOnRun(
  id: string,
  command: TimerRunCommand,
): Promise<TimerRun> {
  return request<TimerRun>(`/timer-runs/${encodeURIComponent(id)}/actions`, {
    method: "POST",
    body: command,
    expect: 200,
  });
}

/** POST /admin/users/:id/login-code — break-glass sign-in code when email is down (admin only, audited). */
export function issueLoginCode(
  userId: string,
): Promise<{ code: string; expiresAt: string }> {
  return request<{ code: string; expiresAt: string }>(
    `/admin/users/${encodeURIComponent(userId)}/login-code`,
    {
      method: "POST",
      expect: 200,
    },
  );
}

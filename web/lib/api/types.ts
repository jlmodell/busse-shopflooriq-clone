/**
 * JSON shapes for `/api/v1`.
 *
 * Ticket fields match `server/internal/ticket` json tags. Queue and station
 * fields match `server/internal/model`. Times are RFC3339 strings. Durations
 * on queues are integer seconds.
 */

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

export type ApiErrorBody = {
  error: string;
  message: string;
};

export function isApiErrorBody(value: unknown): value is ApiErrorBody {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  const body = value as Record<string, unknown>;
  return typeof body.error === "string" && typeof body.message === "string";
}

/** Stable `error` codes the UI understands. HTTP status is separate. */
export const API_ERROR = {
  badEmail: "bad_email",
  domain: "domain",
  expired: "expired",
  used: "used",
  mismatch: "mismatch",
  tooMany: "too_many",
  unauthorized: "unauthorized",
  forbidden: "forbidden",
  duplicate: "duplicate",
  slowDown: "slow_down",
  invalidTransition: "invalid_transition",
  resultRequired: "result_required",
  reasonRequired: "reason_required",
  cancelNotAllowed: "cancel_not_allowed",
} as const;

export type TicketStatus =
  "waiting" | "accepted" | "started" | "completed" | "rejected" | "cancelled";

export type TicketAction =
  "accept" | "start" | "complete" | "reject" | "cancel" | "transfer" | "pickup";

/** Open filter from §4: waiting, accepted, or started. */
export type TicketListStatus = TicketStatus | "open";

export type Ticket = {
  id: string;
  queueId: string;
  stationId: string;
  status: TicketStatus;
  reason: string;
  note: string;
  result: string;
  assigneeId: string;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
  acceptedAt?: string;
  closedAt?: string;
  level: number;
  /** "sfiq" on imported history. Live tickets omit it. */
  source?: string;
  /** Emails a ladder has notified so far (cumulative). */
  reached?: string[];
  /** Photos and documents (POST /tickets/:id/files). */
  files?: {
    id: string;
    name: string;
    type: string;
    size: number;
    by: string;
    at: string;
  }[];
};

/**
 * Body of POST /tickets/:id/actions. `actorId` and `at` exist on the Go
 * Command; the server should set them from the session and its clock and
 * ignore client values.
 */
export type TicketCommand = {
  action: TicketAction;
  actorId?: string;
  result?: string;
  reason?: string;
  toQueueId?: string;
  toUserId?: string;
  at?: string;
};

export type CreateTicketBody = {
  stationId: string;
  queueId: string;
  reason?: string;
  note?: string;
};

export type TicketListQuery = {
  queue?: string;
  station?: string;
  status?: TicketListStatus;
};

/**
 * Roles named in the spec. The users collection lists admin, supervisor, and
 * responder. `kiosk` may be a session (`stationId`) rather than a user role.
 * `roles` stays `string[]` so an extra role does not fail sign-in parsing.
 */
export type Role = "admin" | "supervisor" | "responder" | "kiosk";

export type User = {
  id: string;
  email: string;
  name: string;
  roles: string[];
  active: boolean;
  queueIds: string[];
  department?: string;
  title?: string;
  managerId?: string;
  phone?: string;
  /** Shift this person works; hunt groups skip them when off shift. */
  shiftId?: string;
  /** Vacation/out: skipped like off-shift. */
  away?: boolean;
  sfiqId?: string;
  createdAt?: string;
  updatedAt?: string;
};

/**
 * GET /me. A person session sets `user`. A kiosk session sets `stationId`.
 * POST /auth/verify returns `User` itself, not this wrapper.
 */
export type Me = {
  user?: User;
  stationId?: string;
};

export type RequestCodeBody = {
  email: string;
};

export type VerifyCodeBody = {
  email: string;
  code: string;
};

/**
 * Matches `server/internal/model`. Timer fields are integer seconds.
 * `notify` keys are "0" (new), "1" (overdue), "2" (escalated).
 * `escalation` steps are still untyped.
 */
export type Queue = {
  id: string;
  name: string;
  notify: Record<string, string[]>;
  reasons: string[];
  results: string[];
  reasonRequired: boolean;
  resultRequired: boolean;
  multipleAllowed: boolean;
  cancelAllowed: boolean;
  waitingWarnAfter: number;
  assignedWarnAfter: number;
  autoEscalateAfter: number;
  depthThreshold: number;
  escalation: unknown[];
  onlineUserIds: string[];
  /** Break calendar. Empty means plant shifts only. */
  calendarId: string;
  sfiqId?: string;
  createdAt: string;
  updatedAt: string;
};

export type Station = {
  id: string;
  name: string;
  lineId: string;
  order: number;
  queueIds: string[];
  andonIds: string[];
  requireConfirm: boolean;
  /** "#rrggbb": responder-area lights show this color when this station is asking. */
  color?: string;
  sfiqId?: string;
  createdAt: string;
  updatedAt: string;
};

/** TV group. `station.lineId` matches `id`. */
export type Line = {
  id: string;
  name: string;
  stationIds: string[];
  order: number;
  sfiqId?: string;
  createdAt?: string;
  updatedAt?: string;
};

/** Instruction text for a station. `GET /channels` returns this shape. */
export type Channel = {
  id: string;
  name: string;
  body: string;
  stationIds: string[];
  sfiqId?: string;
  createdAt?: string;
  updatedAt?: string;
};

/** One admin create, update, or delete. `GET /admin/audit`. */
export type AuditEntry = {
  id: string;
  actorId: string;
  actorEmail: string;
  collection: string;
  docId: string;
  action: string;
  changed: string[];
  at: string;
};

/** Assigned queue responder. No email. `online` is who is on duty right now. */
export type Responder = {
  id: string;
  name: string;
  online: boolean;
};

export type Andon = {
  id: string;
  name: string;
  goveeDevice: string;
  goveeModel: string;
  stationIds: string[];
  queueIds: string[];
  state: string;
  lastSentAt?: string;
  sfiqId?: string;
  createdAt: string;
  updatedAt: string;
};

/** Plant shift. Days are 0=Sunday through 6=Saturday. `start` is "HH:MM". */
export type Shift = {
  id: string;
  name: string;
  days: number[];
  start: string;
  minutes: number;
  sfiqId?: string;
  createdAt?: string;
  updatedAt?: string;
};

export type BreakSpan = {
  name: string;
  start: string;
  end: string;
};

/** Named set of daily breaks. A queue points at one with `calendarId`. */
export type BreakCalendar = {
  id: string;
  name: string;
  days: number[];
  breaks: BreakSpan[];
  sfiqId?: string;
  createdAt?: string;
  updatedAt?: string;
};

export const ADMIN_RESOURCES = [
  "users",
  "queues",
  "stations",
  "andons",
  "lines",
  "channels",
  "shifts",
  "calendars",
  "groups",
  "timers",
] as const;

export type AdminResource = (typeof ADMIN_RESOURCES)[number];

export function isUser(value: unknown): value is User {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  const user = value as Record<string, unknown>;
  return (
    typeof user.id === "string" &&
    typeof user.email === "string" &&
    typeof user.name === "string" &&
    Array.isArray(user.roles) &&
    user.roles.every((role) => typeof role === "string") &&
    typeof user.active === "boolean" &&
    Array.isArray(user.queueIds) &&
    user.queueIds.every((id) => typeof id === "string")
  );
}

export type HuntGroup = {
  id: string;
  name: string;
  memberIds: string[];
  emails: string[];
  strategy: "all" | "first-available" | string;
  createdAt?: string;
  updatedAt?: string;
};

export type PlantSettings = {
  plantName: string;
  timeZone: string;
  /** Write-only: set to change, "off" to clear; never returned. */
  activityWebhook?: string;
  activityWebhookSet?: boolean;
  updatedAt?: string;
};

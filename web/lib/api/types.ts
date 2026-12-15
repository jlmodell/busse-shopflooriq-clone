/**
 * JSON shapes for `/api/v1`.
 *
 * Ticket and command fields mirror `server/internal/ticket` (camelCase).
 * The Go structs have no `json` tags yet, so the server must add tags before
 * it marshals them — encoding/json would otherwise emit `ID`, `QueueID`, `Action`.
 * Times are RFC3339 strings. Auth errors follow `server/internal/auth` sentinels.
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
  invalidTransition: "invalid_transition",
  resultRequired: "result_required",
  reasonRequired: "reason_required",
  cancelNotAllowed: "cancel_not_allowed",
} as const;

export type TicketStatus =
  | "waiting"
  | "accepted"
  | "started"
  | "completed"
  | "rejected"
  | "cancelled";

export type TicketAction =
  | "accept"
  | "start"
  | "complete"
  | "reject"
  | "cancel"
  | "transfer"
  | "pickup";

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
  createdAt: string;
  updatedAt: string;
  level: number;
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
 * Drafts from NOTES §2. Not in Go yet.
 * Timer fields are integer seconds (not encoding/json's nanosecond Duration).
 * `escalation` steps are unspecified, so they stay untyped.
 */
export type Queue = {
  id: string;
  name: string;
  /** Escalation level → hunt-group addresses. Key format is not fixed yet. */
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
  sfiqId?: string;
  createdAt: string;
  updatedAt: string;
};

export type Andon = {
  id: string;
  name: string;
  goveeDevice: string;
  goveeModel: string;
  stationIds: string[];
  state: string;
  lastSentAt?: string;
  sfiqId?: string;
  createdAt: string;
  updatedAt: string;
};

export const ADMIN_RESOURCES = [
  "users",
  "queues",
  "stations",
  "andons",
  "shifts",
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

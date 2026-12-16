import { API_BASE, ApiError } from "@/lib/api/client";
import type { FileRef } from "@/lib/files/files";

export type RouteStep = {
  label: string;
  approvers: string[];
  mode: "any" | "all" | string;
  remindMins: number;
  /** Keep reminding every remindMins until they decide. */
  repeatRemind?: boolean;
  escalateMins: number;
  escalateTo: string[];
};

export type DocRoute = {
  id: string;
  name: string;
  description: string;
  steps: RouteStep[];
  active: boolean;
  /** Hold reminders/escalations/due nudges until Mon–Fri 7–5 plant time. */
  businessHours?: boolean;
  /** Pre-fill a due date this many days out when sending (0 = none). */
  defaultDueDays?: number;
};

export type DocDecision = {
  step: number;
  by: string;
  byName: string;
  decision:
    | "approve"
    | "reject"
    | "comment"
    | "withdraw"
    | "escalated"
    | "reminded"
    | string;
  note: string;
  at: string;
};

export type DocStatus =
  "in_review" | "changes_requested" | "approved" | "rejected" | "withdrawn";

export type Doc = {
  id: string;
  title: string;
  note: string;
  routeId: string;
  routeName: string;
  steps: RouteStep[];
  status: DocStatus;
  step: number;
  stepAt: string;
  waiting: string[];
  approved: string[];
  involved: string[];
  files: FileRef[];
  decisions: DocDecision[];
  createdBy: string;
  createdName: string;
  createdAt: string;
  updatedAt: string;
  closedAt?: string;
  dueAt?: string;
  remindCount?: number;
  businessHours?: boolean;
};

/** Overdue = has a due date in the past and is still open. */
export function isOverdue(d: Doc, now = new Date()): boolean {
  return (
    !!d.dueAt &&
    (d.status === "in_review" || d.status === "changes_requested") &&
    new Date(d.dueAt).getTime() < now.getTime()
  );
}

/** YYYY-MM-DD n days from now (skipping to Monday if it lands on a weekend). */
export function dueDateIn(days: number, from = new Date()): string {
  const d = new Date(from.getTime() + days * 86_400_000);
  if (d.getDay() === 6) d.setDate(d.getDate() + 2);
  if (d.getDay() === 0) d.setDate(d.getDate() + 1);
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

export const STATUS_LABEL: Record<DocStatus, string> = {
  in_review: "In review",
  changes_requested: "Changes needed",
  approved: "Approved",
  rejected: "Rejected",
  withdrawn: "Withdrawn",
};

export function blankStep(): RouteStep {
  return {
    label: "",
    approvers: [],
    mode: "any",
    remindMins: 0,
    escalateMins: 0,
    escalateTo: [],
  };
}

export function stepLabel(d: { steps: RouteStep[] }, i: number): string {
  return d.steps[i]?.label || `Step ${i + 1}`;
}

/** "jsmith@busseinc.com" → "jsmith" (names aren't in the doc). */
export function who(email: string): string {
  return email.replace(/@busseinc\.com$/i, "");
}

export function isWaitingOn(d: Doc, email?: string): boolean {
  return (
    !!email &&
    d.status === "in_review" &&
    d.waiting.includes(email.toLowerCase())
  );
}

/** Steps as done / current / upcoming, for the progress bar. */
export function progress(d: Doc): ("done" | "current" | "todo" | "stopped")[] {
  return d.steps.map((_, i) => {
    if (d.status === "approved" || i < d.step) return "done";
    if (i === d.step)
      return d.status === "in_review" || d.status === "changes_requested"
        ? "current"
        : "stopped";
    return "todo";
  });
}

async function call<T>(
  path: string,
  init: RequestInit = {},
  ok = [200, 201],
): Promise<T> {
  const r = await fetch(`${API_BASE}${path}`, {
    credentials: "include",
    ...init,
  });
  const body = await r.json().catch(() => ({}));
  if (!ok.includes(r.status))
    throw new ApiError(
      r.status,
      body.error ?? "http_error",
      body.message ?? r.statusText,
    );
  return body as T;
}
const json = (method: string, body: unknown): RequestInit => ({
  method,
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify(body),
});

export const listRoutes = () => call<DocRoute[]>("/doc-routes");
export const listAllRoutes = () => call<DocRoute[]>("/admin/doc-routes");
export const listDocs = (box: "waiting" | "mine" | "involved" | "all") =>
  call<Doc[]>(`/docs?box=${box}`);
export const getDoc = (id: string) =>
  call<Doc>(`/docs/${encodeURIComponent(id)}`);
export const submitDoc = (b: {
  title: string;
  note: string;
  routeId: string;
  dueDate?: string;
}) => call<Doc>("/docs", json("POST", b));
export type Decision =
  "approve" | "reject" | "comment" | "return" | "delegate" | "resubmit";
export const decide = (id: string, decision: Decision, note: string, to = "") =>
  call<Doc>(
    `/docs/${encodeURIComponent(id)}/decision`,
    json("POST", { decision, note, to }),
  );
export const withdraw = (id: string, note: string) =>
  call<Doc>(`/docs/${encodeURIComponent(id)}/withdraw`, json("POST", { note }));
export const checkRoute = (r: DocRoute) =>
  call<{ problems: string[] }>("/admin/doc-routes/check", json("POST", r));
export function saveRoute(r: DocRoute) {
  return r.id
    ? call<DocRoute>(
        `/admin/doc-routes/${encodeURIComponent(r.id)}`,
        json("PUT", r),
      )
    : call<DocRoute>("/admin/doc-routes", json("POST", r));
}

export async function uploadDocFile(id: string, file: File): Promise<Doc> {
  const { shrinkImage } = await import("@/lib/files/files");
  const small = await shrinkImage(file);
  const form = new FormData();
  form.append("file", small, small.name);
  return call<Doc>(
    `/docs/${encodeURIComponent(id)}/files`,
    { method: "POST", body: form },
    [201],
  );
}

import { API_BASE, ApiError } from "@/lib/api/client";

/** A flow as GET /admin/flows/:id returns it (flowdoc.Doc, JSON tags). */
export type Rung = {
  at: string;
  label?: string;
  notify: string[];
  channels?: string[];
  /** Ignored: lights always show the asking station's color. */
  andon?: string;
};

export type Flow = {
  id?: string;
  name: string;
  color?: string;
  stations: string[];
  message?: string;
  reasons?: string[];
  require: { reason: boolean; result: boolean };
  results?: string[];
  allowMultiple: boolean;
  allowCancel: boolean;
  calendar?: string;
  stopOn?: string;
  skipBusy: boolean;
  repeat?: string;
  ladder: Rung[];
};

export type FlowSummary = {
  id: string;
  name: string;
  color: string;
  stations: string[];
  rungs: number;
};

export type SimStep = {
  at: string;
  label: string;
  reaches: string[] | null;
  channels: string[];
  light: string;
  problems?: string[];
  note?: string;
};

export type Simulation = {
  station: string;
  problems: string[];
  timeline: SimStep[];
};

export const CHANNELS = [
  "screen",
  "email",
  "push",
  "sms",
  "call",
  "teams",
] as const;

export function blankFlow(): Flow {
  return {
    name: "",
    stations: [],
    require: { reason: false, result: false },
    allowMultiple: false,
    allowCancel: true,
    stopOn: "accept",
    skipBusy: false,
    ladder: [
      {
        at: "0m",
        label: "New request",
        notify: [],
        channels: ["screen", "email", "push"],
      },
    ],
  };
}

/**
 * The server parses flows as YAML with snake_case keys (and refuses unknown
 * keys). JSON is valid YAML, so we send JSON with the YAML key names.
 */
export function toBody(f: Flow): string {
  const clean = (xs?: string[]) =>
    (xs ?? []).map((x) => x.trim()).filter(Boolean);
  const body: Record<string, unknown> = {
    name: f.name.trim(),
    stations: clean(f.stations),
    require: f.require,
    allow_multiple: f.allowMultiple,
    allow_cancel: f.allowCancel,
    skip_busy: f.skipBusy,
    ladder: f.ladder.map((r) => {
      const o: Record<string, unknown> = {
        at: r.at.trim() || "0m",
        notify: clean(r.notify),
      };
      if (r.label?.trim()) o.label = r.label.trim();
      if (r.channels?.length) o.channels = r.channels;
      return o;
    }),
  };
  if (f.color) body.color = f.color;
  if (f.message?.trim()) body.message = f.message.trim();
  if (clean(f.reasons).length) body.reasons = clean(f.reasons);
  if (clean(f.results).length) body.results = clean(f.results);
  if (f.calendar) body.calendar = f.calendar;
  if (f.stopOn) body.stop_on = f.stopOn;
  if (f.repeat?.trim()) body.repeat = f.repeat.trim();
  return JSON.stringify(body);
}

/** "15m" → 15, "1h30m" → 90, "" → 0; null when unreadable. */
export function minutes(s: string): number | null {
  const t = s.trim().toLowerCase();
  if (t === "" || t === "0") return 0;
  const m = /^(?:(\d+)h)?\s*(?:(\d+)m)?$/.exec(t);
  if (!m || (!m[1] && !m[2])) return null;
  return Number(m[1] ?? 0) * 60 + Number(m[2] ?? 0);
}

/** Rungs must climb in time; returns a message per out-of-order rung. */
export function ladderProblems(l: Rung[]): string[] {
  const out: string[] = [];
  let prev = -1;
  l.forEach((r, i) => {
    const m = minutes(r.at);
    if (m === null)
      out.push(`Rung ${i + 1}: "${r.at}" isn't a time like 0m, 15m or 1h30m.`);
    else if (m <= prev && i > 0)
      out.push(`Rung ${i + 1} must come after rung ${i}.`);
    else prev = m;
    if (r.notify.length === 0) out.push(`Rung ${i + 1}: pick who to notify.`);
  });
  return out;
}

/** Human label for a notify target ("group:Maint" → "Maint (group)"). */
export function targetLabel(
  t: string,
  nameByEmail: Map<string, string> = new Map(),
): string {
  const [kind, ...rest] = t.split(":");
  const arg = rest.join(":");
  switch (kind) {
    case "group":
      return arg.endsWith("/all")
        ? `${arg.slice(0, -4)} (whole group)`
        : `${arg} (group)`;
    case "user":
    case "email":
      return nameByEmail.get(arg.toLowerCase()) ?? arg;
    case "dept":
      return `${arg} (department)`;
    case "role":
      return `${arg} (title)`;
    case "manager-of":
      return `Manager of ${targetLabel(arg, nameByEmail)}`;
    default:
      return t;
  }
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
  if (!ok.includes(r.status)) {
    const e = new ApiError(
      r.status,
      body.error ?? "http_error",
      body.message ?? r.statusText,
    );
    (e as ApiError & { problems?: string[] }).problems = body.problems;
    throw e;
  }
  return body as T;
}

export const listFlows = () => call<FlowSummary[]>("/admin/flows");
export const getFlow = (id: string) =>
  call<Flow>(`/admin/flows/${encodeURIComponent(id)}`);

export function saveFlow(f: Flow, id?: string, dry = false) {
  const path = id ? `/admin/flows/${encodeURIComponent(id)}` : "/admin/flows";
  return call<{ ok: true; id?: string; flow: Flow }>(
    path + (dry ? "?dry=true" : ""),
    {
      method: id ? "PUT" : "POST",
      headers: { "Content-Type": "application/yaml" },
      body: toBody(f),
    },
  );
}

/** Raw YAML save (the "YAML" tab). */
export function saveYAML(yaml: string, id?: string) {
  const path = id ? `/admin/flows/${encodeURIComponent(id)}` : "/admin/flows";
  return call<{ ok: true; id?: string; flow: Flow }>(path, {
    method: id ? "PUT" : "POST",
    headers: { "Content-Type": "application/yaml" },
    body: yaml,
  });
}

export async function getYAML(id: string): Promise<string> {
  const r = await fetch(
    `${API_BASE}/admin/flows/${encodeURIComponent(id)}/yaml`,
    { credentials: "include" },
  );
  if (!r.ok) throw new ApiError(r.status, "http_error", "Couldn't load YAML");
  return r.text();
}

export function simulate(f: Flow, stationId?: string) {
  return call<Simulation>(
    `/admin/flows/simulate${stationId ? `?station=${encodeURIComponent(stationId)}` : ""}`,
    {
      method: "POST",
      headers: { "Content-Type": "application/yaml" },
      body: toBody(f),
    },
    [200, 422],
  );
}

export function problemsOf(e: unknown): string[] {
  const p = (e as { problems?: string[] })?.problems;
  return Array.isArray(p) && p.length
    ? p
    : [(e as Error)?.message ?? "Something went wrong"];
}

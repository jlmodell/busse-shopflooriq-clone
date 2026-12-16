import { API_BASE, ApiError } from "@/lib/api/client";
import type { PlantSettings } from "@/lib/api/types";

let cached: PlantSettings | null = null;
let pending: Promise<PlantSettings> | null = null;

/** GET /settings (cached for the page). */
export function loadPlantSettings(fresh = false): Promise<PlantSettings> {
  if (cached && !fresh) return Promise.resolve(cached);
  if (pending && !fresh) return pending;
  pending = fetch(`${API_BASE}/settings`, { credentials: "include" }).then(
    async (r) => {
      const j = await r.json().catch(() => ({}));
      if (!r.ok)
        throw new ApiError(
          r.status,
          j.error ?? "http_error",
          j.message ?? "Could not load settings",
        );
      cached = j as PlantSettings;
      if (cached.timeZone) setPlantTimeZone(cached.timeZone);
      return cached;
    },
  );
  return pending;
}

export async function savePlantSettings(
  s: PlantSettings,
): Promise<PlantSettings> {
  const r = await fetch(`${API_BASE}/admin/settings`, {
    method: "PUT",
    credentials: "include",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      plantName: s.plantName,
      timeZone: s.timeZone,
      activityWebhook: s.activityWebhook ?? "",
    }),
  });
  const j = await r.json().catch(() => ({}));
  if (!r.ok)
    throw new ApiError(
      r.status,
      j.error ?? "http_error",
      j.message ?? "Could not save",
    );
  cached = j as PlantSettings;
  setPlantTimeZone(cached.timeZone);
  return cached;
}

// ---- plant time zone for formatting ----

let plantTZ: string | undefined;

export function setPlantTimeZone(tz: string) {
  plantTZ = tz;
}

export function plantTimeZone(): string | undefined {
  return plantTZ;
}

/** Format a time in the plant's time zone (falls back to the PC's zone until loaded). */
export function plantTime(
  d: Date | string | number,
  opts: Intl.DateTimeFormatOptions = { hour: "numeric", minute: "2-digit" },
): string {
  const date = d instanceof Date ? d : new Date(d);
  try {
    return date.toLocaleString("en-US", { ...opts, timeZone: plantTZ });
  } catch {
    return date.toLocaleString("en-US", opts);
  }
}

/** Posts a test line to the Discord activity channel. */
export async function testActivity(): Promise<void> {
  const r = await fetch(`${API_BASE}/admin/settings/test-activity`, {
    method: "POST",
    credentials: "include",
  });
  if (!r.ok) {
    const j = await r.json().catch(() => ({}));
    throw new ApiError(
      r.status,
      j.error ?? "http_error",
      j.message ?? "Discord didn't accept it",
    );
  }
}

export type StatusItem = {
  ticketId: string;
  person?: string;
  personId?: string;
  queue: string;
  queueId: string;
  station: string;
  stationId: string;
  status: string;
  level: number;
  rung: string;
  color: string;
  since: string;
};

/** "now", "4m", "1h 12m" */
export function formatAge(since: string, now: Date): string {
  const ms = now.getTime() - Date.parse(since);
  if (!Number.isFinite(ms) || ms < 60_000) return "now";
  const m = Math.floor(ms / 60_000);
  return m < 60 ? `${m}m` : `${Math.floor(m / 60)}h ${m % 60}m`;
}

/** Go server origin, no path. Shared by the rewrite and the SSE proxy. */
export function serverOrigin(): string {
  const configured = process.env.SFIQ_SERVER_URL ?? "http://127.0.0.1:8080";
  return configured.replace(/\/+$/, "");
}

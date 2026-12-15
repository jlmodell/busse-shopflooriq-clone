import { serverOrigin } from "@/lib/api/origin";

export const dynamic = "force-dynamic";

/**
 * Proxy SSE without buffering.
 * The rewrite in next.config holds the body, so ticket events never arrive.
 * This route is more specific and streams the Go `/stream` response through.
 */
export async function GET(request: Request) {
  const incoming = new URL(request.url);
  const upstream = await fetch(
    `${serverOrigin()}/api/v1/stream${incoming.search}`,
    {
      headers: {
        accept: "text/event-stream",
        cookie: request.headers.get("cookie") ?? "",
      },
      cache: "no-store",
    },
  );

  const headers = new Headers();
  const contentType = upstream.headers.get("content-type");
  headers.set("Content-Type", contentType ?? "text/event-stream");
  headers.set("Cache-Control", "no-cache, no-transform");
  headers.set("X-Accel-Buffering", "no");

  return new Response(upstream.body, { status: upstream.status, headers });
}

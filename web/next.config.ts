import type { NextConfig } from "next";

/** Go server origin, no path. `.env` is loaded before this file runs. */
function serverOrigin(): string {
  const configured = process.env.SFIQ_SERVER_URL ?? "http://127.0.0.1:8080";
  return configured.replace(/\/+$/, "");
}

const nextConfig: NextConfig = {
  async rewrites() {
    const origin = serverOrigin();
    return [
      {
        source: "/api/v1/:path*",
        destination: `${origin}/api/v1/:path*`,
      },
    ];
  },
};

export default nextConfig;

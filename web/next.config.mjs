// Plain JavaScript on purpose: a .ts config needs the TypeScript package at
// run time, which the production image doesn't carry.

/** Go server origin, no path (same rule as lib/api/origin.ts). */
function serverOrigin() {
  return (process.env.SFIQ_SERVER_URL ?? "http://127.0.0.1:8080").replace(/\/+$/, "");
}

/** @type {import("next").NextConfig} */
const nextConfig = {
  // .next/standalone: a self-contained server (node server.js) with only the
  // packages it needs, so the Docker image is small and quick to build.
  output: "standalone",
  poweredByHeader: false,
  async headers() {
    return [
      {
        // pages only; /api/v1 responses set their own headers
        source: "/((?!api/).*)",
        headers: [
          { key: "X-Frame-Options", value: "DENY" },
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "Referrer-Policy", value: "same-origin" },
        ],
      },
    ];
  },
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

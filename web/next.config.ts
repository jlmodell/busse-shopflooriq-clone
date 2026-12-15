import type { NextConfig } from "next";
import { serverOrigin } from "./lib/api/origin";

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

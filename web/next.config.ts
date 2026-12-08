import type { NextConfig } from "next";

const apiOrigin = process.env.OPS_API_INTERNAL_URL ?? "http://127.0.0.1:8080";

const nextConfig: NextConfig = {
  poweredByHeader: false,
  async rewrites() {
    return [{ source: "/api/v1/:path*", destination: apiOrigin + "/api/v1/:path*" }];
  },
};

export default nextConfig;

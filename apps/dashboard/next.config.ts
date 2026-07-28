import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  output: "standalone",
  distDir: ".next",
  async rewrites() {
    return [
      {
        source: "/api/findings/:path*",
        destination: `${process.env.API_URL || "http://localhost:8081"}/api/v1/findings/:path*`,
      },
      {
        source: "/api/health/:path*",
        destination: `${process.env.API_URL || "http://localhost:8081"}/health/:path*`,
      },
    ];
  },
};

export default nextConfig;

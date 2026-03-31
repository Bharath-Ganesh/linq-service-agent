import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  output: 'standalone', // required for Docker self-contained bundle
  experimental: {
    serverActions: { allowedOrigins: ['*'] },
  },
};

export default nextConfig;

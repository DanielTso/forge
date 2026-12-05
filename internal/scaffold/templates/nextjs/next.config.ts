import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // The Dockerfile builds with BUILD_STANDALONE=1: Next then bundles a self-contained server into
  // .next/standalone, so the image needs no node_modules. Locally, `next start` serves the normal build.
  output: process.env.BUILD_STANDALONE === "1" ? "standalone" : undefined,
};

export default nextConfig;

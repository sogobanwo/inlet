import path from "node:path";
import type { NextConfig } from "next";

// The repo root, because the shop uses the SDK straight from sdk/.
const root = path.join(__dirname, "../../..");

const nextConfig: NextConfig = {
  // The dashboard passes /shop here, so every page shares one address.
  basePath: "/shop",
  transpilePackages: ["@inlet/brand"],
  turbopack: { root },
  outputFileTracingRoot: root,
  // Set by the Dockerfile.
  ...(process.env.STANDALONE && { output: "standalone" }),
};

export default nextConfig;

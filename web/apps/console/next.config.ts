import path from "node:path";
import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // The dashboard passes /staff here, so every page shares one address.
  basePath: "/staff",
  transpilePackages: ["@inlet/brand"],
  // Set by the Dockerfile: a self-contained server, traced from the workspace root.
  ...(process.env.STANDALONE && {
    output: "standalone",
    outputFileTracingRoot: path.join(__dirname, "../.."),
  }),
};

export default nextConfig;

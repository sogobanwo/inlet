import path from "node:path";
import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  transpilePackages: ["@inlet/brand"],
  // Set by the Dockerfile. The dashboard app serves this site on its own address,
  // so the assets need a prefix to keep the two apps' files apart.
  ...(process.env.STANDALONE && {
    output: "standalone",
    outputFileTracingRoot: path.join(__dirname, "../.."),
    assetPrefix: "/site-assets",
  }),
};

export default nextConfig;

import path from "node:path";
import { createMDX } from "fumadocs-mdx/next";
import type { NextConfig } from "next";

const withMDX = createMDX();

const config: NextConfig = {
  reactStrictMode: true,
  transpilePackages: ["@inlet/brand"],
  // Set by the Dockerfile. The dashboard app serves the docs on its own address,
  // so the assets need a prefix to keep the apps' files apart.
  ...(process.env.STANDALONE && {
    output: "standalone",
    outputFileTracingRoot: path.join(import.meta.dirname, "../.."),
    assetPrefix: "/docs-assets",
  }),
  // Map `/docs/<slug>.md` to the markdown route handler, which lives off the
  // /docs path so it does not clash with the catch-all docs page.
  async rewrites() {
    return [
      {
        source: "/docs/:path*.md",
        destination: "/llms.mdx/docs/:path*",
      },
      {
        source: "/docs.md",
        destination: "/llms.mdx/docs",
      },
    ];
  },
};

export default withMDX(config);

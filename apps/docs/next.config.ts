import { createMDX } from "fumadocs-mdx/next";
import type { NextConfig } from "next";

const withMDX = createMDX();

const config: NextConfig = {
  reactStrictMode: true,
  transpilePackages: ["@inlet/brand"],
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

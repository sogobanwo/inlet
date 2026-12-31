import path from "node:path";
import type { NextConfig } from "next";

// Where the landing site (apps/marketing) runs. When set, it serves every path
// this app doesn't have, so both share one address. Read when building.
const marketingUrl = process.env.MARKETING_URL?.replace(/\/+$/, "");

// Where the demo shop (apps/store) runs. Also read when building.
const storeUrl = process.env.STORE_URL?.replace(/\/+$/, "");

// Where the staff console (apps/console) runs. Also read when building.
const consoleUrl = process.env.CONSOLE_URL?.replace(/\/+$/, "");

// Where the docs (apps/docs) run. Also read when building.
const docsUrl = process.env.DOCS_URL?.replace(/\/+$/, "");

// Where the API runs. When set, SDK users can reach its customer endpoints at /v1.
const apiUrl = process.env.PUBLIC_API_URL?.replace(/\/+$/, "");

const nextConfig: NextConfig = {
  transpilePackages: ["@inlet/brand"],
  // Set by the Dockerfile: a self-contained server, traced from the workspace root.
  ...(process.env.STANDALONE && {
    output: "standalone",
    outputFileTracingRoot: path.join(__dirname, "../.."),
  }),
  async redirects() {
    return [
      { source: "/auth", destination: "/signin", permanent: false },
      { source: "/overview", destination: "/dashboard", permanent: false },
      ...(marketingUrl ? [] : [{ source: "/", destination: "/dashboard", permanent: false }]),
    ];
  },
  async rewrites() {
    return {
      beforeFiles: [
        ...(storeUrl ? [{ source: "/shop/:path*", destination: `${storeUrl}/shop/:path*` }] : []),
        ...(consoleUrl ? [{ source: "/staff/:path*", destination: `${consoleUrl}/staff/:path*` }] : []),
        ...(docsUrl
          ? ["/docs/:path*", "/docs.md", "/docs-search", "/docs-assets/:path*"].map((source) => ({
              source,
              destination: `${docsUrl}${source}`,
            }))
          : []),
        ...(apiUrl ? [{ source: "/v1/:path*", destination: `${apiUrl}/v1/:path*` }] : []),
      ],
      afterFiles: [],
      fallback: marketingUrl
        ? [{ source: "/:path*", destination: `${marketingUrl}/:path*` }]
        : [],
    };
  },
};

export default nextConfig;

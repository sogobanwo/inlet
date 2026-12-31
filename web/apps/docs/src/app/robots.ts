import type { MetadataRoute } from "next";

const SITE_URL = "https://inlet.thecodedcoder.xyz";

export default function robots(): MetadataRoute.Robots {
  return {
    rules: [{ userAgent: "*", allow: "/" }],
    sitemap: `${SITE_URL}/sitemap.xml`,
  };
}

import type { BaseLayoutProps } from "fumadocs-ui/layouts/shared";
import { InletWordmark } from "@inlet/brand";

/**
 * Base layout props shared by every fumadocs surface. Centralising it
 * keeps the wordmark, GitHub link, and cross-links consistent.
 */
export const baseOptions: BaseLayoutProps = {
  nav: {
    title: <InletWordmark size={22} />,
    url: "/docs",
    transparentMode: "top",
  },
  githubUrl: "https://github.com/jes-labs/inlet-web",
  links: [
    {
      type: "main",
      text: "Home",
      url: "https://inlet.dev",
      external: true,
    },
    {
      type: "main",
      text: "Dashboard",
      url: "https://dashboard.inlet.dev",
      external: true,
    },
  ],
};

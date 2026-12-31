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
  githubUrl: "https://github.com/sogobanwo/inlet",
  links: [
    {
      type: "main",
      text: "Home",
      url: "https://inlet.thecodedcoder.xyz",
      external: true,
    },
    {
      type: "main",
      text: "Dashboard",
      url: "https://inlet.thecodedcoder.xyz/dashboard",
      external: true,
    },
  ],
};

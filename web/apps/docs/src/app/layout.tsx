import type { Metadata } from "next";
import { fontVariables } from "@inlet/brand/fonts";
import { RootProvider } from "fumadocs-ui/provider/next";
import "./globals.css";

const SITE_URL = "https://inlet.thecodedcoder.xyz";

export const metadata: Metadata = {
  metadataBase: new URL(SITE_URL),
  title: {
    default: "Inlet docs · Chain-agnostic wallet infrastructure",
    template: "%s · Inlet docs",
  },
  description:
    "Developer documentation for Inlet: detect on-chain deposits, attribute them by memo, reconcile, and settle with verifiable Merkle proofs.",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en" className={fontVariables} suppressHydrationWarning>
      <body className="flex min-h-screen flex-col">
        <RootProvider search={{ options: { api: "/docs-search" } }}>{children}</RootProvider>
      </body>
    </html>
  );
}

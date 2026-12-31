import type { Metadata } from "next";
import Link from "next/link";
import { fontVariables } from "@inlet/brand/fonts";
import "./globals.css";

export const metadata: Metadata = {
  title: { default: "Upwind Kites", template: "%s | Upwind Kites" },
  description: "A demo kite shop that takes Stellar payments with Inlet.",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" className={`${fontVariables} antialiased`}>
      <body className="flex min-h-dvh flex-col">
        <p className="bg-navy px-4 py-2 text-center text-sm text-white">
          This is a demo shop. It uses free test money, and nothing gets shipped.
        </p>
        <header className="bg-sky">
          <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-x-6 gap-y-1 px-5 py-4">
            <Link href="/" className="font-display text-2xl font-semibold tracking-tight">
              Upwind Kites
            </Link>
            {/* A plain link, because the landing page is outside this app's /shop. */}
            {/* eslint-disable-next-line @next/next/no-html-link-for-pages */}
            <a href="/" className="text-sm underline underline-offset-4">
              Payments by Inlet
            </a>
          </div>
        </header>
        <main className="flex-1">{children}</main>
      </body>
    </html>
  );
}

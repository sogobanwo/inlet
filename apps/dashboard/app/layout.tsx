import type { Metadata } from "next";
import { fontVariables } from "@inlet/brand/fonts";
import { ThemeProvider } from "@/components/providers/theme-provider";
import { EnvProvider } from "@/components/providers/env-provider";
import { ToastProvider } from "@/components/providers/toast-provider";
import "./globals.css";

export const metadata: Metadata = {
  title: {
    default: "Inlet Dashboard",
    template: "%s · Inlet",
  },
  description:
    "Manage wallets, deposit routes, transfers, settlement proofs, webhooks, and API keys.",
  robots: { index: false, follow: false },
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en" className={`${fontVariables} antialiased`} suppressHydrationWarning>
      <body>
        <ThemeProvider>
          <EnvProvider>
            <ToastProvider>{children}</ToastProvider>
          </EnvProvider>
        </ThemeProvider>
      </body>
    </html>
  );
}

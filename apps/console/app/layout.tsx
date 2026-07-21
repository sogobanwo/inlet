import type { Metadata } from "next";
import { fontVariables } from "@inlet/brand/fonts";
import { ThemeProvider } from "@/components/providers/theme-provider";
import { TenantProvider } from "@/components/providers/tenant-provider";
import { ToastProvider } from "@/components/providers/toast-provider";
import "./globals.css";

export const metadata: Metadata = {
  title: {
    default: "Inlet Console",
    template: "%s · Inlet Console",
  },
  description: "Staff operations console: reconciliation, chain and delivery health, audit.",
  robots: { index: false, follow: false },
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html
      lang="en"
      className={`${fontVariables} antialiased`}
      data-theme="dark"
      suppressHydrationWarning
    >
      <body>
        <ThemeProvider>
          <TenantProvider>
            <ToastProvider>{children}</ToastProvider>
          </TenantProvider>
        </ThemeProvider>
      </body>
    </html>
  );
}

import type { Metadata } from "next";
import { fontVariables } from "@inlet/brand/fonts";
import { ThemeProvider } from "@/components/chrome/theme-provider";
import { Navbar } from "@/components/chrome/navbar";
import { Footer } from "@/components/chrome/footer";
import { siteDescription } from "@/content/site";
import "./globals.css";

export const metadata: Metadata = {
  metadataBase: new URL("https://inlet.thecodedcoder.xyz"),
  title: {
    default: "Inlet · Crypto deposits customers can check",
    template: "%s · Inlet",
  },
  description: siteDescription,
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
          {/* overflow-x-clip, not hidden: hidden breaks position:sticky on the navbar */}
          <div className="relative min-h-screen overflow-x-clip">
            <div
              aria-hidden
              className="pointer-events-none fixed inset-0 z-0"
              style={{
                background:
                  "radial-gradient(60% 50% at 18% 8%, var(--glow-cobalt) 0%, transparent 60%), radial-gradient(50% 45% at 88% 22%, var(--glow-camel) 0%, transparent 55%)",
              }}
            />
            <Navbar />
            <main className="relative z-[1]">{children}</main>
            <Footer />
          </div>
        </ThemeProvider>
      </body>
    </html>
  );
}

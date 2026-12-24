import localFont from "next/font/local";

// Bundled, so builds do not depend on Google Fonts. Latin only; each font's
// license is beside it in ../fonts.

// Display: marketing headlines and section titles. Single weight, never below 24px.
export const display = localFont({
  src: [
    { path: "../fonts/instrument-serif.woff2", weight: "400", style: "normal" },
    { path: "../fonts/instrument-serif-italic.woff2", weight: "400", style: "italic" },
  ],
  variable: "--font-instrument",
  display: "swap",
  adjustFontFallback: "Times New Roman",
});

// UI: nav, body, buttons, labels, forms.
export const sans = localFont({
  src: "../fonts/schibsted-grotesk.woff2",
  weight: "400 700",
  variable: "--font-schibsted",
  display: "swap",
});

// Data: every on-chain value, code samples.
export const mono = localFont({
  src: "../fonts/spline-sans-mono.woff2",
  weight: "400 500",
  variable: "--font-spline",
  display: "swap",
});

// Logo only: the "inlet" wordmark is set in Jost 500.
export const logo = localFont({
  src: "../fonts/jost.woff2",
  weight: "400 600",
  variable: "--font-jost",
  display: "swap",
});

export const fontVariables = [
  display.variable,
  sans.variable,
  mono.variable,
  logo.variable,
].join(" ");

import {
  Instrument_Serif,
  Jost,
  Schibsted_Grotesk,
  Spline_Sans_Mono,
} from "next/font/google";

// Display: marketing headlines and section titles. Single weight, never below 24px.
export const display = Instrument_Serif({
  subsets: ["latin"],
  weight: "400",
  style: ["normal", "italic"],
  variable: "--font-instrument",
  display: "swap",
});

// UI: nav, body, buttons, labels, forms.
export const sans = Schibsted_Grotesk({
  subsets: ["latin"],
  weight: ["400", "500", "600", "700"],
  variable: "--font-schibsted",
  display: "swap",
});

// Data: every on-chain value, code samples.
export const mono = Spline_Sans_Mono({
  subsets: ["latin"],
  weight: ["400", "500"],
  variable: "--font-spline",
  display: "swap",
});

// Logo only: the "inlet" wordmark is set in Jost 500.
export const logo = Jost({
  subsets: ["latin"],
  weight: ["400", "500", "600"],
  variable: "--font-jost",
  display: "swap",
});

export const fontVariables = [
  display.variable,
  sans.variable,
  mono.variable,
  logo.variable,
].join(" ");

import * as React from "react";

export const inletColors = {
  cobalt: "#1d3faf",
  glassBlue: "#3f6fd1",
  camel: "#c79a68",
  brown: "#6f4423",
  bone: "#f4efe6",
  ink: "#14161c",
} as const;

// Mark 4c "Channel": a transparent cut through the stem of the "t".
const CHANNEL_MASK =
  "linear-gradient(to bottom, #000 0 58.5%, rgba(0,0,0,0) 58.5% 68.5%, #000 68.5% 100%)";

export interface InletWordmarkProps extends React.HTMLAttributes<HTMLSpanElement> {
  /** Font size in px. Navbar 32, footer 30, mobile sheet 24, CTA 34. */
  size?: number;
  /** Wordmark color. Defaults to the themed --wordmark variable. */
  color?: string;
}

/**
 * The "inlet" wordmark in Jost 500. The channel is a CSS mask, so the cut is
 * genuinely transparent and inherits whatever sits behind the logo.
 */
export function InletWordmark({
  size = 32,
  color = "var(--wordmark)",
  style,
  ...props
}: InletWordmarkProps) {
  return (
    <span
      style={{
        fontFamily: "var(--font-jost), system-ui, sans-serif",
        fontWeight: 500,
        fontSize: size,
        letterSpacing: "-0.045em",
        color,
        lineHeight: 1,
        display: "inline-flex",
        ...style,
      }}
      {...props}
    >
      inle
      <span style={{ position: "relative", display: "inline-block" }}>
        <span
          style={{
            display: "inline-block",
            WebkitMaskImage: CHANNEL_MASK,
            maskImage: CHANNEL_MASK,
          }}
        >
          t
        </span>
        <span
          aria-hidden
          style={{
            position: "absolute",
            left: "0.01em",
            top: "0.575em",
            width: "0.12em",
            height: "0.12em",
            borderRadius: "50%",
            background: inletColors.camel,
          }}
        />
      </span>
    </span>
  );
}

export interface InletIconProps extends React.SVGProps<SVGSVGElement> {
  /** Glyph color. Defaults to bone, for cobalt or ink tiles. */
  glyph?: string;
  /** Accent drop color. Defaults to camel. */
  drop?: string;
}

/** The app symbol: the "i" carrying the same channel cut and camel drop. */
export function InletIcon({
  glyph = inletColors.bone,
  drop = inletColors.camel,
  ...props
}: InletIconProps) {
  const maskId = React.useId();
  return (
    <svg viewBox="0 0 100 100" style={{ overflow: "visible" }} {...props}>
      <defs>
        <mask id={maskId}>
          <rect x="-10" y="-10" width="120" height="120" fill="#fff" />
          <rect x="22" y="62.5" width="56" height="10" rx="5" fill="#000" />
        </mask>
      </defs>
      <g mask={`url(#${maskId})`} fill={glyph}>
        <rect x="42" y="32" width="16" height="56" rx="7" />
        <circle cx="50" cy="16.5" r="8.5" />
      </g>
      <circle cx="32" cy="67.5" r="6" fill={drop} />
    </svg>
  );
}

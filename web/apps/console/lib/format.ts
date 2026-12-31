/** Middle truncation: both ends of a hash/address carry identifying info. */
export function middleTruncate(value: string, head = 6, tail = 4): string {
  if (value.length <= head + tail + 1) return value;
  return `${value.slice(0, head)}…${value.slice(-tail)}`;
}

/**
 * Base units -> padded display ("25000000000" @ 7 -> "2500.0000000").
 * Mirrors inlet-stellar formatBaseUnits but keeps the full fraction so
 * numeric columns align.
 */
export function formatAmount(raw: string, decimals: number): string {
  const v = BigInt(raw).toString();
  if (decimals === 0) return v;
  const pad = v.padStart(decimals + 1, "0");
  return `${pad.slice(0, -decimals)}.${pad.slice(-decimals)}`;
}

/** Compact stat display: 341200 -> "341.2k". */
export function formatCompact(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}k`;
  return String(n);
}

/** "just now", "4m ago", "3h ago", then the date. */
export function timeAgo(iso: string): string {
  const seconds = Math.max(0, (Date.now() - Date.parse(iso)) / 1000);
  if (seconds < 60) return "just now";
  if (seconds < 3600) return `${Math.floor(seconds / 60)}m ago`;
  if (seconds < 86400) return `${Math.floor(seconds / 3600)}h ago`;
  return formatDate(iso);
}

export function formatDate(iso: string | number): string {
  return new Date(iso).toLocaleString("en", { dateStyle: "medium", timeStyle: "short" });
}

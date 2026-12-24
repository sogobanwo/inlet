/** Middle truncation: both ends of a hash/address carry identifying info. */
export function middleTruncate(value: string, head = 6, tail = 4): string {
  if (value.length <= head + tail + 1) return value;
  return `${value.slice(0, head)}…${value.slice(-tail)}`;
}

/**
 * Base units -> padded display ("25000000000" @ 7 -> "2500.0000000").
 * Mirrors @inlet/sdk formatBaseUnits but keeps the full fraction so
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

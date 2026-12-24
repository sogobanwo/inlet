/**
 * Base-unit amount helpers. amount_raw is a decimal string covering the full
 * uint256 range, which exceeds Number safety — all arithmetic here is BigInt.
 */

const DIGITS = /^[0-9]+$/;

/** "25000000" @ 7 decimals -> "2.5". Trailing fraction zeros are trimmed. */
export function formatBaseUnits(raw: string, decimals: number): string {
  if (!DIGITS.test(raw)) throw new Error(`formatBaseUnits: not a base-unit string: ${raw}`);
  if (!Number.isInteger(decimals) || decimals < 0) throw new Error("formatBaseUnits: bad decimals");
  const v = BigInt(raw).toString(); // normalizes leading zeros
  if (decimals === 0) return v;
  const pad = v.padStart(decimals + 1, "0");
  const intPart = pad.slice(0, -decimals);
  const frac = pad.slice(-decimals).replace(/0+$/, "");
  return frac === "" ? intPart : `${intPart}.${frac}`;
}

/**
 * "1.5" @ 18 decimals -> "1500000000000000000". Rejects (never silently
 * truncates) fraction digits beyond `decimals`.
 */
export function parseToBaseUnits(display: string, decimals: number): string {
  if (!Number.isInteger(decimals) || decimals < 0) throw new Error("parseToBaseUnits: bad decimals");
  const m = /^([0-9]+)(?:\.([0-9]+))?$/.exec(display);
  if (!m) throw new Error(`parseToBaseUnits: not a decimal amount: ${display}`);
  const frac = m[2] ?? "";
  if (frac.length > decimals) {
    throw new Error(`parseToBaseUnits: ${display} has more than ${decimals} fraction digits`);
  }
  const units = BigInt(m[1]) * 10n ** BigInt(decimals) + BigInt(frac.padEnd(decimals, "0") || "0");
  return units.toString();
}

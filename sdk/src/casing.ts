/** snake_case -> camelCase, single segment. "created_at" -> "createdAt". */
function toCamel(key: string): string {
  return key.replace(/_([a-z0-9])/g, (_, c) => c.toUpperCase());
}

/**
 * Recursively rewrites object keys from the API's snake_case wire format
 * (matching this project's schema/webhook-payload convention, see
 * IMPLEMENTATION.md §8) into the camelCase this SDK's types declare.
 * Values are never touched — amount_raw stays a decimal string, not a
 * number, since it can exceed Number safety (see amounts.ts).
 */
export function snakeToCamelDeep(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(snakeToCamelDeep);
  if (value !== null && typeof value === "object") {
    const out: Record<string, unknown> = {};
    for (const [k, v] of Object.entries(value as Record<string, unknown>)) {
      out[toCamel(k)] = snakeToCamelDeep(v);
    }
    return out;
  }
  return value;
}

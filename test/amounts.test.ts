import assert from "node:assert/strict";
import { test } from "node:test";

import { formatBaseUnits, parseToBaseUnits } from "../src/index.js";

const UINT256_MAX = "115792089237316195423570985008687907853269984665640564039457584007913129639935";

test("uint256 max survives a round trip (the whole point of strings)", () => {
  const display = formatBaseUnits(UINT256_MAX, 18);
  assert.equal(parseToBaseUnits(display, 18), UINT256_MAX);
});

test("formatBaseUnits", () => {
  assert.equal(formatBaseUnits("25000000", 7), "2.5");
  assert.equal(formatBaseUnits("10000000", 7), "1");
  assert.equal(formatBaseUnits("1", 7), "0.0000001");
  assert.equal(formatBaseUnits("0", 7), "0");
  assert.equal(formatBaseUnits("42", 0), "42");
});

test("parseToBaseUnits", () => {
  assert.equal(parseToBaseUnits("1.5", 7), "15000000");
  assert.equal(parseToBaseUnits("0.0000001", 7), "1");
  assert.equal(parseToBaseUnits("1.5", 18), "1500000000000000000");
  assert.equal(parseToBaseUnits("42", 0), "42");
});

test("excess fraction digits are rejected, never truncated", () => {
  assert.throws(() => parseToBaseUnits("0.00000001", 7));
  assert.throws(() => parseToBaseUnits("1.123456789012345678901", 18));
});

test("garbage is rejected", () => {
  assert.throws(() => formatBaseUnits("1.5", 7));
  assert.throws(() => formatBaseUnits("-1", 7));
  assert.throws(() => parseToBaseUnits("1,5", 7));
  assert.throws(() => parseToBaseUnits("1e18", 0));
});

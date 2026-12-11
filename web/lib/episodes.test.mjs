import test from "node:test";
import assert from "node:assert/strict";
import { parseEpisodeNumbers } from "./episodes.ts";

test("exact episode parsing preserves gaps and canonical ordering", () => {
  assert.deepEqual(parseEpisodeNumbers("4, 1, 2"), [1, 2, 4]);
  assert.deepEqual(parseEpisodeNumbers(""), []);
  assert.deepEqual(parseEpisodeNumbers("  "), []);
  assert.deepEqual(parseEpisodeNumbers("100000"), [100000]);
});
test("exact episode parsing rejects ambiguous and excessive selections", () => {
  for (const value of ["0", "-1", "100001", "1,1", "1,01", "1.5", "1e2", "1/3", "1,", ",1", "1,,2", "+1", "x", "9".repeat(71000), Array(10001).fill("1").join(",")]) {
    assert.throws(() => parseEpisodeNumbers(value));
  }
});

test("explicit ranges expand inclusively without filling gaps", () => {
  assert.deepEqual(parseEpisodeNumbers("125, ۱–۱۲۰، ١٢٨-١٣٠, 132 — 132"), [
    ...Array.from({ length: 120 }, (_, i) => i + 1), 125, 128, 129, 130, 132,
  ]);
  assert.deepEqual(parseEpisodeNumbers(" 2 - 3, 10, 8−9 "), [2, 3, 8, 9, 10]);
  const limit = parseEpisodeNumbers("90001-100000");
  assert.equal(limit.length, 10_000);
  assert.equal(limit[0], 90001);
  assert.equal(limit.at(-1), 100000);
});

test("invalid and overlapping ranges do not produce a partial selection", () => {
  for (const value of ["3-1", "1-", "-3", "1–2–3", "2.5–3", "0-1", "100000-100001", "1-2, 2", "1-4,3–5", "۱–۳، ٢", "1-2,٢", "1;2", "1 2"]) {
    assert.throws(() => parseEpisodeNumbers(value));
  }
  assert.throws(() => parseEpisodeNumbers("1-10001"), /at most 10,000/);
  assert.throws(() => parseEpisodeNumbers("1-9999, 10001-10002"), /at most 10,000/);
});

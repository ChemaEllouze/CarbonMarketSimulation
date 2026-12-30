import assert from "node:assert/strict";
import test from "node:test";
import { createRunRows, describeEpisode, dropRepeatedRuns, EPISODE_TEXTS, parseRunName, parseTicks } from "../web/js/comparison-data.js";

test("sums up an episode with its mean prices and its gap to the real price", () => {
  const episode = { real: [10, 20], median: [12, 22], error: 2, controlError: 13.7 };
  assert.equal(describeEpisode(episode), "Mean price: €17.0 simulated, €15.0 real. Mean week-by-week gap: €2.0, against €13.7 for the control.");
});

test("has a title, a story and a control for each real episode", () => {
  for (const texts of Object.values(EPISODE_TEXTS)) {
    assert.ok(texts.title && texts.story && texts.control);
  }
});

test("reads prices and suspended turns from ticks.csv by column name and refuses a file without prices", () => {
  assert.deepEqual(parseTicks("turn,volume,price,fundamentalValue\n1,10,25,20\n2,0,26.5,20\n"), { prices: [25, 26.5], suspendedTurns: null });
  assert.deepEqual(parseTicks("price,isSuspended\n25,false\n26,true\n26,true\n"), { prices: [25, 26, 26], suspendedTurns: 2 });
  assert.throws(() => parseTicks("turn,volume\n1,10"), /price/);
});

test("splits run folder names, including numbered ones", () => {
  assert.deepEqual(parseRunName("2026-12-13_20h30_crisis-and-reform_seed2008_2"), { label: "crisis-and-reform", date: "2026-12-13 20:30, seed 2008" });
  assert.deepEqual(parseRunName("other"), { label: "other", date: "" });
});

test("compares the key indicators of the chosen runs", () => {
  const run = { prices: [60, 70, 80], suspendedTurns: 4, summary: { bubbles: [{}], crashes: [], maxDrawdown: 0.123, totalVolume: 30265, complianceRate: 0.67 } };
  const rows = Object.fromEntries(createRunRows([run, { prices: [50], suspendedTurns: null }]).map(({ label, values }) => [label, values]));
  assert.deepEqual(rows["Mean price"], ["€70.0", "€50.0"]);
  assert.deepEqual(rows["Final price"], ["€80.0", "€50.0"]);
  assert.deepEqual(rows.Bubbles, ["1", "—"]);
  assert.deepEqual(rows.Crashes, ["0", "—"]);
  assert.deepEqual(rows["Max drawdown"], ["12%", "—"]);
  assert.deepEqual(rows["Allowances traded"], ["30,265", "—"]);
  assert.deepEqual(rows["Suspended turns"], ["4", "—"]);
  assert.deepEqual(rows["Compliant industrials"], ["67%", "—"]);
});

test("keeps only the most recent of identical runs", () => {
  const params = { a: "x", b: "x", c: "y", d: undefined };
  assert.deepEqual(dropRepeatedRuns(["a", "b", "c", "d"], folder => params[folder]), ["a", "c", "d"]);
});

test("explains the gap with the real price for every episode", () => {
  for (const texts of Object.values(EPISODE_TEXTS)) {
    assert.ok(texts.gap.length > 40);
  }
});

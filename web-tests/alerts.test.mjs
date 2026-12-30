import assert from "node:assert/strict";
import test from "node:test";
import { detectAlert, recentDrop } from "../web/js/alerts.js";
import { ALERT_SECONDS, createAlertSound } from "../web/js/alert-sounds.js";

const run = (prices, deviations = []) => prices.map((price, index) => ({
  turn: index + 1,
  quote: { price },
  fundamentalValue: 20,
  indicators: { deviationFromFV: deviations[index] ?? 0 },
}));

test("measures the drop from the highest of the last ten turns", () => {
  assert.equal(recentDrop(run([100])), 0);
  assert.ok(Math.abs(recentDrop(run([100, 90, 80])) - 0.2) < 1e-9);
  assert.equal(recentDrop(run([100, ...Array(10).fill(80)])), 0);
});

test("alerts once when a crash crosses the threshold", () => {
  assert.equal(detectAlert([]), null);
  assert.equal(detectAlert(run([100, 95, 90, 84])), null);
  const alert = detectAlert(run([100, 95, 90, 84, 79]));
  assert.equal(alert.type, "crash");
  assert.match(alert.message, /21%/);
  assert.equal(detectAlert(run([100, 95, 90, 84, 79, 77])), null);
});

test("alerts once when a bubble has lasted ten turns", () => {
  const flat = count => Array(count).fill(30);
  const high = count => Array(count).fill(0.5);
  assert.equal(detectAlert(run(flat(9), high(9))), null);
  const alert = detectAlert(run(flat(10), high(10)));
  assert.equal(alert.type, "bubble");
  assert.match(alert.message, /50% above.*for 10 turns/);
  assert.equal(detectAlert(run(flat(11), high(11))), null);
});

test("puts the crash before the bubble", () => {
  assert.equal(detectAlert(run([...Array(9).fill(40), 31], Array(10).fill(0.6))).type, "crash");
});

test("alerts once when the circuit breaker halts the market", () => {
  const reports = run([50, 50, 50]);
  reports[2].isSuspended = true;
  assert.equal(detectAlert(reports).type, "breaker");
  reports.push({ ...reports[2], turn: 4 });
  assert.equal(detectAlert(reports), null);
});

test("gives each alert its own finance sound, short and without clicks", () => {
  const RATE = 22050;
  const peak = samples => samples.reduce((largest, value) => Math.max(largest, Math.abs(value)), 0);
  // Energy of each 50 ms slice.
  const energy = samples => {
    const slice = RATE / 20;
    const values = [];
    for (let start = 0; start + slice <= samples.length; start += slice) {
      values.push(samples.slice(start, start + slice).reduce((sum, value) => sum + value * value, 0));
    }
    return values;
  };
  const sounds = {};
  for (const type of ["bubble", "crash", "breaker"]) {
    const samples = createAlertSound(type, RATE);
    sounds[type] = samples;
    assert.equal(samples.length, Math.round(ALERT_SECONDS[type] * RATE));
    assert.ok(samples.every(Number.isFinite));
    assert.ok(peak(samples) > 0.5 && peak(samples) <= 0.81);
    // Smooth start and end.
    assert.ok(Math.abs(samples[0]) < 0.01 && Math.abs(samples.at(-1)) < 0.01);
  }
  // Crash: the final thud is lower than the first ticks.
  const zeroCrossings = samples => samples.reduce((count, value, index) => count + (index > 0 && (samples[index - 1] < 0) !== (value < 0) ? 1 : 0), 0);
  const crash = sounds.crash;
  assert.ok(zeroCrossings(crash.slice(Math.round(0.95 * RATE), Math.round(1.25 * RATE))) < zeroCrossings(crash.slice(0, Math.round(0.3 * RATE))));
  // Bell: it keeps ringing through the whole first second.
  assert.ok(energy(sounds.breaker).slice(0, 20).every(value => value > 0.01));
  // Cash register: the “ching” is louder than the end.
  const bubble = energy(sounds.bubble);
  assert.ok(Math.max(...bubble.slice(1, 5)) > 10 * bubble.at(-2));
  assert.throws(() => createAlertSound("panic", RATE), RangeError);
});

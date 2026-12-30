import assert from "node:assert/strict";
import test from "node:test";
import { createMockPriceSeries } from "./mock-data.js";

test("creates a deterministic series of 250 ordered turns", () => {
  const series = createMockPriceSeries();

  assert.deepEqual(series, createMockPriceSeries());
  assert.equal(series.length, 250);
  assert.ok(Object.isFrozen(series));
  assert.ok(Object.isFrozen(series[0]));

  series.forEach((point, index) => {
    assert.equal(point.turn, index + 1);
    assert.ok(Number.isFinite(point.price) && point.price > 0);
    assert.ok(Number.isFinite(point.fundamental) && point.fundamental > 0);
    assert.equal(typeof point.bubble, "boolean");
  });
});

test("keeps the moving average empty until it has 25 prices", () => {
  const series = createMockPriceSeries();

  assert.ok(series.slice(0, 24).every(point => point.movingAverage === null));

  for (let index = 24; index < series.length; index += 1) {
    const windowStart = index - 24;
    const windowTotal = series
      .slice(windowStart, index + 1)
      .reduce((total, point) => total + point.price, 0);
    const expected = Number((windowTotal / 25).toFixed(2));

    assert.ok(Number.isFinite(series[index].movingAverage));
    assert.equal(series[index].movingAverage, expected);
  }
});

test("marks one explicit 30-turn demo bubble interval", () => {
  const bubbleTurns = createMockPriceSeries()
    .filter(point => point.bubble)
    .map(point => point.turn);

  assert.deepEqual(
    bubbleTurns,
    Array.from({ length: 30 }, (_, index) => index + 121),
  );
});

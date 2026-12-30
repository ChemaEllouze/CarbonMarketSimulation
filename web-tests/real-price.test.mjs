import assert from "node:assert/strict";
import test from "node:test";
import { createLiveSnapshot } from "../web/js/live-data.js";
import { createCandlestickMarkup } from "../web/js/price-chart.js";
import { createRealComparisonItems, describeRealComparison } from "../web/js/real-price.js";

const plain = text => text.replace(/[  ]/g, " ");
const report = (turn, price, realPrice) => ({
  turn, quote: { turn, price, volume: 1 }, fundamentalValue: 0,
  ...(realPrice === undefined ? {} : { date: `2006-01-${String(turn).padStart(2, "0")}`, realPrice }),
});

test("shows nothing without real prices, and the message when the file is unreadable", () => {
  assert.equal(describeRealComparison([]), null);
  assert.equal(describeRealComparison([report(1, 20)]), null);
  assert.deepEqual(describeRealComparison([{ ...report(1, 20), realPriceError: "real price unavailable" }]), { error: "real price unavailable" });
});

test("compares the two prices turn by turn", () => {
  const comparison = describeRealComparison([report(1, 10, 8), report(2, 12, 16)]);
  assert.deepEqual(comparison, { date: "2006-01-02", real: 16, simulated: 12, gap: -4, meanGap: 3, correlation: null, ended: false });
  const items = Object.fromEntries(createRealComparisonItems(comparison).map(({ label, value }) => [label, plain(value)]));
  assert.deepEqual(items, { Date: "2 January 2006", Real: "€16.00", Simulated: "€12.00", Gap: "-€4.00 (-25%)", "Mean gap": "€3.00", Correlation: "—" });
});

test("gives a correlation from 20 turns on, and none for a flat price", () => {
  const rising = Array.from({ length: 20 }, (_, index) => report(index + 1, 10 + index, 30 + 2 * index));
  assert.ok(Math.abs(describeRealComparison(rising).correlation - 1) < 1e-9);
  assert.equal(describeRealComparison(rising.slice(0, 19)).correlation, null);
  assert.equal(describeRealComparison(rising.map(r => ({ ...r, realPrice: 5 }))).correlation, null);
});

test("keeps a real price of zero, and says when the real data is over", () => {
  const comparison = describeRealComparison([report(1, 1, 0), report(2, 1)]);
  assert.equal(comparison.real, 0);
  assert.equal(comparison.ended, true);
  const items = createRealComparisonItems(comparison);
  assert.equal(items[0].label, "Last real price");
  assert.equal(plain(items[3].value), "+€1.00", "no percentage of a zero price");
});

test("draws the real price up to the current turn, inside the scale", () => {
  const { priceSeries } = createLiveSnapshot([report(1, 20, 60), report(2, 21, 62), report(3, 22)]);
  assert.deepEqual(priceSeries.map(point => point.real), [60, 62, null]);
  const markup = createCandlestickMarkup(priceSeries);
  assert.equal(markup.match(/class="chart-real"/g).length, 1);
  assert.doesNotMatch(markup, /NaN|chart-real-tag/);
  assert.match(createCandlestickMarkup(priceSeries.slice(0, 2)), /Real 62.0/);
  assert.doesNotMatch(createCandlestickMarkup(priceSeries.map(point => ({ ...point, real: null }))), /chart-real/);
});

test("never overlaps the labels of the last price, the fundamental value and the real price", () => {
  for (const real of [20, 20.1, 19.9, 25, 15]) {
    const series = [1, 2].map(turn => ({ turn, price: 20, fundamental: 20, movingAverage: null, real }));
    const boxes = [...createCandlestickMarkup(series).matchAll(/-tag"><rect x="[\d.]+" y="([\d.]+)" width="[\d.]+" height="([\d.]+)"/g)].map(([, y, height]) => [Number(y), Number(y) + Number(height)]).sort((a, b) => a[0] - b[0]);
    assert.equal(boxes.length, 3);
    boxes.slice(1).forEach((box, index) => assert.ok(box[0] >= boxes[index][1], `${real}: ${JSON.stringify(boxes)}`));
  }
});

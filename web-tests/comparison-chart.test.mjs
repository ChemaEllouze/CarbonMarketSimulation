import assert from "node:assert/strict";
import test from "node:test";
import { chartGeometry, createLegend, createLineChart, niceStep } from "../web/js/comparison-chart.js";

test("uses round steps and a zero baseline that holds every value", () => {
  assert.equal(niceStep(100, 5), 20);
  assert.equal(niceStep(7, 5), 2);
  const { top, y } = chartGeometry([{ values: [10, 93] }]);
  assert.equal(top, 100);
  assert.ok(y(0) > y(93) && y(93) >= y(top));
  assert.ok(chartGeometry([{ values: [10], high: [180] }]).top >= 180);
});

test("draws one line per series and escapes names", () => {
  const series = [{ label: "<b>", color: "#fff", values: [1, 2], dash: true }, { label: "b", color: "#000", values: [2, 3, 4], low: [1, 2, 3], high: [3, 4, 5] }];
  const markup = createLineChart(series, [{ index: 0, label: "Year 1" }, { index: 9, label: "outside" }], "Price");
  assert.equal(markup.match(/class="line"/g).length, 2);
  assert.equal(markup.match(/class="band"/g).length, 1);
  assert.doesNotMatch(markup, /NaN|outside/);
  assert.match(createLegend(series), /&lt;b&gt;/);
  assert.match(createLineChart(series, [], "Price", 330), /viewBox="0 0 330 300"/);
  const years = Array.from({ length: 5 }, (_, year) => ({ index: year * 50, label: `Year ${year + 1}` }));
  const narrow = createLineChart([{ label: "a", color: "#fff", values: Array(250).fill(1) }], years, "Price", 240);
  assert.deepEqual(narrow.match(/Year \d/g), ["Year 1", "Year 3", "Year 5"]);
  assert.match(createLineChart([], [], "Price"), /No data/);
});

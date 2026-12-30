import assert from "node:assert/strict";
import test from "node:test";
import {
  aggregateCandles,
  createCandlestickMarkup,
  createPriceScale,
  FULL_VIEW,
  panChartView,
  resolveChartWindow,
  zoomChartView,
  describePriceChange,
  splitPrice,
  summarizePriceSeries,
} from "../web/js/price-chart.js";
import { createMockPriceSeries } from "./mock-data.js";

test("aggregates 250 turns into 50 five-turn candles", () => {
  const series = createMockPriceSeries();
  const candles = aggregateCandles(series);

  assert.equal(candles.length, 50);
  assert.deepEqual(candles[0], {
    startTurn: 1,
    endTurn: 5,
    open: series[0].price,
    close: series[4].price,
    high: Math.max(...series.slice(0, 5).map(point => point.price)),
    low: Math.min(...series.slice(0, 5).map(point => point.price)),
    volume: series.slice(0, 5).reduce((total, point) => total + (point.volume ?? 0), 0),
  });
  assert.equal(candles.at(-1).endTurn, 250);
  assert.equal(candles.at(-1).close, series.at(-1).price);
});

test("keeps a final partial candle for one to four turns", () => {
  const series = createMockPriceSeries();

  for (let turnCount = 1; turnCount <= 4; turnCount += 1) {
    const partialSeries = series.slice(0, turnCount);
    const [candle] = aggregateCandles(partialSeries);

    assert.equal(aggregateCandles(partialSeries).length, 1);
    assert.equal(candle.open, partialSeries[0].price);
    assert.equal(candle.close, partialSeries.at(-1).price);
    assert.equal(candle.high, Math.max(...partialSeries.map(point => point.price)));
    assert.equal(candle.low, Math.min(...partialSeries.map(point => point.price)));
    assert.doesNotMatch(createCandlestickMarkup(partialSeries), /NaN|Infinity/);
  }
});

test("never puts a negative price on the scale when all values are positive", () => {
  const scale = createPriceScale([0, 25, 100]);
  assert.equal(scale.minimum, 0);
  assert.equal(scale.maximum, 105);
  const zero = createPriceScale([0]);
  assert.equal(zero.minimum, 0);
  assert.ok(zero.maximum > 0);
});

test("creates finite scales for single and constant prices", () => {
  assert.equal(createPriceScale([]), null);

  for (const values of [[42], [42, 42, 42]]) {
    const scale = createPriceScale(values);

    assert.ok(scale.maximum > scale.minimum);
    assert.ok(Number.isFinite(scale.map(values[0])));
    assert.ok(Number.isFinite(scale.map(scale.minimum)));
    assert.ok(Number.isFinite(scale.map(scale.maximum)));
  }
});

test("draws the mockup grid and one SVG candle per five-turn block", () => {
  const markup = createCandlestickMarkup(createMockPriceSeries());
  const candleCount = [...markup.matchAll(/<g class="candle-(?:up|down)">/g)].length;
  const grid = markup.match(/<g class="chart-grid"[^>]*>(.*?)<\/g>/)?.[1] ?? "";
  const gridY = [...grid.matchAll(/y1="([\d.]+)"/g)].map(match => Number(match[1]));

  assert.equal(candleCount, 50);
  assert.equal(gridY.length, 6);
  assert.equal(gridY[0], 16);
  assert.equal(gridY.at(-1), 400);
  assert.match(markup, /width="11"/);
  assert.doesNotMatch(markup, />Tour<\/text>/);
  assert.doesNotMatch(markup, /NaN|Infinity/);
});

test("plots fundamental and moving average on a shared price scale", () => {
  const series = [
    { turn: 1, price: 10, fundamental: 100, movingAverage: null, bubble: false },
    { turn: 2, price: 12, fundamental: 110, movingAverage: null, bubble: false },
    { turn: 3, price: 14, fundamental: null, movingAverage: 130, bubble: false },
    { turn: 4, price: 16, fundamental: 120, movingAverage: 140, bubble: false },
  ];
  const markup = createCandlestickMarkup(series);
  const fundamentalPath = markup.match(/<path class="chart-fv" d="([^"]+)"/)?.[1];
  const movingAveragePath = markup.match(/<path class="chart-ma" d="([^"]+)"/)?.[1];

  assert.ok(fundamentalPath);
  assert.ok(movingAveragePath);
  assert.equal((fundamentalPath.match(/M /g) ?? []).length, 2);
  assert.match(markup, />146.50<\/text>/);
  assert.match(markup, /class="chart-fv"/);
  assert.match(markup, /class="chart-ma"/);
});

test("plots the same price series used for the card summary", () => {
  const series = createMockPriceSeries();
  const summary = summarizePriceSeries(series);
  const markup = createCandlestickMarkup(series);
  const pricePath = markup.match(/<path class="chart-line" d="([^"]+)"/)?.[1];
  const plottedPoints = pricePath?.match(/[ML] /g)?.length;
  const referencePrice = series[series.length - 21].price;
  const scaleValues = series.flatMap(point => [point.price, point.fundamental, point.movingAverage])
    .filter(Number.isFinite);
  const scale = createPriceScale(scaleValues);
  const finalPoint = pricePath?.match(/L ([\d.]+) ([\d.]+)$/);

  assert.equal(summary.currentPrice, series.at(-1).price);
  assert.equal(summary.annualHigh, Math.max(...series.map(point => point.price)));
  assert.equal(summary.annualLow, Math.min(...series.map(point => point.price)));
  assert.equal(summary.fundamental, series.at(-1).fundamental);
  assert.equal(summary.change20Turns, ((summary.currentPrice - referencePrice) / referencePrice) * 100);
  assert.equal(plottedPoints, series.length);
  assert.equal(Number(finalPoint?.[1]), 1050.5);
  assert.equal(Number(finalPoint?.[2]), Number(scale.map(summary.currentPrice).toFixed(3)));
});

test("omits a 20-turn change when the series is too short", () => {
  const summary = summarizePriceSeries(createMockPriceSeries().slice(0, 20));

  assert.equal(summary.change20Turns, null);
});

test("does not plot moving-average points during its null warm-up", () => {
  const markup = createCandlestickMarkup(createMockPriceSeries());
  const movingAveragePath = markup.match(/<path class="chart-ma" d="([^"]+)"/)?.[1];
  const pointCount = movingAveragePath?.match(/[ML] /g)?.length;

  assert.equal(pointCount, 226);
});

test("shades only explicit bubble annotations and separates distinct periods", () => {
  const series = [
    { turn: 1, price: 10, fundamental: 10, movingAverage: null, bubble: false },
    { turn: 2, price: 200, fundamental: 10, movingAverage: null, bubble: true },
    { turn: 3, price: 10, fundamental: 10, movingAverage: null, bubble: true },
    { turn: 4, price: 200, fundamental: 10, movingAverage: null, bubble: false },
    { turn: 5, price: 10, fundamental: 10, movingAverage: null, bubble: true },
  ];
  const markup = createCandlestickMarkup(series);
  const bubbleCount = [...markup.matchAll(/class="chart-bubble"/g)].length;

  assert.equal(bubbleCount, 2);
});

test("does not shade turns without a bubble annotation", () => {
  const series = [
    { turn: 1, price: 10, fundamental: 10, movingAverage: null, bubble: false },
    { turn: 2, price: 200, fundamental: 10, movingAverage: null, bubble: false },
  ];

  assert.doesNotMatch(createCandlestickMarkup(series), /class="chart-bubble"/);
});

test("shows a readable empty state without drawing invalid coordinates", () => {
  const markup = createCandlestickMarkup([]);

  assert.match(markup, /No price data to display/);
  assert.doesNotMatch(markup, /NaN|Infinity/);
});

function shortSeries(overrides = []) {
  return Array.from({ length: 10 }, (_, index) => ({
    turn: index + 1,
    price: 50 + index,
    volume: 0,
    fundamental: 30,
    movingAverage: null,
    bubble: false,
    ...overrides[index],
  }));
}

test("draws one volume bar per traded candle, the largest 60 px high", () => {
  const series = shortSeries([{ volume: 100 }, { volume: 200 }, {}, {}, {}, { volume: 600 }]);
  const markup = createCandlestickMarkup(series);
  const bars = [...markup.matchAll(/<rect class="volume-(up|down)" x="[\d.]+" y="([\d.]+)" width="11" height="([\d.]+)"/g)];

  assert.equal(bars.length, 2);
  assert.deepEqual(bars.map(bar => Number(bar[3])), [30, 60]);
  assert.deepEqual(bars.map(bar => Number(bar[2]) + Number(bar[3])), [470, 470]);
  assert.doesNotMatch(createCandlestickMarkup(shortSeries()), /class="volume-/);
});

test("labels the last price and the fundamental value on the right", () => {
  const markup = createCandlestickMarkup(shortSeries());

  assert.match(markup, /<g class="chart-price-tag">.*?>59.00<\/text>/);
  assert.match(markup, /<g class="chart-fundamental-tag">.*?>FV 30.0<\/text>/);
  assert.match(markup, /<line class="chart-last-line" x1="0" y1="([\d.]+)" x2="1056" y2="\1"\/>/);
  assert.match(markup, /<circle class="chart-last-dot" cx="1050.5"/);
  const withoutFundamental = shortSeries([{}, {}, {}, {}, {}, {}, {}, {}, {}, { fundamental: null }]);
  assert.doesNotMatch(createCandlestickMarkup(withoutFundamental), /chart-fundamental-tag/);
});

test("moves the fundamental tag away when it would cover the price tag", () => {
  const series = shortSeries([{}, {}, {}, {}, {}, {}, {}, {}, {}, { fundamental: 58.9 }]);
  const markup = createCandlestickMarkup(series);
  const centerOf = tag => {
    const rect = markup.match(new RegExp(`<g class="${tag}"><rect [^>]*y="([\\d.]+)"[^>]*height="([\\d.]+)"`));
    return Number(rect[1]) + Number(rect[2]) / 2;
  };
  const priceCenter = centerOf("chart-price-tag");
  const fundamentalCenter = centerOf("chart-fundamental-tag");

  assert.ok(Math.abs(fundamentalCenter - priceCenter - 24) < 0.6);
});

test("does not write a price tick under the last-price tag", () => {
  const markup = createCandlestickMarkup(shortSeries());
  const ticks = [...(markup.match(/<g class="chart-axis"[^>]*>(.*?)<\/g>/)?.[1] ?? "").matchAll(/>([\d.]+)<\/text>/g)]
    .map(match => match[1]);

  assert.deepEqual(ticks, ["54.07", "47.69", "41.31", "34.93", "28.55"]);
});

test("splits the big price into whole part and cents", () => {
  assert.deepEqual(splitPrice(93.79), { whole: "93", fraction: ".79" });
  assert.deepEqual(splitPrice(25), { whole: "25", fraction: ".00" });
  assert.deepEqual(splitPrice(1234.5), { whole: "1,234", fraction: ".50" });
});

test("describes the 20-turn change badge", () => {
  assert.deepEqual(describePriceChange(18.14), { text: "▲ +18.14%", direction: "up" });
  assert.deepEqual(describePriceChange(-3.2), { text: "▼ -3.20%", direction: "down" });
  assert.deepEqual(describePriceChange(0.001), { text: "0.00%", direction: null });
  assert.deepEqual(describePriceChange(null), { text: "—", direction: null });
});

test("draws the wicks from the traded extremes, beyond the candle body", () => {
  const series = shortSeries([{ high: 57, low: 48.5 }, { high: 51, low: 46 }]);
  const [candle] = aggregateCandles(series);
  assert.deepEqual([candle.open, candle.close, candle.high, candle.low], [50, 54, 57, 46]);
  const [, top, bottom, bodyTop, bodyHeight] = createCandlestickMarkup(series)
    .match(/<g class="candle-up"><line x1="[\d.]+" y1="([\d.]+)" x2="[\d.]+" y2="([\d.]+)"\/><rect x="[\d.]+" y="([\d.]+)" width="11" height="([\d.]+)"/)
    .map(Number);
  assert.ok(top < bodyTop && bottom > bodyTop + bodyHeight);
});

test("narrows the candles so hundreds of them never overlap", () => {
  const series = Array.from({ length: 1750 }, (_, index) => ({ turn: index + 1, price: 50 + (index % 7) }));
  const width = Number(createCandlestickMarkup(series).match(/<rect x="[\d.]+" y="[\d.]+" width="([\d.]+)"/)[1]);
  assert.ok(width < 1056 / 350 && width >= 1);
});

test("zooms around the pointer and keeps candles aligned", () => {
  assert.deepEqual(resolveChartWindow(250, FULL_VIEW), { start: 0, end: 250, live: true });
  const live = zoomChartView(250, FULL_VIEW, 0.5, 1);
  assert.deepEqual(live, { span: 125, end: null });
  assert.deepEqual(resolveChartWindow(263, live), { start: 135, end: 263, live: true });
  const middle = zoomChartView(250, FULL_VIEW, 0.4, 0.5);
  assert.deepEqual(resolveChartWindow(250, middle), { start: 75, end: 175, live: false });
  assert.equal(resolveChartWindow(251, middle).start, 75);
  assert.equal(zoomChartView(250, { span: 30, end: null }, 0.1, 1).span, 25);
  assert.equal(zoomChartView(250, live, 4, 1), FULL_VIEW);
});

test("pans inside the simulation and rejoins the live edge", () => {
  const view = { span: 100, end: null };
  assert.deepEqual(panChartView(250, view, -40), { span: 100, end: 210 });
  assert.deepEqual(panChartView(250, view, -999), { span: 100, end: 100 });
  assert.deepEqual(panChartView(250, { span: 100, end: 210 }, 60), { span: 100, end: null });
  assert.equal(panChartView(250, FULL_VIEW, -40), FULL_VIEW);
  assert.doesNotMatch(createCandlestickMarkup(shortSeries(), { live: false }), /chart-last-price|chart-price-tag/);
});

test("fits the scale to prices when zoomed and points to the fundamental value", () => {
  const full = createCandlestickMarkup(shortSeries());
  const zoomed = createCandlestickMarkup(shortSeries(), { zoomed: true });
  assert.match(full, />28.55<\/text>/);
  assert.doesNotMatch(zoomed, />28.55<\/text>/);
  assert.match(full, />FV 30.0<\/text>/);
  assert.match(zoomed, />FV 30.0 ↓<\/text>/);
  assert.match(zoomed, /class="overlays"[^>]*clip-path/);
});

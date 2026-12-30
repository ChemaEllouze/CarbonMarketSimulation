import assert from "node:assert/strict";
import test from "node:test";
import {
  calculateCumulativeDepth,
  calculateMarketIndicators,
  calculateSpread,
  createAgentHeatmapMarkup,
  createOrderBookMarkup,
  createTransactionsMarkup,
  createSparklineMarkup,
  describeSpread,
  createRegulatorEventsMarkup,
  createWealthMarkup,
  formatEuroCompact,
  formatKpiValues,
  formatPnl,
  heatTileColor,
  formatCompactQuantity,
} from "../web/js/dashboard.js";

test("renders the agent heatmap grouped by type like the mockup", () => {
  const agents = [
    { id: "industrial-1", type: "industrial", label: "Cement plant #1", pnl: -18.3 },
    { id: "industrial-2", type: "industrial", label: "Steel mill #2", pnl: -6.4 },
    { id: "trend-1", type: "trend", label: "Trend follower 1", pnl: 33.5 },
    { id: "trend-2", type: "trend", label: "Trend follower 2", pnl: 35.5 },
    { id: "marketmaker-1", type: "marketmaker", label: "Market maker 1", pnl: 11.6 },
    { id: "marketmaker-2", type: "marketmaker", label: "Market maker 2", pnl: 12.1 },
    { id: "random-1", type: "random", label: "Random trader 1", pnl: 4.2 },
    { id: "random-6", type: "random", label: "Random trader 6", pnl: -0.3 },
  ];
  const markup = createAgentHeatmapMarkup(agents);

  assert.equal((markup.match(/class="heat-tile"/g) ?? []).length, agents.length);
  const titles = [...markup.matchAll(/<i class="heat-dot (\w+)" aria-hidden="true"><\/i>([^<]+)</g)]
    .map(match => `${match[1]}:${match[2]}`);
  assert.deepEqual(titles, ["green:Industrials", "violet:Trend followers", "cyan:Market makers", "amber:Random traders"]);
  assert.match(markup, /style="background: rgba\(207, 111, 99, 0.579\)" title="Cement plant #1: −18.3% since turn 1"[^>]*><span class="heat-name">Cement plant<\/span><strong class="heat-pnl">−18.3%<\/strong>/);
  assert.match(markup, /aria-label="Trend follower 1: \+33.5% since turn 1"/);
});

test("renders a readable empty heatmap and escapes agent labels", () => {
  assert.match(createAgentHeatmapMarkup([]), /role="status"/);
  assert.match(createAgentHeatmapMarkup(null), /Agent performance unavailable/);

  const markup = createAgentHeatmapMarkup([{ id: "industrial-1", type: "industrial", label: "<script>", pnl: null }]);
  assert.doesNotMatch(markup, /<script>/);
  assert.match(markup, /&lt;script&gt;/);
  assert.match(markup, /N\/A/);
  assert.doesNotMatch(markup, /Market makers/);

  assert.throws(() => createAgentHeatmapMarkup("invalid"), TypeError);
  assert.throws(() => createAgentHeatmapMarkup([{ id: "x", type: "unknown", label: "X", pnl: 0 }]), TypeError);

  const twins = createAgentHeatmapMarkup([
    { id: "industrial-1", type: "industrial", label: "Steel mill #1", pnl: 1 },
    { id: "industrial-2", type: "industrial", label: "Steel mill #2", pnl: 2 },
    { id: "industrial-3", type: "industrial", label: "Lime #3", pnl: 3 },
  ]);
  const names = [...twins.matchAll(/class="heat-name">([^<]+)</g)].map(match => match[1]);
  assert.deepEqual(names, ["Steel mill #1", "Steel mill #2", "Lime"]);
});

test("colours heatmap tiles with the mockup's opacity scale", () => {
  assert.equal(heatTileColor(4.2), "rgba(127, 176, 133, 0.241)");
  assert.equal(heatTileColor(11.6), "rgba(127, 176, 133, 0.418)");
  assert.equal(heatTileColor(-19.2), "rgba(207, 111, 99, 0.601)");
  assert.equal(heatTileColor(-0.3), "rgba(207, 111, 99, 0.147)");
  assert.equal(heatTileColor(33.5), "rgba(127, 176, 133, 0.74)");
  assert.equal(heatTileColor(0.04), "rgba(236, 235, 228, 0.06)");
  assert.equal(heatTileColor(null), "rgba(236, 235, 228, 0.06)");
  assert.equal(formatPnl(33.5), "+33.5%");
  assert.equal(formatPnl(-0.3), "−0.3%");
  assert.equal(formatPnl(0.04), "0.0%");
  assert.equal(formatPnl(null), "N/A");
});

test("calculates cumulative depth from the best level outward", () => {
  const levels = [
    { price: 85, quantity: 100 },
    { price: 84, quantity: 250 },
    { price: 83, quantity: 400 },
  ];

  assert.deepEqual(calculateCumulativeDepth(levels), [
    { price: 85, quantity: 100, cumulative: 100 },
    { price: 84, quantity: 250, cumulative: 350 },
    { price: 83, quantity: 400, cumulative: 750 },
  ]);
});

test("calculates a positive spread from the best bid and ask", () => {
  const spread = calculateSpread({
    bids: [{ price: 85, quantity: 100 }, { price: 84, quantity: 200 }],
    asks: [{ price: 85.18, quantity: 100 }, { price: 85.34, quantity: 200 }],
  });

  assert.equal(spread, 0.18);
  assert.equal(calculateSpread({ bids: [], asks: [] }), null);
  assert.equal(calculateSpread({ bids: [{ price: 85 }], asks: [{ price: 84 }] }), -1);
});

const designBook = {
  bids: [{ price: 93.56, quantity: 2722 }, { price: 93.46, quantity: 1601 }, { price: 92.73, quantity: 756 }],
  asks: [{ price: 94.03, quantity: 2208 }, { price: 94.13, quantity: 1483 }, { price: 94.85, quantity: 6649 }],
};

test("renders bids on the left and asks on the right, best prices next to each other", () => {
  const markup = createOrderBookMarkup(designBook, { price: 93.79, change: 0.92 });
  const prices = [...markup.matchAll(/<span class="price">([^<]+)<\/span>/g)].map(match => match[1]);
  const cumulative = [...markup.matchAll(/<span class="cumulative">([^<]+)<\/span>/g)].map(match => match[1]);

  assert.deepEqual(prices, ["93.56", "93.46", "92.73", "94.03", "94.13", "94.85"]);
  assert.deepEqual(cumulative, ["2.7k", "4.3k", "5.1k", "2.2k", "3.7k", "10.3k"]);
  assert.ok(markup.indexOf('class="book-last"') < markup.indexOf('class="book-side bid-side"'));
  assert.ok(markup.indexOf('class="book-side bid-side"') < markup.indexOf('class="book-side ask-side"'));
  assert.match(markup, /<span>TOTAL<\/span><span>QTY<\/span><span>BID €<\/span>/);
  assert.match(markup, /<span>ASK €<\/span><span>QTY<\/span><span>TOTAL<\/span>/);
  assert.match(markup, /<strong class="book-last-price up">93.79 ↑<\/strong>/);
  assert.match(markup, /Spread €0.47 · 0.50%/);
  assert.doesNotMatch(markup, /NaN|Infinity/);
});

test("mirrors the columns: price is the inner column on both sides", () => {
  const markup = createOrderBookMarkup(designBook);
  const row = side => markup.match(new RegExp(`<div class="book-row ${side}-row">(.*?)</div>`))[1];
  assert.ok(row("bid").indexOf('class="cumulative"') < row("bid").indexOf('class="price"'));
  assert.ok(row("ask").indexOf('class="price"') < row("ask").indexOf('class="cumulative"'));
});

test("sizes depth bars as a share of the largest cumulative depth", () => {
  const markup = createOrderBookMarkup(designBook, null);
  const widths = [...markup.matchAll(/style="width: ([\d.]+)%" class="depth-bar"/g)].map(match => Number(match[1]));
  assert.deepEqual(widths, [26.3, 41.8, 49.1, 21.4, 35.7, 100]);
});

test("keeps the non-empty side of a one-sided order book", () => {
  const markup = createOrderBookMarkup({ bids: [], asks: [{ price: 85, quantity: 100 }] }, { price: 84, change: -1 });
  assert.match(markup, /No buy orders/);
  assert.match(markup, /<span class="price">85.00<\/span>/);
  assert.match(markup, /Spread —/);
  assert.match(markup, /<strong class="book-last-price down">84.00 ↓<\/strong>/);
  const empty = createOrderBookMarkup({ bids: [], asks: [] });
  assert.match(empty, /No sell orders/);
  assert.match(empty, /<strong class="book-last-price">—<\/strong>/);
});

test("shows the spread of the residual order book, or a dash when one side is empty", () => {
  const residual = { bids: [{ price: 24.9, quantity: 10 }], asks: [{ price: 25, quantity: 5 }] };
  assert.match(createOrderBookMarkup(residual), /Spread €0.10/);
  assert.match(createOrderBookMarkup({ bids: [], asks: residual.asks }), /Spread —/);
  assert.doesNotMatch(createOrderBookMarkup(residual), /Crossed orders/);
});

test("describes the spread in euros and as a share of the mid price", () => {
  const spread = describeSpread(designBook);
  assert.equal(spread.spread, 0.47);
  assert.ok(Math.abs(spread.percent - 0.47 / 93.795 * 100) < 1e-9);
  assert.equal(describeSpread({ bids: [], asks: designBook.asks }), null);
});

test("renders transactions newest first, coloured by the tick rule", () => {
  const markup = createTransactionsMarkup([
    { turn: 1479, buyer: "trend-2", seller: "industrial-8", price: 92.82, quantity: 1030, buyerLabel: "Trend follower 2", sellerLabel: "Refinery #8" },
    { turn: 1480, buyer: "random-8", seller: "random-3", price: 93.02, quantity: 1646 },
    { turn: 1480, buyer: "marketmaker-2", seller: "industrial-4", price: 93.02, quantity: 120 },
    { turn: 1481, buyer: "industrial-2", seller: "industrial-8", price: 92.9, quantity: 212 },
    { turn: 1481, buyer: "random-3", seller: "trend-2", price: 92.9, quantity: 1775 },
  ]);
  const rows = [...markup.matchAll(/<tr class="([^"]+)"/g)].map(match => match[1]);

  assert.deepEqual(rows, ["trade-down flash-1", "trade-down flash-2", "trade-up", "trade-up", "trade-up"]);
  assert.match(markup, /<td class="trade-price">92.90<\/td><td class="trade-quantity">1,775<\/td>/);
  assert.match(markup, />Trend follower 2 → Refinery #8</);
  assert.match(markup, />random-8 → random-3</);
  assert.match(markup, /<tr class="trade-up" data-buyer="random-8" data-seller="random-3">/);
  assert.doesNotMatch(markup, /NaN|Infinity|€/);
});

test("flashes at most the three newest trades of the latest turn", () => {
  const trades = Array.from({ length: 5 }, (_, index) => ({ turn: 7, buyer: "a", seller: "b", price: 25 + index, quantity: 1 }));
  const flashes = [...createTransactionsMarkup(trades).matchAll(/flash-(\d)/g)].map(match => match[1]);
  assert.deepEqual(flashes, ["1", "2", "3"]);
});

test("renders an accessible empty transaction state", () => {
  const markup = createTransactionsMarkup([]);

  assert.match(markup, /<tr>/);
  assert.match(markup, /colspan="4"/);
  assert.match(markup, /No recent trades/);
});

test("escapes transaction participant names", () => {
  const markup = createTransactionsMarkup([{
    turn: 250,
    buyer: "<Buyer>",
    seller: "Seller & Co",
    price: 85.88,
    quantity: 420,
  }]);

  assert.match(markup, /&lt;Buyer&gt;/);
  assert.match(markup, /Seller &amp; Co/);
});

test("reads known market indicators from a complete demo snapshot", () => {
  const snapshot = {
    indicators: {
      deviationFromFundamental: 0,
      volatility: 0,
      maxDrawdown: 0,
    },
    quoteVolume: 750,
    averageSpread: 0.2,
    regulation: { allowancesInCirculation: 1950000 },
  };

  const indicators = calculateMarketIndicators(snapshot);

  assert.equal(indicators.fundamentalGap, 0);
  assert.equal(indicators.volatility, 0);
  assert.equal(indicators.volume, 750);
  assert.equal(indicators.averageSpread, 0.2);
  assert.equal(indicators.drawdown, 0);
  assert.equal(indicators.circulatingAllowances, 1950000);
});

test("reads drawdown and a non-zero fundamental gap", () => {
  const snapshot = {
    indicators: {
      deviationFromFundamental: 0.375,
      volatility: null,
      maxDrawdown: 0.25,
    },
    quoteVolume: null,
    averageSpread: null,
    regulation: { allowancesInCirculation: null },
  };

  const indicators = calculateMarketIndicators(snapshot);

  assert.equal(indicators.fundamentalGap, 37.5);
  assert.equal(indicators.drawdown, 25);
  assert.equal(indicators.volume, null);
  assert.equal(indicators.averageSpread, null);
  assert.equal(indicators.circulatingAllowances, null);
});

test("returns unavailable values for missing reference data", () => {
  const indicators = calculateMarketIndicators({
    indicators: {},
  });

  assert.equal(indicators.fundamentalGap, null);
  assert.equal(indicators.volatility, null);
  assert.equal(indicators.volume, null);
  assert.equal(indicators.averageSpread, null);
  assert.equal(indicators.circulatingAllowances, null);
});

test("formats ticker quantities like the mockup", () => {
  assert.equal(formatCompactQuantity(0), "0");
  assert.equal(formatCompactQuantity(374), "374");
  assert.equal(formatCompactQuantity(55400), "55.4k");
  assert.equal(formatCompactQuantity(785000), "785.0k");
  assert.equal(formatCompactQuantity(1950000), "1.95M");
  assert.equal(formatCompactQuantity(999960), "1.00M");
  assert.equal(formatCompactQuantity(null), "N/A");
  assert.throws(() => formatCompactQuantity(-1), TypeError);
  assert.throws(() => formatCompactQuantity(Number.NaN), TypeError);
});

test("writes each KPI value and colour like the mockup", () => {
  const kpis = formatKpiValues({
    fundamentalGap: 4.1,
    volatility: 1.25,
    volume: 55400,
    averageSpread: 0.46,
    drawdown: 36.5,
    circulatingAllowances: 811100,
    msrReserve: 4000,
  });

  assert.deepEqual(Object.fromEntries(kpis), {
    fundamentalGap: { text: "+4.1%", tone: "up" },
    volatility: { text: "1.25%", tone: null },
    volume: { text: "55.4k", tone: null },
    averageSpread: { text: "€0.46", tone: null },
    drawdown: { text: "−36.5%", tone: "down" },
    circulatingAllowances: { text: "811.1k", tone: "amber" },
    msrReserve: { text: "4.0k", tone: null },
  });
});

test("colours a negative gap in red and shows N/A for missing values", () => {
  const kpis = formatKpiValues({
    fundamentalGap: -12.34,
    volatility: null,
    volume: null,
    averageSpread: null,
    drawdown: 0,
    circulatingAllowances: null,
    msrReserve: null,
  });

  assert.deepEqual(kpis.get("fundamentalGap"), { text: "−12.3%", tone: "down" });
  assert.deepEqual(kpis.get("drawdown"), { text: "0.0%", tone: null });
  assert.deepEqual(kpis.get("volatility"), { text: "N/A", tone: null });
  assert.deepEqual(kpis.get("circulatingAllowances"), { text: "N/A", tone: null });
});

test("draws a sparkline from the oldest to the latest value", () => {
  const markup = createSparklineMarkup([10, null, 30, 20], "volume");
  const line = markup.match(/class="sparkline-line" d="([^"]+)"/)[1];

  assert.equal(line, "M0 38 L57.3 2 L86 20");
  assert.match(markup, /<circle class="sparkline-dot" cx="86" cy="20" r="2.5"\/>/);
  assert.match(markup, /fill="url\(#sparkline-volume\)" d="M0 38 L57.3 2 L86 20 L86 40 L0 40 Z"/);
  assert.match(createSparklineMarkup([5, 5, 5], "flat"), /d="M0 20 L43 20 L86 20"/);
  assert.equal(createSparklineMarkup([7], "one"), "");
  assert.equal(createSparklineMarkup([null, null], "none"), "");
});

test("ranks agent types by wealth change around a centred zero bar", () => {
  const markup = createWealthMarkup([
    { type: "industrial", wealth: 3489.26e6, change: 3.06 },
    { type: "trend", wealth: 1459.75e6, change: 18.12 },
    { type: "random", wealth: 308.82e6, change: -0.83 },
  ]);
  const fills = [...markup.matchAll(/class="wealth-fill (up|down)" style="width: ([\d.]+)%"/g)].map(match => `${match[1]} ${match[2]}`);

  assert.deepEqual(fills, ["up 8.44", "up 50", "down 2.29"]);
  assert.match(markup, /<span class="wealth-value">€3,489.26M<\/span><strong class="wealth-change up">\+3.06%<\/strong>/);
  assert.match(markup, /<strong class="wealth-change down">−0.83%<\/strong>/);
  assert.deepEqual([...markup.matchAll(/class="wealth-name">([^<]+)/g)].map(match => match[1]), ["Industrials", "Trend followers", "Random traders"]);
  assert.doesNotMatch(createWealthMarkup([{ type: "marketmaker", wealth: 10, change: null }]), /wealth-fill/);
  assert.match(createWealthMarkup([]), /Wealth unavailable/);
  assert.throws(() => createWealthMarkup([{ type: "regulator", wealth: 1, change: 0 }]), TypeError);
});

test("writes wealth like the mockup", () => {
  assert.equal(formatEuroCompact(3489.26e6), "€3,489.26M");
  assert.equal(formatEuroCompact(102350), "€102.35k");
  assert.equal(formatEuroCompact(812.4), "€812.40");
  assert.equal(formatEuroCompact(-34930), "−€34.93k");
  assert.equal(formatEuroCompact(-12.5), "−€12.50");
  assert.equal(formatEuroCompact(Number.NaN), "N/A");
});

test("renders regulator events with their icon and major flag", () => {
  const markup = createRegulatorEventsMarkup([
    { turn: 1483, type: "auction", major: false, title: "Auction cleared", message: "9,400 EUA sold at €93.79 by the regulator (R11-R12)." },
    { turn: 1478, type: "circuitBreaker", major: true, title: "Circuit breaker triggered", message: "<b>" },
  ]);
  assert.match(markup, /<article class="feed-item" data-major="false"><span class="feed-icon cyan" aria-hidden="true"><img src="assets\/icon-gavel.svg"/);
  assert.match(markup, /<strong>Auction cleared<\/strong><span>T1483<\/span>/);
  assert.match(markup, /data-major="true"><span class="feed-icon amber"[^>]*><img src="assets\/icon-shield.svg"/);
  assert.match(markup, /&lt;b&gt;/);
  assert.match(createRegulatorEventsMarkup([]), /No events/);
  assert.throws(() => createRegulatorEventsMarkup([{ turn: 1, type: "unknown" }]), TypeError);
});

import assert from "node:assert/strict";
import test from "node:test";
import {
  calculateMarketIndicators,
  createOrderBookMarkup,
  createRegulatorEventsMarkup,
  createWealthMarkup,
  createAgentHeatmapMarkup,
  createTransactionsMarkup,
} from "../web/js/dashboard.js";
import { createLiveSnapshot, describeAgent, describeBubble, detectBubbles, percentChange } from "../web/js/live-data.js";
import { createCandlestickMarkup, summarizePriceSeries } from "../web/js/price-chart.js";

function report(turn, overrides = {}) {
  return {
    turn,
    year: 1,
    quote: { turn, price: 25, volume: 0 },
    trades: null,
    lastBids: null,
    lastAsks: null,
    fundamentalValue: 60,
    isSuspended: false,
    circulatingAllowances: 900,
    indicators: null,
    ...overrides,
  };
}

test("returns an empty live snapshot before the first turn", () => {
  const snapshot = createLiveSnapshot([]);

  assert.equal(snapshot.turn, null);
  assert.deepEqual(snapshot.priceSeries, []);
  assert.deepEqual(snapshot.orderBook, { bids: [], asks: [] });
  assert.deepEqual(snapshot.transactions, []);
  assert.equal(snapshot.quoteVolume, null);
  assert.equal(snapshot.averageSpread, null);
  assert.equal(snapshot.agents, null);
  assert.deepEqual(snapshot.wealthByType, []);
  assert.deepEqual(snapshot.regulatorEvents, []);
  assert.throws(() => createLiveSnapshot(null), TypeError);
});

test("builds one price point per turn with a 25-turn moving average", () => {
  const reports = Array.from({ length: 26 }, (_, index) => report(index + 1, {
    quote: { turn: index + 1, price: index + 1, volume: 10 * index },
    fundamentalValue: 100 + index,
  }));
  delete reports[25].quote.volume;
  const series = createLiveSnapshot(reports).priceSeries;

  assert.equal(series.length, 26);
  assert.deepEqual(series[0], { turn: 1, price: 1, high: 1, low: 1, volume: 0, fundamental: 100, movingAverage: null, bubble: false, real: null });
  assert.equal(series[24].volume, 240);
  assert.equal(series[25].volume, 0);
  assert.equal(series[23].movingAverage, null);
  assert.equal(series[24].movingAverage, 13);
  assert.equal(series[25].movingAverage, 14);
});

test("reads each turn's high and low from its trades and closing price", () => {
  const trade = price => ({ turn: 1, buyer: "random-1", seller: "trend-1", price, quantity: 1 });
  const [traded, quiet] = createLiveSnapshot([
    report(1, { quote: { turn: 1, price: 25, volume: 2 }, trades: [trade(24.2), trade(26.1)] }),
    report(2, { quote: { turn: 2, price: 27, volume: 0 }, trades: null }),
  ]).priceSeries;
  assert.deepEqual([traded.low, traded.high], [24.2, 26.1]);
  assert.deepEqual([quiet.low, quiet.high], [27, 27]);
});

test("groups the latest order book by price and keeps the eighteen best levels", () => {
  const order = (side, price, quantity) => ({ agentId: "agent-1", side, price, quantity });
  const snapshot = createLiveSnapshot([
    report(1, { lastBids: [order("Buy", 99, 50)] }),
    report(2, {
      lastBids: Array.from({ length: 20 }, (_, index) => 10 + index).map(price => order("Buy", price, 1)).concat(order("Buy", 29, 4)),
      lastAsks: [order("Sell", 31, 2), order("Sell", 30, 3), order("Sell", 30, 7)],
    }),
  ]);

  assert.deepEqual(snapshot.orderBook.bids, [
    { price: 29, quantity: 5 },
    ...Array.from({ length: 17 }, (_, index) => 28 - index).map(price => ({ price, quantity: 1 })),
  ]);
  assert.deepEqual(snapshot.orderBook.asks, [
    { price: 30, quantity: 10 },
    { price: 31, quantity: 2 },
  ]);
});

test("keeps the sixty most recent trades across all turns, with readable names", () => {
  const trade = (turn, index) => ({ turn, buyer: "industrial-2", seller: `trend-${index}`, price: 25 + index, quantity: index + 1 });
  const snapshot = createLiveSnapshot([
    report(1, { trades: Array.from({ length: 30 }, (_, index) => trade(1, index)) }),
    report(2, { trades: null }),
    report(3, {
      trades: Array.from({ length: 35 }, (_, index) => trade(3, index + 30)),
      agents: [{ id: "industrial-2", type: "industrial", sector: "steel", cash: 0, allowances: 0, wealth: 0 }],
    }),
  ]);

  assert.equal(snapshot.transactions.length, 60);
  assert.deepEqual(snapshot.transactions[0], {
    ...trade(1, 5), buyerLabel: "Steel mill #2", sellerLabel: "Trend follower 5",
  });
  assert.equal(snapshot.transactions.at(-1).sellerLabel, "Trend follower 64");
});

test("names agents from their Go identifier", () => {
  assert.equal(describeAgent("industrial-1", "cement"), "Cement plant #1");
  assert.equal(describeAgent("industrial-3", "fertiliser"), "Fertiliser #3");
  assert.equal(describeAgent("industrial-3"), "Industrial #3");
  assert.equal(describeAgent("trend-14"), "Trend follower 14");
  assert.equal(describeAgent("marketmaker-4"), "Market maker 4");
  assert.equal(describeAgent("random-27"), "Random trader 27");
  assert.equal(describeAgent("regulator"), "Regulator");
  assert.equal(describeAgent("someone"), "someone");
});

test("measures each agent's P&L since its first report", () => {
  const wallet = (id, type, wealth, sector) => ({ id, type, sector, cash: 0, allowances: 0, wealth });
  const performance = createLiveSnapshot([
    report(1, { agents: [wallet("industrial-1", "industrial", 100000, "cement"), wallet("trend-1", "trend", 50000), wallet("random-1", "random", 0)] }),
    report(2, { agents: [wallet("industrial-1", "industrial", 81700, "cement"), wallet("trend-1", "trend", 66750), wallet("random-1", "random", 10)] }),
  ]).agents;

  assert.equal(performance.length, 3);
  assert.deepEqual(performance[0], { id: "industrial-1", type: "industrial", label: "Cement plant #1", pnl: performance[0].pnl });
  assert.ok(Math.abs(performance[0].pnl - -18.3) < 1e-9);
  assert.ok(Math.abs(performance[1].pnl - 33.5) < 1e-9);
  assert.equal(performance[2].pnl, null);
  assert.equal(createLiveSnapshot([report(1)]).agents, null);
});

test("averages the spread over the last twenty turns that have one", () => {
  const reports = Array.from({ length: 25 }, (_, index) => report(index + 1, {
    indicators: index === 24 ? {} : { spread: index + 1 },
  }));
  const snapshot = createLiveSnapshot(reports);

  assert.equal(snapshot.spreadHistory.length, 20);
  assert.deepEqual(snapshot.spreadHistory[0], { turn: 5, spread: 5 });
  assert.deepEqual(snapshot.spreadHistory.at(-1), { turn: 24, spread: 24 });
  assert.equal(snapshot.averageSpread, 14.5);
});

test("maps the latest indicators and keeps only valid regulation values", () => {
  const snapshot = createLiveSnapshot([report(1), report(2, {
    year: 2,
    quote: { turn: 2, price: 26, volume: 18 },
    circulatingAllowances: 48,
    isSuspended: true,
    indicators: {
      return: 0.04,
      volatility: 0.012,
      maxDrawdown: 0.005,
      deviationFromFV: -0.68,
      msrReserve: 4220,
      yearEmissions: 960,
      complianceRate: 0.9,
      interventions: 3,
      turnsUntilSurrender: 18,
      yearCap: 9800,
    },
    capByYear: [10000, 9800],
  })]);

  assert.equal(snapshot.turn, 2);
  assert.equal(snapshot.isSuspended, true);
  assert.equal(snapshot.quoteVolume, 18);
  assert.deepEqual(snapshot.indicators, {
    return: 0.04,
    volatility: 0.012,
    maxDrawdown: 0.005,
    deviationFromFundamental: -0.68,
  });
  assert.deepEqual(snapshot.regulation, {
    year: 2, emissionsCap: 9800, allowancesInCirculation: 48, msrReserve: 4220, interventions: 3, capByYear: [10000, 9800],
  });
  assert.deepEqual(snapshot.compliance, { complianceRate: 0.9, turnsUntilSurrender: 18, yearProgress: 1 / 19 });

  const invalid = createLiveSnapshot([report(1, {
    year: 0,
    circulatingAllowances: -1,
    indicators: { msrReserve: 12.5, complianceRate: 1.2, turnsUntilSurrender: -1 },
    capByYear: [10000, -5],
  })]);
  assert.deepEqual(invalid.regulation, {
    year: null, emissionsCap: null, allowancesInCirculation: null, msrReserve: null, interventions: null, capByYear: [],
  });
  assert.deepEqual(invalid.compliance, { complianceRate: null, turnsUntilSurrender: null, yearProgress: null });
});

test("produces snapshots that the dashboard panels accept", () => {
  const reports = [
    report(1),
    report(2, {
      quote: { turn: 2, price: 25.86, volume: 20 },
      trades: [{ turn: 2, buyer: "industrial-1", seller: "marketmaker-1", price: 25.86, quantity: 20 }],
      lastBids: [{ agentId: "industrial-1", side: "Buy", price: 25.5, quantity: 3 }],
      lastAsks: [{ agentId: "marketmaker-1", side: "Sell", price: 26.41, quantity: 20 }],
      indicators: { spread: 0.91, msrReserve: 4220, deviationFromFV: -0.57 },
    }),
    report(3, {
      lastBids: [{ agentId: "trend-1", side: "Buy", price: 31.7, quantity: 3 }],
      indicators: { msrReserve: 4220 },
      agents: [
        { id: "industrial-1", type: "industrial", sector: "cement", cash: 100000, allowances: 0, wealth: 100000 },
        { id: "marketmaker-1", type: "marketmaker", cash: 0, allowances: 0, wealth: 0 },
      ],
    }),
  ];

  for (const snapshot of [createLiveSnapshot([]), createLiveSnapshot(reports.slice(0, 2)), createLiveSnapshot(reports)]) {
    assert.doesNotThrow(() => {
      const last = snapshot.priceSeries.at(-1);
      createOrderBookMarkup(snapshot.orderBook, last ? { price: last.price, change: snapshot.ticker.spotChange } : null);
      createTransactionsMarkup(snapshot.transactions);
      createAgentHeatmapMarkup(snapshot.agents);
      createRegulatorEventsMarkup(snapshot.regulatorEvents);
      createWealthMarkup(snapshot.wealthByType);
      calculateMarketIndicators(snapshot);
      createCandlestickMarkup(snapshot.priceSeries);
      if (snapshot.priceSeries.length > 0) {
        summarizePriceSeries(snapshot.priceSeries);
      }
    });
    assert.doesNotMatch(createCandlestickMarkup(snapshot.priceSeries), /NaN|Infinity/);
  }
  assert.doesNotMatch(createOrderBookMarkup(createLiveSnapshot(reports.slice(0, 2)).orderBook, false), /fictives/);
});

test("computes ticker changes from the previous turn and the previous year", () => {
  const reports = [
    report(1, { year: 1, quote: { turn: 1, price: 50, volume: 0 }, fundamentalValue: 0, indicators: { yearCap: 10000 } }),
    report(2, { year: 1, quote: { turn: 2, price: 52, volume: 0 }, fundamentalValue: 40, indicators: { yearCap: 10000 } }),
    report(3, { year: 2, quote: { turn: 3, price: 39, volume: 0 }, fundamentalValue: 50, indicators: { yearCap: 9800 } }),
  ];

  const yearOne = createLiveSnapshot(reports.slice(0, 2)).ticker;
  assert.ok(Math.abs(yearOne.spotChange - 4) < 1e-9);
  assert.equal(yearOne.fundamentalChange, null);
  assert.equal(yearOne.yearCapChange, null);

  const snapshot = createLiveSnapshot(reports);
  assert.equal(snapshot.ticker.spotChange, -25);
  assert.equal(snapshot.ticker.fundamentalChange, 25);
  assert.ok(Math.abs(snapshot.ticker.yearCapChange - -2) < 1e-9);
  assert.equal(snapshot.regulation.emissionsCap, 9800);

  assert.deepEqual(createLiveSnapshot([]).ticker,
    { spotChange: null, fundamentalChange: null, yearCapChange: null });
});

test("percentChange refuses missing values and a zero starting value", () => {
  assert.equal(percentChange(80, 100), 25);
  assert.equal(percentChange(0, 10), null);
  assert.equal(percentChange(undefined, 10), null);
  assert.equal(percentChange(10, null), null);
  assert.equal(percentChange(10, Number.NaN), null);
});

test("keeps the last 40 turns of each KPI in the unit of its card", () => {
  const reports = Array.from({ length: 45 }, (_, index) => report(index + 1, {
    quote: { turn: index + 1, price: 25, volume: index },
    circulatingAllowances: 1000 + index,
    indicators: { deviationFromFV: 0.041, volatility: 0.0125, maxDrawdown: 0.365, spread: index % 2 ? 0.5 : undefined },
  }));
  const history = createLiveSnapshot(reports).kpiHistory;

  assert.equal(history.volume.length, 40);
  assert.equal(history.volume[0], 5);
  assert.equal(history.circulatingAllowances.at(-1), 1044);
  assert.ok(Math.abs(history.fundamentalGap[0] - 4.1) < 1e-9);
  assert.equal(history.volatility[0], 1.25);
  assert.equal(history.drawdown[0], -36.5);
  assert.deepEqual(history.spread.slice(0, 2), [0.5, null]);
});

const withDeviation = (turn, deviation, fundamentalValue = 60) => report(turn, {
  fundamentalValue,
  indicators: { deviationFromFV: deviation },
});

test("detects bubbles: more than 30 % above the fundamental for 10 turns", () => {
  const short = [0.4, 0.5, 0.1, 0.4, 0.4, 0.4].map((deviation, index) => withDeviation(index + 1, deviation));
  assert.deepEqual(detectBubbles(short, 3), [false, false, false, true, true, true]);
  const cut = [0.4, 0.4, 0.3, 0.4, 0.4].map((deviation, index) => withDeviation(index + 1, deviation));
  assert.deepEqual(detectBubbles(cut, 2), [true, true, false, true, true]);
  const unknown = [withDeviation(1, 0.4), withDeviation(2, 0, 0), withDeviation(3, 0.4)];
  assert.deepEqual(detectBubbles(unknown, 2), [false, false, false]);

  const reports = Array.from({ length: 11 }, (_, index) => withDeviation(index + 1, index === 0 ? 0 : 0.35));
  assert.equal(createLiveSnapshot(reports.slice(0, 10)).priceSeries.some(point => point.bubble), false);
  const series = createLiveSnapshot(reports).priceSeries;
  assert.deepEqual(series.map(point => point.bubble), [false, ...Array(10).fill(true)]);
});

test("summarises the ongoing bubble from the latest turns", () => {
  const reports = [0.1, 0.35, 0.4, 0.041].map((deviation, index) => withDeviation(index + 1, deviation));
  const calm = describeBubble(reports);
  assert.ok(Math.abs(calm.deviation - 4.1) < 1e-9);
  assert.equal(calm.streak, 0);

  assert.deepEqual(describeBubble(reports.slice(0, 3)), { deviation: 40, streak: 2, isBubble: false });
  assert.deepEqual(describeBubble([withDeviation(1, 0, 0)]), { deviation: null, streak: 0, isBubble: false });
  assert.equal(createLiveSnapshot([withDeviation(1, 0, 0)]).indicators.deviationFromFundamental, null);
  assert.deepEqual(describeBubble([]), { deviation: null, streak: 0, isBubble: false });
});

test("measures each agent type's wealth change since turn 1", () => {
  const wealth = (turn, values) => report(turn, { indicators: Object.fromEntries(Object.entries(values).map(([type, value]) => [`wealth.${type}`, value])) });
  const rows = createLiveSnapshot([
    wealth(1, { random: 100, industrial: 1000, trend: 0 }),
    wealth(2, { random: 99.17, industrial: 1030.6, trend: 50, marketmaker: 10 }),
  ]).wealthByType;

  assert.deepEqual(rows.map(row => row.type), ["industrial", "trend", "marketmaker", "random"]);
  assert.ok(Math.abs(rows[0].change - 3.06) < 1e-9);
  assert.equal(rows[1].change, null);
  assert.equal(rows[2].change, 0);
  assert.ok(Math.abs(rows[3].change - -0.83) < 1e-9);
});

test("builds the regulator feed from what changes between turns", () => {
  const turn = (number, overrides = {}) => report(number, {
    year: number <= 3 ? 1 : 2,
    quote: { turn: number, price: 25 + number, volume: 0 },
    ...overrides,
    indicators: {
      yearCap: number <= 3 ? 10000 : 9800,
      msrReserve: 100,
      turnsUntilSurrender: (3 - number % 3) % 3,
      ...overrides.indicators,
    },
  });
  const events = createLiveSnapshot([
    turn(1, { trades: [
      { turn: 1, buyer: "trend-1", seller: "regulator", price: 25.5, quantity: 10 },
      { turn: 1, buyer: "random-1", seller: "regulator", price: 26.5, quantity: 30 },
      { turn: 1, buyer: "random-1", seller: "trend-1", price: 30, quantity: 99 },
    ] }),
    turn(2, { isSuspended: true }),
    turn(3, { indicators: { complianceRate: 0.5 } }),
    turn(4, { indicators: { msrReserve: 350 } }),
  ]).regulatorEvents;

  assert.deepEqual(events.map(event => `${event.turn} ${event.type} ${event.major}`), [
    "4 msr true", "4 cap false", "3 surrender true", "3 reopening true", "2 circuitBreaker true", "1 auction false", "1 cap false",
  ]);
  const message = type => events.find(event => event.type === type).message;
  assert.equal(message("auction"), "40 EUA sold at €26.25 by the regulator (R11-R12).");
  assert.equal(message("circuitBreaker"), "+3.8% move in one turn · market suspended (R31).");
  assert.equal(message("surrender"), "Year 1: 50% of industrials compliant (R16).");
  assert.equal(message("msr"), "250 allowances placed in the reserve (R9, R29).");
  assert.equal(events.find(event => event.turn === 4 && event.type === "cap").message, "Year 2: 9,800 EUA created (R5).");
});

test("announces a bubble once, on its tenth turn", () => {
  const reports = Array.from({ length: 25 }, (_, index) => withDeviation(index + 1, index < 2 ? 0 : 0.31));
  const bubbles = createLiveSnapshot(reports).regulatorEvents.filter(event => event.type === "bubble");
  assert.deepEqual(bubbles.map(event => [event.turn, event.message]), [[12, "Price +31.0% vs FV, over 30% for 10 turns."]]);
});

test("describes the last turns in plain English", async () => {
  const { describeSituation } = await import("../web/js/live-data.js");
  const turn = (n, price, extra = {}) => ({ turn: n, quote: { price }, fundamentalValue: 50, indicators: { turnsUntilSurrender: 20 }, trades: [], ...extra });
  const reports = Array.from({ length: 10 }, (_, i) => turn(i + 1, 50 + i, {
    trades: [{ buyer: "trend-1", seller: "industrial-2", price: 50, quantity: 10 }],
  }));
  const text = describeSituation(reports).replace(/[  ]/g, " ");
  assert.match(text, /^Trend followers are the biggest net buyers: price \+18% in 9 turns\./);
  assert.match(text, /close to the fundamental value/);
  assert.match(describeSituation([turn(1, 80)]), /above the fundamental value: bubble risk/);
  assert.match(describeSituation([turn(1, 50, { isSuspended: true, indicators: { turnsUntilSurrender: 2 } })]), /suspended.*Allowance surrender in 2 turns\./);
  assert.equal(describeSituation([]), null);
});

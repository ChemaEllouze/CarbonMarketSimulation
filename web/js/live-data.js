// Live data: turns the turn reports received from the server into a dashboard snapshot.
import { describeRealComparison } from "./real-price.js";

const MOVING_AVERAGE_WINDOW = 25;
const ORDER_BOOK_DEPTH = 18;
const RECENT_TRANSACTIONS = 60;
const SPREAD_HISTORY_LENGTH = 20;
const KPI_HISTORY_LENGTH = 40;

// Turns the reports received so far into everything the dashboard shows.
export function createLiveSnapshot(reports) {
  if (!Array.isArray(reports)) {
    throw new TypeError("Turn reports must be an array.");
  }

  const valid = reports.filter(report => report && Number.isSafeInteger(report.turn));
  const latest = valid.length > 0 ? valid[valid.length - 1] : null;
  const latestIndicators = latest?.indicators ?? {};

  const bubbleTurns = detectBubbles(valid);
  const priceSeries = valid.map((report, index) => {
    let movingAverage = null;
    if (index >= MOVING_AVERAGE_WINDOW - 1) {
      const window = valid.slice(index - MOVING_AVERAGE_WINDOW + 1, index + 1);
      movingAverage = window.reduce((total, r) => total + r.quote.price, 0) / MOVING_AVERAGE_WINDOW;
    }
    return {
      turn: report.turn,
      price: report.quote.price,
      ...turnPriceRange(report),
      volume: Number.isFinite(report.quote.volume) ? report.quote.volume : 0,
      fundamental: report.fundamentalValue,
      movingAverage,
      bubble: bubbleTurns[index],
      real: Number.isFinite(report.realPrice) ? report.realPrice : null,
    };
  });

  const orderBook = {
    bids: groupOrdersByPrice(latest?.lastBids).sort((a, b) => b.price - a.price).slice(0, ORDER_BOOK_DEPTH),
    asks: groupOrdersByPrice(latest?.lastAsks).sort((a, b) => a.price - b.price).slice(0, ORDER_BOOK_DEPTH),
  };

  const sectors = new Map((latest?.agents ?? []).map(agent => [agent.id, agent.sector]));
  const transactions = valid
    .flatMap(report => report.trades ?? [])
    .slice(-RECENT_TRANSACTIONS)
    .map(({ turn, buyer, seller, price, quantity }) => ({
      turn,
      buyer,
      seller,
      price,
      quantity,
      buyerLabel: describeAgent(buyer, sectors.get(buyer)),
      sellerLabel: describeAgent(seller, sectors.get(seller)),
    }));

  const spreadHistory = valid
    .filter(report => Number.isFinite(report.indicators?.spread))
    .slice(-SPREAD_HISTORY_LENGTH)
    .map(report => ({ turn: report.turn, spread: report.indicators.spread }));
  const averageSpread = spreadHistory.length > 0
    ? spreadHistory.reduce((total, point) => total + point.spread, 0) / spreadHistory.length
    : null;

  const indicators = {
    return: latestIndicators.return,
    volatility: latestIndicators.volatility,
    maxDrawdown: latestIndicators.maxDrawdown,
    deviationFromFundamental: latest ? deviationOrNull(latest) : null,
  };

  const complianceRate = latestIndicators.complianceRate;
  const regulation = {
    year: Number.isSafeInteger(latest?.year) && latest.year > 0 ? latest.year : null,
    emissionsCap: wholeQuantityOrNull(latestIndicators.yearCap),
    allowancesInCirculation: wholeQuantityOrNull(latest?.circulatingAllowances),
    msrReserve: wholeQuantityOrNull(latestIndicators.msrReserve),
    interventions: wholeQuantityOrNull(latestIndicators.interventions),
    capByYear: Array.isArray(latest?.capByYear) && latest.capByYear.every(cap => Number.isSafeInteger(cap) && cap >= 0)
      ? [...latest.capByYear]
      : [],
  };
  const compliance = {
    complianceRate: Number.isFinite(complianceRate) && complianceRate >= 0 && complianceRate <= 1
      ? complianceRate
      : null,
    turnsUntilSurrender: wholeQuantityOrNull(latestIndicators.turnsUntilSurrender),
    yearProgress: describeYearProgress(valid),
  };

  const previous = valid.length > 1 ? valid[valid.length - 2] : null;
  const lastOfPreviousYear = valid.findLast(report => report.year === latest?.year - 1);
  const ticker = {
    spotChange: percentChange(previous?.quote?.price, latest?.quote?.price),
    fundamentalChange: percentChange(previous?.fundamentalValue, latest?.fundamentalValue),
    yearCapChange: percentChange(lastOfPreviousYear?.indicators?.yearCap, latestIndicators.yearCap),
  };

  return {
    turn: latest?.turn ?? null,
    isSuspended: latest?.isSuspended === true,
    priceSeries,
    orderBook,
    transactions,
    spreadHistory,
    quoteVolume: Number.isFinite(latest?.quote?.volume) ? latest.quote.volume : null,
    averageSpread,
    indicators,
    agents: createAgentPerformance(valid),
    wealthByType: createWealthByType(valid),
    regulation,
    compliance,
    regulatorEvents: createRegulatorEvents(valid),
    ticker,
    kpiHistory: createKpiHistory(valid.slice(-KPI_HISTORY_LENGTH)),
    bubble: describeBubble(valid),
    realComparison: describeRealComparison(valid),
    situation: describeSituation(valid),
  };
}

export const SITUATION_WINDOW = 10;

const BUYER_GROUPS = new Map([
  ["industrial", "Industrials"],
  ["trend", "Trend followers"],
  ["marketmaker", "Market makers"],
  ["random", "Random traders"],
]);

// Sentences of “What is happening?” for the latest turns.
export function describeSituation(reports) {
  const latest = reports.at(-1);
  if (!latest) {
    return null;
  }
  const sentences = [];
  if (latest.isSuspended === true) {
    sentences.push("The market is suspended by the circuit breaker: no trades this turn.");
  }

  const recent = reports.slice(-SITUATION_WINDOW);
  const net = new Map();
  for (const trade of recent.flatMap(report => report.trades ?? [])) {
    const add = (id, quantity) => {
      const type = String(id).split("-")[0];
      if (BUYER_GROUPS.has(type)) {
        net.set(type, (net.get(type) ?? 0) + quantity);
      }
    };
    add(trade.buyer, trade.quantity);
    add(trade.seller, -trade.quantity);
  }
  const [buyer] = [...net.entries()].filter(([, quantity]) => quantity > 0).sort((a, b) => b[1] - a[1]);

  const first = recent[0]?.quote?.price;
  const last = latest.quote?.price;
  const change = percentChange(first, last);
  const turns = recent.length - 1;
  const move = change === null || turns === 0
    ? ""
    : Math.abs(change) < 0.5
      ? `price stable over ${turns} turns`
      : `price ${change > 0 ? "+" : "−"}${formatOne(Math.abs(change))}% in ${turns} turns`;
  if (buyer && move) {
    sentences.push(`${BUYER_GROUPS.get(buyer[0])} are the biggest net buyers: ${move}.`);
  } else if (move) {
    sentences.push(`${move.charAt(0).toUpperCase()}${move.slice(1)}.`);
  }

  const fundamental = latest.fundamentalValue;
  if (Number.isFinite(fundamental) && fundamental > 0 && Number.isFinite(last)) {
    const gap = (last - fundamental) / fundamental;
    if (gap > BUBBLE_THRESHOLD) {
      sentences.push(`The price is ${formatOne(gap * 100)}% above the fundamental value: bubble risk.`);
    } else if (gap < -BUBBLE_THRESHOLD) {
      sentences.push(`The price is ${formatOne(-gap * 100)}% below the fundamental value: allowances are cheap.`);
    } else {
      sentences.push("The price stays close to the fundamental value.");
    }
  }
  const left = latest.indicators?.turnsUntilSurrender;
  if (Number.isSafeInteger(left) && left > 0 && left <= 5) {
    sentences.push(`Allowance surrender in ${left} turn${left > 1 ? "s" : ""}.`);
  }
  return sentences.join(" ");
}

const formatOne = value => value.toLocaleString("en-GB", { maximumFractionDigits: 1 });

export const BUBBLE_THRESHOLD = 0.3;
export const BUBBLE_MIN_TURNS = 10;

// (price − fundamental value) / fundamental value, or null.
function deviationOrNull(report) {
  const deviation = report.indicators?.deviationFromFV;
  return Number.isFinite(report.fundamentalValue) && report.fundamentalValue > 0 && Number.isFinite(deviation)
    ? deviation
    : null;
}

// Marks each turn that belongs to a bubble (more than 30% above the fundamental value for 10 turns).
export function detectBubbles(reports, minTurns = BUBBLE_MIN_TURNS) {
  const flags = reports.map(() => false);
  let runStart = 0;
  reports.forEach((report, index) => {
    const deviation = deviationOrNull(report);
    if (deviation === null || deviation <= BUBBLE_THRESHOLD) {
      runStart = index + 1;
      return;
    }
    if (index - runStart + 1 >= minTurns) {
      flags.fill(true, runStart, index + 1);
    }
  });
  return flags;
}

// The ongoing bubble, if any: its length and gap.
export function describeBubble(reports) {
  const latest = reports.at(-1);
  const deviation = latest ? deviationOrNull(latest) : null;
  let streak = 0;
  for (let index = reports.length - 1; index >= 0; index -= 1) {
    const value = deviationOrNull(reports[index]);
    if (value === null || value <= BUBBLE_THRESHOLD) {
      break;
    }
    streak += 1;
  }
  return {
    deviation: deviation === null ? null : deviation * 100,
    streak,
    isBubble: streak >= BUBBLE_MIN_TURNS,
  };
}

// History of each indicator, for the sparklines.
export function createKpiHistory(reports) {
  const finiteOrNull = value => (Number.isFinite(value) ? value : null);
  const scaled = (value, factor) => (Number.isFinite(value) ? value * factor : null);
  return {
    fundamentalGap: reports.map(report => scaled(deviationOrNull(report), 100)),
    volatility: reports.map(report => scaled(report.indicators?.volatility, 100)),
    volume: reports.map(report => finiteOrNull(report.quote?.volume)),
    spread: reports.map(report => finiteOrNull(report.indicators?.spread)),
    drawdown: reports.map(report => scaled(report.indicators?.maxDrawdown, -100)),
    circulatingAllowances: reports.map(report => finiteOrNull(report.circulatingAllowances)),
    msrReserve: reports.map(report => finiteOrNull(report.indicators?.msrReserve)),
  };
}

// Change from before to after, in percent.
export function percentChange(before, after) {
  if (!Number.isFinite(before) || !Number.isFinite(after) || before === 0) {
    return null;
  }
  return (after / before - 1) * 100;
}

// Share of the current compliance year already played, from 0 to 1.
export function describeYearProgress(reports) {
  const latest = reports.at(-1);
  const turnsLeft = latest?.indicators?.turnsUntilSurrender;
  if (!latest || !Number.isSafeInteger(turnsLeft) || turnsLeft < 0) {
    return null;
  }
  const position = reports.filter(report => report.year === latest.year).length;
  return position / (position + turnsLeft);
}

const WEALTH_TYPES = ["industrial", "trend", "marketmaker", "random"];

// Wealth change of each agent type since turn 1.
export function createWealthByType(reports) {
  const latest = reports.at(-1);
  if (!latest) {
    return [];
  }
  return WEALTH_TYPES
    .filter(type => Number.isFinite(latest.indicators?.[`wealth.${type}`]))
    .map(type => {
      const key = `wealth.${type}`;
      const first = reports.find(report => Number.isFinite(report.indicators?.[key]));
      const before = first.indicators[key];
      const wealth = latest.indicators[key];
      return { type, wealth, change: before > 0 ? percentChange(before, wealth) : null };
    });
}

const REGULATOR_EVENT_LIMIT = 40;

// Regulator feed: new cap, auctions, surrenders, MSR, circuit breaker.
export function createRegulatorEvents(reports) {
  const events = [];
  const quantity = value => formatQuantity(value);
  let streak = 0;
  reports.forEach((report, index) => {
    const previous = index > 0 ? reports[index - 1] : null;
    const indicators = report.indicators ?? {};
    const add = (type, major, title, message) => events.push({ turn: report.turn, type, major, title, message });

    if (Number.isFinite(indicators.yearCap) && previous?.year !== report.year) {
      add("cap", false, "New cap", `Year ${report.year}: ${quantity(indicators.yearCap)} EUA created (R5).`);
    }
    const auctionTrades = (report.trades ?? []).filter(trade => trade.seller === "regulator");
    if (auctionTrades.length > 0) {
      const sold = auctionTrades.reduce((total, trade) => total + trade.quantity, 0);
      const average = auctionTrades.reduce((total, trade) => total + trade.price * trade.quantity, 0) / sold;
      add("auction", false, "Auction cleared", `${quantity(sold)} EUA sold at €${PRICE_FORMAT.format(average)} by the regulator (R11-R12).`);
    }
    if (report.isSuspended === true && previous && previous.isSuspended !== true) {
      const change = percentChange(previous.quote?.price, report.quote?.price);
      const move = change === null ? "" : `${SIGNED_PERCENT.format(change).replace("-", "−")}% move in one turn · `;
      add("circuitBreaker", true, "Circuit breaker triggered", `${move}market suspended (R31).`);
    }
    if (report.isSuspended !== true && previous?.isSuspended === true) {
      add("reopening", true, "Market reopened", "Suspension over · postponed auctions resume (R13).");
    }
    const deviation = deviationOrNull(report);
    streak = deviation !== null && deviation > BUBBLE_THRESHOLD ? streak + 1 : 0;
    if (streak === BUBBLE_MIN_TURNS) {
      add("bubble", true, "Bubble detected", `Price ${SIGNED_PERCENT.format(deviation * 100)}% vs FV, over ${BUBBLE_THRESHOLD * 100}% for ${BUBBLE_MIN_TURNS} turns.`);
    }
    const previousReserve = previous?.indicators?.msrReserve;
    if (Number.isFinite(indicators.msrReserve) && Number.isFinite(previousReserve) && indicators.msrReserve !== previousReserve) {
      const difference = indicators.msrReserve - previousReserve;
      add("msr", true, difference > 0 ? "MSR · allowances withheld" : "MSR · reinjection",
        difference > 0
          ? `${quantity(difference)} allowances placed in the reserve (R9, R29).`
          : `${quantity(-difference)} allowances released from the reserve to auctions (R29).`);
    }
    if (indicators.turnsUntilSurrender === 0) {
      const rate = indicators.complianceRate;
      add("surrender", true, "Yearly surrender", Number.isFinite(rate)
        ? `Year ${report.year}: ${PERCENT_FORMAT.format(rate * 100)}% of industrials compliant (R16).`
        : `Year ${report.year}: allowances surrendered by industrials (R16).`);
    }
  });
  return events.reverse().slice(0, REGULATOR_EVENT_LIMIT);
}

// Lowest and highest trade price of a turn.
function turnPriceRange(report) {
  const prices = (report.trades ?? []).map(trade => trade.price).filter(Number.isFinite);
  prices.push(report.quote.price);
  return { high: Math.max(...prices), low: Math.min(...prices) };
}

const PRICE_FORMAT = new Intl.NumberFormat("en-GB", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const PERCENT_FORMAT = new Intl.NumberFormat("en-GB", { maximumFractionDigits: 1 });
const SIGNED_PERCENT = new Intl.NumberFormat("en-GB", { minimumFractionDigits: 1, maximumFractionDigits: 1, signDisplay: "exceptZero" });
const QUANTITY_FORMAT = new Intl.NumberFormat("en-GB", { maximumFractionDigits: 0 });
const formatQuantity = value => QUANTITY_FORMAT.format(value);

export const SECTOR_LABELS = new Map([
  ["cement", "Cement plant"],
  ["steel", "Steel mill"],
  ["electric-steel", "Electric steel mill"],
  ["aluminium", "Aluminium"],
  ["aluminum", "Aluminium"],
  ["ammonia", "Ammonia"],
  ["hydrogen", "Hydrogen"],
  ["glass", "Glassworks"],
  ["refinery", "Refinery"],
  ["paper", "Paper mill"],
  ["lime", "Lime"],
  ["ceramics", "Ceramics"],
  ["power", "Power producer"],
  ["electricity", "Power producer"],
  ["power-coal", "Coal plant"],
  ["power-gas", "Gas plant"],
  ["chemicals", "Chemicals"],
]);
const AGENT_TYPE_LABELS = new Map([
  ["trend", "Trend follower"],
  ["marketmaker", "Market maker"],
  ["random", "Random trader"],
]);

// Display name of an industrial sector.
export function sectorLabel(sector) {
  return typeof sector === "string" && sector.trim() !== ""
    ? SECTOR_LABELS.get(sector) ?? sector.charAt(0).toUpperCase() + sector.slice(1)
    : "Industrial";
}

// Readable name of an agent, such as “Cement plant #3”.
export function describeAgent(id, sector) {
  if (id === "regulator") {
    return "Regulator";
  }
  const match = /^([a-z]+)-(\d+)$/.exec(String(id));
  if (!match) {
    return String(id);
  }
  const [, type, number] = match;
  if (type === "industrial") {
    return `${sectorLabel(sector)} #${number}`;
  }
  return AGENT_TYPE_LABELS.has(type) ? `${AGENT_TYPE_LABELS.get(type)} ${number}` : String(id);
}

// Wealth change of each agent since turn 1.
export function createAgentPerformance(reports) {
  const latestAgents = reports.at(-1)?.agents;
  if (!Array.isArray(latestAgents) || latestAgents.length === 0) {
    return null;
  }
  const startingWealth = new Map();
  for (const report of reports) {
    for (const agent of report.agents ?? []) {
      if (!startingWealth.has(agent.id) && Number.isFinite(agent.wealth)) {
        startingWealth.set(agent.id, agent.wealth);
      }
    }
  }
  return latestAgents.map(agent => {
    const before = startingWealth.get(agent.id);
    return {
      id: agent.id,
      type: agent.type,
      label: describeAgent(agent.id, agent.sector),
      pnl: before > 0 ? percentChange(before, agent.wealth) : null,
    };
  });
}

// Adds up the quantities of the orders at the same price.
function groupOrdersByPrice(orders) {
  const quantityByPrice = new Map();
  for (const order of orders ?? []) {
    quantityByPrice.set(order.price, (quantityByPrice.get(order.price) ?? 0) + order.quantity);
  }
  return [...quantityByPrice].map(([price, quantity]) => ({ price, quantity }));
}

// The value if it is a whole non-negative number, else null.
function wholeQuantityOrNull(value) {
  return Number.isSafeInteger(value) && value >= 0 ? value : null;
}

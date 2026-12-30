// Dashboard rendering: pure markup builders and the panel updater.
const quantityFormatter = new Intl.NumberFormat("en-GB", {
  maximumFractionDigits: 0,
});

// Adds a running total to the order book levels.
export function calculateCumulativeDepth(levels) {
  if (!Array.isArray(levels)) {
    throw new TypeError("Order book levels must be an array.");
  }

  let cumulative = 0;
  return levels.map((level, index) => {
    if (!level || !Number.isFinite(level.price) || level.price <= 0
      || !Number.isFinite(level.quantity) || level.quantity <= 0) {
      throw new TypeError(`Invalid order book level at index ${index}.`);
    }

    cumulative += level.quantity;
    return {
      ...level,
      cumulative,
    };
  });
}

// Best ask minus best bid, or null.
export function calculateSpread(orderBook) {
  if (!orderBook || !Array.isArray(orderBook.bids) || !Array.isArray(orderBook.asks)) {
    return null;
  }
  if (orderBook.bids.length === 0 || orderBook.asks.length === 0) {
    return null;
  }

  const bestBid = Math.max(...orderBook.bids.map(level => level.price));
  const bestAsk = Math.min(...orderBook.asks.map(level => level.price));
  if (!Number.isFinite(bestBid) || !Number.isFinite(bestAsk)) {
    return null;
  }

  return Number((bestAsk - bestBid).toFixed(2));
}

// Values of the indicator cards.
export function calculateMarketIndicators(snapshot) {
  if (!snapshot || typeof snapshot !== "object") {
    throw new TypeError("Market snapshot is required.");
  }

  const indicators = snapshot.indicators && typeof snapshot.indicators === "object"
    ? snapshot.indicators
    : {};

  return {
    fundamentalGap: Number.isFinite(indicators.deviationFromFundamental)
      ? indicators.deviationFromFundamental * 100
      : null,
    volatility: Number.isFinite(indicators.volatility)
      ? indicators.volatility * 100
      : null,
    volume: Number.isFinite(snapshot.quoteVolume) ? snapshot.quoteVolume : null,
    averageSpread: Number.isFinite(snapshot.averageSpread) ? snapshot.averageSpread : null,
    drawdown: Number.isFinite(indicators.maxDrawdown)
      ? indicators.maxDrawdown * 100
      : null,
    circulatingAllowances: Number.isFinite(snapshot.regulation?.allowancesInCirculation)
      ? snapshot.regulation.allowancesInCirculation
      : null,
    msrReserve: Number.isFinite(snapshot.regulation?.msrReserve) ? snapshot.regulation.msrReserve : null,
  };
}

const kpiOneDecimal = new Intl.NumberFormat("en-GB", { minimumFractionDigits: 1, maximumFractionDigits: 1 });
const kpiTwoDecimals = new Intl.NumberFormat("en-GB", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const withMinusSign = text => text.replace("-", "−");

// Formatted text of each indicator card.
export function formatKpiValues(indicators) {
  const missing = { text: "N/A", tone: null };
  const value = (number, format) => (number === null ? missing : format(number));
  const signedTone = rounded => (rounded > 0 ? "up" : rounded < 0 ? "down" : null);

  return new Map([
    ["fundamentalGap", value(indicators.fundamentalGap, gap => {
      const rounded = Math.round(gap * 10) / 10;
      const sign = rounded > 0 ? "+" : "";
      return { text: withMinusSign(`${sign}${kpiOneDecimal.format(rounded)}%`), tone: signedTone(rounded) };
    })],
    ["volatility", value(indicators.volatility, volatility => ({ text: `${kpiTwoDecimals.format(volatility)}%`, tone: null }))],
    ["volume", value(indicators.volume, volume => ({ text: formatCompactQuantity(volume), tone: null }))],
    ["averageSpread", value(indicators.averageSpread, spread => ({ text: `€${kpiTwoDecimals.format(spread)}`, tone: null }))],
    ["drawdown", value(indicators.drawdown, drawdown => {
      const rounded = Math.round(drawdown * 10) / 10;
      return rounded === 0
        ? { text: `${kpiOneDecimal.format(0)}%`, tone: null }
        : { text: withMinusSign(`-${kpiOneDecimal.format(rounded)}%`), tone: "down" };
    })],
    ["circulatingAllowances", value(indicators.circulatingAllowances, quantity => ({ text: formatCompactQuantity(quantity), tone: "amber" }))],
    ["msrReserve", value(indicators.msrReserve, quantity => ({ text: formatCompactQuantity(quantity), tone: null }))],
  ]);
}

const SPARKLINE = Object.freeze({ width: 86, height: 40, top: 2, bottom: 38 });

// Small SVG curve of an indicator's history.
export function createSparklineMarkup(values, key) {
  const points = (Array.isArray(values) ? values : [])
    .map((value, index) => ({ index, value }))
    .filter(point => Number.isFinite(point.value));
  if (points.length < 2) {
    return "";
  }
  const { width, height, top, bottom } = SPARKLINE;
  const lowest = Math.min(...points.map(point => point.value));
  const highest = Math.max(...points.map(point => point.value));
  const lastIndex = values.length - 1;
  const round = number => Number(number.toFixed(1));
  const x = index => round((index / lastIndex) * width);
  const y = value => round(highest === lowest
    ? (top + bottom) / 2
    : bottom - ((value - lowest) / (highest - lowest)) * (bottom - top));

  const line = points.map((point, index) => `${index === 0 ? "M" : "L"}${x(point.index)} ${y(point.value)}`).join(" ");
  const first = points[0];
  const last = points[points.length - 1];
  const gradientId = `sparkline-${key}`;
  return [
    `<svg class="sparkline" viewBox="0 0 ${width} ${height}" width="${width}" height="${height}" aria-hidden="true">`,
    `<defs><linearGradient id="${gradientId}" x1="0" y1="0" x2="0" y2="1">`,
    '<stop offset="0" stop-color="currentColor" stop-opacity="0.35"/>',
    '<stop offset="1" stop-color="currentColor" stop-opacity="0"/>',
    "</linearGradient></defs>",
    `<path class="sparkline-area" fill="url(#${gradientId})" d="${line} L${x(last.index)} ${height} L${x(first.index)} ${height} Z"/>`,
    `<path class="sparkline-line" d="${line}"/>`,
    `<circle class="sparkline-dot" cx="${x(last.index)}" cy="${y(last.value)}" r="2.5"/>`,
    "</svg>",
  ].join("");
}

const compactFormatters = {
  unit: new Intl.NumberFormat("en-GB", { maximumFractionDigits: 0 }),
  thousand: new Intl.NumberFormat("en-GB", { minimumFractionDigits: 1, maximumFractionDigits: 1 }),
  million: new Intl.NumberFormat("en-GB", { minimumFractionDigits: 2, maximumFractionDigits: 2 }),
};
// Short quantity such as 4.7k.
export function formatCompactQuantity(value) {
  if (value === null || value === undefined) {
    return "N/A";
  }
  if (!Number.isFinite(value) || value < 0) {
    throw new TypeError("Invalid compact quantity.");
  }
  const thousands = Math.round(value / 100) / 10;
  if (value < 1000) {
    return compactFormatters.unit.format(value);
  }
  if (thousands < 1000) {
    return `${compactFormatters.thousand.format(thousands)}k`;
  }
  return `${compactFormatters.million.format(value / 1e6)}M`;
}

const bookPriceFormatter = new Intl.NumberFormat("en-GB", {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});

// Text of the spread line of the order book.
export function describeSpread(orderBook) {
  const spread = calculateSpread(orderBook);
  if (spread === null) {
    return null;
  }
  const bestBid = Math.max(...orderBook.bids.map(level => level.price));
  const bestAsk = Math.min(...orderBook.asks.map(level => level.price));
  return { spread, percent: (spread / ((bestBid + bestAsk) / 2)) * 100 };
}

// Bids and asks side by side, with depth bars.
export function createOrderBookMarkup(orderBook, lastPrice = null) {
  const bids = calculateCumulativeDepth(Array.isArray(orderBook?.bids) ? orderBook.bids : []);
  const asks = calculateCumulativeDepth(Array.isArray(orderBook?.asks) ? orderBook.asks : []);
  const largest = Math.max(0, ...[...bids, ...asks].map(level => level.cumulative));

  const row = (level, side) => {
    const width = largest > 0 ? (level.cumulative / largest) * 100 : 0;
    const cells = [
      `<span class="price">${bookPriceFormatter.format(level.price)}</span>`,
      `<span class="amount">${quantityFormatter.format(level.quantity)}</span>`,
      `<span class="cumulative">${formatCompactQuantity(level.cumulative)}</span>`,
    ];
    return [
      `<div class="book-row ${side}-row">`,
      `<span style="width: ${width.toFixed(1)}%" class="depth-bar" aria-hidden="true"></span>`,
      ...(side === "bid" ? cells.reverse() : cells),
      "</div>",
    ].join("");
  };
  const side = (levels, name, label, head, emptyText) => [
    `<div class="book-side ${name}-side" aria-label="${label}">`,
    `<div class="book-head" aria-hidden="true">${head.map(text => `<span>${text}</span>`).join("")}</div>`,
    levels.length === 0 ? `<p class="book-empty">${emptyText}</p>` : levels.map(level => row(level, name)).join(""),
    "</div>",
  ].join("");

  let priceText = "—";
  let direction = "";
  if (lastPrice && Number.isFinite(lastPrice.price)) {
    const arrow = lastPrice.change > 0 ? " ↑" : lastPrice.change < 0 ? " ↓" : "";
    direction = lastPrice.change > 0 ? " up" : lastPrice.change < 0 ? " down" : "";
    priceText = `${bookPriceFormatter.format(lastPrice.price)}${arrow}`;
  }
  const spread = describeSpread(orderBook);
  let spreadText = "Spread —";
  if (spread !== null) {
    spreadText = `Spread €${bookPriceFormatter.format(spread.spread)} · ${bookPriceFormatter.format(spread.percent)}%`;
  }

  return [
    '<div class="book-last" role="status">',
    `<strong class="book-last-price${direction}">${priceText}</strong>`,
    `<span>${spreadText}</span>`,
    "</div>",
    '<div class="book-ladder">',
    side(bids, "bid", "Buy orders, highest price first", ["TOTAL", "QTY", "BID €"], "No buy orders"),
    side(asks, "ask", "Sell orders, lowest price first", ["ASK €", "QTY", "TOTAL"], "No sell orders"),
    "</div>",
  ].join("");
}

// Escapes text before it goes into markup.
export function escapeHtml(value) {
  return String(value)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

const FLASHED_TRANSACTIONS = 3;

// List of the latest trades.
export function createTransactionsMarkup(transactions) {
  if (!Array.isArray(transactions) || transactions.length === 0) {
    return '<tr><td colspan="4" class="trade-empty" role="status">No recent trades</td></tr>';
  }

  let direction = "up";
  let previousPrice = null;
  const rows = transactions.map(transaction => {
    if (!transaction
      || !Number.isFinite(transaction.turn)
      || !Number.isFinite(transaction.price)
      || !Number.isFinite(transaction.quantity)
      || typeof transaction.buyer !== "string"
      || typeof transaction.seller !== "string") {
      throw new TypeError("Invalid recent transaction.");
    }
    if (previousPrice !== null && transaction.price !== previousPrice) {
      direction = transaction.price > previousPrice ? "up" : "down";
    }
    previousPrice = transaction.price;
    return { transaction, direction };
  }).reverse();

  const latestTurn = rows[0].transaction.turn;
  return rows.map(({ transaction, direction: rowDirection }, index) => {
    const flash = index < FLASHED_TRANSACTIONS && transaction.turn === latestTurn
      ? ` flash-${index + 1}`
      : "";
    const buyer = escapeHtml(transaction.buyerLabel ?? transaction.buyer);
    const seller = escapeHtml(transaction.sellerLabel ?? transaction.seller);
    return [
      `<tr class="trade-${rowDirection}${flash}" data-buyer="${escapeHtml(transaction.buyer)}" data-seller="${escapeHtml(transaction.seller)}">`,
      `<td class="trade-turn">${transaction.turn}</td>`,
      `<td class="trade-agents" title="${buyer} → ${seller}">${buyer} → ${seller}</td>`,
      `<td class="trade-price">${bookPriceFormatter.format(transaction.price)}</td>`,
      `<td class="trade-quantity">${quantityFormatter.format(transaction.quantity)}</td>`,
      "</tr>",
    ].join("");
  }).join("");
}

const HEATMAP_GROUPS = new Map([
  ["industrial", { label: "Industrials", dot: "green" }],
  ["trend", { label: "Trend followers", dot: "violet" }],
  ["marketmaker", { label: "Market makers", dot: "cyan" }],
  ["random", { label: "Random traders", dot: "amber" }],
]);

// Green or red tile colour, stronger as the gain or loss grows.
export function heatTileColor(pnl) {
  const rounded = Number.isFinite(pnl) ? Math.round(pnl * 10) / 10 : 0;
  if (rounded === 0) {
    return "rgba(236, 235, 228, 0.06)";
  }
  const alpha = Math.min(0.74, 0.14 + 0.024 * Math.abs(rounded));
  const rgb = rounded > 0 ? "127, 176, 133" : "207, 111, 99";
  return `rgba(${rgb}, ${Number(alpha.toFixed(3))})`;
}

const pnlFormatter = new Intl.NumberFormat("en-GB", { minimumFractionDigits: 1, maximumFractionDigits: 1 });

// Signed gain or loss in percent.
export function formatPnl(pnl) {
  if (!Number.isFinite(pnl)) {
    return "N/A";
  }
  const rounded = Math.round(pnl * 10) / 10;
  const sign = rounded > 0 ? "+" : rounded < 0 ? "−" : "";
  return `${sign}${pnlFormatter.format(Math.abs(rounded))}%`;
}

// One tile per agent, coloured by its gain or loss.
export function createAgentHeatmapMarkup(agents) {
  if (agents === null || agents === undefined || (Array.isArray(agents) && agents.length === 0)) {
    return '<p class="heatmap-empty" role="status">Agent performance unavailable</p>';
  }
  if (!Array.isArray(agents)) {
    throw new TypeError("Agent performance data must be an array.");
  }

  const groups = new Map([...HEATMAP_GROUPS.keys()].map(type => [type, []]));
  agents.forEach((agent, index) => {
    if (!agent
      || typeof agent.id !== "string"
      || typeof agent.label !== "string"
      || !groups.has(agent.type)
      || !(agent.pnl === null || Number.isFinite(agent.pnl))) {
      throw new TypeError(`Invalid agent performance record at index ${index}.`);
    }
    groups.get(agent.type).push(agent);
  });

  const withoutNumber = label => label.replace(/ #\d+$/, "");
  const sectorCounts = new Map();
  for (const agent of groups.get("industrial")) {
    const sector = withoutNumber(agent.label);
    sectorCounts.set(sector, (sectorCounts.get(sector) ?? 0) + 1);
  }
  const tileName = agent => (agent.type === "industrial" && sectorCounts.get(withoutNumber(agent.label)) === 1
    ? withoutNumber(agent.label)
    : agent.label);

  return [...groups.entries()]
    .filter(([, groupAgents]) => groupAgents.length > 0)
    .map(([type, groupAgents]) => {
      const { label, dot } = HEATMAP_GROUPS.get(type);
      const headingId = `heat-group-${type}`;
      const tiles = groupAgents.map(agent => {
        const name = escapeHtml(agent.label);
        const pnl = formatPnl(agent.pnl);
        const description = `${name}: ${pnl === "N/A" ? "unknown P&amp;L" : `${pnl} since turn 1`}`;
        return [
          `<div class="heat-tile" role="listitem" data-agent-id="${escapeHtml(agent.id)}" style="background: ${heatTileColor(agent.pnl)}" title="${description}" aria-label="${description}">`,
          `<span class="heat-name">${escapeHtml(tileName(agent))}</span>`,
          `<strong class="heat-pnl">${pnl}</strong>`,
          "</div>",
        ].join("");
      }).join("");
      return [
        `<div class="heat-group" role="group" aria-labelledby="${headingId}">`,
        `<p class="heat-group-title" id="${headingId}"><i class="heat-dot ${dot}" aria-hidden="true"></i>${label}</p>`,
        `<div class="heat-tiles" role="list">${tiles}</div>`,
        "</div>",
      ].join("");
    }).join("");
}

const AGENT_TYPES = new Map([
  ["industrial", { label: "Industrials", tone: "green" }],
  ["trend", { label: "Trend followers", tone: "violet" }],
  ["marketmaker", { label: "Market makers", tone: "cyan" }],
  ["random", { label: "Random traders", tone: "amber" }],
]);

const twoDecimals = new Intl.NumberFormat("en-GB", { minimumFractionDigits: 2, maximumFractionDigits: 2 });

// Short amount in euros such as €1.20M.
export function formatEuroCompact(value) {
  if (!Number.isFinite(value)) {
    return "N/A";
  }
  const sign = value < 0 ? "−" : "";
  const size = Math.abs(value);
  if (size >= 1e6) {
    return `${sign}€${twoDecimals.format(size / 1e6)}M`;
  }
  if (size >= 1e3) {
    return `${sign}€${twoDecimals.format(size / 1e3)}k`;
  }
  return `${sign}€${twoDecimals.format(size)}`;
}

// Percent with its sign.
function formatSignedPercent(value) {
  const rounded = Math.round(value * 100) / 100;
  const sign = rounded > 0 ? "+" : rounded < 0 ? "−" : "";
  return `${sign}${twoDecimals.format(Math.abs(rounded))}%`;
}

// “Who wins, who loses” rows by agent type.
export function createWealthMarkup(rows) {
  if (!Array.isArray(rows) || rows.length === 0) {
    return '<p class="panel-empty" role="status">Wealth unavailable</p>';
  }
  const largest = Math.max(...rows.map(row => (Number.isFinite(row.change) ? Math.abs(row.change) : 0)));
  return rows.map(row => {
    const type = AGENT_TYPES.get(row.type);
    if (!type || !Number.isFinite(row.wealth)) {
      throw new TypeError(`Invalid wealth row: ${row?.type}.`);
    }
    const known = Number.isFinite(row.change);
    const direction = !known || row.change === 0 ? "" : row.change > 0 ? "up" : "down";
    const share = known && largest > 0 ? Math.abs(row.change) / largest * 50 : 0;
    const bar = direction === ""
      ? ""
      : `<span class="wealth-fill ${direction}" style="width: ${Number(share.toFixed(2))}%"></span>`;
    return [
      '<div class="wealth-item">',
      '<p class="wealth-line">',
      `<i class="wealth-dot ${type.tone}" aria-hidden="true"></i>`,
      `<span class="wealth-name">${type.label}</span>`,
      `<span class="wealth-value">${formatEuroCompact(row.wealth)}</span>`,
      `<strong class="wealth-change ${direction}">${known ? formatSignedPercent(row.change) : "N/A"}</strong>`,
      "</p>",
      `<div class="wealth-bar" aria-hidden="true"><span class="wealth-zero"></span>${bar}</div>`,
      "</div>",
    ].join("");
  }).join("");
}

const EVENT_ICONS = new Map([
  ["auction", { icon: "gavel", tone: "cyan" }],
  ["reopening", { icon: "check", tone: "green" }],
  ["surrender", { icon: "check", tone: "green" }],
  ["circuitBreaker", { icon: "shield", tone: "amber" }],
  ["bubble", { icon: "bubble", tone: "red" }],
  ["msr", { icon: "reserve", tone: "violet" }],
  ["cap", { icon: "reserve", tone: "violet" }],
]);

// Items of the regulator feed.
export function createRegulatorEventsMarkup(events) {
  if (!Array.isArray(events) || events.length === 0) {
    return '<p class="panel-empty" role="status">No events yet</p>';
  }
  return events.map(event => {
    const style = EVENT_ICONS.get(event?.type);
    if (!style || !Number.isSafeInteger(event.turn)) {
      throw new TypeError(`Invalid regulator event: ${event?.type}.`);
    }
    return [
      `<article class="feed-item" data-major="${event.major === true}">`,
      `<span class="feed-icon ${style.tone}" aria-hidden="true"><img src="assets/icon-${style.icon}.svg" alt="" width="14" height="14"></span>`,
      '<div class="feed-copy">',
      `<p class="feed-line"><strong>${escapeHtml(event.title)}</strong><span>T${event.turn}</span></p>`,
      `<p class="feed-message">${escapeHtml(event.message)}</p>`,
      "</div>",
      "</article>",
    ].join("");
  }).join("");
}

// Filters the regulator feed by event type.
export function installFeedFilter() {
  const feed = document.querySelector(".feed");
  const buttons = document.querySelectorAll(".feed-filter button");
  buttons.forEach(button => {
    button.addEventListener("click", () => {
      buttons.forEach(other => other.setAttribute("aria-pressed", String(other === button)));
      if (feed) {
        feed.dataset.filter = button.dataset.filter;
      }
    });
  });
}

// Fills every panel with a snapshot.
export function initializeDashboard(snapshot) {
  if (!snapshot || typeof snapshot !== "object") {
    throw new TypeError("Dashboard snapshot is required.");
  }
  const indicators = calculateMarketIndicators(snapshot);
  const kpis = formatKpiValues(indicators);
  const kpiHistoryKeys = new Map([
    ["fundamentalGap", "fundamentalGap"],
    ["volatility", "volatility"],
    ["volume", "volume"],
    ["averageSpread", "spread"],
    ["drawdown", "drawdown"],
    ["circulatingAllowances", "circulatingAllowances"],
    ["msrReserve", "msrReserve"],
  ]);
  const write = (selector, update) => {
    const element = document.querySelector(selector);
    if (element) {
      update(element);
    }
  };

  write(".order-card .book", book => {
    const lastPoint = Array.isArray(snapshot.priceSeries) ? snapshot.priceSeries.at(-1) : undefined;
    const lastPrice = lastPoint ? { price: lastPoint.price, change: snapshot.ticker?.spotChange ?? null } : null;
    book.innerHTML = createOrderBookMarkup(snapshot.orderBook, lastPrice);
  });
  write(".transactions tbody", body => {
    body.innerHTML = createTransactionsMarkup(snapshot.transactions);
  });
  write("#transactions-count", element => {
    const count = Array.isArray(snapshot.transactions) ? snapshot.transactions.length : 0;
    element.textContent = count === 0 ? "" : `Last ${count} trade${count > 1 ? "s" : ""}`;
  });
  write(".heatmap-body", body => {
    body.innerHTML = createAgentHeatmapMarkup(snapshot.agents);
  });
  write("#agents-count", element => {
    const count = Array.isArray(snapshot.agents) ? snapshot.agents.length : 0;
    element.textContent = count === 0 ? "Gain or loss %" : `Gain or loss % · ${count} agent${count > 1 ? "s" : ""}`;
  });
  write("#what-happens", element => {
    element.textContent = snapshot.situation ?? "Waiting for the first turn.";
  });
  write(".wealth-body", body => {
    body.innerHTML = createWealthMarkup(snapshot.wealthByType);
  });
  write(".feed", feed => {
    feed.innerHTML = createRegulatorEventsMarkup(snapshot.regulatorEvents);
  });
  write("#turn-volume", element => {
    element.textContent = indicators.volume === null ? "N/A" : formatCompactQuantity(indicators.volume);
  });
  document.querySelectorAll(".kpi-grid .kpi[data-kpi]").forEach(card => {
    const key = card.dataset.kpi;
    const value = card.querySelector(".kpi-value");
    const sparkline = card.querySelector(".kpi-spark");
    if (value && kpis.has(key)) {
      const view = kpis.get(key);
      value.textContent = view.text;
      for (const tone of ["up", "down", "amber"]) {
        value.classList.toggle(tone, view.tone === tone);
      }
    }
    if (sparkline && kpiHistoryKeys.has(key)) {
      sparkline.innerHTML = createSparklineMarkup(snapshot.kpiHistory?.[kpiHistoryKeys.get(key)], key);
    }
  });

  return snapshot;
}

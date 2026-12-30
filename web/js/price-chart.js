// Price chart: candles or line, fundamental value, moving average, real price, zoom.

export const CANDLE_TURN_COUNT = 5;
const VIEWBOX_WIDTH = 1128;
const VIEWBOX_HEIGHT = 470;
const PLOT = Object.freeze({
  left: 0,
  right: 1056,
  top: 16,
  bottom: 400,
});
const EDGE_MARGIN = 5.5;
const VOLUME = Object.freeze({ bottom: 470, maxHeight: 60 });
const LABEL_X = 1058;
const AXIS_LABEL_X = 1066;
const Y_TICK_COUNT = 6;
const CANDLE_WIDTH_RATIO = 0.68;
const CANDLE_WIDTH_RANGE = Object.freeze({ min: 1, max: 11 });
const MIN_VISIBLE_TURNS = 25;
export const FULL_VIEW = Object.freeze({ span: null, end: null });
const MONO_CHARACTER_RATIO = 0.6;

const chartNumber = value => Number(value.toFixed(3));
const fundamentalTagFormatter = new Intl.NumberFormat("en-GB", {
  minimumFractionDigits: 1,
  maximumFractionDigits: 1,
});
const priceFormatter = new Intl.NumberFormat("en-GB", {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});
const percentFormatter = new Intl.NumberFormat("en-GB", {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
  signDisplay: "always",
});

// Groups the turns into candles of CANDLE_TURN_COUNT turns.
export function aggregateCandles(series) {
  if (!Array.isArray(series)) {
    throw new TypeError("Price series must be an array.");
  }

  const candles = [];

  for (let start = 0; start < series.length; start += CANDLE_TURN_COUNT) {
    const points = series.slice(start, start + CANDLE_TURN_COUNT);

    points.forEach((point, index) => {
      if (!point || !Number.isFinite(point.turn) || !Number.isFinite(point.price)) {
        throw new TypeError(`Invalid price point at index ${start + index}.`);
      }
    });

    const prices = points.map(point => point.price);
    candles.push({
      startTurn: points[0].turn,
      endTurn: points[points.length - 1].turn,
      open: points[0].price,
      close: points[points.length - 1].price,
      high: Math.max(...prices, ...points.map(point => point.high).filter(Number.isFinite)),
      low: Math.min(...prices, ...points.map(point => point.low).filter(Number.isFinite)),
      volume: points.reduce((total, point) => total + (Number.isFinite(point.volume) ? point.volume : 0), 0),
    });
  }

  return candles;
}

// First and last turn shown for a zoom.
export function resolveChartWindow(turnCount, view) {
  const end = view.end === null ? turnCount : Math.min(view.end, turnCount);
  const span = view.span === null ? turnCount : view.span;
  const start = Math.floor(Math.max(0, end - span) / CANDLE_TURN_COUNT) * CANDLE_TURN_COUNT;
  return { start, end, live: end === turnCount };
}

// Zooms in or out around an anchor.
export function zoomChartView(turnCount, view, factor, anchor = 1) {
  const { start, end, live } = resolveChartWindow(turnCount, view);
  const visible = end - start;
  const step = factor < 1 ? Math.floor : Math.ceil;
  const span = Math.max(MIN_VISIBLE_TURNS, step((visible * factor) / CANDLE_TURN_COUNT) * CANDLE_TURN_COUNT);
  if (span >= turnCount) {
    return FULL_VIEW;
  }
  if (live && anchor > 0.8) {
    return { span, end: null };
  }
  return clampView(turnCount, span, start + anchor * visible + (1 - anchor) * span);
}

// Moves the zoomed window by some turns.
export function panChartView(turnCount, view, turns) {
  if (view.span === null || view.span >= turnCount) {
    return view;
  }
  return clampView(turnCount, view.span, resolveChartWindow(turnCount, view).end + turns);
}

// Keeps the window inside the run.
function clampView(turnCount, span, end) {
  const aligned = Math.max(span, Math.round(end / CANDLE_TURN_COUNT) * CANDLE_TURN_COUNT);
  return { span, end: aligned >= turnCount ? null : aligned };
}

// Price axis that fits the values shown.
export function createPriceScale(values, top = PLOT.top, bottom = PLOT.bottom) {
  if (!Array.isArray(values)) {
    throw new TypeError("Scale values must be an array.");
  }
  if (!Number.isFinite(top) || !Number.isFinite(bottom) || top >= bottom) {
    throw new RangeError("Scale bounds must be finite and top must be less than bottom.");
  }
  if (values.length === 0) {
    return null;
  }

  let minimum = Infinity;
  let maximum = -Infinity;

  values.forEach((value, index) => {
    if (!Number.isFinite(value)) {
      throw new TypeError(`Invalid scale value at index ${index}.`);
    }
    minimum = Math.min(minimum, value);
    maximum = Math.max(maximum, value);
  });

  const valueRange = maximum - minimum;
  const padding = valueRange === 0
    ? Math.max(Math.abs(minimum) * 0.05, 1)
    : valueRange * 0.05;
  const domainMinimum = minimum >= 0 ? Math.max(0, minimum - padding) : minimum - padding;
  const domainMaximum = maximum + padding;

  if (!Number.isFinite(domainMinimum) || !Number.isFinite(domainMaximum) || domainMinimum >= domainMaximum) {
    throw new RangeError("Price range cannot be represented on the chart.");
  }

  return Object.freeze({
    minimum: domainMinimum,
    maximum: domainMaximum,
    map(value) {
      if (!Number.isFinite(value)) {
        throw new TypeError("Scale input must be finite.");
      }
      return bottom - ((value - domainMinimum) / (domainMaximum - domainMinimum)) * (bottom - top);
    },
  });
}

// x position of a turn.
function getTurnPosition(turn, firstTurn, lastTurn) {
  const left = PLOT.left + EDGE_MARGIN;
  const right = PLOT.right - EDGE_MARGIN;
  if (firstTurn === lastTurn) {
    return (left + right) / 2;
  }
  return left + ((turn - firstTurn) / (lastTurn - firstTurn)) * (right - left);
}

// x position of the middle of a candle.
function candleCenter(candle, firstTurn, lastTurn) {
  return getTurnPosition((candle.startTurn + candle.endTurn) / 2, firstTurn, lastTurn);
}

// Width of a candle for the number of candles shown.
function candleWidth(candleCount) {
  const pitch = (PLOT.right - PLOT.left) / candleCount;
  return chartNumber(Math.min(CANDLE_WIDTH_RANGE.max, Math.max(CANDLE_WIDTH_RANGE.min, pitch * CANDLE_WIDTH_RATIO)));
}

// SVG candles.
function createCandlesMarkup(candles, scale) {
  const firstTurn = candles[0].startTurn;
  const lastTurn = candles[candles.length - 1].endTurn;
  const width = candleWidth(candles.length);

  return candles.map(candle => {
    const x = candleCenter(candle, firstTurn, lastTurn);
    const openY = scale.map(candle.open);
    const closeY = scale.map(candle.close);
    const bodyHeight = Math.max(Math.abs(closeY - openY), 1);
    const bodyY = (openY + closeY - bodyHeight) / 2;
    const direction = candle.close >= candle.open ? "up" : "down";

    return [
      `<g class="candle-${direction}">`,
      `<line x1="${chartNumber(x)}" y1="${chartNumber(scale.map(candle.high))}" x2="${chartNumber(x)}" y2="${chartNumber(scale.map(candle.low))}"/>`,
      `<rect x="${chartNumber(x - width / 2)}" y="${chartNumber(bodyY)}" width="${width}" height="${chartNumber(bodyHeight)}"/>`,
      "</g>",
    ].join("");
  }).join("");
}

// Volume bars under the candles.
function createVolumeMarkup(candles) {
  const firstTurn = candles[0].startTurn;
  const lastTurn = candles[candles.length - 1].endTurn;
  const width = candleWidth(candles.length);
  const largest = Math.max(...candles.map(candle => candle.volume));
  if (!(largest > 0)) {
    return "";
  }

  const bars = candles
    .filter(candle => candle.volume > 0)
    .map(candle => {
      const x = candleCenter(candle, firstTurn, lastTurn);
      const height = (candle.volume / largest) * VOLUME.maxHeight;
      const direction = candle.close >= candle.open ? "up" : "down";
      return `<rect class="volume-${direction}" x="${chartNumber(x - width / 2)}" y="${chartNumber(VOLUME.bottom - height)}" width="${width}" height="${chartNumber(height)}"/>`;
    })
    .join("");
  return `<g class="chart-volume" aria-hidden="true">${bars}</g>`;
}

// Width of a price tag for its text.
function tagWidth(text, fontSize, horizontalPadding) {
  return chartNumber(text.length * fontSize * MONO_CHARACTER_RATIO + 2 * horizontalPadding);
}

// Tags of the last price, fundamental value and real price.
function createLastPriceMarkup(series, scale) {
  const latest = series[series.length - 1];
  const dotX = getTurnPosition(latest.turn, series[0].turn, latest.turn);
  const priceY = scale.map(latest.price);
  const priceText = priceFormatter.format(latest.price);
  const priceTag = { height: 23, y: priceY };
  const parts = [
    `<g class="chart-last-price" aria-hidden="true">`,
    `<line class="chart-last-line" x1="${PLOT.left}" y1="${chartNumber(priceY)}" x2="${PLOT.right}" y2="${chartNumber(priceY)}"/>`,
    `<circle class="chart-last-halo" cx="${chartNumber(dotX)}" cy="${chartNumber(priceY)}" r="9"/>`,
    `<circle class="chart-last-dot" cx="${chartNumber(dotX)}" cy="${chartNumber(priceY)}" r="4"/>`,
    `<g class="chart-price-tag">`,
    `<rect x="${LABEL_X}" y="${chartNumber(priceY - priceTag.height / 2)}" width="${tagWidth(priceText, 11.5, 8)}" height="${priceTag.height}" rx="5"/>`,
    `<text x="${LABEL_X + 8}" y="${chartNumber(priceY + 4)}">${priceText}</text>`,
    "</g>",
  ];
  const tags = [priceTag];

  const fundamental = getOptionalSeriesValue(latest, "fundamental", series.length - 1);
  if (fundamental !== null) {
    const height = 21;
    const gap = (priceTag.height + height) / 2 + 2;
    const arrow = fundamental > scale.maximum ? " ↑" : fundamental < scale.minimum ? " ↓" : "";
    let y = scale.map(Math.min(scale.maximum, Math.max(scale.minimum, fundamental)));
    if (Math.abs(y - priceY) < gap) {
      y = fundamental <= latest.price ? priceY + gap : priceY - gap;
    }
    const text = `FV ${fundamentalTagFormatter.format(fundamental)}${arrow}`;
    parts.push(
      `<g class="chart-fundamental-tag">`,
      `<rect x="${LABEL_X + 0.5}" y="${chartNumber(y - height / 2 + 0.5)}" width="${tagWidth(text, 10, 6) - 1}" height="${height - 1}" rx="4"/>`,
      `<text x="${LABEL_X + 6}" y="${chartNumber(y + 3.5)}">${text}</text>`,
      "</g>",
    );
    tags.push({ height, y });
  }

  const real = getOptionalSeriesValue(latest, "real", series.length - 1);
  if (real !== null) {
    const height = 21;
    const y = findFreeLabelPosition(scale.map(real), height, tags);
    const text = `Real ${fundamentalTagFormatter.format(real)}`;
    parts.push(
      `<g class="chart-real-tag">`,
      `<rect x="${LABEL_X + 0.5}" y="${chartNumber(y - height / 2 + 0.5)}" width="${tagWidth(text, 10, 6) - 1}" height="${height - 1}" rx="4"/>`,
      `<text x="${LABEL_X + 6}" y="${chartNumber(y + 3.5)}">${text}</text>`,
      "</g>",
    );
    tags.push({ height, y });
  }
  parts.push("</g>");
  return { markup: parts.join(""), tags };
}

// Closest height where a tag does not overlap the others.
function findFreeLabelPosition(wanted, height, tags) {
  const gaps = tags.map(tag => (tag.height + height) / 2 + 2);
  const isFree = y => tags.every((tag, index) => Math.abs(tag.y - y) >= gaps[index] - 0.001);
  return [wanted, ...tags.flatMap((tag, index) => [tag.y - gaps[index], tag.y + gaps[index]])]
    .filter(y => isFree(y) && y - height / 2 >= 0 && y + height / 2 <= VIEWBOX_HEIGHT)
    .sort((a, b) => Math.abs(a - wanted) - Math.abs(b - wanted))[0] ?? wanted;
}

// Price grid and labels.
function createAxesMarkup(scale, tags) {
  const yTicks = Array.from({ length: Y_TICK_COUNT }, (_, index) => {
    const value = scale.maximum - ((scale.maximum - scale.minimum) * index) / (Y_TICK_COUNT - 1);
    return { value, y: scale.map(value) };
  });

  const grid = yTicks
    .map(tick => `<line x1="${PLOT.left}" y1="${chartNumber(tick.y)}" x2="${PLOT.right}" y2="${chartNumber(tick.y)}"/>`)
    .join("");
  const labels = yTicks
    .filter(tick => tags.every(tag => Math.abs(tick.y - tag.y) > tag.height / 2 + 6))
    .map(tick => `<text x="${AXIS_LABEL_X}" y="${chartNumber(tick.y + 4)}">${priceFormatter.format(tick.value)}</text>`)
    .join("");

  return {
    grid: `<g class="chart-grid" aria-hidden="true">${grid}</g>`,
    labels: `<g class="chart-axis" aria-hidden="true">${labels}</g>`,
  };
}

// A value of a series, or null when missing.
function getOptionalSeriesValue(point, field, index) {
  const value = point[field];

  if (value === null || value === undefined) {
    return null;
  }
  if (!Number.isFinite(value)) {
    throw new TypeError(`Invalid ${field} value at index ${index}.`);
  }
  return value;
}

// SVG path of a line (price, fundamental value, moving average, real price).
function createSeriesPath(series, field, scale, firstTurn, lastTurn) {
  const segments = [];
  let segment = [];

  series.forEach((point, index) => {
    const value = getOptionalSeriesValue(point, field, index);

    if (value === null) {
      if (segment.length > 0) {
        segments.push(segment);
        segment = [];
      }
      return;
    }

    segment.push({
      turn: point.turn,
      value,
    });
  });

  if (segment.length > 0) {
    segments.push(segment);
  }

  return segments.map(points => {
    const [first, ...rest] = points;
    const start = `M ${chartNumber(getTurnPosition(first.turn, firstTurn, lastTurn))} ${chartNumber(scale.map(first.value))}`;
    const lines = rest
      .map(point => `L ${chartNumber(getTurnPosition(point.turn, firstTurn, lastTurn))} ${chartNumber(scale.map(point.value))}`)
      .join(" ");

    return `${start}${lines ? ` ${lines}` : ""}`;
  }).join(" ");
}

// Shaded zones of the bubbles.
function createBubbleMarkup(series, firstTurn, lastTurn) {
  const ranges = [];
  let startTurn = null;
  let endTurn = null;

  const finishRange = () => {
    if (startTurn !== null) {
      ranges.push({ startTurn, endTurn });
      startTurn = null;
      endTurn = null;
    }
  };

  series.forEach(point => {
    if (point.bubble !== true) {
      finishRange();
      return;
    }

    if (startTurn === null || point.turn !== endTurn + 1) {
      finishRange();
      startTurn = point.turn;
    }
    endTurn = point.turn;
  });
  finishRange();

  if (ranges.length === 0) {
    return "";
  }

  const rectangles = ranges.map(range => {
    const startX = firstTurn === lastTurn
      ? getTurnPosition(firstTurn, firstTurn, lastTurn) - 6
      : getTurnPosition(Math.max(firstTurn, range.startTurn - 0.5), firstTurn, lastTurn);
    const endX = firstTurn === lastTurn
      ? startX + 12
      : getTurnPosition(Math.min(lastTurn, range.endTurn + 0.5), firstTurn, lastTurn);

    return `<rect class="chart-bubble" x="${chartNumber(startX)}" y="${PLOT.top}" width="${chartNumber(endX - startX)}" height="${PLOT.bottom - PLOT.top}"/>`;
  }).join("");

  return `<g aria-hidden="true">${rectangles}</g>`;
}

// The whole price chart.
export function createCandlestickMarkup(series, { live = true, zoomed = false } = {}) {
  const candles = aggregateCandles(series);

  if (candles.length === 0) {
    return `<text class="chart-axis chart-empty" x="${VIEWBOX_WIDTH / 2}" y="${VIEWBOX_HEIGHT / 2}" text-anchor="middle">No price data to display</text>`;
  }

  const overlayValues = series.flatMap((point, index) => [
    zoomed ? null : getOptionalSeriesValue(point, "fundamental", index),
    getOptionalSeriesValue(point, "movingAverage", index),
    getOptionalSeriesValue(point, "real", index),
  ]).filter(value => value !== null);
  const values = [
    ...candles.flatMap(candle => [candle.low, candle.high]),
    ...overlayValues,
  ];
  const scale = createPriceScale(values);
  const firstTurn = candles[0].startTurn;
  const lastTurn = candles[candles.length - 1].endTurn;
  const pricePath = createSeriesPath(series, "price", scale, firstTurn, lastTurn);
  const fundamentalPath = createSeriesPath(series, "fundamental", scale, firstTurn, lastTurn);
  const movingAveragePath = createSeriesPath(series, "movingAverage", scale, firstTurn, lastTurn);
  const realPath = createSeriesPath(series, "real", scale, firstTurn, lastTurn);
  const lastPrice = live ? createLastPriceMarkup(series, scale) : { markup: "", tags: [] };
  const axes = createAxesMarkup(scale, lastPrice.tags);

  return [
    createBubbleMarkup(series, firstTurn, lastTurn),
    axes.grid,
    createVolumeMarkup(candles),
    `<g class="candles" aria-hidden="true">${createCandlesMarkup(candles, scale)}</g>`,
    `<g class="line-series" aria-hidden="true">`,
    pricePath ? `<path class="chart-line" d="${pricePath}"/>` : "",
    "</g>",
    `<clipPath id="chart-plot"><rect x="${PLOT.left}" y="${PLOT.top - 2}" width="${PLOT.right - PLOT.left}" height="${PLOT.bottom - PLOT.top + 4}"/></clipPath>`,
    `<g class="overlays" aria-hidden="true" clip-path="url(#chart-plot)">`,
    fundamentalPath ? `<path class="chart-fv" d="${fundamentalPath}"/>` : "",
    movingAveragePath ? `<path class="chart-ma" d="${movingAveragePath}"/>` : "",
    realPath ? `<path class="chart-real" d="${realPath}"/>` : "",
    "</g>",
    lastPrice.markup,
    axes.labels,
  ].join("");
}

// Last price, change, yearly high and low.
export function summarizePriceSeries(series) {
  if (!Array.isArray(series) || series.length === 0) {
    throw new TypeError("Price series must contain at least one turn.");
  }

  const prices = series.map((point, index) => {
    if (!point || !Number.isFinite(point.price)) {
      throw new TypeError(`Invalid price point at index ${index}.`);
    }
    return point.price;
  });
  const latest = series[series.length - 1];

  if (!Number.isFinite(latest.fundamental)) {
    throw new TypeError("The latest turn must have a finite fundamental value.");
  }

  const comparisonIndex = series.length - 1 - 20;
  const comparisonPrice = comparisonIndex >= 0 ? prices[comparisonIndex] : null;

  if (comparisonPrice === 0) {
    throw new RangeError("Cannot calculate a percentage change from a zero price.");
  }

  return {
    currentPrice: latest.price,
    change20Turns: comparisonPrice === null
      ? null
      : ((latest.price - comparisonPrice) / comparisonPrice) * 100,
    annualHigh: Math.max(...prices),
    annualLow: Math.min(...prices),
    fundamental: latest.fundamental,
  };
}

// Splits a price into units and cents for the large display.
export function splitPrice(value) {
  const text = priceFormatter.format(value);
  const point = text.lastIndexOf(".");
  return { whole: text.slice(0, point), fraction: text.slice(point) };
}

// Arrow and text of a price change.
export function describePriceChange(change) {
  if (change === null) {
    return { text: "—", direction: null };
  }
  const rounded = Math.round(change * 100) / 100;
  if (rounded === 0) {
    return { text: `${percentFormatter.format(0)}%`.replace("+", ""), direction: null };
  }
  return rounded > 0
    ? { text: `▲ ${percentFormatter.format(rounded)}%`, direction: "up" }
    : { text: `▼ ${percentFormatter.format(rounded)}%`, direction: "down" };
}

// Finds an element or throws.
function requireElement(root, selector) {
  const element = root.querySelector(selector);

  if (!element) {
    throw new Error(`Required price chart element not found: ${selector}`);
  }
  return element;
}

let chartView = FULL_VIEW;
let drawnSeries = [];
let showReal = true;

// Redraws the chart with the latest snapshot.
function drawChart() {
  const card = requireElement(document, ".price-card");
  const svg = requireElement(card, ".chart-box svg");
  const turnCount = drawnSeries.length;
  const { start, end, live } = resolveChartWindow(turnCount, chartView);
  const visible = drawnSeries.slice(start, end).map(point => showReal ? point : { ...point, real: null });
  const zoomed = end - start < turnCount;
  svg.querySelector(".chart-drawing")?.remove();
  svg.insertAdjacentHTML("beforeend", `<g class="chart-drawing">${createCandlestickMarkup(visible, { live, zoomed })}</g>`);

  card.querySelector(".chart-range").textContent = zoomed ? `Turns ${visible[0].turn} to ${visible.at(-1).turn}` : "";
  card.querySelector('[data-zoom="in"]').disabled = Math.min(chartView.span ?? Infinity, end - start) <= MIN_VISIBLE_TURNS;
  card.querySelector('[data-zoom="out"]').disabled = !zoomed;
  card.querySelector('[data-zoom="all"]').disabled = !zoomed;
  card.querySelector(".chart-live").hidden = live;
  card.querySelector(".chart-box").classList.toggle("is-zoomed", zoomed);
}

// Zoom buttons, wheel and drag on the chart.
function installChartZoom(card) {
  const box = requireElement(card, ".chart-box");
  const expandButton = requireElement(card, ".chart-expand");
  const setView = view => {
    chartView = view;
    drawChart();
  };
  const zoom = (factor, anchor) => setView(zoomChartView(drawnSeries.length, chartView, factor, anchor));
  const pan = turns => setView(panChartView(drawnSeries.length, chartView, turns));
  const visibleTurns = () => {
    const { start, end } = resolveChartWindow(drawnSeries.length, chartView);
    return end - start;
  };
  const plotWidth = () => requireElement(box, "svg").getBoundingClientRect().width * (PLOT.right / VIEWBOX_WIDTH);
  const anchorAt = clientX => {
    const left = requireElement(box, "svg").getBoundingClientRect().left;
    return Math.min(1, Math.max(0, (clientX - left) / plotWidth()));
  };

  const actions = { in: () => zoom(0.6, 1), out: () => zoom(1 / 0.6, 1), all: () => setView(FULL_VIEW) };
  card.querySelectorAll("[data-zoom]").forEach(button => {
    button.addEventListener("click", actions[button.dataset.zoom]);
  });
  requireElement(card, ".chart-live").addEventListener("click", () => setView({ ...chartView, end: null }));

  let lastPageScroll = -Infinity;
  window.addEventListener("scroll", () => {
    lastPageScroll = performance.now();
  }, { passive: true });
  box.addEventListener("wheel", event => {
    const zoomed = chartView.span !== null;
    if (drawnSeries.length <= MIN_VISIBLE_TURNS || performance.now() - lastPageScroll < 300) {
      return;
    }
    if (Math.abs(event.deltaX) > Math.abs(event.deltaY) || event.shiftKey) {
      if (zoomed) {
        event.preventDefault();
        pan(((event.deltaX || event.deltaY) / plotWidth()) * visibleTurns());
      }
      return;
    }
    if (event.deltaY === 0 || (event.deltaY > 0 && !zoomed)) {
      return;
    }
    event.preventDefault();
    zoom(event.deltaY < 0 ? 0.8 : 1.25, anchorAt(event.clientX));
  }, { passive: false });

  const pointers = new Map();
  let gesture = null;
  const startGesture = () => {
    const [first, second] = [...pointers.values()];
    gesture = first === undefined ? null : {
      view: chartView,
      turns: visibleTurns(),
      x: first,
      distance: second === undefined ? null : Math.max(1, Math.abs(second - first)),
    };
  };
  box.addEventListener("pointerdown", event => {
    if (event.button !== 0 || drawnSeries.length === 0) {
      return;
    }
    pointers.set(event.pointerId, event.clientX);
    box.setPointerCapture(event.pointerId);
    startGesture();
  });
  box.addEventListener("pointermove", event => {
    if (!pointers.has(event.pointerId)) {
      return;
    }
    pointers.set(event.pointerId, event.clientX);
    const [first, second] = [...pointers.values()];
    if (gesture.distance !== null && second !== undefined) {
      const factor = gesture.distance / Math.max(1, Math.abs(second - first));
      setView(zoomChartView(drawnSeries.length, gesture.view, factor, anchorAt((first + second) / 2)));
    } else if (gesture.view.span !== null) {
      box.classList.add("is-dragging");
      setView(panChartView(drawnSeries.length, gesture.view, -((first - gesture.x) / plotWidth()) * gesture.turns));
    }
  });
  for (const name of ["pointerup", "pointercancel"]) {
    box.addEventListener(name, event => {
      pointers.delete(event.pointerId);
      box.classList.remove("is-dragging");
      startGesture();
    });
  }

  box.addEventListener("dblclick", actions.all);

  box.addEventListener("keydown", event => {
    const quarter = Math.max(CANDLE_TURN_COUNT, visibleTurns() / 4);
    const action = {
      "+": actions.in, "=": actions.in, "-": actions.out, 0: actions.all,
      ArrowLeft: () => pan(-quarter), ArrowRight: () => pan(quarter),
    }[event.key];
    if (action && !event.ctrlKey && !event.metaKey && !event.altKey) {
      event.preventDefault();
      action();
    }
  });

  const setExpanded = expanded => {
    card.classList.toggle("is-expanded", expanded);
    document.documentElement.classList.toggle("has-expanded-chart", expanded);
    expandButton.setAttribute("aria-pressed", String(expanded));
    expandButton.title = expanded ? "Shrink the chart (Esc)" : "Expand the chart";
  };
  expandButton.addEventListener("click", () => setExpanded(!card.classList.contains("is-expanded")));
  document.addEventListener("keydown", event => {
    if (event.key === "Escape" && card.classList.contains("is-expanded") && !document.querySelector("dialog[open]")) {
      setExpanded(false);
    }
  });
}

// Updates the price card.
export function renderPriceChart(snapshot) {
  if (!snapshot || typeof snapshot !== "object" || !Array.isArray(snapshot.priceSeries)) {
    throw new TypeError("Price chart snapshot is required.");
  }
  const card = requireElement(document, ".price-card");
  const priceWhole = requireElement(card, "#current-price-whole");
  const priceFraction = requireElement(card, "#current-price-fraction");
  const changeBadge = requireElement(card, "#price-change");
  const annualHigh = requireElement(card, "#annual-high");
  const annualLow = requireElement(card, "#annual-low");
  const fundamental = requireElement(card, "#fundamental-price");
  const series = snapshot.priceSeries;

  if (series.length < drawnSeries.length) {
    chartView = { ...chartView, end: null };
  }
  drawnSeries = series;
  drawChart();

  if (series.length === 0) {
    for (const element of [priceWhole, changeBadge, annualHigh, annualLow, fundamental]) {
      element.textContent = "—";
    }
    priceFraction.textContent = "";
    changeBadge.classList.remove("up", "down");
    return;
  }

  const summary = summarizePriceSeries(series);
  const price = splitPrice(summary.currentPrice);
  priceWhole.textContent = price.whole;
  priceFraction.textContent = price.fraction;
  annualHigh.textContent = priceFormatter.format(summary.annualHigh);
  annualLow.textContent = priceFormatter.format(summary.annualLow);
  fundamental.textContent = priceFormatter.format(summary.fundamental);
  const change = describePriceChange(summary.change20Turns);
  changeBadge.textContent = change.text;
  changeBadge.classList.toggle("up", change.direction === "up");
  changeBadge.classList.toggle("down", change.direction === "down");
}

// Sets up the price card once.
export function initializePriceChart(snapshot) {
  if (!snapshot || typeof snapshot !== "object" || !Array.isArray(snapshot.priceSeries)) {
    throw new TypeError("Price chart snapshot is required.");
  }
  const card = requireElement(document, ".price-card");
  const svg = requireElement(card, ".chart-box svg");
  const modeButtons = [...card.querySelectorAll("[data-chart-mode]")];
  const modes = new Set(modeButtons.map(button => button.dataset.chartMode));

  if (modeButtons.length !== 2 || modes.size !== 2 || !modes.has("candles") || !modes.has("line")) {
    throw new Error("Price chart must provide one button for each display mode.");
  }

  const activeButtons = modeButtons.filter(button => button.getAttribute("aria-pressed") === "true");
  if (activeButtons.length !== 1) {
    throw new Error("Exactly one price chart mode must be active initially.");
  }

  renderPriceChart(snapshot);
  installChartZoom(card);
  const realToggle = requireElement(card, "#real-toggle");
  realToggle.addEventListener("click", () => {
    showReal = !showReal;
    realToggle.setAttribute("aria-pressed", String(showReal));
    drawChart();
  });

  const setMode = mode => {
    if (!modes.has(mode)) {
      throw new RangeError(`Unsupported price chart mode: ${mode}`);
    }

    svg.classList.toggle("chart-mode-candles", mode === "candles");
    svg.classList.toggle("chart-mode-line", mode === "line");
    modeButtons.forEach(button => {
      const active = button.dataset.chartMode === mode;
      button.setAttribute("aria-pressed", String(active));
      button.classList.toggle("active", active);
    });
  };

  setMode(activeButtons[0].dataset.chartMode);
  modeButtons.forEach(button => {
    button.addEventListener("click", () => setMode(button.dataset.chartMode));
  });
}

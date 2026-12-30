// Line chart of the Comparison page, drawn in SVG.
import { escapeHtml } from "./dashboard.js";

export const CHART = Object.freeze({ width: 720, height: 300, left: 46, right: 14, top: 12, bottom: 28 });
const EURO = new Intl.NumberFormat("en-GB", { maximumFractionDigits: 2, minimumFractionDigits: 2 });

// Rounded step between axis ticks.
export function niceStep(range, count) {
  const rough = range / count;
  const power = 10 ** Math.floor(Math.log10(rough));
  return [1, 2, 5, 10].map(factor => factor * power).find(step => step >= rough);
}

// Scales that turn a turn index and a price into SVG coordinates.
export function chartGeometry(series, width = CHART.width) {
  const turns = Math.max(0, ...series.map(({ values }) => values.length));
  const highest = Math.max(0, ...series.flatMap(({ values, high = [] }) => [...values, ...high]).filter(Number.isFinite));
  const step = niceStep(highest || 1, 5);
  const top = Math.ceil((highest || 1) / step) * step;
  const x = index => CHART.left + (turns <= 1 ? 0 : (index / (turns - 1)) * (width - CHART.left - CHART.right));
  const y = value => CHART.height - CHART.bottom - (value / top) * (CHART.height - CHART.top - CHART.bottom);
  return { turns, top, step, x, y };
}

const path = (values, { x, y }) => values.map((value, index) => `${index === 0 ? "M" : "L"}${x(index).toFixed(1)} ${y(value).toFixed(1)}`).join("");

// SVG chart of one or more price curves, with optional bands.
export function createLineChart(series, ticks, title, width = CHART.width) {
  const geometry = chartGeometry(series, width);
  if (geometry.turns === 0) {
    return '<p class="empty">No data to display</p>';
  }
  const { top, step, x, y, turns } = geometry;
  const right = width - CHART.right;
  const grid = Array.from({ length: Math.round(top / step) + 1 }, (_, index) => index * step)
    .map(value => `<line x1="${CHART.left}" x2="${right}" y1="${y(value).toFixed(1)}" y2="${y(value).toFixed(1)}"/><text x="${CHART.left - 8}" y="${(y(value) + 4).toFixed(1)}" text-anchor="end">${Number(value.toFixed(2)).toLocaleString("en-GB")}</text>`)
    .join("");
  const shown = ticks.filter(({ index }) => index < turns);
  const widest = Math.max(0, ...shown.map(({ label }) => label.length * 7 + 8));
  const gap = shown.length > 1 ? x(shown[1].index) - x(shown[0].index) : widest;
  const every = Math.max(1, Math.ceil(widest / gap));
  const axis = shown.filter((_, position) => position % every === 0)
    .map(({ index, label }) => `<text x="${x(index).toFixed(1)}" y="${CHART.height - 8}" text-anchor="start">${escapeHtml(label)}</text>`)
    .join("");
  const bands = series.filter(({ low, high }) => low && high)
    .map(({ low, high, color }) => `<path class="band" fill="${color}" d="${path(high, geometry)}${low.map((value, index) => `L${x(index).toFixed(1)} ${y(value).toFixed(1)}`).reverse().join("")}Z"/>`)
    .join("");
  const lines = series.map(({ values, color, dash }) => `<path class="line" stroke="${color}"${dash ? ' stroke-dasharray="6 4"' : ""} d="${path(values, geometry)}"/>`).join("");
  return `<svg class="line-chart" viewBox="0 0 ${width} ${CHART.height}" role="img" aria-label="${escapeHtml(title)}" tabindex="0"><g class="grid">${grid}${axis}</g>${bands}${lines}<line class="crosshair" y1="${CHART.top}" y2="${CHART.height - CHART.bottom}" hidden/></svg>`;
}

// Legend items of a chart.
export function createLegend(series) {
  return series.map(({ label, color, dash }) => `<li><svg width="22" height="4" aria-hidden="true"><line x1="0" x2="22" y1="2" y2="2" stroke="${color}" stroke-width="2"${dash ? ' stroke-dasharray="6 4"' : ""}/></svg>${escapeHtml(label)}</li>`).join("");
}

// Shows the values under the pointer.
export function installChartTooltip(container, series, describeTurn, width = CHART.width) {
  const svg = container.querySelector("svg.line-chart");
  if (!svg) {
    return;
  }
  const { turns, x } = chartGeometry(series, width);
  const crosshair = svg.querySelector(".crosshair");
  const tooltip = document.createElement("div");
  tooltip.className = "chart-tooltip";
  tooltip.hidden = true;
  container.append(tooltip);
  let current = 0;
  const hide = () => {
    tooltip.hidden = true;
    crosshair.setAttribute("hidden", "");
  };
  const show = index => {
    current = Math.min(turns - 1, Math.max(0, index));
    const position = x(current);
    crosshair.removeAttribute("hidden");
    crosshair.setAttribute("x1", position);
    crosshair.setAttribute("x2", position);
    const title = document.createElement("strong");
    title.textContent = describeTurn(current);
    const rows = series.filter(({ values }) => current < values.length).map(({ label, color, values }) => {
      const row = document.createElement("span");
      const key = document.createElement("i");
      key.style.background = color;
      const value = document.createElement("b");
      value.textContent = `€${EURO.format(values[current])}`;
      row.append(key, value, label);
      return row;
    });
    tooltip.replaceChildren(title, ...rows);
    tooltip.hidden = false;
    const left = (position / width) * svg.clientWidth;
    const flip = left + tooltip.offsetWidth + 24 > svg.clientWidth;
    tooltip.style.left = `${Math.max(0, flip ? left - tooltip.offsetWidth - 12 : left + 12)}px`;
  };
  svg.addEventListener("pointermove", event => {
    const bounds = svg.getBoundingClientRect();
    const position = ((event.clientX - bounds.left) / bounds.width) * width;
    show(Math.round(((position - CHART.left) / (width - CHART.left - CHART.right)) * (turns - 1)));
  });
  svg.addEventListener("pointerleave", hide);
  svg.addEventListener("blur", hide);
  svg.addEventListener("focus", () => show(current));
  svg.addEventListener("keydown", event => {
    const move = { ArrowLeft: -1, ArrowRight: 1, PageUp: -10, PageDown: 10 }[event.key];
    if (move) {
      event.preventDefault();
      show(current + move);
    }
  });
}

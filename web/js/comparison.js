// Comparison page: real episodes and saved runs.
import { createLegend, createLineChart, installChartTooltip } from "./comparison-chart.js";
import { createRunRows, describeEpisode, dropRepeatedRuns, EPISODE_TEXTS, parseRunName, parseTicks } from "./comparison-data.js";
import { escapeHtml } from "./dashboard.js";

const RUN_COLORS = ["#8fb0c4", "#c9a86a", "#7fb085", "#a99fc9"];
const REFERENCE_COLOR = "#a9b2b8";
const REAL_COLOR = "#ecebe4";
const MAX_RUNS = RUN_COLORS.length;
const $ = selector => document.querySelector(selector);

// Fetches a URL and returns JSON or text, or throws the server's message.
async function load(url, read = "json") {
  const response = await fetch(url);
  if (!response.ok) {
    throw new Error((await response.text()).trim() || `error ${response.status}`);
  }
  return response[read]();
}

const drawings = new Map();
const resizing = new ResizeObserver(entries => {
  for (const { target } of entries) {
    const drawing = drawings.get(target);
    if (drawing && target.clientWidth > 0 && target.clientWidth !== drawing.width) {
      drawing.paint();
    }
  }
});
// Draws a chart and redraws it when its width changes.
function drawChart(container, legend, series, ticks, title, describeTurn) {
  const drawing = {
    width: 0,
    paint() {
      drawing.width = container.clientWidth || undefined;
      container.innerHTML = createLineChart(series, ticks, title, drawing.width);
      installChartTooltip(container, series, describeTurn, drawing.width);
    },
  };
  drawings.set(container, drawing);
  drawing.paint();
  legend.innerHTML = createLegend(series);
  resizing.observe(container);
}

const yearTicks = (turns, turnsPerYear, label) => Array.from({ length: Math.ceil(turns / turnsPerYear) }, (_, year) => ({ index: year * turnsPerYear, label: label(year) }));

// Draws each real episode with its real price and control.
async function initializeEpisodes() {
  const status = $("#episodes-status");
  let episodes;
  try {
    episodes = await load("/api/study/episodes");
  } catch (error) {
    status.textContent = `The episodes could not be computed: ${error.message}`;
    return;
  }
  status.textContent = `Each episode is simulated ${episodes[0]?.seeds ?? 0} times with different random seeds. The “Simulated price” line is the median; the shaded band holds 8 simulations out of 10.`;
  const grid = $("#episode-grid");
  for (const episode of episodes) {
    const texts = EPISODE_TEXTS[episode.name] ?? { title: episode.name, story: "", control: "control" };
    const card = document.createElement("article");
    card.className = "surface episode";
    card.innerHTML = `<h3>${escapeHtml(texts.title)}</h3><p>${escapeHtml(texts.story)}</p><ul class="legend"></ul><div class="chart"></div><p class="episode-result">${escapeHtml(describeEpisode(episode))}</p>${texts.gap ? `<p class="episode-gap"><strong>Where the gap comes from.</strong> ${escapeHtml(texts.gap)}</p>` : ""}`;
    grid.append(card);
    const start = new Date(`${episode.startDate}T00:00:00Z`);
    const dateOf = index => new Date(start.getTime() + (index * 365.25 / episode.turnsPerYear) * 86400000);
    const series = [
      { label: `Control, ${texts.control}`, color: REFERENCE_COLOR, dash: true, values: episode.control },
      { label: "Simulated price", color: RUN_COLORS[0], values: episode.median, low: episode.low, high: episode.high },
      { label: "Real price", color: REAL_COLOR, values: episode.real },
    ];
    drawChart(card.querySelector(".chart"), card.querySelector(".legend"), series, yearTicks(episode.real.length, episode.turnsPerYear, year => String(start.getUTCFullYear() + year)), `${texts.title}: real, simulated and control prices, in euros`, index => dateOf(index).toLocaleDateString("en-GB", { month: "long", year: "numeric", timeZone: "UTC" }));
  }
}

// Lists the saved runs and draws the prices of the chosen ones.
async function initializeRuns() {
  const status = $("#runs-status");
  const list = $("#run-list");
  const cache = new Map();
  let chosen = [];
  const colors = new Map();
  let request = 0;
  let folders;
  try {
    folders = (await load("/api/results")).sort().reverse();
    const sameNameAndSeed = folder => folder.replace(/^[\d-]+_\d{2}h\d{2}_/, "").replace(/_\d+$/, "");
    const repeated = folders.filter(folder => folders.some(other => other !== folder && sameNameAndSeed(other) === sameNameAndSeed(folder)));
    const params = new Map(await Promise.all(repeated.map(async folder =>
      [folder, await load(`/results/${encodeURIComponent(folder)}/params.json`, "text").catch(() => undefined)])));
    folders = dropRepeatedRuns(folders, folder => params.get(folder));
  } catch (error) {
    status.textContent = `The list of simulations could not be read: ${error.message}`;
    return;
  }
  status.textContent = folders.length === 0 ? "No saved simulation yet. Run one from the dashboard." : "Pick at least two simulations.";
  list.innerHTML = folders.map(folder => {
    const { label, date } = parseRunName(folder);
    return `<li><label><input type="checkbox" value="${escapeHtml(folder)}"><span>${escapeHtml(label)}<small>${escapeHtml(date)}</small></span></label></li>`;
  }).join("");

  const loadRun = async folder => {
    if (!cache.has(folder)) {
      const base = `/results/${encodeURIComponent(folder)}`;
      const [ticks, summary] = await Promise.all([load(`${base}/ticks.csv`, "text"), load(`${base}/summary.json`)]);
      cache.set(folder, { ...parseTicks(ticks), summary });
    }
    return cache.get(folder);
  };
  const render = async () => {
    for (const input of list.querySelectorAll("input")) {
      input.disabled = !input.checked && chosen.length >= MAX_RUNS;
    }
    request += 1;
    const mine = request;
    const names = [...chosen];
    const loaded = await Promise.allSettled(names.map(loadRun));
    if (mine !== request) {
      return;
    }
    const broken = names.filter((_, index) => loaded[index].status === "rejected");
    const runs = names.flatMap((folder, index) => loaded[index].status === "fulfilled"
      ? [{ ...loaded[index].value, ...parseRunName(folder), color: colors.get(folder) }] : []);
    status.textContent = broken.length > 0
      ? `Unfinished or unreadable simulation, ignored: ${broken.map(folder => Object.values(parseRunName(folder)).join(", ")).join("; ")}.`
      : runs.length < 2 ? "Pick at least two simulations." : "";
    const visible = runs.length > 0;
    const head = `<thead><tr><th scope="col"></th>${runs.map(({ label, date, color }) => `<th scope="col"><i style="background: ${color}"></i>${escapeHtml(label)}<small>${escapeHtml(date)}</small></th>`).join("")}</tr></thead>`;
    const body = createRunRows(runs).map(({ label, values }) => `<tr><th scope="row">${escapeHtml(label)}</th>${values.map(value => `<td>${escapeHtml(value)}</td>`).join("")}</tr>`).join("");
    $("#runs-table").innerHTML = visible ? `${head}<tbody>${body}</tbody>` : "";
    if (!visible) {
      drawings.delete($("#runs-chart"));
      $("#runs-chart").replaceChildren();
      $("#runs-legend").replaceChildren();
      return;
    }
    const series = runs.map(({ label, date, color, prices }) => ({ label: `${label}, ${date}`, color, values: prices }));
    const turns = Math.max(...series.map(({ values }) => values.length));
    const step = Math.max(1, Math.round(turns / 5));
    const ticks = Array.from({ length: 5 }, (_, index) => ({ index: index * step, label: `Turn ${index * step + 1}` }));
    drawChart($("#runs-chart"), $("#runs-legend"), series, ticks, "Price per turn of the chosen simulations, in euros", index => `Turn ${index + 1}`);
  };
  list.addEventListener("change", event => {
    const { checked, value } = event.target;
    if (checked) {
      colors.set(value, RUN_COLORS.find(color => ![...colors.values()].includes(color)));
      chosen = [...chosen, value];
    } else {
      colors.delete(value);
      chosen = chosen.filter(folder => folder !== value);
    }
    render();
  });
  $("#run-filter").addEventListener("input", event => {
    const query = event.target.value.trim().toLowerCase();
    for (const item of list.children) {
      item.hidden = !item.textContent.toLowerCase().includes(query);
    }
  });
}

initializeEpisodes();
initializeRuns();

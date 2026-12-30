// Dashboard entry point: wires the live stream to the panels.
import { initializeAlerts } from "./alerts.js";
import { initializeControls } from "./controls.js";
import { initializeDashboard, installFeedFilter } from "./dashboard.js";
import { createLiveSnapshot } from "./live-data.js";
import { initializePriceChart, renderPriceChart } from "./price-chart.js";
import { renderRealComparison } from "./real-price.js";
import { initializeScenarioDrawer } from "./scenario-drawer.js";
import { initializeSearch } from "./search.js";

let reports = [];

const emptySnapshot = createLiveSnapshot(reports);
let latestSnapshot = emptySnapshot;
initializeDashboard(emptySnapshot);
initializePriceChart(emptySnapshot);
const alerts = initializeAlerts();
const controls = initializeControls({ onReset: resetDashboard });
initializeScenarioDrawer({ getScenario: controls.getScenario, onApply: controls.setScenario });
installSearchShortcut();
installFeedFilter();
initializeSearch(() => latestSnapshot.agents);
connectToEvents();

// Opens the search with Cmd+K or Ctrl+K.
function installSearchShortcut() {
  const search = document.querySelector("#agent-search");
  const hint = document.querySelector("#search-shortcut");
  if (!search) {
    return;
  }
  const isMac = /Mac|iPhone|iPad/.test(navigator.platform);
  if (hint) {
    hint.textContent = isMac ? "⌘K" : "Ctrl K";
  }
  document.addEventListener("keydown", event => {
    if (event.key.toLowerCase() === "k" && (isMac ? event.metaKey : event.ctrlKey)) {
      event.preventDefault();
      search.focus();
    }
  });
}

// Listens to the server's turn stream (/events).
function connectToEvents() {
  const events = new EventSource("/events");

  events.onmessage = message => showReport(message.data);

  events.addEventListener("end", () => {
    controls.showEnd();
    events.close();
    connectToEvents();
  });

  events.addEventListener("simulationError", message => {
    let text = "the simulation failed";
    try {
      text = JSON.parse(message.data).message || text;
    } catch {
    }
    controls.showError(text);
  });

  events.onerror = () => {};
}

// Empties every panel before a new run.
function resetDashboard() {
  reports = [];
  alerts.clear();
  latestSnapshot = emptySnapshot;
  initializeDashboard(emptySnapshot);
  renderPriceChart(emptySnapshot);
  renderRealComparison(emptySnapshot);
}

// Adds a turn report and redraws the dashboard.
function showReport(data) {
  let report;
  try {
    report = JSON.parse(data);
  } catch (error) {
    console.error("Unreadable turn report:", error);
    return;
  }

  const last = reports[reports.length - 1];
  if (last && report.turn <= last.turn) {
    reports = [];
  }
  reports.push(report);
  alerts.checkTurn(reports);

  const snapshot = createLiveSnapshot(reports);
  latestSnapshot = snapshot;
  initializeDashboard(snapshot);
  renderPriceChart(snapshot);
  renderRealComparison(snapshot);
  controls.showTurn(report);
}

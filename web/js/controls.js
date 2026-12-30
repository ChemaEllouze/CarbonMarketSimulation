// Simulation controls: play, pause, speed and reset.

export const SPEED_MULTIPLIERS = Object.freeze([0.5, 1, 2, 4, 8]);
export const BASE_TURNS_PER_SECOND = 5;
export const DEFAULT_MULTIPLIER = 1;

export const DEFAULT_SHOCK_MAGNITUDE = 0.3;
export const DEFAULT_CIRCUIT_BREAKER = Object.freeze({ threshold: 0.1, suspensionDuration: 3 });

const IDLE_STATUS = Object.freeze({ none: "WAITING", finished: "FINISHED", failed: "FAILED" });

// Icon, label and status text of the play button for a state.
export function describeControls(state, lastRun) {
  if (!(lastRun in IDLE_STATUS)) {
    throw new RangeError(`Unknown last run outcome: ${lastRun}`);
  }
  const descriptions = {
    idle: { buttonIcon: "play", buttonLabel: "Start the simulation", statusText: IDLE_STATUS[lastRun] },
    running: { buttonIcon: "pause", buttonLabel: "Pause the simulation", statusText: "LIVE" },
    paused: { buttonIcon: "play", buttonLabel: "Resume the simulation", statusText: "PAUSED" },
  };
  const description = descriptions[state];
  if (!description) {
    throw new RangeError(`Unknown controls state: ${state}`);
  }
  return {
    ...description,
    statusLabel: `Simulation status: ${description.statusText.toLowerCase()}`,
    statusPaused: state !== "running",
  };
}

// What a click on the play button does in a state.
export function playButtonAction(state) {
  switch (state) {
    case "idle":
      return { request: "run", nextState: "running" };
    case "running":
      return { request: "control", settings: { paused: true }, nextState: "paused" };
    case "paused":
      return { request: "control", settings: { paused: false }, nextState: "running" };
    default:
      throw new RangeError(`Unknown controls state: ${state}`);
  }
}

// Reads the HTTP status of POST /api/run.
export function runOutcome(status) {
  if (status === 202) {
    return "started";
  }
  if (status === 409) {
    return "alreadyRunning";
  }
  return "refused";
}

// State after a click, idle if an error arrived meanwhile.
export function stateAfterClick(action, errorArrivedMeanwhile) {
  return errorArrivedMeanwhile ? "idle" : action.nextState;
}

// A turn received while idle means a run has started.
export function stateAfterTurn(state) {
  return state === "idle" ? "running" : state;
}

// Total turns of a scenario, or null if unknown.
export function countTurns(scenario) {
  const years = scenario?.nbYears;
  const turnsPerYear = scenario?.turnsPerYear;
  if (!Number.isSafeInteger(years) || years <= 0 || !Number.isSafeInteger(turnsPerYear) || turnsPerYear <= 0) {
    return null;
  }
  return years * turnsPerYear;
}

// Header text “Year y · Turn t/total”.
export function formatTurnChip(year, turn, totalTurns) {
  const progress = totalTurns === null ? `Turn ${turn}` : `Turn ${turn}/${totalTurns}`;
  return year === null ? progress : `Year ${year} · ${progress}`;
}

// Share of the run already played, from 0 to 1.
export function runProgress(turn, totalTurns) {
  return totalTurns === null ? 0 : Math.min(1, Math.max(0, turn / totalTurns));
}

// Turns per second of a speed button.
export function formatSpeed(multiplier) {
  return String(turnsPerSecondFor(multiplier));
}

// Tooltip of a speed button: turns per second and seconds per year.
export function describeSpeed(multiplier, turnsPerYear = 50) {
  const turns = turnsPerSecondFor(multiplier);
  const seconds = turnsPerYear / turns;
  const year = seconds < 1 ? "less than a second" : `${Math.round(seconds * 10) / 10} s`;
  return `${formatSpeed(multiplier)} turns per second: a ${turnsPerYear}-turn year in ${year}`;
}

// Turns per second sent to the server for a speed multiplier.
export function turnsPerSecondFor(multiplier) {
  return multiplier * BASE_TURNS_PER_SECOND;
}

// Markup of the speed buttons.
export function createSpeedButtonsMarkup(multipliers, selected, turnsPerYear = 50) {
  return multipliers
    .map(multiplier => `<button type="button" data-speed="${multiplier}" aria-pressed="${multiplier === selected}" title="${describeSpeed(multiplier, turnsPerYear)}" aria-label="${describeSpeed(multiplier, turnsPerYear)}">${formatSpeed(multiplier)}</button>`)
    .join("");
}

// Whether the scenario uses the shock and the circuit breaker.
export function readLaunchOptions(scenario) {
  return {
    shock: (scenario?.shock?.magnitude ?? 0) > 0,
    circuitBreaker: scenario?.testedRules?.circuitBreaker?.enabled === true,
  };
}

// Copy of the scenario with the shock and circuit breaker switched on or off.
export function applyLaunchOptions(scenario, options) {
  const copy = structuredClone(scenario);
  const totalTurns = countTurns(scenario) ?? 0;
  if (!options.shock) {
    copy.shock = { start: 0, end: 0, magnitude: 0 };
  } else if (!readLaunchOptions(scenario).shock) {
    copy.shock = {
      start: Math.floor(totalTurns / 3) + 1,
      end: Math.max(Math.floor(totalTurns / 3) + 1, Math.floor((2 * totalTurns) / 3)),
      magnitude: DEFAULT_SHOCK_MAGNITUDE,
    };
  }
  copy.testedRules = { ...copy.testedRules };
  const breaker = copy.testedRules.circuitBreaker ?? {};
  const valid = breaker.threshold >= 0 && breaker.suspensionDuration > 0;
  copy.testedRules.circuitBreaker = options.circuitBreaker && !valid
    ? { enabled: true, ...DEFAULT_CIRCUIT_BREAKER }
    : { ...DEFAULT_CIRCUIT_BREAKER, ...breaker, enabled: options.circuitBreaker };
  return copy;
}

// Same scenario as the last launch with a new random seed, so a relaunch gives a new run; otherwise unchanged.
export function seedForLaunch(scenario, lastLaunched, random = Math.random) {
  if (lastLaunched === null || JSON.stringify(scenario) !== lastLaunched) {
    return scenario;
  }
  const seed = 1 + Math.floor(random() * 999999);
  return { ...scenario, seed: seed === scenario.seed ? seed + 1 : seed };
}

// Wires play, pause, speed and reset to the server.
export function initializeControls({ onReset = () => {} } = {}) {
  const playButton = document.querySelector(".dock-play");
  const playIcon = playButton.querySelector(".icon-play");
  const pauseIcon = playButton.querySelector(".icon-pause");
  const speedGroup = document.querySelector(".dock-speeds");
  const resetButton = document.querySelector(".dock-reset");
  const dockMessage = document.querySelector(".dock-message");
  const scenarioChip = document.querySelector("#scenario-chip");
  const turnChip = document.querySelector("#turn-chip");
  const liveStatus = document.querySelector("#live-status");
  const progressLine = document.querySelector(".topbar-progress");

  let state = "idle";
  let scenario = null;
  let pending = null;
  let totalTurns = null;
  let lastRun = "none";
  let lastLaunched = null;
  let failures = 0;
  let speed = DEFAULT_MULTIPLIER;

  const render = () => {
    const view = describeControls(state, lastRun);
    playIcon.toggleAttribute("hidden", view.buttonIcon !== "play");
    pauseIcon.toggleAttribute("hidden", view.buttonIcon !== "pause");
    playButton.setAttribute("aria-label", view.buttonLabel);
    playButton.disabled = scenario === null;
    liveStatus.textContent = view.statusText;
    liveStatus.setAttribute("aria-label", view.statusLabel);
    liveStatus.classList.toggle("paused", view.statusPaused);
    resetButton.disabled = state !== "idle";
  };
  const showMessage = (text, tone = "error") => {
    dockMessage.textContent = text;
    dockMessage.dataset.tone = tone;
    dockMessage.hidden = text === "";
  };

  const showTurnChip = (year, turn) => {
    turnChip.textContent = formatTurnChip(year, turn, totalTurns);
    const progress = runProgress(turn, totalTurns);
    progressLine.style.setProperty("--progress", progress);
    progressLine.setAttribute("aria-valuenow", String(Math.round(progress * 100)));
  };
  const showScenarioHeader = () => {
    totalTurns = countTurns(scenario);
    scenarioChip.textContent = scenario.title || scenario.name;
    showTurnChip(null, 0);
  };
  const adoptScenario = next => {
    scenario = next;
    pending = null;
    drawSpeeds();
    if (lastRun === "none") {
      showScenarioHeader();
    }
  };

  const showReady = () => showMessage(`Scenario “${scenario.title || scenario.name}” ready: start the simulation.`, "info");

  function drawSpeeds() {
    speedGroup.innerHTML = createSpeedButtonsMarkup(SPEED_MULTIPLIERS, speed, scenario?.turnsPerYear ?? 50);
  }
  drawSpeeds();
  speedGroup.addEventListener("click", event => {
    const button = event.target.closest("[data-speed]");
    if (!button) {
      return;
    }
    const chosen = Number(button.dataset.speed);
    sendControl({ turnsPerSecond: turnsPerSecondFor(chosen) })
      .then(() => {
        speed = chosen;
        drawSpeeds();
      })
      .catch(error => showMessage(`ERROR · ${error.message}`));
  });
  sendControl({ turnsPerSecond: turnsPerSecondFor(speed) }).catch(error => showMessage(`ERROR · ${error.message}`));

  render();
  fetch("/api/scenario")
    .then(response => {
      if (!response.ok) {
        throw new Error(`scenario unavailable (${response.status})`);
      }
      return response.json();
    })
    .then(loaded => {
      adoptScenario(loaded);
      render();
    })
    .catch(error => {
      showMessage(`ERROR · ${error.message}`);
      render();
    });

  playButton.addEventListener("click", async () => {
    const action = playButtonAction(state);
    const failuresBefore = failures;
    try {
      if (action.request === "run") {
        const launched = seedForLaunch(scenario, lastLaunched);
        const reseeded = launched !== scenario;
        scenario = launched;
        lastLaunched = JSON.stringify(scenario);
        showScenarioHeader();
        const response = await fetch("/api/run", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(scenario),
        });
        const outcome = runOutcome(response.status);
        if (outcome === "refused") {
          throw new Error(`run refused (${response.status}): ${(await response.text()).trim()}`);
        }
        if (outcome === "alreadyRunning") {
          await sendControl({ paused: false });
        }
        showMessage(reseeded ? `Same scenario relaunched with a new seed (${scenario.seed}): the simulation will differ.` : "", "info");
      } else {
        await sendControl(action.settings);
      }
      state = stateAfterClick(action, failures !== failuresBefore);
    } catch (error) {
      showMessage(`ERROR · ${error.message}`);
    }
    render();
  });

  resetButton.addEventListener("click", () => {
    if (state !== "idle") {
      return;
    }
    lastRun = "none";
    if (scenario !== null) {
      showScenarioHeader();
    }
    showMessage("");
    onReset();
    render();
  });

  const showTurn = report => {
    state = stateAfterTurn(state);
    showTurnChip(report.year, report.turn);
    render();
  };

  const showEnd = () => {
    state = "idle";
    lastRun = "finished";
    if (pending !== null) {
      adoptScenario(pending);
      showReady();
    }
    render();
  };

  const showError = message => {
    failures += 1;
    state = "idle";
    lastRun = "failed";
    if (pending !== null) {
      adoptScenario(pending);
    }
    showMessage(`ERROR · ${message}`);
    render();
  };

  const getScenario = () => pending ?? scenario;
  const setScenario = next => {
    if (state === "idle") {
      adoptScenario(next);
      showReady();
    } else {
      pending = next;
      showMessage(`Scenario “${next.title || next.name}” kept for the next run.`, "info");
    }
    render();
  };

  return { showTurn, showEnd, showError, getScenario, setScenario };
}

// Sends speed or pause to POST /api/control.
async function sendControl(settings) {
  const response = await fetch("/api/control", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(settings),
  });
  if (response.status !== 204) {
    throw new Error(`setting refused (${response.status}): ${(await response.text()).trim()}`);
  }
}

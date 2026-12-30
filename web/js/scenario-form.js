// Scenario form: field definitions, parsing and balance of supply and demand.
import { applyLaunchOptions, readLaunchOptions } from "./controls.js";
import { SECTOR_LABELS } from "./live-data.js";

export const PARAMETER_SECTIONS = Object.freeze([
  {
    id: "calendar",
    title: "Calendar",
    description: "Length of the simulation and random seed.",
    fields: [
      { path: "name", label: "Scenario name", kind: "text", help: "Used in the name of the results folder." },
      { path: "nbYears", label: "Length", kind: "integer", unit: "years", min: 1, max: 50, rule: "R2", help: "Number of years simulated." },
      { path: "turnsPerYear", label: "Turns per year", kind: "integer", unit: "turns", min: 1, max: 365, rule: "R1", help: "One turn = one trading week, 50 a year. Every scenario provided uses 50." },
      { path: "seed", label: "Seed", kind: "integer", rule: "R3", help: "The randomness of the simulation. Relaunching the same scenario draws a new seed automatically." },
    ],
  },
  {
    id: "cap",
    title: "Cap and allocation",
    description: "The supply of allowances: how many are created each year, and what share is given for free.",
    fields: [
      {
        path: "cap.trajectory", label: "Cap trajectory", kind: "select", rule: "R5",
        options: [
          { value: "linear", label: "Linear: the real EU ETS rule" },
          { value: "stable", label: "Stable: no reduction" },
          { value: "geometric", label: "Geometric: for experiments" },
        ],
        help: "Linear: the cap falls by the same number of allowances each year; this is the EU ETS rule. Stable: used for 2005-2007 (phase 1) and the “No regulation” scenario. Geometric: the cap falls by the same percentage each year; used by the “Geometric cap” scenario.",
      },
      { path: "cap.initialCap", label: "Cap in year 1", kind: "integer", unit: "EUA", min: 1, step: 100, rule: "R5", help: "Allowances created in the first year. 1 allowance = 0.1 Mt of CO₂ in the current-market scenarios." },
      { path: "cap.reductionRate", label: "Yearly reduction", kind: "percent", unit: "%/yr", min: 0, max: 100, step: 0.1, rule: "R5", help: "2.2% a year from 2021 to 2023, then 4.3% from 2024 and 4.4% from 2028 (Fit for 55)." },
      { path: "cap.freeAllocationShare", label: "Free share", kind: "percent", unit: "%", min: 0, max: 100, step: 1, rule: "R6", help: "Share of the cap given to industrials; the rest is auctioned." },
    ],
  },
  {
    id: "shock",
    title: "Activity shock",
    description: "A crisis that cuts production, and so emissions and the demand for allowances.",
    fields: [
      { path: "shock.magnitude", label: "Activity drop", kind: "percent", unit: "%", min: 0, max: 100, step: 1, rule: "R15", help: "0% = no shock. 30%: plants produce and emit 30% less." },
      { path: "shock.start", label: "Start", kind: "integer", unit: "turn", min: 0, rule: "R15", help: "First turn of the crisis." },
      { path: "shock.end", label: "End", kind: "integer", unit: "turn", min: 0, rule: "R15", help: "Last turn of the crisis." },
    ],
  },
  {
    id: "market",
    title: "Price and penalty",
    description: "Starting price and fine for non-compliant industrials.",
    fields: [
      { path: "initialPrice", label: "Initial price", kind: "number", unit: "€/t", min: 0.01, step: 0.5, help: "Allowance price at the first turn." },
      { path: "penaltyPerTon", label: "Penalty", kind: "number", unit: "€/t", min: 0.01, step: 1, rule: "R16", help: "Fine per allowance missing at the surrender: €100/t since 2008, indexed to inflation. It caps the price industrials are willing to pay." },
    ],
  },
  {
    id: "traders",
    title: "Traders",
    description: "The financial agents: they emit nothing, they buy and sell.",
    fields: [
      { path: "nbRandomTraders", label: "Random traders", kind: "integer", unit: "agents", min: 0, max: 200, rule: "R26", help: "Random orders around the price: they bring liquidity." },
      { path: "nbTrendFollowers", label: "Trend followers", kind: "integer", unit: "agents", min: 0, max: 200, rule: "R27", help: "Buy when the price rises: they amplify bubbles." },
      { path: "nbMarketMakers", label: "Market makers", kind: "integer", unit: "agents", min: 0, max: 50, rule: "R28", help: "Always quote a buy and a sell price." },
    ],
  },
  {
    id: "msr",
    title: "Market Stability Reserve (MSR)",
    description: "Withholds part of the surplus from auctions when too many allowances circulate, and releases some when they run short.",
    fields: [
      { path: "msr.upperThreshold", label: "Upper threshold", kind: "integer", unit: "EUA", min: 0, step: 100, rule: "R29", help: "Above it, part of the surplus is withheld from auctions. 833 Mt in the EU ETS, or 8,330 allowances. Very large = no MSR." },
      { path: "msr.lowerThreshold", label: "Lower threshold", kind: "integer", unit: "EUA", min: 0, step: 100, rule: "R29", help: "Below it, allowances from the reserve go back to auction. 400 Mt in the EU ETS, or 4,000 allowances." },
    ],
  },
  {
    id: "rules",
    title: "Tested market rules",
    description: "Safeguards that do not exist in the EU ETS: switch them on to measure their effect on bubbles and crashes.",
    fields: [
      { path: "testedRules.feeRate", label: "Transaction fees", kind: "percent", unit: "%", min: 0, max: 100, step: 0.1, rule: "R30", help: "A tax on each trade, in % of the amount, paid to the regulator by both buyer and seller. It makes quick round trips less profitable. 0% = no fees." },
      { path: "testedRules.circuitBreaker.enabled", label: "Circuit breaker", kind: "toggle", rule: "R31", help: "Halts trading for a few turns when the price moves too much in one turn, to break a panic." },
      { path: "testedRules.circuitBreaker.threshold", label: "Move threshold", kind: "percent", unit: "%", min: 0, step: 0.5, rule: "R31", enabledBy: "testedRules.circuitBreaker.enabled", help: "One-turn price move that triggers the halt. Set too low, the market is suspended most of the time (see “Overly strict circuit breaker”)." },
      { path: "testedRules.circuitBreaker.suspensionDuration", label: "Halt length", kind: "integer", unit: "turns", min: 1, rule: "R31", enabledBy: "testedRules.circuitBreaker.enabled", help: "Auctions due during the halt are postponed to the reopening (R13)." },
      { path: "testedRules.priceCorridor.enabled", label: "Price corridor", kind: "toggle", rule: "R32", help: "Rejects orders outside a price range." },
      { path: "testedRules.priceCorridor.floor", label: "Price floor", kind: "number", unit: "€/t", min: 0, step: 1, rule: "R32", enabledBy: "testedRules.priceCorridor.enabled" },
      { path: "testedRules.priceCorridor.ceiling", label: "Price ceiling", kind: "number", unit: "€/t", min: 0, step: 1, rule: "R32", enabledBy: "testedRules.priceCorridor.enabled" },
      { path: "testedRules.positionLimit.enabled", label: "Position limit", kind: "toggle", rule: "R33", help: "Stops a trader from cornering the allowances." },
      { path: "testedRules.positionLimit.limit", label: "Maximum allowances held", kind: "integer", unit: "EUA", min: 0, step: 10, rule: "R33", enabledBy: "testedRules.positionLimit.enabled", help: "For agents that are not industrials." },
    ],
  },
].map(section => Object.freeze({ ...section, fields: Object.freeze(section.fields.map(field => Object.freeze(field))) })));

export const INDUSTRIAL_FIELDS = Object.freeze([
  {
    path: "sector", label: "Sector", kind: "select", rule: "R7",
    options: [...new Map([...SECTOR_LABELS].filter(([code]) => code !== "electricity" && code !== "aluminum")).entries()]
      .map(([value, label]) => ({ value, label })),
  },
  { path: "count", label: "Number of plants", kind: "integer", unit: "plants", min: 1, max: 50 },
  { path: "production", label: "Production", kind: "number", unit: "t/yr", min: 1, step: 100, rule: "R14", help: "Tonnes produced per year and per plant." },
  { path: "intensity", label: "Intensity", kind: "number", unit: "tCO₂/t", min: 0.01, step: 0.05, rule: "R14", help: "CO₂ emitted per tonne produced." },
  { path: "benchmark", label: "Benchmark", kind: "number", unit: "tCO₂/t", min: 0, step: 0.05, rule: "R8", help: "Reference intensity of the sector: basis of the free allocation." },
  { path: "abatementCost", label: "Abatement cost", kind: "number", unit: "€/t", min: 0, step: 5, rule: "R25", help: "The plant invests to cut its emissions when the price exceeds this cost." },
].map(field => Object.freeze(field)));

const DEFAULT_INDUSTRIAL = Object.freeze({
  count: 1,
  sector: "cement",
  production: 470.833,
  benchmark: 0.8,
  intensity: 0.8,
  abatementCost: 110,
  reductionPerInvestment: 0.05,
  investmentDelay: 5,
  costGrowth: 0.15,
  minIntensity: 0.4,
  minBuyShare: 0.1,
  maxBuyShare: 1,
  minUrgency: 0.00285,
  maxUrgency: 0.003,
  sellShare: 0.1,
  initialCash: 64033,
  initialAllowances: 299,
});

// Splits “a.b[0].c” into keys.
export function splitPath(path) {
  return path
    .replace(/\[(\d+)\]/g, ".$1")
    .split(".")
    .map(step => (/^\d+$/.test(step) ? Number(step) : step));
}

// Path of a field of an industrial group.
export function industrialFieldPath(index, path) {
  return `industrials[${index}].${path}`;
}

// Value at a path.
export function getValue(scenario, path) {
  return splitPath(path).reduce((current, step) => (current == null ? undefined : current[step]), scenario);
}

// Copy of the scenario with a value set at a path.
export function setValue(scenario, path, value) {
  const steps = splitPath(path);
  const copy = structuredClone(scenario);
  let current = copy;
  steps.slice(0, -1).forEach((step, index) => {
    if (current[step] == null || typeof current[step] !== "object") {
      current[step] = typeof steps[index + 1] === "number" ? [] : {};
    }
    current = current[step];
  });
  current[steps.at(-1)] = value;
  return copy;
}

// Definition of the field at a path.
export function findField(path) {
  const industrial = /^industrials\[(\d+)\]\.(.+)$/.exec(path);
  if (industrial) {
    return INDUSTRIAL_FIELDS.find(field => field.path === industrial[2]) ?? null;
  }
  for (const section of PARAMETER_SECTIONS) {
    const field = section.fields.find(candidate => candidate.path === path);
    if (field) {
      return field;
    }
  }
  return null;
}

const INPUT_NUMBER = new Intl.NumberFormat("en-GB", { useGrouping: false, maximumFractionDigits: 6 });

// Text shown in an input.
export function toInputText(field, value) {
  if (value == null) {
    return "";
  }
  if (field.kind === "percent") {
    return INPUT_NUMBER.format(Number((value * 100).toFixed(10)));
  }
  if (field.kind === "number" || field.kind === "integer") {
    return INPUT_NUMBER.format(value);
  }
  return String(value);
}

// Value read from an input, or an error.
export function readInputText(field, text) {
  if (field.kind === "text" || field.kind === "date" || field.kind === "select") {
    return { value: String(text).trim() };
  }
  const cleaned = String(text).replace(/[\s  ]/g, "").replace(/^([-+]?\d{1,3})((?:,\d{3})+)(?=\.|$)/, (_, head, groups) => head + groups.replaceAll(",", ""));
  if (cleaned === "" || !/^[-+]?(\d+\.?\d*|\.\d+)$/.test(cleaned)) {
    return { error: "Enter a number." };
  }
  const number = Number(cleaned);
  if (field.kind === "integer" && !Number.isInteger(number)) {
    return { error: "Enter a whole number." };
  }
  if (field.kind === "percent") {
    return { value: Number((number / 100).toPrecision(12)) };
  }
  return { value: number };
}

// Whether a field applies, given the other settings.
export function isFieldEnabled(field, scenario) {
  return field.enabledBy === undefined || getValue(scenario, field.enabledBy) === true;
}

// Fills the values a newly enabled setting needs.
export function completeParameter(scenario, path) {
  const rules = scenario.testedRules;
  switch (path) {
    case "shock.magnitude": {
      if (!(scenario.shock.magnitude > 0) || scenario.shock.start > 0 || scenario.shock.end > 0) {
        return scenario;
      }
      const options = { ...readLaunchOptions(scenario), shock: true };
      const suggested = applyLaunchOptions(setValue(scenario, path, 0), options).shock;
      return setValue(scenario, "shock", { ...suggested, magnitude: scenario.shock.magnitude });
    }
    case "testedRules.circuitBreaker.enabled":
      return rules.circuitBreaker.enabled
        ? applyLaunchOptions(scenario, { ...readLaunchOptions(scenario), circuitBreaker: true })
        : scenario;
    case "testedRules.priceCorridor.enabled": {
      const corridor = rules.priceCorridor;
      if (!corridor.enabled || corridor.floor > 0 || corridor.ceiling > 0) {
        return scenario;
      }
      const floor = Number((scenario.initialPrice / 2).toFixed(2));
      return setValue(scenario, "testedRules.priceCorridor", { enabled: true, floor, ceiling: Math.max(floor, scenario.penaltyPerTon) });
    }
    case "testedRules.positionLimit.enabled":
      return rules.positionLimit.enabled && !(rules.positionLimit.limit > 0)
        ? setValue(scenario, "testedRules.positionLimit.limit", Math.ceil(capForYear(scenario.cap, 1) / 10))
        : scenario;
    default:
      return scenario;
  }
}

// Whether two scenarios are equal.
export function sameScenario(first, second) {
  const sortKeys = (_, value) => (value !== null && typeof value === "object" && !Array.isArray(value)
    ? Object.fromEntries(Object.entries(value).sort(([a], [b]) => (a < b ? -1 : 1)))
    : value);
  return JSON.stringify(first, sortKeys) === JSON.stringify(second, sortKeys);
}

// Copy of the scenario with a new industrial group.
export function createIndustrial(scenario) {
  const industrials = Array.isArray(scenario.industrials) ? scenario.industrials : [];
  const template = industrials.at(-1) ?? DEFAULT_INDUSTRIAL;
  return setValue(scenario, "industrials", [...structuredClone(industrials), structuredClone(template)]);
}

// Copy of the scenario without an industrial group.
export function removeIndustrial(scenario, index) {
  const industrials = Array.isArray(scenario.industrials) ? scenario.industrials : [];
  return setValue(scenario, "industrials", industrials.filter((_, position) => position !== index));
}

// Cap of a year for the chosen trajectory.
export function capForYear(cap, year) {
  const initial = cap?.initialCap ?? 0;
  const rate = cap?.reductionRate ?? 0;
  switch (cap?.trajectory) {
    case "linear":
      return Math.floor(Math.max(0, initial * (1 - rate * (year - 1))));
    case "geometric":
      return Math.floor(initial * (1 - rate) ** (year - 1));
    default:
      return Math.floor(initial);
  }
}

// Years, turns, agents and supply of a scenario.
export function summarizeScenario(scenario) {
  const years = positiveInteger(scenario?.nbYears);
  const turnsPerYear = positiveInteger(scenario?.turnsPerYear);
  const totalTurns = years !== null && turnsPerYear !== null ? years * turnsPerYear : null;
  const industrials = Array.isArray(scenario?.industrials) ? scenario.industrials : [];
  const plants = industrials.reduce((total, group) => total + (positiveInteger(group.count) ?? 0), 0);
  const traders = ["nbRandomTraders", "nbTrendFollowers", "nbMarketMakers"]
    .reduce((total, key) => total + Math.max(0, Number.isInteger(scenario?.[key]) ? scenario[key] : 0), 0);

  const sumOver = key => industrials.reduce((total, group) => {
    const count = positiveInteger(group.count) ?? 0;
    const value = Number(group.production) * Number(group[key]);
    return total + (Number.isFinite(value) ? count * value : 0);
  }, 0);
  const emissions = sumOver("intensity");

  const capYear1 = capForYear(scenario?.cap, 1);
  const capLastYear = years === null ? null : capForYear(scenario?.cap, years);

  const freeShare = fraction(scenario?.cap?.freeAllocationShare);
  const requested = sumOver("benchmark");
  const envelope = freeShare === null ? null : capYear1 * freeShare;
  const correctionFactor = envelope === null || requested <= 0 ? null : Math.min(1, envelope / requested);

  const auctioned = freeShare === null ? null : Math.floor(capYear1 * (1 - freeShare));

  const coverage = emissions > 0 && capYear1 > 0 ? capYear1 / emissions : null;

  const shock = scenario?.shock;
  const shockActive = Number(shock?.magnitude) > 0;
  const yearOf = turn => (turnsPerYear === null ? null : Math.ceil(turn / turnsPerYear));

  return {
    years,
    turnsPerYear,
    totalTurns,
    plants,
    traders,
    agents: plants + traders,
    emissions,
    capYear1,
    capLastYear,
    freeRequested: requested,
    freeEnvelope: envelope,
    correctionFactor,
    auctioned,
    coverage,
    shock: shockActive
      ? { magnitude: shock.magnitude, start: shock.start, end: shock.end, startYear: yearOf(shock.start), endYear: yearOf(shock.end) }
      : null,
  };
}

// Sentence on whether supply covers emissions.
export function describeMarketBalance(summary) {
  if (summary.coverage === null) {
    return null;
  }
  const gap = Math.round(summary.capYear1 - summary.emissions);
  const quantity = new Intl.NumberFormat("en-GB").format(Math.abs(gap));
  if (summary.coverage < 0.95) {
    return { tone: "tight", title: "Tight market", detail: `${quantity} allowances short in year 1: the price must rise to drive abatement.` };
  }
  if (summary.coverage > 1.05) {
    return { tone: "loose", title: "Ample supply", detail: `${quantity} excess allowances in year 1: little upward pressure.` };
  }
  return { tone: "balanced", title: "Balanced market", detail: "The year 1 cap roughly covers emissions." };
}

// Short summary such as “3 years · 150 turns · 184 agents”.
export function describePreset(scenario) {
  const summary = summarizeScenario(scenario);
  const parts = [];
  if (summary.years !== null) {
    parts.push(`${summary.years} year${summary.years > 1 ? "s" : ""}`);
  }
  if (summary.totalTurns !== null) {
    parts.push(`${summary.totalTurns} turns`);
  }
  parts.push(`${summary.agents} agent${summary.agents > 1 ? "s" : ""}`);
  return parts.join(" · ");
}

// File name used to export a scenario.
export function scenarioFileName(scenario) {
  const slug = String(scenario?.name ?? "")
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");
  return `${slug || "scenario"}.json`;
}

// Reads an imported JSON file, or an error.
export function readImportedScenario(text) {
  let parsed;
  try {
    parsed = JSON.parse(text);
  } catch {
    return { error: "This file is not readable JSON." };
  }
  if (parsed === null || typeof parsed !== "object" || Array.isArray(parsed)) {
    return { error: "This file does not contain a scenario (JSON object expected)." };
  }
  return { scenario: parsed };
}

// Whether a value is a whole number above zero.
function positiveInteger(value) {
  return Number.isSafeInteger(value) && value > 0 ? value : null;
}

// Whether a value is between 0 and 1.
function fraction(value) {
  return Number.isFinite(value) && value >= 0 && value <= 1 ? value : null;
}

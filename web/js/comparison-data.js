// Comparison page data: episode texts and sentences, saved run files.
export const EPISODE_TEXTS = {
  "episode-2006-over-allocation": {
    title: "2005-2007: over-allocation",
    story: "The price collapses when it turns out that too many allowances were distributed.",
    control: "without the over-allocation",
    gap: "At the end of 2006 the real price stays around €13 for longer than ours: the market did not yet know whether the surplus would last. Our model knows it immediately.",
  },
  "episode-2008-2013-crisis": {
    title: "2008-2013: economic crisis",
    story: "Less production, so fewer emissions: the price stays very low.",
    control: "without the crisis",
    gap: "At the end of 2008 our price falls late: the real market was already anticipating the recession. From 2009 to 2011 the real price holds at €13-16 because players were betting on a stricter cap after 2013. In our model the crisis never ends, so nothing supports the price.",
  },
  "episode-2018-msr": {
    title: "2017-2019: MSR reform",
    story: "The reserve removes the excess allowances and the price recovers.",
    control: "without the MSR",
    gap: "Our price rises too early: our agents know about the reform from January 2017, while the real market only learns of it in November 2017 and comes to believe in it during 2018. In 2019 the two prices meet.",
  },
  "episode-2021-2023-rally": {
    title: "2021-2023: Fit for 55",
    story: "The cap falls faster (Fit for 55): the price climbs to about €100 in February 2023.",
    control: "with the former cap reduction (2.2% a year)",
    gap: "2021 is well reproduced. In 2022-2023 the real price is €10 to €15 higher: gas crisis (power plants switch back to coal, which emits more), fund purchases, war in Ukraine. Our model only contains the scarcity of allowances.",
  },
  "episode-2024-2026-current-market": {
    title: "2024-2026: the current market",
    story: "Real 2024 data: 52 industrials, 85 funds, 47 market makers. The yearly average price goes from €64 to €80.",
    control: "with a cap twice as large",
    gap: "The gaps come from shocks missing from the model: the fall of February 2024 (weak industry, cheaper gas), US tariffs in April 2025, the strong rise at the end of 2026.",
  },
};

const EUROS = new Intl.NumberFormat("en-GB", { minimumFractionDigits: 1, maximumFractionDigits: 1 });

const mean = values => values.reduce((total, value) => total + value, 0) / values.length;

// One sentence comparing the simulated, real and control prices of an episode.
export function describeEpisode(episode) {
  const real = mean(episode.real);
  const simulated = mean(episode.median);
  return `Mean price: €${EUROS.format(simulated)} simulated, €${EUROS.format(real)} real. `
    + `Mean week-by-week gap: €${EUROS.format(episode.error)}, against €${EUROS.format(episode.controlError)} for the control.`;
}

// Keeps only the most recent of the runs whose parameters are identical (same parameters and seed give the same run).
export function dropRepeatedRuns(folders, paramsOf) {
  const seen = new Set();
  return folders.filter(folder => {
    const params = paramsOf(folder);
    if (params === undefined) {
      return true;
    }
    if (seen.has(params)) {
      return false;
    }
    seen.add(params);
    return true;
  });
}

// Reads the prices and suspended turns of a ticks.csv file.
export function parseTicks(text) {
  const [header = "", ...lines] = text.trim().split(/\r?\n/);
  const columns = header.split(",");
  const price = columns.indexOf("price");
  const suspended = columns.indexOf("isSuspended");
  if (price < 0) {
    throw new Error("price column missing from ticks.csv");
  }
  const rows = lines.map(line => line.split(","));
  return {
    prices: rows.map(row => Number(row[price])),
    suspendedTurns: suspended < 0 ? null : rows.filter(row => row[suspended] === "true").length,
  };
}

const PERCENT = new Intl.NumberFormat("en-GB", { maximumFractionDigits: 0 });
const QUANTITY = new Intl.NumberFormat("en-GB", { maximumFractionDigits: 0 });
const count = list => Array.isArray(list) ? String(list.length) : "—";

// Key indicators of the chosen runs, one row per indicator and one column per run.
export function createRunRows(runs) {
  const rows = [
    ["Mean price", run => `€${EUROS.format(mean(run.prices))}`],
    ["Final price", run => `€${EUROS.format(run.prices.at(-1))}`],
    ["Bubbles", run => count(run.summary?.bubbles)],
    ["Crashes", run => count(run.summary?.crashes)],
    ["Max drawdown", run => Number.isFinite(run.summary?.maxDrawdown) ? `${PERCENT.format(run.summary.maxDrawdown * 100)}%` : "—"],
    ["Allowances traded", run => Number.isFinite(run.summary?.totalVolume) ? QUANTITY.format(run.summary.totalVolume) : "—"],
    ["Suspended turns", run => run.suspendedTurns === null ? "—" : String(run.suspendedTurns)],
    ["Compliant industrials", run => Number.isFinite(run.summary?.complianceRate) ? `${PERCENT.format(run.summary.complianceRate * 100)}%` : "—"],
  ];
  return rows.map(([label, read]) => ({ label, values: runs.map(read) }));
}

// Splits a results folder name into the scenario name and a readable date.
export function parseRunName(folder) {
  const match = /^(\d{4})-(\d{2})-(\d{2})_(\d{2})h(\d{2})_(.+)_seed(-?\d+)(?:_(\d+))?$/.exec(folder);
  if (!match) {
    return { label: folder, date: "" };
  }
  const [, year, month, day, hour, minute, name, seed] = match;
  return { label: name, date: `${year}-${month}-${day} ${hour}:${minute}, seed ${seed}` };
}

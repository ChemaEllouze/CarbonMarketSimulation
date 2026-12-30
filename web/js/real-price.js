// Real price comparison shown next to the simulated price.

export const CORRELATION_MIN_TURNS = 20;

const euros = new Intl.NumberFormat("en-GB", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const signedEuros = new Intl.NumberFormat("en-GB", { style: "currency", currency: "EUR", signDisplay: "exceptZero" });
const signedPercent = new Intl.NumberFormat("en-GB", { maximumFractionDigits: 0, signDisplay: "exceptZero" });

// Pearson correlation of two series.
function correlate(a, b) {
  const mean = values => values.reduce((sum, value) => sum + value, 0) / values.length;
  const meanA = mean(a);
  const meanB = mean(b);
  let product = 0;
  let squareA = 0;
  let squareB = 0;
  a.forEach((value, index) => {
    product += (value - meanA) * (b[index] - meanB);
    squareA += (value - meanA) ** 2;
    squareB += (b[index] - meanB) ** 2;
  });
  return squareA === 0 || squareB === 0 ? null : product / Math.sqrt(squareA * squareB);
}

// Gap and correlation between the simulated and real prices.
export function describeRealComparison(reports) {
  const error = reports.at(-1)?.realPriceError;
  if (error) {
    return { error };
  }
  const known = reports.filter(report => Number.isFinite(report.realPrice));
  if (known.length === 0) {
    return null;
  }
  const latest = known.at(-1);
  const simulated = known.map(report => report.quote.price);
  const real = known.map(report => report.realPrice);
  return {
    date: latest.date,
    real: latest.realPrice,
    simulated: latest.quote.price,
    gap: latest.quote.price - latest.realPrice,
    meanGap: simulated.reduce((sum, price, index) => sum + Math.abs(price - real[index]), 0) / known.length,
    correlation: known.length >= CORRELATION_MIN_TURNS ? correlate(simulated, real) : null,
    ended: latest !== reports.at(-1),
  };
}

// Items of the line under the price chart.
export function createRealComparisonItems(comparison) {
  const date = new Date(`${comparison.date}T00:00:00Z`).toLocaleDateString("en-GB", { day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });
  const share = comparison.real >= 1 ? ` (${signedPercent.format((comparison.gap / comparison.real) * 100)}%)` : "";
  return [
    { label: comparison.ended ? "Last real price" : "Date", value: date },
    { label: "Real", value: `€${euros.format(comparison.real)}` },
    { label: "Simulated", value: `€${euros.format(comparison.simulated)}` },
    { label: "Gap", value: `${signedEuros.format(comparison.gap)}${share}` },
    { label: "Mean gap", value: `€${euros.format(comparison.meanGap)}` },
    { label: "Correlation", value: comparison.correlation === null ? "—" : euros.format(comparison.correlation) },
  ];
}

// Shows the comparison with the real price.
export function renderRealComparison(snapshot) {
  const line = document.querySelector("#real-comparison");
  const toggle = document.querySelector("#real-toggle");
  if (!line || !toggle) {
    return;
  }
  const comparison = snapshot.realComparison;
  toggle.hidden = !comparison || Boolean(comparison.error);
  line.hidden = !comparison;
  if (!comparison) {
    line.replaceChildren();
    return;
  }
  if (comparison.error) {
    line.textContent = comparison.error.charAt(0).toUpperCase() + comparison.error.slice(1);
    return;
  }
  line.replaceChildren(...createRealComparisonItems(comparison).map(({ label, value }) => {
    const item = document.createElement("span");
    const strong = document.createElement("strong");
    strong.textContent = value;
    item.append(`${label} `, strong);
    return item;
  }));
}

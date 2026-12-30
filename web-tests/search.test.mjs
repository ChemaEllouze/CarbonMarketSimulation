import assert from "node:assert/strict";
import test from "node:test";
import { SEARCH_TARGETS, createAgentHighlightCss, normalizeSearchText, searchDashboard } from "../web/js/search.js";

const agents = [
  { id: "industrial-1", type: "industrial", label: "Cement plant #1", pnl: -18.3 },
  { id: "trend-1", type: "trend", label: "Trend follower 1", pnl: 33.5 },
  { id: "trend-2", type: "trend", label: "Trend follower 2", pnl: 35.5 },
  { id: "marketmaker-1", type: "marketmaker", label: "Market maker 1", pnl: 11.6 },
];

test("normalizes text without accents or case", () => {
  assert.equal(normalizeSearchText("  Écart   to FV "), "ecart to fv");
  assert.equal(normalizeSearchText("Réserve MSR"), "reserve msr");
});

test("finds agents by name or Go identifier", () => {
  assert.deepEqual(searchDashboard("follower 2", agents), [
    { kind: "agent", id: "trend-2", label: "Trend follower 2", detail: "Agent" },
  ]);
  assert.deepEqual(searchDashboard("FOLLOWER", agents).map(result => result.id), ["trend-1", "trend-2"]);
  assert.deepEqual(searchDashboard("industrial-1", agents).map(result => result.label), ["Cement plant #1"]);
  assert.ok(searchDashboard("follower", null).every(result => result.kind === "indicator"));
});

test("finds indicators by name, accent-free word or keyword", () => {
  assert.equal(searchDashboard("volatility", agents)[0].label, "Volatility over 20 turns");
  assert.equal(searchDashboard("msr", agents)[0].selector, '[data-kpi="msrReserve"]');
  assert.deepEqual(searchDashboard("crash", agents).map(result => result.label), ["Max drawdown"]);
  assert.deepEqual(searchDashboard("average spread", agents).map(result => result.label), ["Average spread"]);
  assert.deepEqual(searchDashboard("zzz", agents), []);
  assert.deepEqual(searchDashboard("   ", agents), []);
});

test("ranks names that start with the query first and caps the list", () => {
  assert.deepEqual(searchDashboard("fv", agents).map(result => result.label), ["Fundamental value", "Gap to the fundamental value"]);
  const results = searchDashboard("t", agents);
  assert.equal(results[0].label, "Trend follower 1");
  assert.equal(results.length, 8);
});

test("every indicator targets an element of the page", async () => {
  const { readFile } = await import("node:fs/promises");
  const html = await readFile(new URL("../web/index.html", import.meta.url), "utf8");
  for (const { label, selector } of SEARCH_TARGETS) {
    const needle = selector.startsWith("#")
      ? `id="${selector.slice(1)}"`
      : selector.startsWith(".")
        ? selector.slice(1)
        : selector.slice(1, -1);
    assert.ok(html.includes(needle), `${label}: ${selector} missing from index.html`);
  }
});

test("highlights an agent's tile and trades with a CSS rule", () => {
  const css = createAgentHighlightCss("trend-1");
  assert.match(css, /\.heat-tile\[data-agent-id="trend-1"\]/);
  assert.match(css, /\.trades tr\[data-buyer="trend-1"\], \.trades tr\[data-seller="trend-1"\]/);
  assert.match(createAgentHighlightCss('a"b'), /data-agent-id="a\\"b"/);
});

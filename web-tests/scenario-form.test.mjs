import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import {
  capForYear, completeParameter, createIndustrial, describeMarketBalance, describePreset, findField, getValue,
  isFieldEnabled, readImportedScenario, readInputText, removeIndustrial, sameScenario, scenarioFileName,
  setValue, splitPath, summarizeScenario, toInputText,
} from "../web/js/scenario-form.js";

const crisis = JSON.parse(readFileSync(new URL("../scenario/crisis-and-reform.json", import.meta.url), "utf8"));

test("reads and writes a parameter by its path without touching the scenario", () => {
  assert.deepEqual(splitPath("industrials[2].production"), ["industrials", 2, "production"]);
  assert.equal(getValue(crisis, "industrials[2].sector"), "electric-steel");
  assert.equal(getValue(crisis, "testedRules.priceCorridor.floor"), undefined);
  const changed = setValue(crisis, "testedRules.priceCorridor.enabled", true);
  assert.equal(changed.testedRules.priceCorridor.enabled, true);
  assert.equal(crisis.testedRules.priceCorridor, undefined);
});

test("shows fractions as percents and reads numbers with thousands separators", () => {
  const percent = findField("cap.reductionRate");
  assert.equal(toInputText(percent, 0.022), "2.2");
  assert.equal(toInputText(percent, 0.07), "7");
  assert.deepEqual(readInputText(percent, "2.2"), { value: 0.022 });
  assert.deepEqual(readInputText(percent, "2,2"), { error: "Enter a number." });
  assert.deepEqual(readInputText(findField("cap.initialCap"), "9 000"), { value: 9000 });
  assert.deepEqual(readInputText(findField("cap.initialCap"), "1,250,000"), { value: 1250000 });
  assert.deepEqual(readInputText(findField("nbYears"), "2.5"), { error: "Enter a whole number." });
  assert.deepEqual(readInputText(findField("initialPrice"), "abc"), { error: "Enter a number." });
});

test("finds the form field named by a Go error", () => {
  assert.equal(findField("industrials[1].abatementCost").label, "Abatement cost");
  assert.equal(findField("industrials[1].maxBuyShare"), null);
  assert.equal(findField("shock.end").label, "End");
  assert.equal(findField("amplitude"), null);
  const threshold = findField("testedRules.circuitBreaker.threshold");
  assert.equal(isFieldEnabled(threshold, crisis), true);
  assert.equal(isFieldEnabled(threshold, setValue(crisis, "testedRules.circuitBreaker.enabled", false)), false);
});

test("adds a copy of the last industrial group and removes one", () => {
  const added = createIndustrial(crisis);
  assert.equal(added.industrials.length, 6);
  assert.deepEqual(added.industrials[5], crisis.industrials[4]);
  assert.equal(removeIndustrial(added, 0).industrials[0].sector, "steel");
  assert.equal(createIndustrial({ industrials: [] }).industrials[0].sector, "cement");
});

test("computes the cap like Regulator.ComputeCap (R5)", () => {
  assert.equal(capForYear({ trajectory: "linear", initialCap: 9000, reductionRate: 0.022 }, 5), 8208);
  assert.equal(capForYear({ trajectory: "linear", initialCap: 100, reductionRate: 0.5 }, 4), 0);
  assert.equal(capForYear({ trajectory: "geometric", initialCap: 1000, reductionRate: 0.1 }, 3), 810);
  assert.equal(capForYear({ trajectory: "stable", initialCap: 1000, reductionRate: 0.1 }, 3), 1000);
});

test("summarizes supply against emission demand", () => {
  const summary = summarizeScenario(crisis);
  assert.equal(summary.emissions, 8830);
  assert.equal(summary.totalTurns, 250);
  assert.equal(summary.agents, 21);
  assert.equal(summary.capLastYear, 8208);
  assert.equal(summary.auctioned, 4500);
  assert.equal(describeMarketBalance(summary).tone, "balanced");
  assert.equal(describeMarketBalance(summarizeScenario(setValue(crisis, "cap.initialCap", 7000))).tone, "tight");
  assert.deepEqual([summary.shock.startYear, summary.shock.endYear], [3, 3]);
  assert.equal(describePreset(crisis), "5 years · 250 turns · 21 agents");
});

test("names the exported file and reads an imported one", () => {
  assert.equal(scenarioFileName({ name: "Crisis & réforme" }), "crisis-reforme.json");
  assert.equal(scenarioFileName({}), "scenario.json");
  assert.deepEqual(readImportedScenario('{"name":"x"}'), { scenario: { name: "x" } });
  assert.ok(readImportedScenario("[1]").error);
  assert.ok(readImportedScenario("{").error);
});

test("suggests usable values when a rule is switched on, never over chosen ones", () => {
  const off = {
    ...crisis,
    shock: { start: 0, end: 0, magnitude: 0 },
    testedRules: {
      feeRate: 0,
      circuitBreaker: { enabled: false, threshold: 0, suspensionDuration: 0 },
      priceCorridor: { enabled: false, floor: 0, ceiling: 0 },
      positionLimit: { enabled: false, limit: 0 },
    },
  };
  const change = (scenario, path, value) => completeParameter(setValue(scenario, path, value), path);
  assert.deepEqual(change(off, "shock.magnitude", 0.4).shock, { start: 84, end: 166, magnitude: 0.4 });
  assert.deepEqual(change(off, "testedRules.circuitBreaker.enabled", true).testedRules.circuitBreaker, { enabled: true, threshold: 0.1, suspensionDuration: 3 });
  assert.deepEqual(change(off, "testedRules.priceCorridor.enabled", true).testedRules.priceCorridor, { enabled: true, floor: 12.5, ceiling: 100 });
  assert.deepEqual(change(off, "testedRules.positionLimit.enabled", true).testedRules.positionLimit, { enabled: true, limit: 900 });

  assert.deepEqual(change(crisis, "shock.magnitude", 0.5).shock, { start: 101, end: 140, magnitude: 0.5 });
  const chosen = setValue(off, "testedRules.priceCorridor.floor", 5);
  assert.equal(change(chosen, "testedRules.priceCorridor.enabled", true).testedRules.priceCorridor.floor, 5);
});

test("compares scenarios by value, whatever the key order", () => {
  const reordered = Object.fromEntries(Object.entries(crisis).reverse());
  assert.equal(sameScenario(crisis, reordered), true);
  assert.equal(sameScenario(crisis, setValue(crisis, "industrials[0].count", 3)), false);
});

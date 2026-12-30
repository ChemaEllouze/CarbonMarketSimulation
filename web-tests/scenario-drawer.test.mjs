import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import {
  createBalanceMarkup, createFieldMarkup, createFormMarkup, createIndustrialsMarkup, createPresetsMarkup,
} from "../web/js/scenario-drawer.js";
import { findField, INDUSTRIAL_FIELDS, PARAMETER_SECTIONS, setValue } from "../web/js/scenario-form.js";

const crisis = JSON.parse(readFileSync(new URL("../scenario/crisis-and-reform.json", import.meta.url), "utf8"));
const spaces = text => text.replace(/[  ]/g, " ");

test("draws every described parameter exactly once", () => {
  const paths = [...createFormMarkup(crisis).matchAll(/data-path="([^"]+)"/g)].map(match => match[1]);
  const fixed = PARAMETER_SECTIONS.reduce((total, section) => total + section.fields.length, 0);
  assert.equal(paths.length, fixed + INDUSTRIAL_FIELDS.length * crisis.industrials.length);
  assert.equal(new Set(paths).size, paths.length);
  assert.ok(paths.every(path => findField(path) !== null));
});

test("links each field to its label, help and error", () => {
  const markup = createFieldMarkup(findField("cap.reductionRate"), "cap.reductionRate", crisis);
  assert.match(markup, /<label for="param-cap\.reductionRate">/);
  assert.match(markup, /aria-describedby="param-cap\.reductionRate-help param-cap\.reductionRate-error"/);
  assert.match(markup, /value="2.2"/);
  assert.match(markup, /%\/yr/);
});

test("disables the fields of a switch that is off", () => {
  const path = "testedRules.circuitBreaker.threshold";
  const off = setValue(crisis, "testedRules.circuitBreaker.enabled", false);
  assert.doesNotMatch(createFieldMarkup(findField(path), path, crisis), / disabled/);
  assert.match(createFieldMarkup(findField(path), path, off), / disabled/);
});

test("compares emissions with the free and auctioned parts of the cap", () => {
  const markup = spaces(createBalanceMarkup(crisis));
  assert.match(markup, /tone-balanced/);
  assert.match(markup, /8,830 t/);
  assert.match(markup, /9,000 EUA/);
  assert.match(markup, /bar-emissions" style="width: 98\.1%"/);
  assert.match(markup, /4,500 free/);
  assert.match(markup, /Cap in year 5: 8,208/);
  assert.match(createBalanceMarkup({ ...crisis, industrials: [] }), /at least one industrial/);
});

test("summarizes each industrial group in its closed card", () => {
  const markup = spaces(createIndustrialsMarkup(crisis));
  assert.match(markup, /<strong>Cement plant<\/strong><span>2 plants<\/span><span>2,550 tCO₂\/yr<\/span>/);
  assert.match(markup, /<strong>Glassworks<\/strong><span>1 plant<\/span>/);
});

test("checks the current preset and escapes imported names", () => {
  const presets = [crisis, { ...crisis, name: "<img src=x>" }];
  const markup = createPresetsMarkup(presets, structuredClone(crisis));
  assert.equal(markup.match(/ checked/g).length, 1);
  assert.doesNotMatch(markup, /<img/);
  const hostile = setValue(crisis, "industrials[0].sector", '"><script>');
  assert.doesNotMatch(createFormMarkup(hostile), /<script>/);
  assert.equal(createPresetsMarkup(presets, setValue(crisis, "nbYears", 3)).includes(" checked"), false);
});

import assert from "node:assert/strict";
import test from "node:test";
import {
  applyLaunchOptions,
  BASE_TURNS_PER_SECOND,
  countTurns,
  createSpeedButtonsMarkup,
  DEFAULT_MULTIPLIER,
  describeControls,
  formatSpeed,
  formatTurnChip,
  playButtonAction,
  readLaunchOptions,
  runOutcome,
  runProgress,
  SPEED_MULTIPLIERS,
  stateAfterClick,
  stateAfterTurn,
  turnsPerSecondFor,
  seedForLaunch,
} from "../web/js/controls.js";

test("describes the button and status for each controls state", () => {
  assert.deepEqual(describeControls("idle", "none"), {
    buttonIcon: "play",
    buttonLabel: "Start the simulation",
    statusText: "WAITING",
    statusLabel: "Simulation status: waiting",
    statusPaused: true,
  });
  assert.equal(describeControls("idle", "finished").statusText, "FINISHED");
  assert.equal(describeControls("idle", "failed").statusText, "FAILED");
  assert.equal(describeControls("idle", "failed").statusLabel, "Simulation status: failed");
  assert.deepEqual(describeControls("running", "finished"), {
    buttonIcon: "pause",
    buttonLabel: "Pause the simulation",
    statusText: "LIVE",
    statusLabel: "Simulation status: live",
    statusPaused: false,
  });
  assert.deepEqual(describeControls("paused", "none"), {
    buttonIcon: "play",
    buttonLabel: "Resume the simulation",
    statusText: "PAUSED",
    statusLabel: "Simulation status: paused",
    statusPaused: true,
  });
  assert.throws(() => describeControls("stopped", "none"), RangeError);
  assert.throws(() => describeControls("idle", true), RangeError);
});

test("launches, pauses and resumes with the play button", () => {
  assert.deepEqual(playButtonAction("idle"), { request: "run", nextState: "running" });
  assert.deepEqual(playButtonAction("running"), { request: "control", settings: { paused: true }, nextState: "paused" });
  assert.deepEqual(playButtonAction("paused"), { request: "control", settings: { paused: false }, nextState: "running" });
  assert.throws(() => playButtonAction("stopped"), RangeError);

  let state = "idle";
  const visited = [];
  for (let click = 0; click < 4; click += 1) {
    state = playButtonAction(state).nextState;
    visited.push(state);
  }
  assert.deepEqual(visited, ["running", "paused", "running", "paused"]);
});

test("reads the launch response codes of the server", () => {
  assert.equal(runOutcome(202), "started");
  assert.equal(runOutcome(409), "alreadyRunning");
  for (const status of [200, 204, 400, 404, 500, 503]) {
    assert.equal(runOutcome(status), "refused", `status ${status}`);
  }
});

test("stays stopped when the simulation fails before the launch response", () => {
  const launch = playButtonAction("idle");
  const pause = playButtonAction("running");

  assert.equal(stateAfterClick(launch, false), "running");
  assert.equal(stateAfterClick(launch, true), "idle");
  assert.equal(stateAfterClick(pause, false), "paused");
});

test("switches to running when a turn arrives, but keeps a pause", () => {
  assert.equal(stateAfterTurn("idle"), "running");
  assert.equal(stateAfterTurn("running"), "running");
  assert.equal(stateAfterTurn("paused"), "paused");
});

test("counts the turns of a scenario", () => {
  assert.equal(countTurns({ nbYears: 1, turnsPerYear: 20 }), 20);
  assert.equal(countTurns({ nbYears: 3, turnsPerYear: 250 }), 750);
  for (const scenario of [null, {}, { nbYears: 0, turnsPerYear: 20 }, { nbYears: 2, turnsPerYear: -1 }, { nbYears: 1.5, turnsPerYear: 20 }, { nbYears: "1", turnsPerYear: 20 }]) {
    assert.equal(countTurns(scenario), null, JSON.stringify(scenario));
  }

});

test("shows each speed in turns per second, 5 being the server's starting speed", () => {
  assert.deepEqual(SPEED_MULTIPLIERS.map(formatSpeed), ["2.5", "5", "10", "20", "40"]);
  assert.equal(BASE_TURNS_PER_SECOND, 5);
  assert.equal(turnsPerSecondFor(DEFAULT_MULTIPLIER), 5);
  assert.deepEqual(SPEED_MULTIPLIERS.map(turnsPerSecondFor), [2.5, 5, 10, 20, 40]);

  const markup = createSpeedButtonsMarkup(SPEED_MULTIPLIERS, 2);
  assert.equal((markup.match(/<button /g) ?? []).length, 5);
  assert.deepEqual([...markup.matchAll(/data-speed="([\d.]+)" aria-pressed="true"/g)].map(match => match[1]), ["2"]);
  assert.match(markup, /data-speed="0.5" aria-pressed="false" title="2.5 turns per second: a 50-turn year in 20 s"/);
  assert.match(createSpeedButtonsMarkup([8], 1, 50), /40 turns per second: a 50-turn year in 1.3 s">40<\/button>/);
});

const reference = () => ({
  name: "reference",
  nbYears: 1,
  turnsPerYear: 20,
  shock: { start: 0, end: 0, magnitude: 0 },
  testedRules: { feeRate: 0 },
});

test("starts the launch options from the loaded scenario", () => {
  assert.deepEqual(readLaunchOptions(reference()), { shock: false, circuitBreaker: false });
  assert.deepEqual(readLaunchOptions({
    shock: { start: 3, end: 5, magnitude: 0.2 },
    testedRules: { circuitBreaker: { enabled: true, threshold: 0.05, suspensionDuration: 2 } },
  }), { shock: true, circuitBreaker: true });
  assert.deepEqual(readLaunchOptions(null), { shock: false, circuitBreaker: false });
});

test("sends the chosen launch options without touching the loaded scenario", () => {
  const scenario = reference();
  const before = structuredClone(scenario);

  const plain = applyLaunchOptions(scenario, { shock: false, circuitBreaker: false });
  assert.deepEqual(plain.shock, { start: 0, end: 0, magnitude: 0 });
  assert.equal(plain.testedRules.circuitBreaker.enabled, false);
  assert.equal(plain.testedRules.feeRate, 0);

  const both = applyLaunchOptions(scenario, { shock: true, circuitBreaker: true });
  assert.deepEqual(both.shock, { start: 7, end: 13, magnitude: 0.3 });
  assert.deepEqual(both.testedRules.circuitBreaker, { enabled: true, threshold: 0.1, suspensionDuration: 3 });
  assert.deepEqual(scenario, before);

  const long = applyLaunchOptions({ ...reference(), nbYears: 3, turnsPerYear: 250 }, { shock: true, circuitBreaker: false });
  assert.deepEqual([long.shock.start, long.shock.end], [251, 500]);

  const tuned = {
    ...reference(),
    shock: { start: 2, end: 4, magnitude: 0.5 },
    testedRules: { feeRate: 0.01, circuitBreaker: { enabled: false, threshold: 0.05, suspensionDuration: 6 } },
  };
  const kept = applyLaunchOptions(tuned, { shock: true, circuitBreaker: true });
  assert.deepEqual(kept.shock, { start: 2, end: 4, magnitude: 0.5 });
  assert.deepEqual(kept.testedRules, { feeRate: 0.01, circuitBreaker: { enabled: true, threshold: 0.05, suspensionDuration: 6 } });
  assert.equal(applyLaunchOptions(tuned, { shock: false, circuitBreaker: false }).shock.magnitude, 0);
});

test("writes the header turn chip with the mockup's case", () => {
  assert.equal(formatTurnChip(null, 0, 20), "Turn 0/20");
  assert.equal(formatTurnChip(1, 5, 20), "Year 1 · Turn 5/20");
  assert.equal(formatTurnChip(6, 233, null), "Year 6 · Turn 233");
});

test("measures the run progress for the top bar line", () => {
  assert.equal(runProgress(0, 250), 0);
  assert.equal(runProgress(125, 250), 0.5);
  assert.equal(runProgress(300, 250), 1);
  assert.equal(runProgress(5, null), 0);
});

test("draws a new seed only when the same scenario is launched again", () => {
  const scenario = { name: "x", seed: 42 };
  assert.equal(seedForLaunch(scenario, null), scenario);
  assert.equal(seedForLaunch(scenario, JSON.stringify({ name: "y", seed: 42 })), scenario);
  const again = seedForLaunch(scenario, JSON.stringify(scenario), () => 0.5);
  assert.deepEqual(again, { name: "x", seed: 500000 });
  assert.notEqual(seedForLaunch({ name: "x", seed: 1 }, JSON.stringify({ name: "x", seed: 1 }), () => 0).seed, 1);
});

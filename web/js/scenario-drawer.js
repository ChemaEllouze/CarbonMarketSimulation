// Scenario drawer: shows, edits, validates and runs the scenario.
import { escapeHtml } from "./dashboard.js";
import { sectorLabel } from "./live-data.js";
import {
  completeParameter, createIndustrial, describeMarketBalance, describePreset, findField, getValue,
  INDUSTRIAL_FIELDS, industrialFieldPath, isFieldEnabled, PARAMETER_SECTIONS, readImportedScenario,
  readInputText, removeIndustrial, sameScenario, scenarioFileName, setValue, summarizeScenario, toInputText,
} from "./scenario-form.js";

const QUANTITY = new Intl.NumberFormat("en-GB", { maximumFractionDigits: 0 });
const PERCENT = new Intl.NumberFormat("en-GB", { style: "percent", maximumFractionDigits: 1 });

const INDUSTRIALS_AFTER_SECTION = "cap";

const PRESET_GROUPS = Object.freeze([
  { title: "Tuned on real prices", matches: scenario => /^episode-/.test(scenario.name) },
  { title: "Experiments", matches: () => true },
]);

// Preset list, grouped into real episodes and experiments.
export function createPresetsMarkup(scenarios, current) {
  const groups = PRESET_GROUPS.map(group => ({ title: group.title, items: [] }));
  scenarios.forEach((scenario, index) => {
    groups[PRESET_GROUPS.findIndex(group => group.matches(scenario))].items.push([
      '<label class="preset">',
      `<input type="radio" name="preset" value="${index}"${sameScenario(scenario, current) ? " checked" : ""}>`,
      `<strong>${escapeHtml(scenario.title || scenario.name)}</strong>`,
      scenario.description ? `<small>${escapeHtml(scenario.description)}</small>` : "",
      `<span>${escapeHtml(describePreset(scenario))}</span>`,
      "</label>",
    ].join(""));
  });
  return groups.filter(group => group.items.length > 0)
    .map(group => `<p class="preset-group">${group.title}</p>${group.items.join("")}`)
    .join("");
}

// Balance between allowances supplied and emissions.
export function createBalanceMarkup(scenario) {
  const summary = summarizeScenario(scenario);
  const balance = describeMarketBalance(summary);
  if (balance === null) {
    return '<p class="balance-empty">A cap and at least one industrial are needed to compute the market balance.</p>';
  }

  const scale = Math.max(summary.capYear1, summary.emissions);
  const width = value => `${Number(((value / scale) * 100).toFixed(1))}%`;
  const free = summary.auctioned === null ? null : summary.capYear1 - summary.auctioned;
  const capBar = free === null
    ? `<i class="bar-free" style="width: ${width(summary.capYear1)}"></i>`
    : `<i class="bar-free" style="width: ${width(free)}"></i><i class="bar-auction" style="width: ${width(summary.auctioned)}"></i>`;

  const notes = [];
  if (free !== null) {
    notes.push(`<span class="key-free">${QUANTITY.format(free)} free</span>`, `<span class="key-auction">${QUANTITY.format(summary.auctioned)} auctioned</span>`);
  }
  if (summary.years > 1) {
    notes.push(`<span>Cap in year ${summary.years}: ${QUANTITY.format(summary.capLastYear)}</span>`);
  }
  if (summary.correctionFactor !== null && summary.correctionFactor < 1) {
    notes.push(`<span>Free allocation requests met at ${PERCENT.format(summary.correctionFactor)}</span>`);
  }

  return [
    `<p class="balance-verdict tone-${balance.tone}"><strong>${balance.title}</strong> ${balance.detail}</p>`,
    '<dl class="balance-bars">',
    `<div><dt>Emissions</dt><dd><span class="balance-bar" aria-hidden="true"><i class="bar-emissions" style="width: ${width(summary.emissions)}"></i></span>${QUANTITY.format(summary.emissions)} t</dd></div>`,
    `<div><dt>Cap</dt><dd><span class="balance-bar" aria-hidden="true">${capBar}</span>${QUANTITY.format(summary.capYear1)} EUA</dd></div>`,
    "</dl>",
    `<p class="balance-notes">${notes.join("")}</p>`,
  ].join("");
}

// Label, input and help of one field.
export function createFieldMarkup(field, path, scenario) {
  const id = `param-${path}`;
  const value = getValue(scenario, path);
  const help = field.help ? `<p class="field-help" id="${id}-help">${escapeHtml(field.help)}</p>` : "";
  const enabled = isFieldEnabled(field, scenario);
  const attributes = [
    `id="${id}"`,
    `data-path="${path}"`,
    `aria-describedby="${field.help ? `${id}-help ` : ""}${id}-error"`,
    enabled ? "" : "disabled",
  ].filter(Boolean).join(" ");
  return [
    `<div class="field kind-${field.kind}${enabled ? "" : " is-off"}">`,
    `<div class="field-text"><label for="${id}">${escapeHtml(field.label)}</label>`,
    field.rule ? `<span class="field-rule" title="Business rule ${field.rule}">${field.rule}</span>` : "",
    `${help}</div>`,
    `<div class="field-control">${createControlMarkup(field, value, attributes)}</div>`,
    `<p class="field-error" id="${id}-error" hidden></p>`,
    "</div>",
  ].join("");
}

// Input or select of a field.
function createControlMarkup(field, value, attributes) {
  if (field.kind === "toggle") {
    return `<input type="checkbox" role="switch" ${attributes}${value === true ? " checked" : ""}>`;
  }
  if (field.kind === "select") {
    const options = field.options.map(option =>
      `<option value="${option.value}"${option.value === value ? " selected" : ""}>${escapeHtml(option.label)}</option>`);
    return `<select ${attributes}>${options.join("")}</select>`;
  }
  const text = escapeHtml(toInputText(field, value));
  if (field.kind === "date") {
    return `<input type="date" ${attributes} value="${text}">`;
  }
  const mode = { integer: ' inputmode="numeric"', number: ' inputmode="decimal"', percent: ' inputmode="decimal"' }[field.kind] ?? "";
  const unit = field.unit ? `<span class="field-unit">${escapeHtml(field.unit)}</span>` : "";
  return `<input type="text" ${attributes}${mode} autocomplete="off" spellcheck="false" value="${text}">${unit}`;
}

// Markup of a list of fields.
function createFieldListMarkup(fields, scenario, pathOf) {
  return fields.map(field => createFieldMarkup(field, pathOf(field), scenario)).join("");
}

// One-line summary of an industrial group.
export function createIndustrialSummaryMarkup(group) {
  const emissions = QUANTITY.format(group.count * group.production * group.intensity);
  return [
    `<strong>${escapeHtml(sectorLabel(group.sector))}</strong>`,
    `<span>${QUANTITY.format(group.count)} plant${group.count > 1 ? "s" : ""}</span>`,
    `<span>${emissions} tCO₂/yr</span>`,
  ].join("");
}

// Editable list of industrial groups.
export function createIndustrialsMarkup(scenario) {
  const industrials = Array.isArray(scenario?.industrials) ? scenario.industrials : [];
  const cards = industrials.map((group, index) => [
    `<details class="industrial" data-industrial="${index}">`,
    `<summary>${createIndustrialSummaryMarkup(group)}</summary>`,
    createFieldListMarkup(INDUSTRIAL_FIELDS, scenario, field => industrialFieldPath(index, field.path)),
    `<button type="button" class="drawer-button danger" data-remove-industrial="${index}">Remove this group</button>`,
    "</details>",
  ].join(""));
  return [
    '<section class="drawer-section" id="section-industrials" aria-labelledby="section-industrials-title">',
    '<h3 id="section-industrials-title">Industrials</h3>',
    "<p>The demand for allowances: each plant must surrender one per tonne of CO₂ emitted.</p>",
    cards.join("") || '<p class="balance-empty">No industrials: nobody needs allowances.</p>',
    '<button type="button" class="drawer-button" data-add-industrial>Add a group</button>',
    "</section>",
  ].join("");
}

// The whole scenario form.
export function createFormMarkup(scenario) {
  return PARAMETER_SECTIONS.map(section => [
    `<section class="drawer-section" id="section-${section.id}" aria-labelledby="section-${section.id}-title">`,
    `<h3 id="section-${section.id}-title">${escapeHtml(section.title)}</h3>`,
    `<p>${escapeHtml(section.description)}</p>`,
    createFieldListMarkup(section.fields, scenario, field => field.path),
    "</section>",
    section.id === INDUSTRIALS_AFTER_SECTION ? createIndustrialsMarkup(scenario) : "",
  ].join("")).join("");
}

// Opens the drawer, edits, imports, exports and runs a scenario.
export function initializeScenarioDrawer({ getScenario, onApply }) {
  const drawer = document.querySelector("#scenario-drawer");
  const openButton = document.querySelector(".dock-settings");
  const form = drawer.querySelector(".drawer-form");
  const status = drawer.querySelector(".drawer-status");
  const presetList = drawer.querySelector(".preset-list");
  const balance = drawer.querySelector(".balance");
  const fields = drawer.querySelector(".drawer-fields");
  const notice = drawer.querySelector(".drawer-notice");
  const undoButton = drawer.querySelector(".drawer-undo");
  const fileInput = drawer.querySelector(".import-file");
  const restoreButton = drawer.querySelector('[data-action="restore"]');
  const applyButton = drawer.querySelector('[type="submit"]');

  let presets = [];
  let base = null;
  let draft = null;
  let origin = null;
  let undo = null;
  const unreadable = new Map();

  const inputFor = path => fields.querySelector(`[data-path="${CSS.escape(path)}"]`);
  const showNotice = (text, { tone = "info", canUndo = false } = {}) => {
    notice.querySelector("p").textContent = text;
    notice.dataset.tone = tone;
    notice.hidden = text === "";
    undoButton.hidden = !canUndo;
  };
  const showFieldError = (input, message) => {
    const row = input.closest(".field");
    const error = row.querySelector(".field-error");
    error.textContent = message;
    error.hidden = message === "";
    row.classList.toggle("has-error", message !== "");
    input.setAttribute("aria-invalid", String(message !== ""));
  };
  const revealError = (path, message) => {
    const input = path ? inputFor(path) : null;
    if (input === null || input.disabled) {
      showNotice(path ? `${path}: ${message}` : message, { tone: "error" });
      return;
    }
    for (let block = input.closest("details"); block; block = block.parentElement.closest("details")) {
      block.open = true;
    }
    showFieldError(input, message);
    input.focus();
    input.closest(".field").scrollIntoView({ block: "center" });
  };
  const renderState = () => {
    balance.innerHTML = createBalanceMarkup(draft);
    presetList.querySelectorAll("input").forEach(radio => {
      radio.checked = unreadable.size === 0 && sameScenario(presets[Number(radio.value)], draft);
    });
    restoreButton.disabled = unreadable.size === 0 && sameScenario(origin, draft);
    status.textContent = unreadable.size === 0 && sameScenario(base, draft)
      ? "They apply to the next run."
      : "Changes not applied yet.";
  };
  const renderAll = () => {
    unreadable.clear();
    fields.innerHTML = createFormMarkup(draft);
    renderState();
  };
  const replaceDraft = (next, nextOrigin, message) => {
    undo = { draft, origin };
    draft = next;
    origin = nextOrigin;
    renderAll();
    showNotice(message, { canUndo: true });
  };
  const renderIndustrials = () => {
    for (const path of [...unreadable.keys()].filter(path => path.startsWith("industrials["))) {
      unreadable.delete(path);
    }
    fields.querySelector("#section-industrials").outerHTML = createIndustrialsMarkup(draft);
    renderState();
  };

  openButton.addEventListener("click", () => {
    const current = getScenario() ?? presets[0];
    if (base === null || !sameScenario(base, current)) {
      base = current;
      draft = current;
      origin ??= presets[0];
      undo = null;
      renderAll();
      showNotice("");
    }
    drawer.showModal();
  });
  drawer.querySelector(".drawer-close").addEventListener("click", () => drawer.close());
  drawer.addEventListener("click", event => {
    if (event.target === drawer) {
      drawer.close();
    }
  });

  fields.addEventListener("input", event => {
    const input = event.target.closest("[data-path]");
    if (!input) {
      return;
    }
    const path = input.dataset.path;
    const field = findField(path);
    const result = field.kind === "toggle" ? { value: input.checked } : readInputText(field, input.value);
    showFieldError(input, "");
    showNotice("");
    if (result.error) {
      unreadable.set(path, result.error);
    } else {
      unreadable.delete(path);
      const before = draft;
      draft = completeParameter(setValue(draft, path, result.value), path);
      refreshDependents(before, path);
    }
    renderState();
  });
  fields.addEventListener("change", event => {
    const path = event.target.dataset.path;
    if (unreadable.has(path)) {
      showFieldError(event.target, unreadable.get(path));
    }
  });
  const refreshDependents = (before, path) => {
    const industrial = /^industrials\[(\d+)\]/.exec(path);
    if (industrial) {
      fields.querySelector(`[data-industrial="${industrial[1]}"] > summary`).innerHTML = createIndustrialSummaryMarkup(draft.industrials[industrial[1]]);
      return;
    }
    for (const section of PARAMETER_SECTIONS) {
      for (const field of section.fields) {
        const input = inputFor(field.path);
        if (field.path !== path && getValue(before, field.path) !== getValue(draft, field.path)) {
          input.value = toInputText(field, getValue(draft, field.path));
          unreadable.delete(field.path);
          showFieldError(input, "");
        }
        if (field.enabledBy === path) {
          const enabled = isFieldEnabled(field, draft);
          input.disabled = !enabled;
          input.closest(".field").classList.toggle("is-off", !enabled);
          if (!enabled && unreadable.delete(field.path)) {
            input.value = toInputText(field, getValue(draft, field.path));
            showFieldError(input, "");
          }
        }
      }
    }
  };

  presetList.addEventListener("change", event => {
    const preset = presets[Number(event.target.value)];
    replaceDraft(preset, preset, `Preset “${preset.title || preset.name}” loaded.`);
  });
  restoreButton.addEventListener("click", () => {
    replaceDraft(origin, origin, `Values of “${origin.title || origin.name}” restored.`);
    undoButton.focus();
  });
  undoButton.addEventListener("click", () => {
    ({ draft, origin } = undo);
    renderAll();
    showNotice("Change undone.");
    applyButton.focus();
  });
  fields.addEventListener("click", event => {
    if (event.target.closest("[data-add-industrial]")) {
      draft = createIndustrial(draft);
      renderIndustrials();
      showNotice("");
      const card = fields.querySelector(".industrial:last-of-type");
      card.open = true;
      card.querySelector("input").focus();
      card.querySelector("input").select();
      return;
    }
    const removeButton = event.target.closest("[data-remove-industrial]");
    if (removeButton) {
      const index = Number(removeButton.dataset.removeIndustrial);
      undo = { draft, origin };
      const name = sectorLabel(draft.industrials[index].sector);
      draft = removeIndustrial(draft, index);
      renderIndustrials();
      showNotice(`Group “${name}” removed.`, { canUndo: true });
      undoButton.focus();
    }
  });

  const findUnreadable = () => {
    const [first] = unreadable;
    if (first) {
      revealError(...first);
    }
    return first !== undefined;
  };

  drawer.querySelector('[data-action="export"]').addEventListener("click", () => {
    if (findUnreadable()) {
      return;
    }
    const url = URL.createObjectURL(new Blob([`${JSON.stringify(draft, null, 2)}\n`], { type: "application/json" }));
    const link = document.createElement("a");
    link.href = url;
    link.download = scenarioFileName(draft);
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
    showNotice(`File ${link.download} downloaded.`);
  });
  drawer.querySelector('[data-action="import"]').addEventListener("click", () => fileInput.click());
  fileInput.addEventListener("change", async () => {
    const [file] = fileInput.files;
    if (!file) {
      return;
    }
    try {
      const { scenario, error } = readImportedScenario(await file.text());
      if (error) {
        throw new Error(error);
      }
      const answer = await validateScenario(scenario);
      if (!answer.valid) {
        const label = answer.field ? `${findField(answer.field)?.label ?? answer.field}: ` : "";
        throw new Error(`${file.name} rejected. ${label}${answer.message}`);
      }
      replaceDraft(answer.scenario, answer.scenario, `${file.name} imported.`);
    } catch (error) {
      showNotice(error.message, { tone: "error" });
    } finally {
      fileInput.value = "";
    }
  });

  form.addEventListener("submit", async event => {
    event.preventDefault();
    if (applyButton.disabled || findUnreadable()) {
      return;
    }
    const sent = draft;
    applyButton.disabled = true;
    try {
      const answer = await validateScenario(sent);
      if (draft !== sent) {
        return;
      }
      if (!answer.valid) {
        revealError(answer.field, answer.message);
        return;
      }
      base = answer.scenario;
      draft = answer.scenario;
      undo = null;
      renderState();
      showNotice("");
      drawer.close();
      onApply(answer.scenario);
    } catch (error) {
      showNotice(error.message, { tone: "error" });
    } finally {
      applyButton.disabled = false;
    }
  });

  fetch("/api/scenarios")
    .then(response => {
      if (!response.ok) {
        throw new Error(`presets unavailable (${response.status})`);
      }
      return response.json();
    })
    .then(loaded => {
      presets = loaded;
      presetList.innerHTML = createPresetsMarkup(presets, presets[0]);
      openButton.disabled = false;
    })
    .catch(error => {
      openButton.title = `Settings unavailable: ${error.message}`;
    });
}

// Asks the server to validate a scenario.
async function validateScenario(scenario) {
  let response;
  try {
    response = await fetch("/api/scenario/validate", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(scenario),
    });
  } catch {
    throw new Error("The server is not responding: the scenario could not be checked.");
  }
  if (!response.ok) {
    throw new Error(`Validation refused by the server (${response.status}): ${(await response.text()).trim()}`);
  }
  return response.json();
}

// Header search over agents and indicators.

const MAX_RESULTS = 8;
const HIGHLIGHT_DURATION = 4000;

export const SEARCH_TARGETS = Object.freeze([
  { label: "EUA allowance price", keywords: "spot quote chart candles", selector: ".price-card" },
  { label: "Fundamental value", keywords: "fv fair price", selector: "#fundamental-price" },
  { label: "Gap to the fundamental value", keywords: "fv deviation premium", selector: '[data-kpi="fundamentalGap"]' },
  { label: "Volatility over 20 turns", keywords: "standard deviation returns risk", selector: '[data-kpi="volatility"]' },
  { label: "Volume traded", keywords: "quantity liquidity", selector: '[data-kpi="volume"]' },
  { label: "Average spread", keywords: "ask bid buy sell", selector: '[data-kpi="averageSpread"]' },
  { label: "Max drawdown", keywords: "worst fall peak trough crash loss", selector: '[data-kpi="drawdown"]' },
  { label: "Allowances in circulation", keywords: "held quotas", selector: '[data-kpi="circulatingAllowances"]' },
  { label: "Change over 20 turns", keywords: "return", selector: "#price-change" },
  { label: "MSR reserve", keywords: "stability regulation", selector: '[data-kpi="msrReserve"]' },
  { label: "Order book", keywords: "orders bids asks depth buy sell", selector: ".order-card" },
  { label: "Live trades", keywords: "transactions", selector: ".transactions" },
  { label: "Agent heat map", keywords: "pnl p&l gains losses heatmap", selector: ".heatmap" },
  { label: "Wealth by agent type", keywords: "cash portfolios", selector: '[aria-labelledby="wealth-title"]' },
  { label: "Regulator feed", keywords: "events interventions", selector: '[aria-labelledby="feed-title"]' },
]);

// Lower case without accents, for matching.
export function normalizeSearchText(text) {
  return String(text)
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/\s+/g, " ")
    .trim();
}

// Agents and indicators matching a query.
export function searchDashboard(query, agents) {
  const normalizedQuery = normalizeSearchText(query);
  if (normalizedQuery === "") {
    return [];
  }
  const words = normalizedQuery.split(" ");
  const candidates = [
    ...(Array.isArray(agents) ? agents : []).map(agent => ({
      result: { kind: "agent", id: agent.id, label: agent.label, detail: "Agent" },
      name: normalizeSearchText(agent.label),
      extra: normalizeSearchText(agent.id),
    })),
    ...SEARCH_TARGETS.map(target => ({
      result: { kind: "indicator", label: target.label, detail: "Indicator", selector: target.selector },
      name: normalizeSearchText(target.label),
      extra: normalizeSearchText(target.keywords),
    })),
  ];

  return candidates
    .map((candidate, index) => {
      const haystack = `${candidate.name} ${candidate.extra}`;
      if (!words.every(word => haystack.includes(word))) {
        return null;
      }
      let rank = 2;
      if (candidate.name.startsWith(normalizedQuery)) {
        rank = 0;
      } else if (candidate.name.split(" ").some(part => part.startsWith(words[0]))) {
        rank = 1;
      }
      return { result: candidate.result, rank, index };
    })
    .filter(match => match !== null)
    .sort((left, right) => left.rank - right.rank || left.index - right.index)
    .slice(0, MAX_RESULTS)
    .map(match => match.result);
}

// CSS that highlights an agent everywhere.
export function createAgentHighlightCss(agentId) {
  const value = String(agentId).replace(/["\\]/g, "\\$&");
  return [
    `.heat-tile[data-agent-id="${value}"] { outline: 2px solid #fff; outline-offset: 2px; }`,
    `.trades tr[data-buyer="${value}"], .trades tr[data-seller="${value}"] { box-shadow: inset 3px 0 0 #fff; background: rgba(255, 255, 255, .08); }`,
  ].join("\n");
}

// Wires the header search.
export function initializeSearch(getAgents) {
  const input = document.querySelector("#agent-search");
  const container = input?.closest(".search");
  if (!input || !container) {
    return;
  }

  const list = document.createElement("ul");
  list.id = "search-results";
  list.className = "search-results";
  list.setAttribute("role", "listbox");
  list.setAttribute("aria-label", "Search results");
  list.hidden = true;
  container.append(list);
  input.setAttribute("role", "combobox");
  input.setAttribute("aria-autocomplete", "list");
  input.setAttribute("aria-controls", list.id);
  input.setAttribute("aria-expanded", "false");

  const highlightStyle = document.createElement("style");
  highlightStyle.id = "search-highlight";
  document.head.append(highlightStyle);
  let highlightTimer = null;

  let results = [];
  let active = -1;

  const close = () => {
    list.hidden = true;
    input.setAttribute("aria-expanded", "false");
    input.removeAttribute("aria-activedescendant");
    active = -1;
  };

  const render = () => {
    if (input.value.trim() === "") {
      close();
      return;
    }
    list.innerHTML = results.length === 0
      ? '<li class="search-empty" role="option" aria-disabled="true">No results</li>'
      : results.map((result, index) => {
        const label = result.label.replace(/[&<>"]/g, character => `&#${character.charCodeAt(0)};`);
        const selected = index === active;
        return `<li id="search-result-${index}" role="option" aria-selected="${selected}" data-index="${index}"><span>${label}</span><small>${result.detail}</small></li>`;
      }).join("");
    list.hidden = false;
    input.setAttribute("aria-expanded", "true");
    if (active >= 0) {
      input.setAttribute("aria-activedescendant", `search-result-${active}`);
      list.querySelector(`#search-result-${active}`)?.scrollIntoView({ block: "nearest" });
    } else {
      input.removeAttribute("aria-activedescendant");
    }
  };

  const choose = result => {
    input.value = "";
    close();
    input.blur();
    const selector = result.kind === "agent"
      ? `.heat-tile[data-agent-id="${CSS.escape(result.id)}"]`
      : result.selector;
    const target = document.querySelector(selector);
    if (!target) {
      return;
    }
    target.scrollIntoView({ behavior: "smooth", block: "center" });
    clearTimeout(highlightTimer);
    if (result.kind === "agent") {
      highlightStyle.textContent = createAgentHighlightCss(result.id);
    } else {
      highlightStyle.textContent = "";
      target.classList.remove("search-hit");
      void target.offsetWidth;
      target.classList.add("search-hit");
    }
    highlightTimer = setTimeout(() => {
      highlightStyle.textContent = "";
      target.classList.remove("search-hit");
    }, HIGHLIGHT_DURATION);
  };

  input.addEventListener("input", () => {
    results = searchDashboard(input.value, getAgents());
    active = results.length > 0 ? 0 : -1;
    render();
  });

  input.addEventListener("keydown", event => {
    if (event.key === "Escape") {
      if (!list.hidden) {
        event.preventDefault();
        close();
      } else {
        input.value = "";
        input.blur();
      }
      return;
    }
    if (list.hidden || results.length === 0) {
      return;
    }
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      const step = event.key === "ArrowDown" ? 1 : -1;
      active = (active + step + results.length) % results.length;
      render();
    } else if (event.key === "Enter" && active >= 0) {
      event.preventDefault();
      choose(results[active]);
    }
  });
  list.addEventListener("mousedown", event => {
    const option = event.target.closest("[data-index]");
    if (option) {
      event.preventDefault();
      choose(results[Number(option.dataset.index)]);
    }
  });
  input.addEventListener("blur", close);
  input.addEventListener("focus", () => {
    if (input.value.trim() !== "") {
      render();
    }
  });
}

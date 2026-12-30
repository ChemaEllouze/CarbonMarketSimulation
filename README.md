<p align="center">
  <img src="docs/logo/logo.svg" alt="carbonAgents" width="280">
</p>

# carbonAgents

An agent-based simulation of the EU carbon market, written in Go. Industrials, market makers and trend followers trade emission allowances through an order book, under rules set by a regulator.

It asks two questions: **can simple agents reproduce the real booms and crashes of the carbon price, and which market rules prevent them?**

![Dashboard: simulated price against the real EUA price, with the order book](docs/screenshots/dashboard.png)

## Highlights

- **Order book market.** Limit orders, price-time priority, cash and inventory reservation, one clearing price per turn.
- **Four trading strategies.** Industrials hedging a yearly obligation, inventory-aware market makers, trend followers and noise traders.
- **Fundamental value** computed every turn from future scarcity (Hotelling's rule), used to detect bubbles.
- **Market rules to test.** Circuit breaker, price corridor, position limit, transaction fees and the EU's Market Stability Reserve.
- **Checked against real prices** from 2005 to 2026, each episode next to a control run without its cause.
- **Deterministic.** The same scenario and seed always give the same trades.
- **Live dashboard** in plain JavaScript and SVG. The Go code uses only the standard library.

## Results

**Reproducing real episodes** (median of 30 seeds). The control is the same market without the cause being tested.

| Episode | Cause tested | Correlation | Mean weekly gap | Control's gap |
|---|---|---|---|---|
| 2005-2007 | Over-allocation | 0.94 | €2.5 | €8.3 |
| 2008-2013 | Economic crisis | 0.80 | €4.3 | €46.5 |
| 2017-2019 | Market Stability Reserve | 0.91 | €4.0 | €7.3 |
| 2021-2023 | Faster cap reduction | 0.83 | €10.8 | €23.1 |
| 2024-2026 | Level of the cap | 0.79 | €4.4 | €19.4 |

**Testing regulation** on a market flooded with trend followers (one seed):

| | No market rules | All rules |
|---|---|---|
| Bubbles | 1 (71% above fair value) | 0 |
| Crashes | 1 (−46%) | 2 (−30%, −25%) |
| Max drawdown | 67% | 42% |
| Volume | 37,663 | 36,347 |
| Industrials compliant | 50% | 100% |

**Limits.** The episodes were tuned on the periods they reproduce, so this is explanation, not prediction. The 2026 back-test gets the yearly average right (€78.5 against €79.5) but misses the final price (€69.1 against €81.8). The model only knows allowance scarcity: gas prices, macro shocks and fund flows are left out, and its volatility is far below the real market's. Details in [docs/scenarios.md](docs/scenarios.md).

![Comparison page: real episodes against the simulation and its control](docs/screenshots/comparison.png)

## Getting started

Requires Go 1.27 or later.

```sh
go run .
```

Open <http://127.0.0.1:8080>, pick a speed and press play. **Settings** loads a preset or edits any parameter; **Compare** shows the real episodes and your own runs side by side.

To run one scenario without the dashboard, with results written to `results/`:

```sh
go run . -scenario scenario/speculative-bubble.json -seed 42
```

<details>
<summary>More screenshots</summary>

![Live trades, regulator feed and agent heat map](docs/screenshots/live-activity.png)

![Scenario settings](docs/screenshots/settings.png)

</details>

## How it works

Each turn is one trading week:

1. The regulator issues free allowances (once a year) and auctions the rest.
2. Industrials produce and emit CO₂.
3. Every agent receives the same market snapshot and decides on its orders.
4. Orders are checked against the rules, matched, and settled at a single price.
5. At year end, industrials surrender allowances for their emissions or pay a penalty.

```
agents/         trading strategies
market/         orders, order book, matching, wallets
regulator/      cap, allocation, auctions, MSR, market rules
orchestrator/   turn loop
indicators/     fundamental value, volatility, drawdown, bubbles, crashes
study/          multi-seed studies: episodes, rules, forecasts
scenario/       scenario format, validation and presets (JSON)
recording/      run results (CSV, JSON)
webserver/      HTTP API and live event stream
web/            dashboard
data/           real EUA prices and EU rules
```

## Tests

```sh
go test ./...
node --test web-tests/*.test.mjs
```

The JavaScript tests require Node 20 or later.

## Documentation

- [Scenarios](docs/scenarios.md): what each preset shows, its results and its limits
- [Glossary, indicators and rules](docs/glossary.md): definitions and the 35 rules of the model
- [Real values](docs/real-values.md): sources of the market data behind the scenarios

## Data

Prices in `data/eua_prices.csv` come from the [EEA](https://www.eea.europa.eu/en/analysis/maps-and-charts/eua-future-prices-200520132011/eua-future-prices-200520132011-excel-file) (futures, 2005 to August 2011) and [EEX](https://www.eex.com/en/market-data/environmentals/eu-ets-auctions) auction reports (since then). `data/build_eua_prices.py` rebuilds the file.

## Author

**Chema Ellouze**

Originally a four-person academic project at the Université de technologie de Compiègne (UTC).

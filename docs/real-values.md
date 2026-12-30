# Real values behind the current-market scenarios

Where the inputs of the 2024-2027 scenarios come from. Scale: **1 model allowance = 0.1 Mt of CO₂**. The model keeps real proportions, not real volumes.

Each value is one of:

- **source**: an official or published figure;
- **estimate**: derived from published figures;
- **tuned**: chosen so that the simulated price resembles the real one. Not an observation.

## 2024-2026 market

`scenario/episode-2024-2026-current-market.json`: 3 years from 15 January 2024, 204 agents. It is also the base of the No regulation, Geometric cap, Speculative bubble, Strong regulation and Overly strict circuit breaker presets.

### Supply

| Parameter | Real | Model | Origin |
|---|---|---|---|
| Allowances in circulation at the start (2023 TNAC) | 1,111.7 Mt | 11,117 | source: Commission, 3 June 2024 |
| 2024 cap | 1,386 Mt | 13,860 | source: `data/eu-rules.json` |
| Cap reduction | 67.6 Mt a year (4.3% of the 2021 cap) | linear, 0.0488 | source: Directive (EU) 2023/959 |
| Free share of the cap | 43% | 0.43 | source: ETS Directive |
| MSR | 400 Mt reserve, 833 / 400 Mt thresholds, 24% withdrawal, 100 Mt release | 4,000, 8,330 / 4,000, 0.24, 1,000 | source: Decision (EU) 2023/852 |
| Starting price | €63.5 | 63.5 | source: `data/eua_prices.csv` |
| Penalty | €100/t, inflation-indexed since 2013 | 118 | estimate of the indexed value |

### Industrials

52 agents, 1 for about 5 of the 259 compliance companies reported by ESMA. 2024 emissions are estimated at 1,045 Mt. The split by sector reuses the 2025 estimate below; power is divided into coal and gas to give them different abatement costs.

| Sector | Agents | Share of emissions | Intensity | Benchmark | Initial abatement cost estimate |
|---|---|---|---|---|---|
| Coal power | 10 | 30% | 0.90 | 0 | €60 |
| Gas power | 16 | 28% | 0.37 | 0.015 | €90 |
| Cement | 6 | 11.2% | 0.80 | 0.656 | €110 |
| Steel | 6 | 10.1% | 1.60 | 1.248 | €100 |
| Refining | 6 | 10.3% | 0.30 | 0.27 | €85 |
| Chemicals | 5 | 6.6% | 1.00 | 0.85 | €90 |
| Glass, paper, other | 3 | 3.8% | 0.60 | 0.51 | €75 |

Intensity cannot fall below 30% (coal), 40% (gas) or 50% (industry) of its starting level.

### Traders

One agent for about 5 position holders reported by ESMA.

| Agent | Stands for | Number | Starting allowances |
|---|---|---|---|
| Trend followers | 425 investment funds | 85 | 9% of TNAC |
| Market makers | ≈ 233 banks and investment firms | 47 | 20% of TNAC |
| Random traders | small participants | 20 | 1% of TNAC |

### Tuned parameters

| Parameter | Value |
|---|---|
| Abatement costs | initial estimates × 1.57, from €94 (coal) to €172 (cement) |
| Share of surplus sold per turn | 3.5% |
| Intensity cut per investment | 7.4%, with costs rising 11% each time |

### Result

Median of 30 seeds.

| | Model | Real |
|---|---|---|
| Mean price 2024 | €67.2 | €64.8 |
| Mean price 2025 | €73.1 | €74.0 |
| Mean price 2026 | €76.9 | €79.3 |
| Mean weekly gap | €4.4 | n/a |
| Correlation | 0.79 | n/a |

## 2025 market, base of the forecasts

The scenarios in `scenario/forecasts/` start from the 2025 market with 103 agents, then apply the cap, circulation and emissions of their starting year.

### Supply

| Parameter | Real | Model | Origin |
|---|---|---|---|
| 2025 cap | 1,318 Mt | 13,180 | estimate: 2024 cap − 4.3% of the 2021 cap |
| Free allocation received | 487.8 Mt in 2024 | ≈ 4,550 | source (2024) |
| Allowances in circulation, 1 January 2025 | 1,148 Mt | 11,480 | source: 2025 TNAC |
| MSR thresholds | 833 and 400 Mt | 8,330 and 4,000 | source: MSR Decision |
| Reserve at the start | 400 Mt (1 January 2026) | 4,000 | source, 2026 value reused for 2025 |
| Penalty | €100/t before indexation | 100 | source |

### Emissions by sector

Verified 2025 emissions of stationary installations: **1,013 Mt** (Commission, SWD(2026) 329).

| Sector | Agents | Emissions | Origin |
|---|---|---|---|
| Power and heat | 15 | 588 Mt | estimate: total minus industry |
| Cement and lime | 3 | 113 Mt | source (2024, EEA data) |
| Iron and steel | 3 | 102 Mt | source (2024, EEA data) |
| Refining | 3 | 104 Mt | source (2024, EEA data) |
| Chemicals | 2 | 67 Mt | estimate |
| Glass, paper, other | 1 | 39 Mt | estimate: rest of industry |

### Starting values of the forecasts

| Parameter | 2026 | 2027 | Origin |
|---|---|---|---|
| Cap | 1,224 Mt | 1,156 Mt | estimate: −4.3% of the 2021 cap a year, and the 27 Mt withdrawal of 2026 |
| Allowances in circulation | 1,023 Mt | ≈ 926 Mt | 2026: source. 2027: estimate, official figure due in May 2027 |
| Emissions | ≈ 998 Mt | ≈ 983 Mt | estimate: −1.5% a year |
| CBAM factor (cement and steel) | 2.5% | 5% | source: CBAM Regulation |

## Sources

- Allowances in circulation and MSR: [Commission, 2025 TNAC communication](https://eur-lex.europa.eu/legal-content/EN/TXT/PDF/?uri=OJ:C_202503180), [2025 auction reduction](https://climate.ec.europa.eu/news-other-reads/news/market-stability-reserve-under-eu-emissions-trading-system-reduce-auction-volume-276-million-2025-05-28_en)
- 2025 emissions: [Commission, SWD(2026) 329](https://eur-lex.europa.eu/legal-content/EN/TXT/HTML/?uri=CELEX%3A52026SC0329), [EEA](https://www.eea.europa.eu/en/analysis/indicators/greenhouse-gas-emissions-under-the), [DEHSt](https://www.dehst.de/SharedDocs/downloads/EN/publications/2025_VET-Report.pdf?__blob=publicationFile&v=4)
- Sectors and free allocation: [ETC CM report 2025/06](https://www.eionet.europa.eu/etcs/etc-cm/products/etc-cm-report-2025-06/@@download/file/ETS-Report_2025_final.pdf), [2024 data by sector](https://www.citiumtech.com/resources/ets/years/2024)
- Position holders: [ESMA 2026 report](https://www.esma.europa.eu/sites/default/files/2026-07/ESMA50-481369926-34622_Carbon_markets_report_2026.pdf), [ESMA 2025 report](https://www.esma.europa.eu/sites/default/files/2025-10/ESMA50-481369926-30552_Carbon_Markets_Report_2025.pdf)
- Penalty: [Commission, monitoring and compliance](https://climate.ec.europa.eu/eu-action/carbon-markets/eu-emissions-trading-system-eu-ets/monitoring-reporting-and-verification_en)
- July 2026 reform proposal: [Commission Q&A](https://ec.europa.eu/commission/presscorner/detail/en/qanda_26_1598), [COM(2026) 153 on the MSR](https://eur-lex.europa.eu/legal-content/EN/TXT/?uri=celex%3A52026PC0153)

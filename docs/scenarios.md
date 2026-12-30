# Scenarios

What each preset shows, what goes into the model, and where the simulated price departs from the real one.

- [How to read the results](#how-to-read-the-results)
- [Real episodes](#real-episodes): five periods of the EU carbon market, compared with real prices
- [Experiments](#experiments): "what if" markets, with no real price
- [Forecasts](#forecasts): out-of-sample runs, and why not to trust them
- [Limits of the model](#limits-of-the-model)

## How to read the results

**Fundamental value (FV).** The price justified by future scarcity. Each turn, the model looks for the lowest price which, growing at 5% a year (Hotelling's rule), makes industrials cut emissions enough to never run out of allowances over the next 60 years. If there are always enough allowances, even at €0, the FV is €0.

**The simulated price follows the FV**, through three mechanisms:

- early in the year, an industrial short of allowances does not pay more than the FV;
- an industrial with a surplus keeps it while the price is below the FV (banking);
- the regulator auctions allowances at the lower of the market price and the FV.

**The gap to the real price** splits into two parts:

```
simulated − real = (simulated − FV) + (FV − real)
                    model lag          everything the real market adds to
                                       or removes from pure scarcity
```

The model lag only matters at the start, while the price catches up with the FV. The rest comes from what the model leaves out: gas prices, wars, fund flows, rumours about reforms.

**Control.** Each episode also runs without its cause (no crisis, no MSR…). If the simulated price stays close to the real one while the control drifts away, the cause matters.

**Conventions.** 1 turn = 1 week, 50 turns a year. Episode figures are medians over 30 seeds (5 seeds for the FV). Experiment figures use the seed in the file. A *bubble* is a price more than 30% above the FV for at least 10 turns; a *crash* is a fall of at least 20% within 10 turns.

## Real episodes

| Episode | Agents | Correlation with real price | Mean weekly gap | Control's mean gap |
|---|---|---|---|---|
| 2005-2007 · over-allocation | 24 | 0.94 | €2.5 | €8.3 |
| 2008-2013 · economic crisis | 19 | 0.80 | €4.3 | €46.5 |
| 2017-2019 · MSR reform | 14 | 0.91 | €4.0 | €7.3 |
| 2021-2023 · Fit for 55 | 23 | 0.83 | €10.8 | €23.1 |
| 2024-2026 · current market | 204 | 0.79 | €4.4 | €19.4 |

The scenarios were tuned to resemble these periods. This is a reproduction, not a prediction, which is why the control matters more than the correlation.

### 2005-2007 · over-allocation

`episode-2006-over-allocation.json`. Control: no drop in activity.

**What happened.** The market opened with almost all allowances given away for free. In April 2006 the first verified emissions came out lower than the allowances distributed, and the price halved within days. Phase 1 allowances could not be carried into 2008, so they ended up worthless.

**In the model.** 95% free allocation, a flat cap and the real €40/t penalty. The discovery of the surplus is represented by a 33% drop in activity from turn 65.

| Half-year | Simulated | FV | Real |
|---|---|---|---|
| 2005 H1 | €12.2 | €27.6 | €13.6 |
| 2005 H2 | €22.3 | €27.6 | €22.6 |
| 2006 H1 | €21.6 | €13.8 | €22.4 |
| 2006 H2 | €8.9 | €0.0 | €12.7 |
| 2007 H1 | €2.6 | €0.0 | €1.3 |
| 2007 H2 | €0.8 | €0.0 | €0.1 |

**Where the gap comes from.** In late 2006 the real market did not yet know whether the surplus would last; the model knows immediately. The model also ignores that phase 1 allowances expire: it reaches an FV of 0 because, with 33% less activity, there are enough allowances for good.

### 2008-2013 · economic crisis

`episode-2008-2013-crisis.json`. Control: no crisis.

**What happened.** The price reached €28 in July 2008, then the recession cut production and emissions. It held at €13-16 until mid-2011, supported by bets on a tighter phase 3, then slid to €4-7 as the surplus reached about 2 billion allowances.

**In the model.** 90% free allocation, a cap falling 0.25% a year, and a 17% drop in activity from turn 34 to the end.

| Half-year | Simulated | FV | Real |
|---|---|---|---|
| 2008 H1 | €25.0 | €55.7 | €23.5 |
| 2008 H2 | €31.5 | €17.8 | €21.4 |
| 2009 H1 | €16.0 | €0.0 | €12.7 |
| 2009 H2 | €9.8 | €0.0 | €14.0 |
| 2010 H1 | €8.2 | €0.0 | €14.0 |
| 2010 H2 | €7.7 | €0.0 | €14.8 |
| 2011 H1 | €6.7 | €0.0 | €15.8 |
| 2011 H2 | €6.6 | €0.0 | €10.9 |
| 2012 H1 | €5.8 | €0.0 | €7.2 |
| 2012 H2 | €5.4 | €0.0 | €7.4 |
| 2013 H1 | €4.7 | €0.0 | €4.3 |
| 2013 H2 | €4.5 | €0.0 | €4.6 |

**Where the gap comes from.** In late 2008 the simulated price was still climbing towards the old FV when the crisis hit, so it turns too late. From mid-2009 to the end of 2011 it is €4 to €9 too low: in the model the crisis never ends, so nothing supports the price. Without the crisis, the control climbs from €25 to €74.

### 2017-2019 · MSR reform

`episode-2018-msr.json`. Control: no MSR.

**What happened.** The market carried a huge surplus and the price sat at €5. In November 2017 the EU agreed that the Market Stability Reserve would absorb 24% of allowances in circulation each year from 2019. The price went from €7 to €25.

**In the model.** The MSR is active from the first turn and withdraws 20% of the allowances above a threshold.

| Half-year | Simulated | FV | Real |
|---|---|---|---|
| 2017 H1 | €7.0 | €23.1 | €4.9 |
| 2017 H2 | €11.5 | €23.1 | €6.6 |
| 2018 H1 | €20.8 | €24.3 | €11.9 |
| 2018 H2 | €24.0 | €24.3 | €19.4 |
| 2019 H1 | €25.3 | €25.5 | €23.6 |
| 2019 H2 | €25.4 | €25.5 | €25.8 |

**Where the gap comes from.** The simulated price rises too early. The agents know about the reform from January 2017; the real market learned of it in November and only came to believe it during 2018. Without the MSR, the FV and the price stay around €10.

### 2021-2023 · Fit for 55

`episode-2021-2023-rally.json`. Control: the previous 2.2% yearly cut.

**What happened.** The EU raised its 2030 target from −40% to −55% net emissions, with a cap falling 4.3% then 4.4% a year instead of 2.2%. The price went from €33 to €60-90 in 2021 and approached €100 in early 2022 and early 2023, with a sharp fall in March 2022 when Ukraine was invaded.

**In the model.** The cap falls by 5.93% of its starting level each year, a simple stand-in for the faster cut and the one-off reductions.

| Half-year | Simulated | FV | Real |
|---|---|---|---|
| 2021 H1 | €46.9 | €64.5 | €43.1 |
| 2021 H2 | €64.3 | €64.5 | €62.6 |
| 2022 H1 | €68.2 | €68.8 | €82.3 |
| 2022 H2 | €67.3 | €67.7 | €78.3 |
| 2023 H1 | €70.3 | €72.1 | €87.2 |
| 2023 H2 | €70.5 | €71.1 | €79.5 |

**Where the gap comes from.** The tighter cap is enough to explain 2021. In 2022-2023 the real price is €9 to €17 higher, consistent with factors the model does not have: the gas crisis (which pushed power plants back to coal) and investment funds buying allowances.

### 2024-2026 · current market

`episode-2024-2026-current-market.json`, the dashboard's starting scenario. Control: a cap twice as large. Every input is sourced in [real-values.md](real-values.md).

**What happened.** The price fell from €63.5 to €51 in February 2024, recovered to €65-75 with a dip in April 2025 (US tariffs), then passed €80, peaking at €89 in autumn 2026.

**In the model.** The real 2024 supply at a scale of 1 allowance = 0.1 Mt of CO₂: a 1,386 Mt cap, 1,112 Mt in circulation and the real MSR parameters. 52 industrials in 7 sectors, 85 trend followers, 47 market makers and 20 random traders.

| Half-year | Simulated | FV | Real |
|---|---|---|---|
| 2024 H1 | €65.7 | €69.3 | €63.5 |
| 2024 H2 | €68.8 | €69.2 | €66.0 |
| 2025 H1 | €71.4 | €72.4 | €70.7 |
| 2025 H2 | €74.7 | €72.4 | €77.2 |
| 2026 H1 | €74.6 | €76.1 | €75.2 |
| 2026 H2 | €79.2 | €76.1 | €84.3 |

**Where the gap comes from.** Scarcity explains the level of the price, not its swings: the real price moves several percent a week, the simulated one about 0.3%. With a doubled cap, the price stays around €51-57.

## Experiments

These markets never existed, so no real price is drawn. Apart from the demo, each starts from the 2024-2026 market and is compared with it, using the same seed (42).

| Scenario | Final price | Max drawdown | Volume | Bubbles | Crashes | Industrials compliant |
|---|---|---|---|---|---|---|
| 2024-2026 market (baseline) | €78.5 | 7% | 30,265 | 0 | 0 | 67% |
| No regulation | €44.1 | 31% | 22,989 | 0 | 0 | 100% |
| Geometric cap | €69.7 | 5% | 30,673 | 0 | 0 | 100% |
| Speculative bubble | €101.7 | 67% | 37,663 | 1 | 1 | 50% |
| Strong regulation | €71.6 | 42% | 36,347 | 0 | 2 | 100% |
| Overly strict circuit breaker | €70.0 | 0% | 10,915 | 0 | 0 | 60% |

### No regulation

`no-regulation.json`: the cap no longer falls, and there is no MSR or market rule.

The FV is €0 throughout, because there will always be enough allowances. The price slides from €63.5 to €44.1 as industrials sell their surplus. **The planned decline of the cap is what gives an allowance its value.**

### Geometric cap

`geometric-cap.json`: the cap falls by 4.88% of *what is left* each year, instead of 4.88% of the *starting cap*.

| Year | Linear cap | Geometric cap |
|---|---|---|
| 2024 | 13,860 | 13,860 |
| 2026 | 12,507 | 12,540 |
| 2033 | 7,773 | 8,835 |
| 2044 | 333 | 5,096 |

Over the three simulated years the two caps are almost identical, yet the yearly average price is €4.4 to €7.3 lower from 2024 on. **Today's price depends on the cap 15 to 20 years from now.**

### Speculative bubble

`speculative-bubble.json`: 250 trend followers instead of 85, with larger orders and twice the cash; 10 market makers instead of 47.

1. **Turns 1-40.** Rising prices attract buyers, who push prices up. The price climbs from €64 to €118, the penalty, which no trader bids above. The FV stays at €69.
2. **Turns 27-50.** Bubble: 24 turns more than 30% above the FV, up to +71%.
3. **Turn 51.** The new year's auctions sell at the FV. The price drops, trend followers turn sellers, and the market loses 46% in 9 turns.
4. **Afterwards.** The price bottoms at €38, well below the FV, and a new rise begins.

**When trend followers dominate, the price loses its link to the fundamental value.**

### Strong regulation

`strong-regulation.json`: the same speculative market, plus a 5% circuit breaker (2-turn halt), a €55-95 price corridor, a 100-allowance position limit, 0.5% fees and the MSR.

The bubble disappears, every industrial ends compliant, and volume drops by only 3.5%. Crashes do not disappear: there are two smaller ones (−30% and −25%) as the price bounces between the corridor's limits.

### Overly strict circuit breaker

`overly-strict-circuit-breaker.json`: trading halts for 3 turns whenever the price moves more than 0.25% in one turn.

The market is closed for 96 turns out of 150 and volume falls by almost two thirds. The price looks stable only because it is frozen, and fewer industrials manage to comply. **A rule can stabilise the price by killing the market**, so volume and halted turns must be read alongside volatility.

### Demo · crisis then reform

`crisis-and-reform.json`: a small fictional market of 21 agents over 5 years, made to show the mechanisms. Activity drops 35% from turn 101 to 140; an MSR and a 10% circuit breaker are active from the start.

The price rises from €25 towards an FV of about €48, crashes by 39% at turn 105 when the crisis cuts demand, then recovers to €49.6.

## Forecasts

`scenario/forecasts/` holds four scenarios built from the 2025 market and the EU rules planned for the following years. They are not listed as presets; load one with:

```sh
go run . -dashboard-scenario scenario/forecasts/forecast-2026-test.json
```

| File | Purpose |
|---|---|
| `forecast-2026-test.json` | Back-test: "forecast" 2026 from early January, then compare with real prices |
| `forecast-2027.json` | 2027 under current rules |
| `forecast-2027-2030.json` | The same rules over four years |
| `forecast-2027-2030-reform.json` | With the MSR reform proposed in July 2026 (12% withdrawal rate) |

**The back-test shows how far to trust them** (median of 30 seeds):

| 2026 | Model | Real |
|---|---|---|
| Yearly average | €78.5 | €79.5 |
| Final price | €69.1 | €81.8 (10 December) |

The average is close, but the path is not: from €86.3 in early January, the simulated price falls much further than the real one. Seeds barely change the result (€69.1-69.3), so the spread between seeds says nothing about the true uncertainty. These are scenarios, not price predictions.

## Limits of the model

- **Only allowance scarcity is modelled.** Gas prices, macro shocks and fund flows are not.
- **Agents know the future rules from the first turn**, so the price reacts to reforms earlier than the real market did.
- **A reform cannot be switched on during a run.**
- **Volatility is far too low** in the calibrated market, and no bubble appears without an unrealistic number of speculators.
- **Industrial wealth excludes product sales**, so industrials always appear to lose money.

# Glossary, indicators and rules

## Carbon market

| Term | Definition |
|---|---|
| **EU ETS** | EU Emissions Trading System, the EU carbon market, created in 2005. |
| **EUA** | European Union Allowance: the right to emit 1 tonne of CO₂. |
| **Cap** | Number of allowances created each year. It falls over time. |
| **Free allocation** | Allowances given to industrials exposed to international competition. |
| **Primary market** | Where allowances are first issued, for free or by auction. |
| **Secondary market** | Where allowances are traded between participants. This is the market we simulate. |
| **Surrender** | Each year, an industrial hands back as many allowances as it emitted. |
| **Compliance** | Having surrendered every allowance due. Otherwise a penalty applies. |
| **Allowance debt** | Allowances missing at the surrender, still due the following year on top of the penalty. |
| **Over-allocation** | More allowances issued than emissions require. Pushes the price down. |
| **TNAC** | Total number of allowances in circulation, the official figure that drives the MSR. |
| **MSR** | Market Stability Reserve: withdraws allowances when too many circulate, releases some when there are too few. |
| **Benchmark** | Reference emission intensity of a sector (tCO₂ per tonne produced), used to compute free allocation. |
| **Emission intensity** | Tonnes of CO₂ emitted per tonne produced. |
| **Abatement cost** | Cost of avoiding one tonne of CO₂. |
| **Fundamental value (FV)** | Theoretical fair price: the value of future scarcity discounted at 5% a year (Hotelling's rule). See R34. |

## Trading

| Term | Definition |
|---|---|
| **Order** | Request to buy or sell a quantity at a limit price. |
| **Order book** | Pending buy and sell orders, sorted by price. |
| **Bid / ask** | Highest buy price / lowest sell price. |
| **Spread** | Ask minus bid. |
| **Matching** | Pairing buyers and sellers whose prices are compatible. |
| **Liquidity** | How easily one can trade without moving the price. |
| **Circuit breaker** | Halts trading when the price moves too fast. |
| **Price corridor** | A price floor and a price ceiling used together. |
| **Position limit** | Maximum number of allowances a non-industrial may hold. |

## Agents

| Agent | Behaviour |
|---|---|
| **Industrial** | Emits CO₂ and must surrender allowances. Buys, sells, banks or invests to cut emissions. |
| **Trend follower** | Buys when the price is above its moving average, sells when below. |
| **Market maker** | Quotes a bid and an ask every turn, and shifts both to keep its inventory near a target. |
| **Random trader** | Noise trader: buys, sells or waits at random. |
| **Regulator** | Sets the cap, issues allowances and applies the rules. Does not speculate. |

## Simulation

| Term | Definition |
|---|---|
| **Turn** | Time step of the simulation: 1 turn = 1 trading week, 50 turns a year. |
| **Orchestrator** | Runs the turn loop and collects the agents' decisions. |
| **Seed** | Number that fixes all randomness: same seed and parameters, same simulation. |
| **Control** | The same scenario without the cause under test. |

## Indicators

P(t) is the price at turn t, FV(t) the fundamental value.

| Indicator | Definition |
|---|---|
| Gap to FV | (P(t) − FV(t)) / FV(t) |
| Return | (P(t) − P(t−1)) / P(t−1) |
| Volatility | Standard deviation of returns over 20 turns |
| Volume | Allowances traded during the turn |
| Average spread | Mean of (ask − bid) over the turns where both sides of the book exist |
| Bubble | Gap to FV above 30% for at least 10 turns. Turns with FV ≤ 0 do not count |
| Crash | Fall of at least 20% within 10 turns |
| Max drawdown | Largest peak-to-trough fall |
| Compliance rate | Share of industrials with no allowance missing at the surrender |
| Wealth by type | Cash + allowances × price, summed per agent type |
| Interventions | Halts + MSR actions + rejected orders |
| Mean gap to real price | Mean of \|simulated − real\|, week by week |
| Correlation | Pearson correlation of the two price series (from 20 turns on) |

Bubble and crash thresholds are defined once, in the `indicators` package, and used everywhere.

## Business rules

Code comments refer to these rules by number.

**Time**

- **R1** A year has `turnsPerYear` turns (50 by default).
- **R2** A run lasts `nbYears × turnsPerYear` turns.
- **R3** All randomness comes from one generator created from the seed.

**Supply**

- **R4** An allowance covers 1 tonne, is indivisible and never expires (banking).
- **R5** The yearly cap follows a `stable`, `linear` or `geometric` trajectory. Linear is the real EU rule.
- **R6** The cap is split between free allocation and auctions.
- **R7** Each industrial belongs to a sector with a benchmark.
- **R8** Free allowances = production × benchmark, scaled down for everyone if demand exceeds the free envelope.
- **R9** Free allowances left over go to the MSR reserve.
- **R10** Auction volume is either computed (cap − free share − MSR withdrawal + MSR release) or read from real data.
- **R11** It is sold in equal lots every `auctionInterval` turns.
- **R12** The regulator offers each lot in the order book, at the lower of the current price and the previous FV. Unsold lots are offered again later in the year.
- **R13** An auction due during a halt is postponed to the reopening.

**Industrial obligations**

- **R14** Emissions per turn = production × activity × intensity / turns per year.
- **R15** Activity is 1, or `1 − shockMagnitude` during a shock.
- **R16** At year end each industrial surrenders its emissions plus its debt. Each missing allowance costs the penalty and stays due the next year.

**Market**

- **R17** Orders are limit orders, valid for one turn.
- **R18** An order is rejected if it is invalid, unfunded, breaks a market rule or arrives during a halt.
- **R19** An accepted order reserves the cash or the allowances it needs.
- **R20** All agents decide on the same market snapshot. Orders are submitted in random order, then matched by price and time priority. Every trade of the turn settles at one clearing price: the last buyer's price if demand is left, the last seller's if supply is left, otherwise the midpoint.
- **R21** The turn's price is the clearing price, or the previous price if nothing traded.

**Agent decisions**

- **R22** An industrial's need = expected yearly emissions + debt − allowances held.
- **R23** If short, it buys a growing share of its need. Its limit price rises from the FV at the start of the year to the penalty at the surrender.
- **R24** If long, it keeps its surplus and buys ahead while the price is below the FV; otherwise it sells part of it.
- **R25** It invests in abatement when the price exceeds its cost. The effect is delayed and each investment costs more than the last.
- **R26** Random trader: random side, price and quantity.
- **R27** Trend follower: trades on the side of the price relative to its moving average.
- **R28** Market maker: quotes both sides. The spread widens with volatility and the quotes shift with inventory.

No trader bids above the penalty or trades during a halt.

**Regulation**

- **R29** MSR: at the start of each year, withdraws a share of the allowances above the upper threshold, or releases a fixed amount below the lower one.
- **R30** Transaction fees, paid by both sides to the regulator.
- **R31** Circuit breaker: a price move above the threshold halts trading for a set number of turns.
- **R32** Price corridor: orders outside the floor and ceiling are rejected.
- **R33** Position limit for non-industrials.

**Measurement**

- **R34** FV = the lowest starting price, growing 5% a year up to the penalty, for which the bank of allowances never runs out over 60 years, given the abatement industrials would actually make at that price.
- **R35** Each turn records the price, trades, FV, indicators and the residual order book. The real price is only compared for `episode-*` and `forecast-*` scenarios.

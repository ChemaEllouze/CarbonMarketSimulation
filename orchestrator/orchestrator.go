// Package orchestrator runs the simulation turn by turn (D4).
package orchestrator

import (
	"fmt"
	"math"
	"math/rand"

	"carbonmarket/agents"
	"carbonmarket/indicators"
	"carbonmarket/market"
	"carbonmarket/output"
	"carbonmarket/regulator"
	"carbonmarket/scenario"
)

// RegulatorActions is what the orchestrator asks the regulator during a turn.
type RegulatorActions interface {
	StartYear(year int, m *market.Market, e []agents.Emitter)
	RunAuction(m *market.Market)
	SetFundamentalValue(value float64)
	PostponeAuction()
	HasPostponedAuction() bool
	ProcessSurrender(m *market.Market, e []agents.Emitter)
	AuthorizeOrder(o market.Order, m *market.Market) bool
	ApplyEndOfTurnRules(m *market.Market)
	GetInterventions() int
	GetMSRReserve() int
	ComputeCap(year int) int
}

// Orchestrator owns the turn loop.
type Orchestrator struct {
	agents              []agents.Agent
	emitters            []agents.Emitter
	market              *market.Market
	regulator           RegulatorActions
	calendar            Calendar
	observers           []output.Observer
	rng                 *rand.Rand
	shock               scenario.ShockParams
	turn                int
	penaltyPerTon       float64
	rejectedOrders      int
	totalRejectedOrders int
	capByYear           []int
	suppliesAhead       []int
	lastFundamental     float64
	msr                 scenario.MSRParams
	complianceRate      float64
	hasComplianceRate   bool
}

// NewOrchestrator creates the market, agents, regulator, and deterministic RNG.
func NewOrchestrator(s scenario.Scenario) *Orchestrator {
	rng := rand.New(rand.NewSource(s.Seed))
	m := market.NewMarket(s.InitialPrice)
	m.SetFeeRate(s.TestedRules.FeeRate)

	o := &Orchestrator{
		market:        m,
		rng:           rng,
		calendar:      Calendar{TurnsPerYear: s.TurnsPerYear, NbYears: s.NbYears, AuctionInterval: s.Auctions.Interval},
		shock:         s.Shock,
		penaltyPerTon: s.PenaltyPerTon,
	}
	openWallet := func(id string, cash float64, allowances int) {
		if err := m.OpenWallet(id, market.Wallet{Cash: cash, Allowances: allowances}); err != nil {
			panic(fmt.Errorf("open wallet for %q: %w", id, err))
		}
	}

	var industrialIDs []string
	industrialNumber := 0
	for _, params := range s.Industrials {
		for i := 0; i < params.Count; i++ {
			industrialNumber++
			id := agents.NewAgentId(agents.TypeIndustrial, industrialNumber)
			industrial := agents.NewIndustrial(
				id, rng, params.Sector, params.Production, params.Benchmark,
				params.Intensity, params.AbatementCost, params.ReductionPerInvestment,
				params.InvestmentDelay, params.MinBuyShare, params.MaxBuyShare,
				params.MinUrgency, params.MaxUrgency, params.SellShare, s.PenaltyPerTon,
			)
			industrial.SetCostCurve(params.CostGrowth, params.MinIntensity)
			o.agents = append(o.agents, industrial)
			o.emitters = append(o.emitters, industrial)
			industrialIDs = append(industrialIDs, id)
			openWallet(id, params.InitialCash, params.InitialAllowances)
		}
	}

	for i := 1; i <= s.NbMarketMakers; i++ {
		id := agents.NewAgentId(agents.TypeMarketMaker, i)
		maker := agents.NewMarketMaker(
			id, rng, s.MarketMaker.BaseSpread, s.MarketMaker.TargetStock, s.MarketMaker.Quantity,
		)
		maker.SetPriceCeiling(s.PenaltyPerTon)
		o.agents = append(o.agents, maker)
		openWallet(id, s.MarketMaker.InitialCash, s.MarketMaker.InitialAllowances)
	}
	for i := 1; i <= s.NbTrendFollowers; i++ {
		id := agents.NewAgentId(agents.TypeTrendFollower, i)
		follower := agents.NewTrendFollower(
			id, rng, s.TrendFollower.Window, s.TrendFollower.PriceOffset, s.TrendFollower.Quantity,
		)
		follower.SetPriceCeiling(s.PenaltyPerTon)
		o.agents = append(o.agents, follower)
		openWallet(id, s.TrendFollower.InitialCash, s.TrendFollower.InitialAllowances)
	}
	for i := 1; i <= s.NbRandomTraders; i++ {
		id := agents.NewAgentId(agents.TypeRandomTrader, i)
		trader := agents.NewRandomTrader(
			id, rng, s.RandomTrader.MaxPriceDeviation, s.RandomTrader.MaxQuantity,
		)
		trader.SetPriceCeiling(s.PenaltyPerTon)
		o.agents = append(o.agents, trader)
		openWallet(id, s.RandomTrader.InitialCash, s.RandomTrader.InitialAllowances)
	}

	o.regulator = regulator.NewRegulator(s, industrialIDs)
	o.capByYear = make([]int, s.NbYears)
	for year := 1; year <= s.NbYears; year++ {
		o.capByYear[year-1] = o.regulator.ComputeCap(year)
	}
	demand := 0.0
	for _, emitter := range o.emitters {
		demand += emitter.GetBenchmark() * emitter.GetProduction()
	}
	o.msr = s.MSR
	o.suppliesAhead = make([]int, s.NbYears+indicators.FundamentalHorizonYears)
	for year := 1; year <= len(o.suppliesAhead); year++ {
		cap := o.regulator.ComputeCap(year)
		envelope := math.Floor(float64(cap) * s.Cap.FreeAllocationShare)
		o.suppliesAhead[year-1] = cap - int(envelope) + int(math.Min(envelope, math.Floor(demand)))
	}
	return o
}

// measureCompliance returns the share of industrials without debt after the surrender.
func (o *Orchestrator) measureCompliance() {
	if len(o.emitters) == 0 {
		return
	}
	compliant := 0
	for _, emitter := range o.emitters {
		if emitter.GetDebt() == 0 {
			compliant++
		}
	}
	o.complianceRate = float64(compliant) / float64(len(o.emitters))
	o.hasComplianceRate = true
}

// AddObserver registers a recipient for turn reports and the end notification.
func (o *Orchestrator) AddObserver(observer output.Observer) {
	if observer == nil {
		panic("observer must not be nil")
	}
	o.observers = append(o.observers, observer)
}

// Run advances the simulation synchronously through every calendar turn.
func (o *Orchestrator) Run() {
	for turn := 1; turn <= o.calendar.GetTotalTurns(); turn++ {
		o.turn = turn
		o.rejectedOrders = 0
		year := o.calendar.GetYear(turn)

		if o.calendar.IsFirstTurnOfYear(turn) {
			for _, emitter := range o.emitters {
				emitter.StartNewYear()
			}
			o.regulator.StartYear(year, o.market, o.emitters)
		}

		activity := 1.0
		if o.shock.Magnitude > 0 && turn >= o.shock.Start && turn <= o.shock.End {
			activity -= o.shock.Magnitude
		}
		for _, emitter := range o.emitters {
			emitter.ProduceTurn(turn, activity, o.calendar.TurnsPerYear)
		}

		if o.calendar.IsAuctionTurn(turn) || o.regulator.HasPostponedAuction() {
			if o.market.IsSuspended() {
				o.regulator.PostponeAuction()
			} else {
				o.regulator.SetFundamentalValue(o.lastFundamental)
				o.regulator.RunAuction(o.market)
			}
		}

		decisions := make([]agents.Decision, len(o.agents))
		for i, agent := range o.agents {
			view := o.market.CreateView(
				agent.GetId(), turn, year, o.calendar.TurnsPerYear,
				o.calendar.GetTurnsUntilSurrender(turn),
			)
			view.FundamentalValue = o.lastFundamental
			agent.Perceive(view)
			agent.Deliberate()
			decisions[i] = agent.Act()
		}

		order := make([]int, len(o.agents))
		for i := range order {
			order[i] = i
		}
		o.rng.Shuffle(len(order), func(i, j int) {
			order[i], order[j] = order[j], order[i]
		})
		for _, i := range order {
			agent := o.agents[i]
			decision := decisions[i]
			if decision.InvestmentCost > 0 {
				if err := o.market.DebitCash(agent.GetId(), decision.InvestmentCost); err != nil {
					panic(fmt.Errorf("debit investment for %q: %w", agent.GetId(), err))
				}
			}
			for _, order := range decision.Orders {
				if !o.regulator.AuthorizeOrder(order, o.market) || o.market.SubmitOrder(order) != nil {
					o.rejectedOrders++
					o.totalRejectedOrders++
				}
			}
		}

		quote, trades := o.market.CloseTurn(turn)
		o.regulator.ApplyEndOfTurnRules(o.market)
		fundamental := o.fundamentalValue()
		o.lastFundamental = fundamental
		if o.calendar.IsLastTurnOfYear(turn) {
			o.regulator.ProcessSurrender(o.market, o.emitters)
			o.measureCompliance()
		}
		report := o.buildReport(quote, trades, fundamental)
		for _, observer := range o.observers {
			observer.OnTurn(report)
		}
	}
	for _, observer := range o.observers {
		observer.OnEnd()
	}
}

// fundamentalValue computes the fundamental value of the turn (R34).
func (o *Orchestrator) fundamentalValue() float64 {
	year := o.calendar.GetYear(o.turn)
	return indicators.FundamentalValue(
		o.emitters, o.market.GetCirculatingAllowances(),
		o.market.GetWallet(market.RegulatorId).Allowances,
		o.suppliesAhead[year:year+indicators.FundamentalHorizonYears], o.msrForecast(), o.penaltyPerTon,
		o.calendar.GetTurnsUntilSurrender(o.turn), o.calendar.TurnsPerYear,
	)
}

// msrForecast returns the MSR parameters and stock used by the fundamental value.
func (o *Orchestrator) msrForecast() indicators.MSRForecast {
	return indicators.MSRForecast{
		Upper: o.msr.UpperThreshold, Lower: o.msr.LowerThreshold,
		Rate: o.msr.WithdrawalRate, Reinjection: o.msr.ReinjectionAmount,
		Reserve: o.regulator.GetMSRReserve(),
	}
}

// buildReport assembles the report of a turn.
func (o *Orchestrator) buildReport(quote market.Quote, trades []market.Trade, fundamental float64) output.TurnReport {
	bids, asks := o.market.GetLastBook()
	quotes := o.market.GetQuotes()
	prices := make([]float64, len(quotes))
	for i, pastQuote := range quotes {
		prices[i] = pastQuote.Price
	}
	indicatorValues := map[string]float64{
		output.IndicatorReturn:              indicators.Return(prices),
		output.IndicatorVolatility:          indicators.Volatility(prices, output.VolatilityWindow),
		output.IndicatorMaxDrawdown:         indicators.MaxDrawdown(prices),
		output.IndicatorDeviationFromFV:     indicators.DeviationFromFundamental(quote.Price, fundamental),
		output.IndicatorMSRReserve:          float64(o.regulator.GetMSRReserve()),
		output.IndicatorInterventions:       float64(o.regulator.GetInterventions() + o.totalRejectedOrders),
		output.IndicatorRejectedOrders:      float64(o.rejectedOrders),
		output.IndicatorYearCap:             float64(o.regulator.ComputeCap(o.calendar.GetYear(o.turn))),
		output.IndicatorTurnsUntilSurrender: float64(o.calendar.GetTurnsUntilSurrender(o.turn)),
	}
	if o.hasComplianceRate {
		indicatorValues[output.IndicatorCompliance] = o.complianceRate
	}
	var yearEmissions float64
	for _, emitter := range o.emitters {
		yearEmissions += float64(emitter.GetYearEmissions())
	}
	indicatorValues[output.IndicatorYearEmissions] = yearEmissions
	if len(bids) > 0 && len(asks) > 0 {
		indicatorValues[output.IndicatorSpread] = asks[0].Price - bids[0].Price
	}
	agentReports := make([]output.AgentReport, 0, len(o.agents))
	for _, agent := range o.agents {
		wallet := o.market.GetWallet(agent.GetId())
		agentType := agents.TypeOf(agent.GetId())
		wealth := wallet.Wealth(quote.Price)
		indicatorValues[output.IndicatorWealthPrefix+agentType] += wealth

		sector := ""
		if industrial, ok := agent.(*agents.Industrial); ok {
			sector = industrial.GetSector()
		}
		agentReports = append(agentReports, output.AgentReport{
			Id:         agent.GetId(),
			Type:       agentType,
			Sector:     sector,
			Cash:       wallet.Cash,
			Allowances: wallet.Allowances,
			Wealth:     wealth,
		})
	}
	indicatorValues[output.IndicatorWealthPrefix+market.RegulatorId] =
		o.market.GetWallet(market.RegulatorId).Wealth(quote.Price)

	return output.TurnReport{
		Turn:                  o.turn,
		Year:                  o.calendar.GetYear(o.turn),
		Quote:                 quote,
		Trades:                trades,
		LastBids:              bids,
		LastAsks:              asks,
		FundamentalValue:      fundamental,
		IsSuspended:           o.market.IsSuspended(),
		CirculatingAllowances: o.market.GetCirculatingAllowances(),
		Indicators:            indicatorValues,
		Agents:                agentReports,
		CapByYear:             o.capByYear,
	}
}

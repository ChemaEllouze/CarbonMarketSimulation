package regulator

import (
	"fmt"
	"math"

	"carbonmarket/agents"
	"carbonmarket/market"
	"carbonmarket/scenario"
)

var _ interface {
	StartYear(int, *market.Market, []agents.Emitter)
	RunAuction(*market.Market)
	SetFundamentalValue(float64)
	PostponeAuction()
	HasPostponedAuction() bool
	ProcessSurrender(*market.Market, []agents.Emitter)
	AuthorizeOrder(market.Order, *market.Market) bool
	ApplyEndOfTurnRules(*market.Market)
	GetInterventions() int
	GetMSRReserve() int
} = (*Regulator)(nil)

// NewRegulator creates a regulator configured by the validated scenario.
func NewRegulator(s scenario.Scenario, industrialIds []string) *Regulator {
	auctionsPerYear := (s.TurnsPerYear + s.Auctions.Interval - 1) / s.Auctions.Interval
	volumes := make(map[int]int, len(s.Auctions.RealVolumes))
	for year, volume := range s.Auctions.RealVolumes {
		volumes[year] = volume
	}
	return &Regulator{
		capTrajectory:       CapTrajectory(s.Cap.Trajectory),
		initialCap:          s.Cap.InitialCap,
		reductionRate:       s.Cap.ReductionRate,
		freeAllocationShare: s.Cap.FreeAllocationShare,
		auctionMode:         s.Auctions.Mode,
		realAuctionVolumes:  volumes,
		auctionsPerYear:     auctionsPerYear,
		msr:                 NewMarketStabilityReserve(s.MSR),
		penaltyPerTon:       s.PenaltyPerTon,
		rules:               NewRules(s.TestedRules, industrialIds),
	}
}

// StartYear applies the annual MSR adjustment, free allocation, and auction supply.
func (r *Regulator) StartYear(year int, m *market.Market, emitters []agents.Emitter) {
	cap := r.ComputeCap(year)
	withholding, reinjection := r.msr.Adjust(m.GetCirculatingAllowances())
	if withholding > 0 || reinjection > 0 {
		r.interventions++
	}

	switch r.auctionMode {
	case scenario.AuctionModeRealData:
		r.yearlyAuctionVolume = r.realAuctionVolumes[year]
	case scenario.AuctionModeComputed:
		volume := float64(cap)*(1-r.freeAllocationShare) - float64(withholding) + float64(reinjection)
		if volume <= 0 {
			r.yearlyAuctionVolume = 0
		} else {
			maxInt := int(^uint(0) >> 1)
			if volume >= float64(maxInt) {
				r.yearlyAuctionVolume = maxInt
			} else {
				r.yearlyAuctionVolume = int(math.Floor(volume))
			}
		}
	default:
		panic(fmt.Sprintf("unknown auction mode %q", r.auctionMode))
	}

	r.AllocateFreeAllowances(cap, m, emitters)
	if err := m.CreditAllowances(market.RegulatorId, r.yearlyAuctionVolume); err != nil {
		panic(fmt.Errorf("credit annual auction supply: %w", err))
	}
	r.auctionsLeft = r.auctionsPerYear
}

// AllocateFreeAllowances distributes the free-allocation envelope among emitters.
func (r *Regulator) AllocateFreeAllowances(cap int, m *market.Market, emitters []agents.Emitter) {
	allocations := calculateFreeAllowancesAndDepositRemainder(cap, r.freeAllocationShare, emitters, r.msr)
	for i, emitter := range emitters {
		if err := m.CreditAllowances(emitter.GetId(), allocations[i]); err != nil {
			panic(fmt.Errorf("credit free allowances to %q: %w", emitter.GetId(), err))
		}
	}
}

// SetFundamentalValue gives the regulator the last fundamental value, used as the auction price when lower than the market price.
func (r *Regulator) SetFundamentalValue(value float64) {
	r.fundamentalValue = value
}

// auctionPrice is the market price, or the fundamental value when it is lower: an auction sells to the bids it receives (R12).
func (r *Regulator) auctionPrice(m *market.Market) float64 {
	price := m.GetCurrentPrice()
	if r.fundamentalValue > 0 && r.fundamentalValue < price {
		return r.fundamentalValue
	}
	return price
}

// RunAuction submits the next scheduled regulator sell order.
func (r *Regulator) RunAuction(m *market.Market) {
	if m.IsSuspended() {
		r.PostponeAuction()
		return
	}
	if r.auctionsLeft <= 0 {
		panic("no auctions remain this year")
	}

	stock := m.GetWallet(market.RegulatorId).Allowances
	quantity := auctionLot(stock, r.auctionsLeft)
	if quantity > 0 {
		order := market.Order{
			AgentId:  market.RegulatorId,
			Side:     market.Sell,
			Price:    r.auctionPrice(m),
			Quantity: quantity,
		}
		if err := m.SubmitOrder(order); err != nil {
			panic(fmt.Errorf("submit auction order: %w", err))
		}
	}
	r.auctionsLeft--
	r.postponedAuction = false
}

// ProcessSurrender removes yearly emissions and carried debt from each emitter.
func (r *Regulator) ProcessSurrender(m *market.Market, emitters []agents.Emitter) {
	for _, emitter := range emitters {
		due := emitter.GetYearEmissions() + emitter.GetDebt()
		missing, err := m.WithdrawAllowances(emitter.GetId(), due)
		if err != nil {
			panic(fmt.Errorf("withdraw allowances from %q: %w", emitter.GetId(), err))
		}
		if missing > 0 {
			if err := m.DebitCash(emitter.GetId(), r.penaltyPerTon*float64(missing)); err != nil {
				panic(fmt.Errorf("debit penalty from %q: %w", emitter.GetId(), err))
			}
		}
		emitter.SetDebt(missing)
	}
}

// AuthorizeOrder returns false when any enabled market rule rejects an order.
func (r *Regulator) AuthorizeOrder(order market.Order, m *market.Market) bool {
	for _, rule := range r.rules {
		if !rule.AuthorizeOrder(order, m) {
			return false
		}
	}
	return true
}

// ApplyEndOfTurnRules applies enabled rules and counts reported interventions.
func (r *Regulator) ApplyEndOfTurnRules(m *market.Market) {
	for _, rule := range r.rules {
		if rule.ApplyEndOfTurn(m) {
			r.interventions++
		}
	}
}

// GetInterventions returns the cumulative number of MSR and rule interventions.
func (r *Regulator) GetInterventions() int {
	return r.interventions
}

// GetMSRReserve returns the current MSR stock.
func (r *Regulator) GetMSRReserve() int {
	return r.msr.GetReserve()
}

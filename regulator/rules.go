package regulator

import (
	"carbonmarket/market"
	"carbonmarket/scenario"
)

// MarketRule authorizes orders and applies end-of-turn market rules.
type MarketRule interface {
	GetName() string
	AuthorizeOrder(o market.Order, m *market.Market) bool
	ApplyEndOfTurn(m *market.Market) bool
}

// CircuitBreaker suspends trading after a large relative price move.
type CircuitBreaker struct {
	threshold          float64
	suspensionDuration int
	remainingTurns     int
}

// NewCircuitBreaker creates a circuit breaker (R31).
func NewCircuitBreaker(threshold float64, suspensionDuration int) *CircuitBreaker {
	return &CircuitBreaker{
		threshold:          threshold,
		suspensionDuration: suspensionDuration,
	}
}

// GetName returns the rule name.
func (r *CircuitBreaker) GetName() string {
	return "CircuitBreaker"
}

// AuthorizeOrder rejects every order while trading is suspended.
func (r *CircuitBreaker) AuthorizeOrder(o market.Order, m *market.Market) bool {
	return !m.IsSuspended()
}

// ApplyEndOfTurn suspends or reopens trading and reports an intervention.
func (r *CircuitBreaker) ApplyEndOfTurn(m *market.Market) bool {
	if m.IsSuspended() {
		r.remainingTurns--
		if r.remainingTurns <= 0 {
			r.remainingTurns = 0
			m.SetSuspended(false)
		}
		return false
	}

	quotes := m.GetQuotes()
	if len(quotes) < 2 {
		return false
	}

	previous := quotes[len(quotes)-2].Price
	current := quotes[len(quotes)-1].Price
	if previous == 0 {
		return false
	}
	if abs((current-previous)/previous) <= r.threshold {
		return false
	}

	r.remainingTurns = r.suspensionDuration
	m.SetSuspended(true)
	return true
}

// PriceCorridor restricts orders to a configured price interval.
type PriceCorridor struct {
	priceFloor   float64
	priceCeiling float64
}

// NewPriceCorridor creates a price corridor (R32).
func NewPriceCorridor(floor float64, ceiling float64) *PriceCorridor {
	return &PriceCorridor{
		priceFloor:   floor,
		priceCeiling: ceiling,
	}
}

// GetName returns the rule name.
func (r *PriceCorridor) GetName() string {
	return "PriceCorridor"
}

// AuthorizeOrder rejects orders priced outside the corridor.
func (r *PriceCorridor) AuthorizeOrder(o market.Order, m *market.Market) bool {
	return o.Price >= r.priceFloor && o.Price <= r.priceCeiling
}

// ApplyEndOfTurn does nothing.
func (r *PriceCorridor) ApplyEndOfTurn(m *market.Market) bool {
	return false
}

// PositionLimit restricts the position of non-industrial agents.
type PositionLimit struct {
	positionLimit int
	industrialIds map[string]bool
}

// NewPositionLimit creates a position limit for non-industrial agents (R33).
func NewPositionLimit(limit int, industrialIds []string) *PositionLimit {
	industrials := make(map[string]bool, len(industrialIds))
	for _, id := range industrialIds {
		industrials[id] = true
	}
	return &PositionLimit{
		positionLimit: limit,
		industrialIds: industrials,
	}
}

// GetName returns the rule name.
func (r *PositionLimit) GetName() string {
	return "PositionLimit"
}

// AuthorizeOrder rejects a buy that would exceed the limit.
func (r *PositionLimit) AuthorizeOrder(o market.Order, m *market.Market) bool {
	if r.industrialIds[o.AgentId] || o.Side == market.Sell {
		return true
	}
	if o.Side != market.Buy {
		return false
	}

	held := m.GetWallet(o.AgentId).Allowances
	pending := m.GetPendingBuys(o.AgentId)
	return held+pending+o.Quantity <= r.positionLimit
}

// ApplyEndOfTurn does nothing.
func (r *PositionLimit) ApplyEndOfTurn(m *market.Market) bool {
	return false
}

// NewRules creates only the tested market rules enabled in the scenario.
func NewRules(params scenario.TestedRulesParams, industrialIds ...[]string) []MarketRule {
	rules := make([]MarketRule, 0, 3)

	if params.CircuitBreaker.Enabled {
		rules = append(rules, NewCircuitBreaker(
			params.CircuitBreaker.Threshold,
			params.CircuitBreaker.SuspensionDuration,
		))
	}
	if params.PriceCorridor.Enabled {
		rules = append(rules, NewPriceCorridor(
			params.PriceCorridor.Floor,
			params.PriceCorridor.Ceiling,
		))
	}
	if params.PositionLimit.Enabled {
		ids := []string(nil)
		if len(industrialIds) > 0 {
			ids = industrialIds[0]
		}
		rules = append(rules, NewPositionLimit(params.PositionLimit.Limit, ids))
	}

	return rules
}

// ConfigureTransactionFee applies the scenario transaction fee to the market.
func ConfigureTransactionFee(m *market.Market, feeRate float64) {
	m.SetFeeRate(feeRate)
}

func abs(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}

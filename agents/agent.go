// Package agents defines the market participants: industrials, market makers, trend followers and random traders.
package agents

import (
	"fmt"
	"math/rand"
	"strings"

	"carbonmarket/market"
)

// Agent types (D2).
const (
	TypeIndustrial    = "industrial"
	TypeMarketMaker   = "marketmaker"
	TypeTrendFollower = "trend"
	TypeRandomTrader  = "random"
)

// NewAgentId builds an agent identifier "<type>-<number>" (D2).
func NewAgentId(agentType string, number int) string {
	return fmt.Sprintf("%s-%d", agentType, number)
}

// TypeOf returns the agent type encoded in an identifier (D2).
func TypeOf(agentId string) string {
	lastDash := strings.LastIndex(agentId, "-")

	if lastDash < 0 {
		return agentId
	}

	return agentId[:lastDash]
}

// Decision is the result of Deliberate: what the agent wants to do this turn.
type Decision struct {
	Orders         []market.Order
	InvestmentCost float64
}

// Agent is a market participant, used by the orchestrator.
type Agent interface {
	GetId() string
	Perceive(view market.MarketView)
	Deliberate()
	Act() Decision
}

// BaseAgent holds what all agents share, everything except Deliberate.
type BaseAgent struct {
	id           string
	view         market.MarketView
	decision     Decision
	rng          *rand.Rand
	priceCeiling float64
}

// NewBaseAgent creates a base agent using the simulation random generator (R3).
func NewBaseAgent(id string, rng *rand.Rand) BaseAgent {
	return BaseAgent{id: id, rng: rng}
}

// GetId returns the agent identifier.
func (a *BaseAgent) GetId() string {
	return a.id
}

// Perceive stores the snapshot and resets the previous decision (R17).
func (a *BaseAgent) Perceive(view market.MarketView) {
	a.view = view
	a.decision = Decision{}
}

// Act returns the decision of the turn.
func (a *BaseAgent) Act() Decision {
	return a.decision
}

// SetPriceCeiling caps the limit price of a non-industrial agent, usually at the penalty.
func (a *BaseAgent) SetPriceCeiling(ceiling float64) {
	a.priceCeiling = ceiling
}

// feeMargin is the cash kept aside for transaction fees (R30).
const feeMargin = 0.01

// addTraderOrder adds a trader order, capped at the price ceiling and limited to the agent's cash and allowances.
func (a *BaseAgent) addTraderOrder(side market.Side, price float64, quantity int) {
	if a.view.IsSuspended {
		return
	}

	if a.priceCeiling > 0 && price > a.priceCeiling {
		price = a.priceCeiling
	}

	cash, allowances := a.view.MyWallet.Cash, a.view.MyWallet.Allowances
	for _, o := range a.decision.Orders {
		if o.Side == market.Buy {
			cash -= o.Price * float64(o.Quantity) * (1 + feeMargin)
		} else {
			allowances -= o.Quantity
		}
	}
	switch side {
	case market.Buy:
		if price > 0 {
			quantity = min(quantity, int(cash/(price*(1+feeMargin))))
		}
	case market.Sell:
		quantity = min(quantity, allowances)
	}
	if quantity < 1 {
		return
	}
	a.addOrder(side, price, quantity)
}

// addOrder adds an order of this agent to the decision, ignoring invalid ones.
func (a *BaseAgent) addOrder(side market.Side, price float64, quantity int) {
	o := market.Order{AgentId: a.id, Side: side, Price: price, Quantity: quantity}
	if !o.IsValid() {
		return
	}
	a.decision.Orders = append(a.decision.Orders, o)
}

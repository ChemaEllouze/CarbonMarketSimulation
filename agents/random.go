package agents

import (
	"math/rand"

	"carbonmarket/market"
)

// RandomTrader is a noise trader (R26).
type RandomTrader struct {
	BaseAgent
	maxPriceDeviation float64
	maxQuantity       int
}

// NewRandomTrader creates a random trader.
func NewRandomTrader(id string, rng *rand.Rand, maxPriceDeviation float64, maxQuantity int) *RandomTrader {
	return &RandomTrader{
		BaseAgent:         NewBaseAgent(id, rng),
		maxPriceDeviation: maxPriceDeviation,
		maxQuantity:       maxQuantity,
	}
}

// Deliberate places one random order around the current price (R26).
func (a *RandomTrader) Deliberate() {
	if a.maxQuantity < 1 {
		return
	}

	var side market.Side
	switch a.rng.Intn(3) {
	case 0:
		side = market.Buy
	case 1:
		side = market.Sell
	default:
		return
	}

	u := (2*a.rng.Float64() - 1) * a.maxPriceDeviation
	price := a.view.CurrentPrice * (1 + u)

	quantity := 1 + a.rng.Intn(a.maxQuantity)

	a.addTraderOrder(side, price, quantity)
}

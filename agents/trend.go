package agents

import (
	"math/rand"

	"carbonmarket/market"
)

// TrendFollower buys rising prices and sells falling ones (R27).
type TrendFollower struct {
	BaseAgent
	window      int
	priceOffset float64
	quantity    int
}

// NewTrendFollower creates a trend follower.
func NewTrendFollower(id string, rng *rand.Rand, window int, priceOffset float64, quantity int) *TrendFollower {
	return &TrendFollower{
		BaseAgent:   NewBaseAgent(id, rng),
		window:      window,
		priceOffset: priceOffset,
		quantity:    quantity,
	}
}

// Deliberate buys when the price is above its moving average and sells when below (R27).
func (a *TrendFollower) Deliberate() {
	average := a.movingAverage()
	if average == 0 {
		return
	}

	currentPrice := a.view.CurrentPrice

	switch {
	case currentPrice > average:
		a.addTraderOrder(market.Buy, currentPrice*(1+a.priceOffset), a.quantity)
	case currentPrice < average:
		a.addTraderOrder(market.Sell, currentPrice*(1-a.priceOffset), a.quantity)
	}
}

// movingAverage returns the mean of the last window prices (R27).
func (a *TrendFollower) movingAverage() float64 {
	history := a.view.PriceHistory

	if a.window < 1 || len(history) < a.window {
		return 0
	}

	lastPrices := history[len(history)-a.window:]

	sum := 0.0
	for _, price := range lastPrices {
		sum += price
	}
	return sum / float64(a.window)
}

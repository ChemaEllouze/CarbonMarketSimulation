package agents

import (
	"math"
	"math/rand"

	"carbonmarket/market"
)

const volatilityLookback = 20

var _ Agent = (*MarketMaker)(nil)

// MarketMaker provides liquidity on both sides of the book.
type MarketMaker struct {
	BaseAgent
	baseSpread  float64
	targetStock int
	quantity    int
}

// NewMarketMaker creates a market maker.
func NewMarketMaker(id string, rng *rand.Rand, baseSpread float64, targetStock int, quantity int) *MarketMaker {
	return &MarketMaker{
		BaseAgent:   NewBaseAgent(id, rng),
		baseSpread:  baseSpread,
		targetStock: targetStock,
		quantity:    quantity,
	}
}

// Deliberate decides the orders of the turn.
func (a *MarketMaker) Deliberate() {
	view := a.view
	price := view.CurrentPrice
	if view.IsSuspended || price <= 0 || !isFinite(price) ||
		a.baseSpread < 0 || !isFinite(a.baseSpread) ||
		a.quantity <= 0 || a.targetStock < 0 {
		return
	}

	spread := a.currentSpread(view.PriceHistory)
	if spread <= 0 || !isFinite(spread) {
		return
	}

	inventoryScale := a.targetStock
	if inventoryScale < a.quantity {
		inventoryScale = a.quantity
	}
	if inventoryScale < 1 {
		inventoryScale = 1
	}
	inventoryImbalance := (float64(a.targetStock) - float64(view.MyWallet.Allowances)) / float64(inventoryScale)
	inventoryImbalance = math.Max(-1, math.Min(1, inventoryImbalance))
	inventorySkew := inventoryImbalance * spread / 4

	referencePrice := price * (1 + inventorySkew)
	bid := referencePrice * (1 - spread/2)
	ask := referencePrice * (1 + spread/2)
	if bid <= 0 || ask <= bid || !isFinite(bid) || !isFinite(ask) {
		return
	}

	a.addTraderOrder(market.Buy, bid, a.quantity)
	a.addTraderOrder(market.Sell, ask, a.quantity)
}

func isFinite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func (a *MarketMaker) currentSpread(prices []float64) float64 {
	return a.baseSpread + 2*recentVolatility(prices)
}

func recentVolatility(prices []float64) float64 {
	if len(prices) < 2 {
		return 0
	}

	start := len(prices) - volatilityLookback - 1
	if start < 0 {
		start = 0
	}

	returns := make([]float64, 0, len(prices)-start-1)
	for i := start + 1; i < len(prices); i++ {
		previous, current := prices[i-1], prices[i]
		if previous <= 0 || current <= 0 ||
			math.IsNaN(previous) || math.IsInf(previous, 0) ||
			math.IsNaN(current) || math.IsInf(current, 0) {
			continue
		}
		returnValue := current/previous - 1
		if !math.IsNaN(returnValue) && !math.IsInf(returnValue, 0) {
			returns = append(returns, returnValue)
		}
	}
	if len(returns) == 0 {
		return 0
	}

	var mean float64
	for _, returnValue := range returns {
		mean += returnValue
	}
	mean /= float64(len(returns))

	var variance float64
	for _, returnValue := range returns {
		difference := returnValue - mean
		variance += difference * difference
	}
	variance /= float64(len(returns))
	return math.Sqrt(variance)
}

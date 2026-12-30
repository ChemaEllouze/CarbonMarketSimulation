package agents

import (
	"math"
	"math/rand"
	"testing"

	"carbonmarket/market"
)

func TestMarketMakerQuotesAroundCurrentPrice(t *testing.T) {
	agent := NewMarketMaker("maker", rand.New(rand.NewSource(1)), 0.1, 10, 2)
	agent.Perceive(market.MarketView{
		CurrentPrice: 100,
		PriceHistory: []float64{100, 100},
		MyWallet:     market.Wallet{Cash: 1000, Allowances: 10},
	})

	agent.Deliberate()
	orders := agent.Act().Orders
	if len(orders) != 2 {
		t.Fatalf("got %d orders, want 2", len(orders))
	}
	if orders[0].Side != market.Buy || orders[1].Side != market.Sell {
		t.Fatalf("got sides %v and %v, want buy then sell", orders[0].Side, orders[1].Side)
	}
	if orders[0].Price != 95 || orders[1].Price != 105 {
		t.Fatalf("got prices %v and %v, want 95 and 105", orders[0].Price, orders[1].Price)
	}
	if orders[0].Quantity != 2 || orders[1].Quantity != 2 {
		t.Fatalf("got quantities %d and %d, want 2 and 2", orders[0].Quantity, orders[1].Quantity)
	}
}

func TestMarketMakerWidensSpreadUsingRecentReturnDeviation(t *testing.T) {
	agent := NewMarketMaker("maker", rand.New(rand.NewSource(1)), 0.1, 10, 2)
	agent.Perceive(market.MarketView{
		CurrentPrice: 99,
		PriceHistory: []float64{100, 110, 99},
		MyWallet:     market.Wallet{Cash: 1000, Allowances: 10},
	})

	agent.Deliberate()
	orders := agent.Act().Orders
	if len(orders) != 2 {
		t.Fatalf("got %d orders, want 2", len(orders))
	}
	if math.Abs(orders[0].Price-84.15) > 1e-9 || math.Abs(orders[1].Price-113.85) > 1e-9 {
		t.Fatalf("got prices %v and %v, want 84.15 and 113.85", orders[0].Price, orders[1].Price)
	}
}

func TestMarketMakerShiftsReferencePriceForLowStock(t *testing.T) {
	agent := NewMarketMaker("maker", rand.New(rand.NewSource(1)), 0.1, 10, 2)
	agent.Perceive(market.MarketView{
		CurrentPrice: 100,
		PriceHistory: []float64{100, 100},
		MyWallet:     market.Wallet{Cash: 1000, Allowances: 0},
	})

	agent.Deliberate()
	orders := agent.Act().Orders
	if len(orders) != 1 || orders[0].Side != market.Buy {
		t.Fatalf("got %v, want a single buy order", orders)
	}
	if math.Abs(orders[0].Price-97.375) > 1e-9 {
		t.Fatalf("got bid %v, want 97.375", orders[0].Price)
	}
}

func TestMarketMakerShiftsReferencePriceForHighStock(t *testing.T) {
	agent := NewMarketMaker("maker", rand.New(rand.NewSource(1)), 0.1, 10, 2)
	agent.Perceive(market.MarketView{
		CurrentPrice: 100,
		PriceHistory: []float64{100, 100},
		MyWallet:     market.Wallet{Cash: 1000, Allowances: 20},
	})

	agent.Deliberate()
	orders := agent.Act().Orders
	if len(orders) != 2 {
		t.Fatalf("got %d orders, want 2", len(orders))
	}
	if math.Abs(orders[0].Price-92.625) > 1e-9 || math.Abs(orders[1].Price-102.375) > 1e-9 {
		t.Fatalf("got prices %v and %v, want 92.625 and 102.375", orders[0].Price, orders[1].Price)
	}
}

func TestMarketMakerDoesNotQuoteWhenSuspendedOrPriceIsInvalid(t *testing.T) {
	tests := []struct {
		name string
		view market.MarketView
	}{
		{name: "suspended", view: market.MarketView{CurrentPrice: 100, IsSuspended: true}},
		{name: "zero price", view: market.MarketView{CurrentPrice: 0}},
		{name: "NaN price", view: market.MarketView{CurrentPrice: math.NaN()}},
		{name: "infinite price", view: market.MarketView{CurrentPrice: math.Inf(1)}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			agent := NewMarketMaker("maker", rand.New(rand.NewSource(1)), 0.1, 10, 2)
			agent.Perceive(test.view)
			agent.Deliberate()
			if got := len(agent.Act().Orders); got != 0 {
				t.Fatalf("got %d orders, want none", got)
			}
		})
	}
}

func TestMarketMakerDoesNotQuoteWithInvalidSpreadOrPrices(t *testing.T) {
	tests := []struct {
		name       string
		baseSpread float64
		history    []float64
	}{
		{name: "zero spread", baseSpread: 0, history: []float64{100, 100}},
		{name: "NaN base spread", baseSpread: math.NaN()},
		{name: "infinite base spread", baseSpread: math.Inf(1)},
		{name: "spread makes bid non-positive", baseSpread: 2},
		{name: "volatility overflows spread", baseSpread: 0.1, history: []float64{1, 1e308, 1}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			agent := NewMarketMaker("maker", rand.New(rand.NewSource(1)), test.baseSpread, 10, 2)
			agent.Perceive(market.MarketView{
				CurrentPrice: 100,
				PriceHistory: test.history,
				MyWallet:     market.Wallet{Cash: 1000, Allowances: 10},
			})

			agent.Deliberate()
			if got := len(agent.Act().Orders); got != 0 {
				t.Fatalf("got %d orders, want none", got)
			}
		})
	}
}

func TestMarketMakerDoesNotQuoteWithInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name        string
		baseSpread  float64
		targetStock int
		quantity    int
	}{
		{name: "negative spread", baseSpread: -0.1, targetStock: 10, quantity: 2},
		{name: "negative target stock", baseSpread: 0.1, targetStock: -1, quantity: 2},
		{name: "non-positive quantity", baseSpread: 0.1, targetStock: 10, quantity: 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			agent := NewMarketMaker("maker", rand.New(rand.NewSource(1)), test.baseSpread, test.targetStock, test.quantity)
			agent.Perceive(market.MarketView{
				CurrentPrice: 100,
				MyWallet:     market.Wallet{Cash: 1000, Allowances: 10},
			})

			agent.Deliberate()
			if got := len(agent.Act().Orders); got != 0 {
				t.Fatalf("got %d orders, want none", got)
			}
		})
	}
}

func TestMarketMakerQuotesWithEmptyPriceHistory(t *testing.T) {
	agent := NewMarketMaker("maker", rand.New(rand.NewSource(1)), 0.1, 10, 2)
	agent.Perceive(market.MarketView{
		CurrentPrice: 100,
		MyWallet:     market.Wallet{Cash: 1000, Allowances: 10},
	})

	agent.Deliberate()
	if got := len(agent.Act().Orders); got != 2 {
		t.Fatalf("got %d orders, want 2", got)
	}
}

// TestMarketMakerNeverQuotesAbovePenalty: a planned sell at 105 is capped at the penalty (100).
func TestMarketMakerNeverQuotesAbovePenalty(t *testing.T) {
	agent := NewMarketMaker("maker", rand.New(rand.NewSource(1)), 0.1, 10, 2)
	agent.SetPriceCeiling(100)
	agent.Perceive(market.MarketView{
		CurrentPrice: 100,
		PriceHistory: []float64{100, 100},
		MyWallet:     market.Wallet{Cash: 1000, Allowances: 10},
	})

	agent.Deliberate()
	orders := agent.Act().Orders
	if len(orders) != 2 || orders[0].Price != 95 || orders[1].Price != 100 {
		t.Fatalf("got %v, want a bid at 95 and an ask capped at 100", orders)
	}
}

// TestTraderOrderIsLimitedToCashAndAllowances: a trader only sends what it can pay for, fees included, and sell.
func TestTraderOrderIsLimitedToCashAndAllowances(t *testing.T) {
	agent := NewMarketMaker("maker", rand.New(rand.NewSource(1)), 0.1, 10, 5)
	agent.Perceive(market.MarketView{
		CurrentPrice: 100,
		PriceHistory: []float64{100, 100},
		MyWallet:     market.Wallet{Cash: 200, Allowances: 1},
	})

	agent.Deliberate()
	orders := agent.Act().Orders
	if len(orders) != 2 || orders[0].Quantity != 2 || orders[1].Quantity != 1 {
		t.Fatalf("got %v, want a buy of 2 and a sell of 1", orders)
	}
}

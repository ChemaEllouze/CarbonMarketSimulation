package market

import (
	"reflect"
	"testing"
)

// newBook fills a book in arrival order, as Market.SubmitOrder does (R20).
func newBook(orders ...Order) *OrderBook {
	b := &OrderBook{}
	for _, o := range orders {
		b.AddOrder(o)
	}
	return b
}

// buy and sell write one order on one line.
func buy(agentId string, price float64, quantity int) Order {
	return Order{AgentId: agentId, Side: Buy, Price: price, Quantity: quantity}
}

func sell(agentId string, price float64, quantity int) Order {
	return Order{AgentId: agentId, Side: Sell, Price: price, Quantity: quantity}
}

// TestMatch: matching of the turn's orders, case by case (R20).
func TestMatch(t *testing.T) {
	tests := []struct {
		name       string
		orders     []Order
		wantTrades []Trade
		wantBids   []Order
		wantAsks   []Order
	}{
		{
			name: "one buyer against two sellers (example of the Match comment)",
			orders: []Order{
				sell("B", 80, 4), sell("C", 81, 10), buy("A", 82, 10),
			},
			wantTrades: []Trade{
				{Turn: 7, Buyer: "A", Seller: "B", Price: 81, Quantity: 4},
				{Turn: 7, Buyer: "A", Seller: "C", Price: 81, Quantity: 6},
			},
			wantBids: []Order{},
			wantAsks: []Order{sell("C", 81, 4)},
		},
		{
			name:       "no trade when the best bid is below the best ask",
			orders:     []Order{buy("A", 79, 5), sell("B", 80, 5)},
			wantTrades: nil,
			wantBids:   []Order{buy("A", 79, 5)},
			wantAsks:   []Order{sell("B", 80, 5)},
		},
		{
			name:       "trade at that price when bid equals ask",
			orders:     []Order{buy("A", 80, 3), sell("B", 80, 3)},
			wantTrades: []Trade{{Turn: 7, Buyer: "A", Seller: "B", Price: 80, Quantity: 3}},
			wantBids:   []Order{},
			wantAsks:   []Order{},
		},
		{
			name:   "best price first, whatever the arrival order; sellers left, so the last ask sets the price",
			orders: []Order{sell("B", 80, 5), sell("C", 79, 5), buy("A", 80, 5)},
			wantTrades: []Trade{
				{Turn: 7, Buyer: "A", Seller: "C", Price: 79, Quantity: 5},
			},
			wantBids: []Order{},
			wantAsks: []Order{sell("B", 80, 5)},
		},
		{
			name:   "first arrived first served at the same price",
			orders: []Order{sell("B", 80, 5), sell("C", 80, 5), buy("A", 80, 5)},
			wantTrades: []Trade{
				{Turn: 7, Buyer: "A", Seller: "B", Price: 80, Quantity: 5},
			},
			wantBids: []Order{},
			wantAsks: []Order{sell("C", 80, 5)},
		},
		{
			name: "partially filled buy stays first; buyers left, so the last bid sets the price",
			orders: []Order{
				buy("A", 81, 10), sell("B", 80, 4), sell("C", 85, 10),
			},
			wantTrades: []Trade{
				{Turn: 7, Buyer: "A", Seller: "B", Price: 81, Quantity: 4},
			},
			wantBids: []Order{buy("A", 81, 6)},
			wantAsks: []Order{sell("C", 85, 10)},
		},
		{
			name: "several buyers and sellers, crossed book fully cleared at one mid price",
			orders: []Order{
				buy("A", 84, 3), buy("B", 82, 3), sell("C", 80, 2), sell("D", 81, 4),
			},
			wantTrades: []Trade{
				{Turn: 7, Buyer: "A", Seller: "C", Price: 81.5, Quantity: 2},
				{Turn: 7, Buyer: "A", Seller: "D", Price: 81.5, Quantity: 1},
				{Turn: 7, Buyer: "B", Seller: "D", Price: 81.5, Quantity: 3},
			},
			wantBids: []Order{},
			wantAsks: []Order{},
		},
		{
			name:       "only buy orders: nothing happens",
			orders:     []Order{buy("A", 80, 5)},
			wantTrades: nil,
			wantBids:   []Order{buy("A", 80, 5)},
			wantAsks:   []Order{},
		},
		{
			name:       "empty book: nothing happens",
			orders:     nil,
			wantTrades: nil,
			wantBids:   []Order{},
			wantAsks:   []Order{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newBook(tt.orders...)

			trades := b.Match(7)

			if !reflect.DeepEqual(trades, tt.wantTrades) {
				t.Errorf("trades = %+v, want %+v", trades, tt.wantTrades)
			}
			if got := b.GetBids(); !reflect.DeepEqual(got, tt.wantBids) {
				t.Errorf("bids left = %+v, want %+v", got, tt.wantBids)
			}
			if got := b.GetAsks(); !reflect.DeepEqual(got, tt.wantAsks) {
				t.Errorf("asks left = %+v, want %+v", got, tt.wantAsks)
			}
		})
	}
}

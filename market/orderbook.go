package market

import "slices"

// OrderBook holds the pending orders of the turn.
type OrderBook struct {
	bids []Order
	asks []Order
}

// AddOrder inserts an order by price then arrival (R20).
func (b *OrderBook) AddOrder(o Order) {
	switch o.Side {
	case Buy:
		position := len(b.bids)
		for i, bid := range b.bids {
			if bid.Price < o.Price {
				position = i
				break
			}
		}
		b.bids = slices.Insert(b.bids, position, o)
	case Sell:
		position := len(b.asks)
		for i, ask := range b.asks {
			if ask.Price > o.Price {
				position = i
				break
			}
		}
		b.asks = slices.Insert(b.asks, position, o)
	}
}

// BestBid returns the highest bid price (R20).
func (b *OrderBook) BestBid() (float64, bool) {
	if len(b.bids) == 0 {
		return 0, false
	}
	return b.bids[0].Price, true
}

// BestAsk returns the lowest ask price (R20).
func (b *OrderBook) BestAsk() (float64, bool) {
	if len(b.asks) == 0 {
		return 0, false
	}
	return b.asks[0].Price, true
}

// Spread returns ask minus bid (R20).
func (b *OrderBook) Spread() (float64, bool) {
	bid, hasBid := b.BestBid()
	ask, hasAsk := b.BestAsk()

	if !hasBid || !hasAsk {
		return 0, false
	}

	return ask - bid, true
}

// Match executes every crossing pair at one clearing price: the last bid if buyers are left, the last ask if sellers are left, the mid price otherwise (R20).
func (b *OrderBook) Match(turn int) []Trade {
	var trades []Trade
	lastBid, lastAsk := 0.0, 0.0
	for len(b.bids) > 0 && len(b.asks) > 0 {
		bid := &b.bids[0]
		ask := &b.asks[0]
		if bid.Price < ask.Price {
			break
		}
		quantity := min(bid.Quantity, ask.Quantity)
		lastBid, lastAsk = bid.Price, ask.Price
		trades = append(trades, Trade{Turn: turn, Buyer: bid.AgentId, Seller: ask.AgentId, Quantity: quantity})
		bid.Quantity -= quantity
		ask.Quantity -= quantity
		if bid.Quantity == 0 {
			b.bids = b.bids[1:]
		}
		if ask.Quantity == 0 {
			b.asks = b.asks[1:]
		}
	}
	if len(trades) == 0 {
		return nil
	}
	demand, supply := 0, 0
	for _, o := range b.bids {
		if o.Price >= lastAsk {
			demand += o.Quantity
		}
	}
	for _, o := range b.asks {
		if o.Price <= lastBid {
			supply += o.Quantity
		}
	}
	price := (lastBid + lastAsk) / 2
	switch {
	case demand > supply:
		price = lastBid
	case supply > demand:
		price = lastAsk
	}
	for i := range trades {
		trades[i].Price = price
	}
	return trades
}

// Clear removes the remaining orders at the end of the turn (R17, R20).
func (b *OrderBook) Clear() {
	b.bids = nil
	b.asks = nil
}

// GetBids returns a copy of the bids, best first (R35).
func (b *OrderBook) GetBids() []Order {
	bids := make([]Order, len(b.bids))
	copy(bids, b.bids)
	return bids
}

// GetAsks returns a copy of the asks, best first (R35).
func (b *OrderBook) GetAsks() []Order {
	asks := make([]Order, len(b.asks))
	copy(asks, b.asks)
	return asks
}

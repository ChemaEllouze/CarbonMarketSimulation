package market

// Side tells whether an order buys or sells.
type Side int

const (
	Buy Side = iota
	Sell
)

// String returns the name of the side.
func (s Side) String() string {
	switch s {
	case Buy:
		return "Buy"
	case Sell:
		return "Sell"
	default:
		return "Unknown"
	}
}

// MarshalText writes the side as "Buy" or "Sell" (R35, D17).
func (s Side) MarshalText() ([]byte, error) {
	return []byte(s.String()), nil
}

// Order is a limit order valid for one turn.
type Order struct {
	AgentId  string  `json:"agentId"`
	Side     Side    `json:"side"`
	Price    float64 `json:"price"`
	Quantity int     `json:"quantity"`
}

// IsValid reports whether the order has an agent, a positive price and a positive quantity.
func (o Order) IsValid() bool {
	return o.AgentId != "" && o.Price > 0 && o.Quantity > 0
}

// Quote summarizes the price and volume of one turn.
type Quote struct {
	Turn   int     `json:"turn"`
	Price  float64 `json:"price"`
	Volume int     `json:"volume"`
}

// MarketView is the read-only copy of the market given to an agent (R20).
type MarketView struct {
	Turn                int
	Year                int
	TurnsPerYear        int
	CurrentPrice        float64
	PriceHistory        []float64
	LastBestBid         float64
	LastBestAsk         float64
	IsSuspended         bool
	MyWallet            Wallet
	TurnsUntilSurrender int
	FundamentalValue    float64
}

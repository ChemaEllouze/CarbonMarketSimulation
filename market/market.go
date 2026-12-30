// Package market holds the order book, the wallets and the settlement of trades.
package market

import (
	"errors"
	"math"
)

// RegulatorId is the agent identifier of the regulator.
const RegulatorId = "regulator"

// Market errors.
var (
	ErrEmptyAgentId           = errors.New("market: empty agent id")
	ErrWalletExists           = errors.New("market: wallet already exists")
	ErrInvalidOrder           = errors.New("market: invalid order")
	ErrNoWallet               = errors.New("market: no wallet for this agent")
	ErrMarketSuspended        = errors.New("market: trading is suspended")
	ErrInsufficientCash       = errors.New("market: not enough available cash")
	ErrInsufficientAllowances = errors.New("market: not enough available allowances")
	ErrInvalidQuantity        = errors.New("market: negative quantity")
	ErrInvalidAmount          = errors.New("market: negative or not finite amount")
)

// Market is the environment that owns the order book and the wallets.
type Market struct {
	book         OrderBook
	wallets      map[string]*Wallet
	blocked      map[string]Wallet
	pendingBuys  map[string]int
	quotes       []Quote
	currentPrice float64
	feeRate      float64
	suspended    bool
	lastBids     []Order
	lastAsks     []Order
}

// NewMarket creates a market with an initial price and the empty wallet of the regulator.
func NewMarket(initialPrice float64) *Market {
	return &Market{
		wallets:      map[string]*Wallet{RegulatorId: {}},
		blocked:      make(map[string]Wallet),
		pendingBuys:  make(map[string]int),
		currentPrice: initialPrice,
	}
}

// OpenWallet opens the wallet of an agent.
func (m *Market) OpenWallet(agentId string, w Wallet) error {
	if agentId == "" {
		return ErrEmptyAgentId
	}

	if _, exists := m.wallets[agentId]; exists {
		return ErrWalletExists
	}

	m.wallets[agentId] = &w
	return nil
}

// SubmitOrder checks an order, reserves what it commits and adds it to the book (R18, R19).
func (m *Market) SubmitOrder(o Order) error {
	if !o.IsValid() || (o.Side != Buy && o.Side != Sell) {
		return ErrInvalidOrder
	}

	wallet, ok := m.wallets[o.AgentId]
	if !ok {
		return ErrNoWallet
	}

	if m.suspended {
		return ErrMarketSuspended
	}

	blocked := m.blocked[o.AgentId]

	switch o.Side {
	case Buy:
		cost := o.Price * float64(o.Quantity) * (1 + m.feeRate)
		if cost > wallet.Cash-blocked.Cash {
			return ErrInsufficientCash
		}
		blocked.Cash += cost
		m.pendingBuys[o.AgentId] += o.Quantity
	case Sell:
		if o.Quantity > wallet.Allowances-blocked.Allowances {
			return ErrInsufficientAllowances
		}
		blocked.Allowances += o.Quantity
	}

	m.blocked[o.AgentId] = blocked
	m.book.AddOrder(o)
	return nil
}

// CloseTurn matches the book, settles the trades and records the quote (R20, R21, R30, R31, R35).
func (m *Market) CloseTurn(turn int) (Quote, []Trade) {
	trades := []Trade{}
	if !m.suspended {
		trades = append(trades, m.book.Match(turn)...)
	}

	m.lastBids = m.book.GetBids()
	m.lastAsks = m.book.GetAsks()

	volume := 0
	for _, t := range trades {
		amount := t.Amount()
		fee := amount * m.feeRate

		buyer := m.wallets[t.Buyer]
		buyer.Cash -= amount + fee
		buyer.Allowances += t.Quantity

		seller := m.wallets[t.Seller]
		seller.Cash += amount - fee
		seller.Allowances -= t.Quantity

		m.wallets[RegulatorId].Cash += 2 * fee

		m.currentPrice = t.Price
		volume += t.Quantity
	}

	m.book.Clear()
	m.blocked = make(map[string]Wallet)
	m.pendingBuys = make(map[string]int)

	quote := Quote{Turn: turn, Price: m.currentPrice, Volume: volume}
	m.quotes = append(m.quotes, quote)
	return quote, trades
}

// CreateView returns the read-only copy of the market given to an agent (R20, D15).
func (m *Market) CreateView(agentId string, turn int, year int, turnsPerYear int, turnsUntilSurrender int) MarketView {
	priceHistory := make([]float64, len(m.quotes))
	for i, q := range m.quotes {
		priceHistory[i] = q.Price
	}

	lastBestBid := 0.0
	if len(m.lastBids) > 0 {
		lastBestBid = m.lastBids[0].Price
	}
	lastBestAsk := 0.0
	if len(m.lastAsks) > 0 {
		lastBestAsk = m.lastAsks[0].Price
	}

	return MarketView{
		Turn:                turn,
		Year:                year,
		TurnsPerYear:        turnsPerYear,
		CurrentPrice:        m.currentPrice,
		PriceHistory:        priceHistory,
		LastBestBid:         lastBestBid,
		LastBestAsk:         lastBestAsk,
		IsSuspended:         m.suspended,
		MyWallet:            m.GetWallet(agentId),
		TurnsUntilSurrender: turnsUntilSurrender,
	}
}

// CreditAllowances adds new allowances to a wallet (R8, R12).
func (m *Market) CreditAllowances(agentId string, q int) error {
	if q < 0 {
		return ErrInvalidQuantity
	}

	wallet, ok := m.wallets[agentId]
	if !ok {
		return ErrNoWallet
	}

	wallet.Allowances += q
	return nil
}

// WithdrawAllowances removes up to q allowances and returns the missing quantity (R16).
func (m *Market) WithdrawAllowances(agentId string, q int) (missing int, err error) {
	if q < 0 {
		return 0, ErrInvalidQuantity
	}

	wallet, ok := m.wallets[agentId]
	if !ok {
		return 0, ErrNoWallet
	}

	withdrawn := min(q, wallet.Allowances)
	wallet.Allowances -= withdrawn

	return q - withdrawn, nil
}

// DebitCash removes cash from a wallet, possibly below zero (R16, R25).
func (m *Market) DebitCash(agentId string, amount float64) error {
	if amount < 0 || math.IsNaN(amount) || math.IsInf(amount, 0) {
		return ErrInvalidAmount
	}

	wallet, ok := m.wallets[agentId]
	if !ok {
		return ErrNoWallet
	}

	wallet.Cash -= amount
	return nil
}

// GetWallet returns a copy of the wallet of an agent.
func (m *Market) GetWallet(agentId string) Wallet {
	if w, ok := m.wallets[agentId]; ok {
		return *w
	}
	return Wallet{}
}

// GetPendingBuys returns the quantity an agent is trying to buy this turn.
func (m *Market) GetPendingBuys(agentId string) int {
	return m.pendingBuys[agentId]
}

// GetCirculatingAllowances returns the allowances held by agents other than the regulator (R12, R29, R34).
func (m *Market) GetCirculatingAllowances() int {
	circulating := 0
	for agentId, wallet := range m.wallets {
		if agentId == RegulatorId {
			continue
		}
		circulating += wallet.Allowances
	}
	return circulating
}

// GetCurrentPrice returns the current price.
func (m *Market) GetCurrentPrice() float64 {
	return m.currentPrice
}

// GetQuotes returns a copy of the quote history.
func (m *Market) GetQuotes() []Quote {
	return append([]Quote(nil), m.quotes...)
}

// GetLastBook returns the residual book of the last closed turn, bids then asks (R35).
func (m *Market) GetLastBook() ([]Order, []Order) {
	bids := make([]Order, len(m.lastBids))
	copy(bids, m.lastBids)
	asks := make([]Order, len(m.lastAsks))
	copy(asks, m.lastAsks)
	return bids, asks
}

// IsSuspended reports whether trading is suspended.
func (m *Market) IsSuspended() bool {
	return m.suspended
}

// SetSuspended suspends or reopens trading.
func (m *Market) SetSuspended(s bool) {
	m.suspended = s
}

// SetFeeRate sets the transaction fee rate.
func (m *Market) SetFeeRate(rate float64) {
	m.feeRate = rate
}

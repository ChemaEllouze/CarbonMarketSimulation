package regulator

import (
	"testing"

	"carbonmarket/market"
	"carbonmarket/scenario"
)

func TestNewRulesCreatesOnlyEnabledRules(t *testing.T) {
	params := scenario.TestedRulesParams{
		CircuitBreaker: scenario.CircuitBreakerParams{
			Enabled:            true,
			Threshold:          0.1,
			SuspensionDuration: 3,
		},
		PriceCorridor: scenario.PriceCorridorParams{
			Enabled: true,
			Floor:   10,
			Ceiling: 100,
		},
		PositionLimit: scenario.PositionLimitParams{
			Enabled: true,
			Limit:   500,
		},
	}

	rules := NewRules(params, []string{"industrial-1"})
	if len(rules) != 3 {
		t.Fatalf("NewRules() created %d rules, want 3", len(rules))
	}

	names := map[string]bool{}
	for _, rule := range rules {
		names[rule.GetName()] = true
	}
	for _, name := range []string{"CircuitBreaker", "PriceCorridor", "PositionLimit"} {
		if !names[name] {
			t.Errorf("NewRules() missing %s", name)
		}
	}
}

func TestNewRulesCreatesNoDisabledRules(t *testing.T) {
	rules := NewRules(scenario.TestedRulesParams{})
	if len(rules) != 0 {
		t.Fatalf("NewRules() created %d rules, want 0", len(rules))
	}
}

func TestNewPriceCorridorBoundaries(t *testing.T) {
	rule := NewPriceCorridor(10, 100)
	m := newTestMarket()

	for _, price := range []float64{10, 100} {
		if !rule.AuthorizeOrder(testOrder(price), m) {
			t.Errorf("AuthorizeOrder accepted=%v, want true at price %v", false, price)
		}
	}
	for _, price := range []float64{9.99, 100.01} {
		if rule.AuthorizeOrder(testOrder(price), m) {
			t.Errorf("AuthorizeOrder accepted outside corridor at price %v", price)
		}
	}
}

func TestPositionLimitCountsHeldAllowancesPendingBuysAndAllowsSells(t *testing.T) {
	rule := NewPositionLimit(10, nil)
	m := newTestMarket()
	if err := m.OpenWallet("trader-1", market.Wallet{Cash: 1000, Allowances: 4}); err != nil {
		t.Fatalf("OpenWallet() error = %v", err)
	}

	pendingBuy := market.Order{
		AgentId: "trader-1", Side: market.Buy, Price: 10, Quantity: 3,
	}
	if err := m.SubmitOrder(pendingBuy); err != nil {
		t.Fatalf("SubmitOrder(pending buy) error = %v", err)
	}

	atLimit := market.Order{
		AgentId: "trader-1", Side: market.Buy, Price: 10, Quantity: 3,
	}
	if !rule.AuthorizeOrder(atLimit, m) {
		t.Error("AuthorizeOrder rejected a buy that reaches the position limit exactly")
	}

	overLimit := market.Order{
		AgentId: "trader-1", Side: market.Buy, Price: 10, Quantity: 4,
	}
	if rule.AuthorizeOrder(overLimit, m) {
		t.Error("AuthorizeOrder accepted a buy above the position limit")
	}

	sell := market.Order{
		AgentId: "trader-1", Side: market.Sell, Price: 10, Quantity: 20,
	}
	if !rule.AuthorizeOrder(sell, m) {
		t.Error("AuthorizeOrder rejected a sell")
	}
}

func TestPositionLimitExemptsIndustrials(t *testing.T) {
	rule := NewPositionLimit(1, []string{"industrial-1"})
	m := newTestMarket()
	if err := m.OpenWallet("industrial-1", market.Wallet{Cash: 1000, Allowances: 100}); err != nil {
		t.Fatalf("OpenWallet() error = %v", err)
	}

	buy := market.Order{
		AgentId: "industrial-1", Side: market.Buy, Price: 10, Quantity: 100,
	}
	if !rule.AuthorizeOrder(buy, m) {
		t.Error("AuthorizeOrder rejected an industrial buy")
	}
}

func TestCircuitBreakerTriggersSuspendsAndReopens(t *testing.T) {
	rule := NewCircuitBreaker(0.1, 3)
	m := newTestMarket()

	m.CloseTurn(1)
	setNextTradePrice(t, m, 65)

	m.CloseTurn(2)
	if rule.ApplyEndOfTurn(m) != true {
		t.Fatal("ApplyEndOfTurn() did not trigger on a 30%% price increase")
	}
	if !m.IsSuspended() {
		t.Fatal("market is not suspended after the threshold breach")
	}

	for turn := 1; turn <= 3; turn++ {
		rule.ApplyEndOfTurn(m)
		if turn < 3 && !m.IsSuspended() {
			t.Fatalf("market reopened too early after suspended turn %d", turn)
		}
	}
	if m.IsSuspended() {
		t.Fatal("market remained suspended after the configured suspension duration")
	}
}

func TestCircuitBreakerDoesNotTriggerAtThreshold(t *testing.T) {
	rule := NewCircuitBreaker(0.1, 2)
	m := newTestMarket()

	m.CloseTurn(1)
	setNextTradePrice(t, m, 55)
	m.CloseTurn(2)

	if rule.ApplyEndOfTurn(m) {
		t.Fatal("ApplyEndOfTurn() triggered on a price move equal to the threshold")
	}
	if m.IsSuspended() {
		t.Fatal("market was suspended on a move equal to the threshold")
	}
}

func TestConfigureTransactionFee(t *testing.T) {
	m := newTestMarket()
	ConfigureTransactionFee(m, 0.1)

	if err := m.OpenWallet("buyer", market.Wallet{Cash: 1000}); err != nil {
		t.Fatalf("OpenWallet(buyer) error = %v", err)
	}
	if err := m.OpenWallet("seller", market.Wallet{Cash: 1000, Allowances: 1}); err != nil {
		t.Fatalf("OpenWallet(seller) error = %v", err)
	}

	if err := m.SubmitOrder(market.Order{
		AgentId: "buyer", Side: market.Buy, Price: 50, Quantity: 1,
	}); err != nil {
		t.Fatalf("SubmitOrder(buyer) error = %v", err)
	}
	if err := m.SubmitOrder(market.Order{
		AgentId: "seller", Side: market.Sell, Price: 50, Quantity: 1,
	}); err != nil {
		t.Fatalf("SubmitOrder(seller) error = %v", err)
	}

	m.CloseTurn(1)

	buyer := m.GetWallet("buyer")
	seller := m.GetWallet("seller")
	regulator := m.GetWallet(market.RegulatorId)

	if buyer.Cash != 945 {
		t.Errorf("buyer cash = %v, want 945", buyer.Cash)
	}
	if seller.Cash != 1045 {
		t.Errorf("seller cash = %v, want 1045", seller.Cash)
	}
	if regulator.Cash != 10 {
		t.Errorf("regulator cash = %v, want 10", regulator.Cash)
	}
}

func setNextTradePrice(t *testing.T, m *market.Market, sellPrice float64) {
	t.Helper()

	buyer := "buyer"
	seller := "seller"
	if err := m.OpenWallet(buyer, market.Wallet{Cash: 1000}); err != nil {
		t.Fatalf("OpenWallet(buyer) error = %v", err)
	}
	if err := m.OpenWallet(seller, market.Wallet{Cash: 1000, Allowances: 1}); err != nil {
		t.Fatalf("OpenWallet(seller) error = %v", err)
	}

	if err := m.SubmitOrder(market.Order{
		AgentId: buyer, Side: market.Buy, Price: sellPrice, Quantity: 1,
	}); err != nil {
		t.Fatalf("SubmitOrder(buy) error = %v", err)
	}
	if err := m.SubmitOrder(market.Order{
		AgentId: seller, Side: market.Sell, Price: sellPrice, Quantity: 1,
	}); err != nil {
		t.Fatalf("SubmitOrder(sell) error = %v", err)
	}
}

func newTestMarket() *market.Market {
	return market.NewMarket(50)
}

func testOrder(price float64) market.Order {
	return market.Order{
		AgentId:  "trader-1",
		Side:     market.Buy,
		Price:    price,
		Quantity: 1,
	}
}

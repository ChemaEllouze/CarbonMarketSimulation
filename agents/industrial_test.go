package agents

import (
	"math"
	"math/rand"
	"testing"

	"carbonmarket/market"
)

func TestIndustrialProduceTurnAccumulatesEmissionsAtCurrentActivity(t *testing.T) {
	agent := NewIndustrial("plant", rand.New(rand.NewSource(1)), "cement", 100, 0.8, 2, 10, 0.25, 2, 0.2, 0.8, 0.1, 0.5, 0.5, 130)

	agent.ProduceTurn(1, 1, 10)
	agent.ProduceTurn(2, 0.5, 10)

	if agent.turnEmissions != 10 {
		t.Fatalf("turn emissions = %v, want 10", agent.turnEmissions)
	}
	if agent.yearEmissions != 30 {
		t.Fatalf("year emissions = %v, want 30", agent.yearEmissions)
	}
	if agent.activity != 0.5 {
		t.Fatalf("activity = %v, want 0.5", agent.activity)
	}
}

func TestIndustrialProduceTurnAppliesDueInvestmentBeforeEmissions(t *testing.T) {
	agent := NewIndustrial("plant", rand.New(rand.NewSource(1)), "cement", 100, 0.8, 2, 10, 0.25, 2, 0.2, 0.8, 0.1, 0.5, 0.5, 130)
	agent.investmentInProgress = true
	agent.investmentEndTurn = 2

	agent.ProduceTurn(2, 1, 100)

	if agent.intensity != 1.5 {
		t.Fatalf("intensity = %v, want 1.5", agent.intensity)
	}
	if agent.turnEmissions != 1.5 || agent.yearEmissions != 1.5 {
		t.Fatalf("emissions = (%v, %v), want (1.5, 1.5)", agent.turnEmissions, agent.yearEmissions)
	}
	if agent.investmentInProgress || agent.investmentEndTurn != 0 {
		t.Fatalf("investment state = (%v, %d), want (false, 0)", agent.investmentInProgress, agent.investmentEndTurn)
	}
}

func TestIndustrialProduceTurnKeepsInvestmentUntilItsEndTurn(t *testing.T) {
	agent := NewIndustrial("plant", rand.New(rand.NewSource(1)), "cement", 100, 0.8, 2, 10, 0.25, 2, 0.2, 0.8, 0.1, 0.5, 0.5, 130)
	agent.investmentInProgress = true
	agent.investmentEndTurn = 3

	agent.ProduceTurn(2, 1, 100)

	if agent.intensity != 2 || agent.turnEmissions != 2 {
		t.Fatalf("intensity/emissions = (%v, %v), want (2, 2)", agent.intensity, agent.turnEmissions)
	}
	if !agent.investmentInProgress || agent.investmentEndTurn != 3 {
		t.Fatalf("investment state = (%v, %d), want (true, 3)", agent.investmentInProgress, agent.investmentEndTurn)
	}
}

func TestIndustrialProduceTurnAvoidsIntermediateOverflow(t *testing.T) {
	agent := NewIndustrial("plant", rand.New(rand.NewSource(1)), "cement", 1e308, 0.8, 1000, 10, 0.25, 2, 0.2, 0.8, 0.1, 0.5, 0.5, 130)

	agent.ProduceTurn(1, 1, 1000)

	if agent.turnEmissions != 1e308 {
		t.Fatalf("turn emissions = %v, want 1e308", agent.turnEmissions)
	}
}

func TestIndustrialProduceTurnPanicsOnInvalidInputs(t *testing.T) {
	tests := []struct {
		name         string
		activity     float64
		turnsPerYear int
	}{
		{name: "zero turns per year", activity: 1, turnsPerYear: 0},
		{name: "negative turns per year", activity: 1, turnsPerYear: -1},
		{name: "negative activity", activity: -0.1, turnsPerYear: 10},
		{name: "activity above one", activity: 1.1, turnsPerYear: 10},
		{name: "NaN activity", activity: math.NaN(), turnsPerYear: 10},
		{name: "infinite activity", activity: math.Inf(1), turnsPerYear: 10},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			agent := NewIndustrial("plant", rand.New(rand.NewSource(1)), "cement", 100, 0.8, 2, 10, 0.25, 2, 0.2, 0.8, 0.1, 0.5, 0.5, 130)
			defer func() {
				if recover() == nil {
					t.Fatal("ProduceTurn did not panic for invalid input")
				}
			}()
			agent.ProduceTurn(1, test.activity, test.turnsPerYear)
		})
	}
}

func TestIndustrialStartNewYearResetsEmissionsButKeepsDebtAndInvestment(t *testing.T) {
	agent := NewIndustrial("plant", rand.New(rand.NewSource(1)), "cement", 100, 0.8, 2, 10, 0.25, 2, 0.2, 0.8, 0.1, 0.5, 0.5, 130)
	agent.ProduceTurn(1, 1, 10)
	agent.debt = 7
	agent.investmentInProgress = true
	agent.investmentEndTurn = 5

	agent.StartNewYear()

	if agent.yearEmissions != 0 || agent.turnEmissions != 0 {
		t.Fatalf("emissions after new year = (%v, %v), want (0, 0)", agent.yearEmissions, agent.turnEmissions)
	}
	if agent.debt != 7 {
		t.Fatalf("debt after new year = %d, want 7", agent.debt)
	}
	if !agent.investmentInProgress || agent.investmentEndTurn != 5 {
		t.Fatalf("investment state after new year = (%v, %d), want (true, 5)", agent.investmentInProgress, agent.investmentEndTurn)
	}
}

func newTestDecisionIndustrial() *Industrial {
	return NewIndustrial("plant", rand.New(rand.NewSource(1)), "cement", 0, 0.8, 0, 10, 0.25, 2, 0.2, 0.8, 0.1, 0.5, 0.5, 130)
}

func TestIndustrialEmitterGetters(t *testing.T) {
	agent := NewIndustrial("plant", rand.New(rand.NewSource(1)), "cement", 100, 0.8, 2, 10, 0.25, 2, 0.2, 0.8, 0.1, 0.5, 0.5, 130)
	agent.debt = 7

	if got := agent.GetProduction(); got != 100 {
		t.Errorf("GetProduction() = %v, want 100", got)
	}
	if got := agent.GetBenchmark(); got != 0.8 {
		t.Errorf("GetBenchmark() = %v, want 0.8", got)
	}
	if got := agent.GetAbatementCost(); got != 10 {
		t.Errorf("GetAbatementCost() = %v, want 10", got)
	}
	if got := agent.GetAvoidedTonsPerYear(); got != 50 {
		t.Errorf("GetAvoidedTonsPerYear() = %v, want 50", got)
	}
	if got := agent.GetDebt(); got != 7 {
		t.Errorf("GetDebt() = %d, want 7", got)
	}

	agent.SetDebt(3)
	if got := agent.GetDebt(); got != 3 {
		t.Errorf("GetDebt() after SetDebt() = %d, want 3", got)
	}
}

func TestIndustrialGetYearEmissionsRoundsUpWithTolerance(t *testing.T) {
	tests := []struct {
		name          string
		emissions     float64
		wantEmissions int
	}{
		{name: "fraction rounds up", emissions: 12.25, wantEmissions: 13},
		{name: "integer floating point residue", emissions: 0.1 + 0.2, wantEmissions: 1},
		{name: "zero emissions", emissions: 0, wantEmissions: 0},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			agent := newTestDecisionIndustrial()
			agent.yearEmissions = test.emissions

			if got := agent.GetYearEmissions(); got != test.wantEmissions {
				t.Errorf("GetYearEmissions() = %d, want %d", got, test.wantEmissions)
			}
		})
	}
}

func TestIndustrialEmissionGettersPanicWhenEmissionsExceedIntRange(t *testing.T) {
	tests := []struct {
		name string
		get  func(*Industrial) int
	}{
		{
			name: "year emissions",
			get: func(agent *Industrial) int {
				agent.yearEmissions = math.MaxFloat64
				return agent.GetYearEmissions()
			},
		},
		{
			name: "expected year emissions",
			get: func(agent *Industrial) int {
				agent.yearEmissions = math.MaxFloat64
				return agent.GetExpectedYearEmissions(0)
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			agent := newTestDecisionIndustrial()
			defer func() {
				if recover() == nil {
					t.Fatal("getter did not panic for emissions outside int range")
				}
			}()
			test.get(agent)
		})
	}
}

func TestIndustrialGetExpectedYearEmissionsRoundsUpAndClampsTurnsLeft(t *testing.T) {
	tests := []struct {
		name          string
		yearEmissions float64
		turnEmissions float64
		turnsLeft     int
		wantEmissions int
	}{
		{name: "includes future turns", yearEmissions: 10.1, turnEmissions: 2.4, turnsLeft: 2, wantEmissions: 15},
		{name: "no future turns", yearEmissions: 10.1, turnEmissions: 2.4, turnsLeft: 0, wantEmissions: 11},
		{name: "negative turns treated as zero", yearEmissions: 10.1, turnEmissions: 2.4, turnsLeft: -1, wantEmissions: 11},
		{name: "integer floating point residue", yearEmissions: 0.1 + 0.2, turnsLeft: 0, wantEmissions: 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			agent := newTestDecisionIndustrial()
			agent.yearEmissions = test.yearEmissions
			agent.turnEmissions = test.turnEmissions

			if got := agent.GetExpectedYearEmissions(test.turnsLeft); got != test.wantEmissions {
				t.Errorf("GetExpectedYearEmissions() = %d, want %d", got, test.wantEmissions)
			}
		})
	}
}

func TestIndustrialComputeNeedRejectsEmissionsOutsideIntRange(t *testing.T) {
	agent := newTestDecisionIndustrial()
	agent.yearEmissions = math.MaxFloat64

	if _, ok := agent.computeNeed(); ok {
		t.Fatal("computeNeed() accepted emissions outside int range")
	}
}

func TestIndustrialSetDebtPanicsForNegativeDebt(t *testing.T) {
	agent := newTestDecisionIndustrial()

	defer func() {
		if recover() == nil {
			t.Fatal("SetDebt() did not panic for negative debt")
		}
	}()
	agent.SetDebt(-1)
}

func TestIndustrialDeliberateComputesProjectedAllowanceNeed(t *testing.T) {
	agent := newTestDecisionIndustrial()
	agent.yearEmissions = 10
	agent.turnEmissions = 10
	agent.debt = 5
	agent.Perceive(market.MarketView{
		TurnsPerYear:        10,
		TurnsUntilSurrender: 9,
		CurrentPrice:        50,
		MyWallet:            market.Wallet{Allowances: 90},
	})

	agent.Deliberate()

	orders := agent.Act().Orders
	if len(orders) != 1 || orders[0].Side != market.Buy ||
		orders[0].Quantity != 3 || math.Abs(orders[0].Price-55) > 1e-9 {
		t.Fatalf("orders = %+v, want buy 3 at 55", orders)
	}
}

func TestIndustrialDeliberateIncreasesBuyShareAndUrgencyNearSurrender(t *testing.T) {
	newBuyer := func(turnsUntilSurrender int) *Industrial {
		agent := newTestDecisionIndustrial()
		agent.debt = 100
		agent.Perceive(market.MarketView{
			Turn:                1,
			TurnsPerYear:        10,
			TurnsUntilSurrender: turnsUntilSurrender,
			CurrentPrice:        100,
		})
		agent.Deliberate()
		return agent
	}

	early := newBuyer(9).Act().Orders
	if len(early) != 1 || early[0].Quantity != 20 || math.Abs(early[0].Price-110) > 1e-9 {
		t.Fatalf("early orders = %+v, want buy 20 at 110", early)
	}

	late := newBuyer(0).Act().Orders
	if len(late) != 1 || late[0].Quantity != 80 || late[0].Price != 130 {
		t.Fatalf("late orders = %+v, want buy 80 capped at 130", late)
	}
}

func TestIndustrialDeliberateSellsSurplusAndDoesNotTradeWhenBalanced(t *testing.T) {
	newTrader := func(allowances int) *Industrial {
		agent := newTestDecisionIndustrial()
		agent.Perceive(market.MarketView{
			TurnsPerYear:        10,
			TurnsUntilSurrender: 0,
			CurrentPrice:        100,
			MyWallet:            market.Wallet{Allowances: allowances},
		})
		agent.Deliberate()
		return agent
	}

	surplus := newTrader(10).Act().Orders
	if len(surplus) != 1 || surplus[0].Side != market.Sell ||
		surplus[0].Quantity != 5 || surplus[0].Price != 50 {
		t.Fatalf("surplus orders = %+v, want sell 5 at 100 × (1 − 0.5)", surplus)
	}

	if orders := newTrader(0).Act().Orders; len(orders) != 0 {
		t.Fatalf("balanced agent submitted orders: %+v", orders)
	}
}

func TestIndustrialDeliberateInvestsOnceWhenPriceExceedsAbatementCost(t *testing.T) {
	agent := NewIndustrial("plant", rand.New(rand.NewSource(1)), "cement", 100, 0.8, 2, 10, 0.25, 2, 0.2, 0.8, 0.1, 0.5, 0.5, 130)
	view := market.MarketView{
		Turn:         5,
		TurnsPerYear: 10,
		CurrentPrice: 11,
		MyWallet:     market.Wallet{Cash: 500},
	}
	agent.Perceive(view)

	agent.Deliberate()

	if got := agent.Act().InvestmentCost; got != 500 {
		t.Fatalf("InvestmentCost = %v, want 500", got)
	}
	if !agent.investmentInProgress || agent.investmentEndTurn != 7 {
		t.Fatalf("investment state = (%v, %d), want (true, 7)", agent.investmentInProgress, agent.investmentEndTurn)
	}

	view.Turn = 6
	agent.Perceive(view)
	agent.Deliberate()
	if got := agent.Act().InvestmentCost; got != 0 {
		t.Fatalf("second InvestmentCost during delay = %v, want 0", got)
	}
}

func TestIndustrialDeliberateSkipsInvestmentWhenCashIsInsufficient(t *testing.T) {
	agent := NewIndustrial("plant", rand.New(rand.NewSource(1)), "cement", 100, 0.8, 2, 10, 0.25, 2, 0.2, 0.8, 0.1, 0.5, 0.5, 130)
	agent.Perceive(market.MarketView{
		Turn:         1,
		TurnsPerYear: 10,
		CurrentPrice: 11,
		MyWallet:     market.Wallet{Cash: 499},
	})

	agent.Deliberate()

	if got := agent.Act().InvestmentCost; got != 0 || agent.investmentInProgress {
		t.Fatalf("investment with insufficient cash = (%v, %v), want (0, false)", got, agent.investmentInProgress)
	}
}

func TestIndustrialDeliberateDoesNotSubmitOrdersDuringSuspension(t *testing.T) {
	agent := newTestDecisionIndustrial()
	agent.debt = 10
	agent.Perceive(market.MarketView{
		TurnsPerYear:        10,
		TurnsUntilSurrender: 0,
		CurrentPrice:        100,
		IsSuspended:         true,
	})

	agent.Deliberate()

	if got := len(agent.Act().Orders); got != 0 {
		t.Fatalf("got %d orders during suspension, want none", got)
	}
}

// TestIndustrialCostCurveRaisesCostAndStopsAtMinIntensity: each investment costs 15 % more and the intensity never falls below its floor.
func TestIndustrialCostCurveRaisesCostAndStopsAtMinIntensity(t *testing.T) {
	agent := NewIndustrial("plant", rand.New(rand.NewSource(1)), "cement", 100, 0.8, 1, 50, 0.1, 0, 0, 1, 0, 0, 0.1, 100)
	agent.SetCostCurve(0.15, 0.7)
	investments := 0
	for turn := 1; turn <= 8; turn++ {
		agent.Perceive(market.MarketView{Turn: turn, CurrentPrice: 90, TurnsPerYear: 50, TurnsUntilSurrender: 40, MyWallet: market.Wallet{Cash: 1e9}})
		agent.Deliberate()
		if agent.Act().InvestmentCost > 0 {
			investments++
		}
	}
	if investments != 4 || math.Abs(agent.intensity-0.7) > 1e-12 {
		t.Fatalf("got %d investments and intensity %v, want 4 and 0.7", investments, agent.intensity)
	}
	if want := 50 * math.Pow(1.15, 4); math.Abs(agent.abatementCost-want) > 1e-9 {
		t.Fatalf("abatement cost %v, want %v", agent.abatementCost, want)
	}
	if agent.GetAvoidedTonsPerYear() != 0 {
		t.Fatalf("avoidable tonnes at the floor: %v, want 0", agent.GetAvoidedTonsPerYear())
	}
}

func TestIndustrialBanksSurplusBelowTheFundamentalValue(t *testing.T) {
	agent := NewIndustrial("plant", rand.New(rand.NewSource(1)), "cement", 100, 0.8, 2, 10, 0.25, 2, 0.2, 0.8, 0.1, 0.5, 0.5, 130)
	agent.Perceive(market.MarketView{
		TurnsPerYear:        10,
		TurnsUntilSurrender: 9,
		CurrentPrice:        50,
		FundamentalValue:    60,
		MyWallet:            market.Wallet{Allowances: 1000},
	})
	agent.Deliberate()
	orders := agent.Act().Orders
	if len(orders) != 1 || orders[0].Side != market.Buy || orders[0].Quantity != 20 || math.Abs(orders[0].Price-55) > 1e-9 {
		t.Fatalf("orders = %+v, want buy 20 (one turn of emissions) at 50 × 1.1", orders)
	}

	agent.Perceive(market.MarketView{
		TurnsPerYear:        10,
		TurnsUntilSurrender: 9,
		CurrentPrice:        70,
		FundamentalValue:    60,
		MyWallet:            market.Wallet{Allowances: 1000},
	})
	agent.Deliberate()
	orders = agent.Act().Orders
	if len(orders) != 1 || orders[0].Side != market.Sell || math.Abs(orders[0].Price-63) > 1e-9 {
		t.Fatalf("orders = %+v, want a sell at 70 × 0.9 above the fundamental value", orders)
	}
}

func TestIndustrialAbatementPathFollowsItsInvestments(t *testing.T) {
	agent := NewIndustrial("plant", rand.New(rand.NewSource(1)), "cement", 100, 0.8, 1, 10, 0.5, 10, 0.1, 1, 0, 0, 0.1, 130)
	agent.SetCostCurve(1, 0.3)
	got := agent.AbatementPath([]float64{15, 15, 25, 25}, 10)
	want := []float64{0, 50, 50, 70}
	for i := range want {
		if math.Abs(got[i]-want[i]) > 1e-9 {
			t.Fatalf("AbatementPath() = %v, want %v (one investment a year, cost doubled each time, intensity never below 0.3)", got, want)
		}
	}
}

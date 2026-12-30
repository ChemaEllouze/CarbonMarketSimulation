package orchestrator

import (
	"math"
	"testing"

	"carbonmarket/agents"
	"carbonmarket/output"
	"carbonmarket/regulator"
	"carbonmarket/scenario"
)

// collectingObserver keeps every report for checks after the run.
type collectingObserver struct {
	reports []output.TurnReport
}

func (c *collectingObserver) OnTurn(r output.TurnReport) { c.reports = append(c.reports, r) }
func (c *collectingObserver) OnEnd()                     {}

// TestReportListsEveryAgentWalletAndYearCap: every agent's wallet and the cap of each year are in each report.
func TestReportListsEveryAgentWalletAndYearCap(t *testing.T) {
	s, err := scenario.LoadFromFile("../scenario/episode-2024-2026-current-market.json")
	if err != nil {
		t.Fatalf("load reference scenario: %v", err)
	}
	wantAgents := s.NbRandomTraders + s.NbTrendFollowers + s.NbMarketMakers
	for _, industrial := range s.Industrials {
		wantAgents += industrial.Count
	}

	observer := &collectingObserver{}
	simulation := NewOrchestrator(s)
	simulation.AddObserver(observer)
	simulation.Run()

	if len(observer.reports) == 0 {
		t.Fatal("no report received")
	}
	for _, report := range observer.reports {
		if len(report.Agents) != wantAgents {
			t.Fatalf("turn %d: %d agent reports, want %d", report.Turn, len(report.Agents), wantAgents)
		}
		seen := map[string]bool{}
		wealthByType := map[string]float64{}
		for _, agent := range report.Agents {
			if seen[agent.Id] {
				t.Fatalf("turn %d: agent %q reported twice", report.Turn, agent.Id)
			}
			seen[agent.Id] = true
			if agent.Type != agents.TypeOf(agent.Id) {
				t.Errorf("turn %d: %s type = %q, want %q", report.Turn, agent.Id, agent.Type, agents.TypeOf(agent.Id))
			}

			want := agent.Cash + float64(agent.Allowances)*report.Quote.Price
			if math.Abs(agent.Wealth-want) > 1e-6 {
				t.Errorf("turn %d: %s wealth = %v, want %v", report.Turn, agent.Id, agent.Wealth, want)
			}
			wealthByType[agent.Type] += agent.Wealth

			if (agent.Type == agents.TypeIndustrial) != (agent.Sector != "") {
				t.Errorf("turn %d: %s (%s) sector = %q", report.Turn, agent.Id, agent.Type, agent.Sector)
			}
		}

		for agentType, total := range wealthByType {
			indicator := report.Indicators[output.IndicatorWealthPrefix+agentType]
			if math.Abs(total-indicator) > 1e-6 {
				t.Errorf("turn %d: wealth of %s = %v, indicator = %v", report.Turn, agentType, total, indicator)
			}
		}
	}
	capOf := regulator.NewRegulator(s, nil)
	for _, report := range observer.reports {
		want := float64(capOf.ComputeCap(report.Year))
		if got := report.Indicators[output.IndicatorYearCap]; got != want {
			t.Errorf("turn %d (year %d): yearCap = %v, want %v", report.Turn, report.Year, got, want)
		}
	}
	if sector := observer.reports[0].Agents[0].Sector; sector != s.Industrials[0].Sector {
		t.Errorf("first industrial sector = %q, want %q", sector, s.Industrials[0].Sector)
	}
}

// debtWatcher records, each turn, the share of industrials without debt when the report is sent.
type debtWatcher struct {
	simulation *Orchestrator
	reports    []output.TurnReport
	debtFree   []float64
}

func (d *debtWatcher) OnTurn(r output.TurnReport) {
	d.reports = append(d.reports, r)
	free := 0
	for _, emitter := range d.simulation.emitters {
		if emitter.GetDebt() == 0 {
			free++
		}
	}
	d.debtFree = append(d.debtFree, float64(free)/float64(len(d.simulation.emitters)))
}
func (d *debtWatcher) OnEnd() {}

// TestReportCarriesComplianceCapTrajectoryAndCountdown: each report carries the compliance rate after a surrender, the cap of every year and the turns left before the surrender.
func TestReportCarriesComplianceCapTrajectoryAndCountdown(t *testing.T) {
	s, err := scenario.LoadFromFile("../scenario/episode-2024-2026-current-market.json")
	if err != nil {
		t.Fatalf("load reference scenario: %v", err)
	}
	s.NbYears = 3
	s.Industrials[0].Count = 3

	simulation := NewOrchestrator(s)
	watcher := &debtWatcher{simulation: simulation}
	simulation.AddObserver(watcher)
	simulation.Run()

	reference := regulator.NewRegulator(s, nil)
	var wantRate float64
	hasRate := false
	for i, report := range watcher.reports {
		position := (report.Turn-1)%s.TurnsPerYear + 1
		if position == s.TurnsPerYear {
			wantRate, hasRate = watcher.debtFree[i], true
		}
		rate, ok := report.Indicators[output.IndicatorCompliance]
		if ok != hasRate {
			t.Fatalf("turn %d: complianceRate present = %v, want %v", report.Turn, ok, hasRate)
		}
		if ok && rate != wantRate {
			t.Fatalf("turn %d: complianceRate %v, want %v", report.Turn, rate, wantRate)
		}
		if len(report.CapByYear) != s.NbYears {
			t.Fatalf("turn %d: %d caps, want %d", report.Turn, len(report.CapByYear), s.NbYears)
		}
		for year, cap := range report.CapByYear {
			if cap != reference.ComputeCap(year+1) {
				t.Fatalf("turn %d: cap of year %d is %d, want %d", report.Turn, year+1, cap, reference.ComputeCap(year+1))
			}
		}
		if got := report.Indicators[output.IndicatorTurnsUntilSurrender]; got != float64(s.TurnsPerYear-position) {
			t.Fatalf("turn %d: turnsUntilSurrender %v, want %d", report.Turn, got, s.TurnsPerYear-position)
		}
	}
	if !hasRate {
		t.Fatal("no surrender happened")
	}
}

// TestMeasureComplianceCountsIndustrialsWithoutDebt: one indebted industrial out of three gives 2/3; with no industrial the rate is unknown.
func TestMeasureComplianceCountsIndustrialsWithoutDebt(t *testing.T) {
	s, err := scenario.LoadFromFile("../scenario/episode-2024-2026-current-market.json")
	if err != nil {
		t.Fatalf("load reference scenario: %v", err)
	}
	s.Industrials = s.Industrials[:1]
	s.Industrials[0].Count = 3
	simulation := NewOrchestrator(s)
	for i, debt := range []int{0, 5, 0} {
		simulation.emitters[i].SetDebt(debt)
	}
	simulation.measureCompliance()
	if !simulation.hasComplianceRate || simulation.complianceRate != 2.0/3.0 {
		t.Fatalf("compliance %v (known %v), want 2/3", simulation.complianceRate, simulation.hasComplianceRate)
	}

	empty := &Orchestrator{}
	empty.measureCompliance()
	if empty.hasComplianceRate {
		t.Fatal("compliance known without any industrial")
	}
}

// Package study answers the project questions with batches of simulations.
package study

import (
	"runtime"
	"sync"

	"carbonmarket/indicators"
	"carbonmarket/orchestrator"
	"carbonmarket/output"
	"carbonmarket/scenario"
)

// Measure names read by the Comparison page.
const (
	MetricCrashes       = "crashes"
	MetricBubbleTurns   = "bubbleTurns"
	MetricMaxDrawdown   = "maxDrawdown"
	MetricVolatility    = "volatility"
	MetricVolume        = "volume"
	MetricSpread        = "spread"
	MetricAveragePrice  = "averagePrice"
	MetricEmissionsCut  = "emissionsCut"
	MetricSuspended     = "suspended"
	MetricComplianceEnd = "complianceEnd"
)

// measurements keeps what a run needs to compute its measures.
type measurements struct {
	prices       []float64
	fundamentals []float64
	volatility   float64
	volTurns     int
	volume       float64
	spread       float64
	spreadTurns  int
	suspended    int
	lastYear     float64
	compliance   float64
}

// OnTurn adds a turn to the measures.
func (m *measurements) OnTurn(r output.TurnReport) {
	m.prices = append(m.prices, r.Quote.Price)
	m.fundamentals = append(m.fundamentals, r.FundamentalValue)
	if len(m.prices) > output.VolatilityWindow {
		m.volatility += r.Indicators[output.IndicatorVolatility]
		m.volTurns++
	}
	m.volume += float64(r.Quote.Volume)
	if spread, ok := r.Indicators[output.IndicatorSpread]; ok && r.Quote.Price > 0 {
		m.spread += spread / r.Quote.Price
		m.spreadTurns++
	}
	if r.IsSuspended {
		m.suspended++
	}
	m.lastYear = r.Indicators[output.IndicatorYearEmissions]
	m.compliance = r.Indicators[output.IndicatorCompliance]
}

// OnEnd does nothing.
func (m *measurements) OnEnd() {}

// metrics computes the measures of a finished run.
func (m *measurements) metrics(s scenario.Scenario) map[string]float64 {
	turns := float64(len(m.prices))
	bubbleTurns := 0
	for _, bubble := range indicators.DetectBubbles(m.prices, m.fundamentals, indicators.BubbleThreshold, indicators.BubbleMinTurns) {
		bubbleTurns += bubble.Duration
	}
	total := 0.0
	for _, price := range m.prices {
		total += price
	}
	result := map[string]float64{
		MetricCrashes:       float64(len(indicators.DetectCrashes(m.prices, indicators.CrashDrop, indicators.CrashMaxTurns))),
		MetricBubbleTurns:   float64(bubbleTurns) / turns,
		MetricMaxDrawdown:   indicators.MaxDrawdown(m.prices),
		MetricVolume:        m.volume / turns,
		MetricAveragePrice:  total / turns,
		MetricSuspended:     float64(m.suspended) / turns,
		MetricComplianceEnd: m.compliance,
	}
	if m.volTurns > 0 {
		result[MetricVolatility] = m.volatility / float64(m.volTurns)
	}
	if m.spreadTurns > 0 {
		result[MetricSpread] = m.spread / float64(m.spreadTurns)
	}
	untouched := 0.0
	for _, group := range s.Industrials {
		untouched += float64(group.Count) * group.Production * group.Intensity
	}
	if untouched > 0 {
		result[MetricEmissionsCut] = 1 - m.lastYear/untouched
	}
	return result
}

// simulate runs a scenario at full speed and returns its measures.
func simulate(s scenario.Scenario) *measurements {
	m := &measurements{}
	simulation := orchestrator.NewOrchestrator(s)
	simulation.AddObserver(m)
	simulation.Run()
	return m
}

// simulateAll runs every scenario in parallel.
func simulateAll(scenarios []scenario.Scenario) []*measurements {
	results := make([]*measurements, len(scenarios))
	slots := make(chan struct{}, runtime.GOMAXPROCS(0))
	var wait sync.WaitGroup
	for i, s := range scenarios {
		wait.Add(1)
		slots <- struct{}{}
		go func() {
			defer wait.Done()
			results[i] = simulate(s)
			<-slots
		}()
	}
	wait.Wait()
	return results
}

// withSeeds returns n copies of a scenario with seeds 1 to n.
func withSeeds(s scenario.Scenario, n int) []scenario.Scenario {
	copies := make([]scenario.Scenario, n)
	for i := range copies {
		copies[i] = s
		copies[i].Seed = int64(i + 1)
	}
	return copies
}

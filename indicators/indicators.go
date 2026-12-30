// Package indicators computes the market indicators (see docs/glossary.md).
package indicators

import (
	"math"

	"carbonmarket/agents"
)

// Return returns the relative price change of the last turn.
func Return(prices []float64) float64 {
	if len(prices) < 2 {
		return 0
	}

	current := prices[len(prices)-1]
	previous := prices[len(prices)-2]

	if previous <= 0 {
		return 0
	}

	return (current - previous) / previous
}

// Volatility returns the standard deviation of the last window returns.
func Volatility(prices []float64, window int) float64 {
	if window < 1 || len(prices) < window+1 {
		return 0
	}

	returns := make([]float64, 0, window)
	for i := len(prices) - window; i < len(prices); i++ {
		returns = append(returns, Return(prices[:i+1]))
	}

	sum := 0.0
	for _, r := range returns {
		sum += r
	}
	mean := sum / float64(window)

	squaredDeviations := 0.0
	for _, r := range returns {
		squaredDeviations += (r - mean) * (r - mean)
	}
	variance := squaredDeviations / float64(window)

	return math.Sqrt(variance)
}

// MaxDrawdown returns the largest relative fall from a peak to a later trough.
func MaxDrawdown(prices []float64) float64 {
	if len(prices) < 2 {
		return 0
	}

	peak := prices[0]
	maxDrawdown := 0.0

	for _, price := range prices[1:] {
		if price > peak {
			peak = price
			continue
		}
		if peak <= 0 {
			continue
		}
		drawdown := (peak - price) / peak
		if drawdown > maxDrawdown {
			maxDrawdown = drawdown
		}
	}

	return maxDrawdown
}

// DeviationFromFundamental returns (price - fundamental) / fundamental, or 0 when the fundamental is not positive.
func DeviationFromFundamental(price, fundamentalValue float64) float64 {
	if fundamentalValue <= 0 {
		return 0
	}

	return (price - fundamentalValue) / fundamentalValue
}

// Fundamental value parameters (R34).
const (
	FundamentalHorizonYears = 60
	FundamentalDiscountRate = 0.05
)

// MSRForecast is what the fundamental value needs to know about the MSR.
type MSRForecast struct {
	Upper, Lower, Reinjection, Reserve int
	Rate                               float64
}

// FundamentalValue returns the price that clears future scarcity, discounted with the Hotelling rule (R34).
func FundamentalValue(emitters []agents.Emitter, circulating, auctionStock int, futureSupply []int, msr MSRForecast, penaltyPerTon float64, turnsLeft, turnsPerYear int) float64 {
	thisYear, perYear := 0.0, 0.0
	for _, emitter := range emitters {
		thisYear += float64(emitter.GetExpectedYearEmissions(turnsLeft) + emitter.GetDebt())
		perYear += float64(emitter.GetExpectedYearEmissions(turnsPerYear) - emitter.GetYearEmissions())
	}
	perYear = math.Max(perYear, 0)
	fraction := 0.0
	if turnsPerYear > 0 {
		fraction = float64(turnsLeft) / float64(turnsPerYear)
	}

	prices := make([]float64, len(futureSupply)+1)
	avoided := make([]float64, len(prices))
	enough := func(p0 float64) bool {
		for year := range prices {
			prices[year] = math.Min(p0*math.Pow(1+FundamentalDiscountRate, float64(year)), penaltyPerTon)
			avoided[year] = 0
		}
		for _, emitter := range emitters {
			for year, tons := range emitter.AbatementPath(prices, turnsPerYear) {
				avoided[year] += tons
			}
		}
		bank := float64(circulating+auctionStock) - thisYear + math.Min(perYear, avoided[0])*fraction
		if bank < 0 && prices[0] < penaltyPerTon {
			return false
		}
		reserve := float64(msr.Reserve)
		for i, issued := range futureSupply {
			supply := float64(issued)
			switch {
			case msr.Rate > 0 && bank > float64(msr.Upper):
				withheld := math.Min(supply, math.Floor(msr.Rate*(bank-float64(msr.Upper))))
				supply -= withheld
				reserve += withheld
			case bank < float64(msr.Lower):
				released := math.Min(float64(msr.Reinjection), reserve)
				supply += released
				reserve -= released
			}
			bank += supply - perYear + math.Min(perYear, avoided[i+1])
			if bank < 0 && prices[i+1] < penaltyPerTon {
				return false
			}
		}
		return true
	}

	if enough(0) {
		return 0
	}
	low, high := 0.0, penaltyPerTon
	for range 40 {
		middle := (low + high) / 2
		if enough(middle) {
			high = middle
		} else {
			low = middle
		}
	}
	return high
}

// Bubble and crash definitions shared by summary.json, the studies and the page (docs/glossary.md):
// a bubble is a price more than 30 % above the fundamental value for 10 turns, a crash a fall of 20 % within 10 turns.
const (
	BubbleThreshold = 0.3
	BubbleMinTurns  = 10
	CrashDrop       = 0.2
	CrashMaxTurns   = 10
)

// Bubble is a run of turns where the price exceeds the fundamental value.
type Bubble struct {
	StartTurn int     `json:"startTurn"`
	Duration  int     `json:"duration"`
	Amplitude float64 `json:"amplitude"`
}

// DetectBubbles returns every bubble of a price history.
func DetectBubbles(prices, fundamentalValues []float64, threshold float64, minDuration int) []Bubble {
	n := min(len(prices), len(fundamentalValues))
	if minDuration < 1 {
		minDuration = 1
	}

	var bubbles []Bubble
	inBubble := false
	start := 0
	amplitude := 0.0

	for i := 0; i <= n; i++ {
		above := false
		deviation := 0.0
		if i < n {
			deviation = DeviationFromFundamental(prices[i], fundamentalValues[i])
			above = fundamentalValues[i] > 0 && deviation > threshold
		}

		if above {
			if !inBubble {
				inBubble = true
				start = i
				amplitude = 0
			}
			amplitude = max(amplitude, deviation)
			continue
		}

		if inBubble {
			duration := i - start
			if duration >= minDuration {
				bubbles = append(bubbles, Bubble{
					StartTurn: start + 1,
					Duration:  duration,
					Amplitude: amplitude,
				})
			}
			inBubble = false
		}
	}

	return bubbles
}

// Crash is a fast price fall.
type Crash struct {
	StartTurn int     `json:"startTurn"`
	Duration  int     `json:"duration"`
	Drop      float64 `json:"drop"`
}

// DetectCrashes returns every crash of a price history.
func DetectCrashes(prices []float64, dropThreshold float64, maxTurns int) []Crash {
	if maxTurns < 2 {
		return nil
	}

	var crashes []Crash
	inCrash := false
	peak := 0
	trough := 0

	for j := 1; j <= len(prices); j++ {
		crashing := false
		windowPeak := -1
		if j < len(prices) {
			for i := max(0, j-maxTurns+1); i < j; i++ {
				if windowPeak == -1 || prices[i] >= prices[windowPeak] {
					windowPeak = i
				}
			}

			if prices[windowPeak] > 0 {
				drop := (prices[windowPeak] - prices[j]) / prices[windowPeak]
				crashing = drop > dropThreshold
			}
		}

		if crashing {
			if !inCrash {
				inCrash = true
				peak = windowPeak
				trough = j
			} else if prices[j] < prices[trough] {
				trough = j
			}
			continue
		}

		if inCrash {
			crashes = append(crashes, Crash{
				StartTurn: peak + 1,
				Duration:  trough - peak,
				Drop:      (prices[peak] - prices[trough]) / prices[peak],
			})
			inCrash = false
		}
	}

	return crashes
}

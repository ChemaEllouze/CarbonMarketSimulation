package study

import (
	"fmt"
	"math"
	"path/filepath"

	"carbonmarket/scenario"
)

// TrendFollowerCounts are the numbers of trend followers tried for each rule.
var TrendFollowerCounts = []int{0, 4, 7, 14}

// Stat is a measure averaged over the seeds.
type Stat struct {
	Mean  float64 `json:"mean"`
	Delta float64 `json:"delta"`
	Clear bool    `json:"clear"`
}

// RuleLevel is the result of a rule for one number of trend followers.
type RuleLevel struct {
	TrendFollowers int             `json:"trendFollowers"`
	Metrics        map[string]Stat `json:"metrics"`
	Price          []float64       `json:"price"`
}

// RuleResult is a rule scenario and its results.
type RuleResult struct {
	Name     string            `json:"name"`
	Scenario scenario.Scenario `json:"scenario"`
	Levels   []RuleLevel       `json:"levels"`
}

// RulesStudy is the answer sent to the Comparison page.
type RulesStudy struct {
	Seeds       int          `json:"seeds"`
	Industrials int          `json:"industrials"`
	Rules       []RuleResult `json:"rules"`
}

// Rules compares the market rules.
func Rules(dir string, seeds int) (RulesStudy, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return RulesStudy{}, err
	}
	if len(paths) == 0 {
		return RulesStudy{}, fmt.Errorf("no rule scenario in %q", dir)
	}
	study := RulesStudy{Seeds: seeds}
	var runs []scenario.Scenario
	for _, path := range paths {
		s, err := scenario.LoadFromFile(path)
		if err != nil {
			return RulesStudy{}, err
		}
		study.Rules = append(study.Rules, RuleResult{Name: s.Name, Scenario: s})
		for _, count := range TrendFollowerCounts {
			s.NbTrendFollowers = count
			runs = append(runs, withSeeds(s, seeds)...)
		}
	}
	for _, group := range study.Rules[0].Scenario.Industrials {
		study.Industrials += group.Count
	}

	results := simulateAll(runs)

	reference := make([][]map[string]float64, len(TrendFollowerCounts))
	for rule := range study.Rules {
		for level, count := range TrendFollowerCounts {
			start := (rule*len(TrendFollowerCounts) + level) * seeds
			group := results[start : start+seeds]
			metrics := make([]map[string]float64, seeds)
			prices := make([][]float64, seeds)
			for i, result := range group {
				metrics[i] = result.metrics(runs[start+i])
				prices[i] = result.prices
			}
			if rule == 0 {
				reference[level] = metrics
			}
			study.Rules[rule].Levels = append(study.Rules[rule].Levels, RuleLevel{
				TrendFollowers: count,
				Metrics:        compare(metrics, reference[level]),
				Price:          quantiles(prices, 0.5),
			})
		}
	}
	return study, nil
}

// compare computes the Stat of each measure against the reference.
func compare(values, reference []map[string]float64) map[string]Stat {
	means := make(map[string][]float64)
	gaps := make(map[string][]float64)
	for i := range values {
		for name, value := range values[i] {
			means[name] = append(means[name], value)
			if base, ok := reference[i][name]; ok {
				gaps[name] = append(gaps[name], value-base)
			}
		}
	}
	stats := make(map[string]Stat)
	for name := range means {
		mean, _ := meanAndError(means[name])
		delta, standardError := meanAndError(gaps[name])
		stats[name] = Stat{Mean: mean, Delta: delta, Clear: math.Abs(delta) > 2*standardError}
	}
	return stats
}

// meanAndError returns the mean and its standard error.
func meanAndError(values []float64) (mean, standardError float64) {
	n := float64(len(values))
	if n == 0 {
		return 0, math.Inf(1)
	}
	for _, value := range values {
		mean += value / n
	}
	if n < 2 {
		return mean, math.Inf(1)
	}
	variance := 0.0
	for _, value := range values {
		variance += (value - mean) * (value - mean) / (n - 1)
	}
	return mean, math.Sqrt(variance / n)
}

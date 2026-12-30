package study

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"carbonmarket/scenario"
)

// TestMain: runs the tests from the project root, where scenarios find data/eua_prices.csv.
func TestMain(m *testing.M) {
	if err := os.Chdir(".."); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

const rulesDir = "scenario/rules"

// TestRuleScenariosOnlyDifferByTheirRule: two rule markets are comparable only if the rule is the only difference.
func TestRuleScenariosOnlyDifferByTheirRule(t *testing.T) {
	paths, _ := filepath.Glob(filepath.Join(rulesDir, "*.json"))
	if len(paths) < 2 {
		t.Fatalf("%d rule scenarios in %s, want at least 2", len(paths), rulesDir)
	}
	var reference scenario.Scenario
	for i, path := range paths {
		s, err := scenario.LoadFromFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 && (s.Name != "no-rule" || s.TestedRules != scenario.TestedRulesParams{}) {
			t.Errorf("%s: first file must be the market without any rule", path)
		}
		s.Name, s.TestedRules, s.MSR = "", scenario.TestedRulesParams{}, scenario.MSRParams{}
		if i == 0 {
			reference = s
		} else if !reflect.DeepEqual(s, reference) {
			t.Errorf("%s differs from the reference by more than its rule", path)
		}
	}
}

// TestRulesComparesEachRuleWithTheReference: each rule has a result per trend-follower count, the reference has no gap with itself, and the result is reproducible.
func TestRulesComparesEachRuleWithTheReference(t *testing.T) {
	first, err := Rules(rulesDir, 3)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Rules(rulesDir, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Error("two identical studies gave different results")
	}
	if first.Industrials != 7 {
		t.Errorf("Industrials = %d, want 7", first.Industrials)
	}
	for _, rule := range first.Rules {
		if len(rule.Levels) != len(TrendFollowerCounts) {
			t.Fatalf("%s: %d levels, want %d", rule.Name, len(rule.Levels), len(TrendFollowerCounts))
		}
		last := rule.Levels[len(rule.Levels)-1]
		if len(last.Price) != 250 {
			t.Errorf("%s: %d prices, want 250", rule.Name, len(last.Price))
		}
		suspended := last.Metrics[MetricSuspended].Mean
		if rule.Name == "no-rule" {
			for name, stat := range last.Metrics {
				if stat.Delta != 0 || stat.Clear {
					t.Errorf("reference %s = %+v, want no difference with itself", name, stat)
				}
			}
			if suspended != 0 {
				t.Errorf("market without rule suspended %v of the time", suspended)
			}
		}
		if rule.Name == "circuit-breaker" && suspended == 0 {
			t.Error("the circuit breaker never trips: the rule is not tested")
		}
	}
	if _, err := Rules(t.TempDir(), 3); err == nil {
		t.Error("Rules(empty folder) error = nil")
	}
}

// TestCompareSeparatesClearEffectsFromNoise: a gap of the same sign on every seed is clear; a gap that changes sign is not.
func TestCompareSeparatesClearEffectsFromNoise(t *testing.T) {
	reference := []map[string]float64{{"a": 10, "b": 10}, {"a": 20, "b": 20}, {"a": 30, "b": 30}}
	values := []map[string]float64{{"a": 8, "b": 15}, {"a": 18, "b": 14}, {"a": 28, "b": 31}}
	stats := compare(values, reference)
	if got := stats["a"]; math.Abs(got.Mean-18) > 1e-9 || math.Abs(got.Delta+2) > 1e-9 || !got.Clear {
		t.Errorf("steady effect = %+v, want mean 18, delta -2, clear", got)
	}
	if stats["b"].Clear {
		t.Errorf("noise = %+v, want not clear", stats["b"])
	}
	delete(values[0], "a")
	if got := compare(values, reference)["a"]; math.Abs(got.Mean-23) > 1e-9 || math.Abs(got.Delta+2) > 1e-9 {
		t.Errorf("with a missing value = %+v, want mean 23, delta -2", got)
	}
}

// TestEpisodesFollowTheRealPrice: each episode follows the real price, and except 2018 is much closer to it than its control.
func TestEpisodesFollowTheRealPrice(t *testing.T) {
	episodes, err := Episodes("scenario", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(episodes) != 5 {
		t.Fatalf("%d episodes, want 5", len(episodes))
	}
	for _, episode := range episodes {
		if episode.Correlation < 0.7 {
			t.Errorf("%s: correlation %.2f, want at least 0.7", episode.Name, episode.Correlation)
		}
		if episode.Name != "episode-2018-msr" && episode.Error > episode.ControlError*2/3 {
			t.Errorf("%s: error %.1f €, control %.1f €", episode.Name, episode.Error, episode.ControlError)
		}
	}
}

// TestRealPricesFollowDates: turn 1 takes the price of the start date and turn 51 the price one year later.
func TestRealPricesFollowDates(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("prices.csv", []byte("date,price\n2005-01-03,8\n2005-12-30,20\n2006-01-02,21\n2006-01-09,22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := scenario.Scenario{NbYears: 2, TurnsPerYear: 50, RealData: scenario.RealDataParams{PriceFile: "prices.csv", StartDate: "2005-01-03"}}
	dates, prices, err := RealPrices(s)
	if err != nil {
		t.Fatal(err)
	}
	if len(prices) != 51 || len(dates) != 51 || prices[0] != 8 || prices[49] != 8 || prices[50] != 21 {
		t.Fatalf("%d dates, prices = %v", len(dates), prices)
	}
	if dates[0] != "2005-01-03" || dates[50] != "2006-01-03" {
		t.Errorf("dates of turns 1 and 51 = %s, %s", dates[0], dates[50])
	}

	s.RealData = scenario.RealDataParams{}
	if _, prices, err := RealPrices(s); prices != nil || err != nil {
		t.Errorf("no price file: prices = %v, error = %v, want nothing", prices, err)
	}
	for _, real := range []scenario.RealDataParams{
		{PriceFile: "prices.csv", StartDate: "2004-01-01"},
		{PriceFile: "prices.csv", StartDate: "2030-01-01"},
		{PriceFile: "absent.csv", StartDate: "2005-01-03"},
		{PriceFile: "../prices.csv", StartDate: "2005-01-03"},
		{PriceFile: "/etc/passwd", StartDate: "2005-01-03"},
	} {
		s.RealData = real
		if _, _, err := RealPrices(s); err == nil {
			t.Errorf("%+v: error = nil", real)
		}
	}
}

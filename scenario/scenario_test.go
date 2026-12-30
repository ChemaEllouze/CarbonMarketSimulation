package scenario

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validScenarioJSON = `{
  "name": "test",
  "seed": 42,
  "nbYears": 2,
  "initialPrice": 25,
  "industrials": [{
    "count": 1,
    "sector": "cement",
    "production": 1000000,
    "benchmark": 0.656,
    "intensity": 0.81,
    "abatementCost": 60,
    "reductionPerInvestment": 0.05,
    "investmentDelay": 250,
    "minBuyShare": 0.01,
    "maxBuyShare": 0.2,
    "minUrgency": 0,
    "maxUrgency": 0.05,
    "sellShare": 0.1,
    "initialCash": 50000000,
    "initialAllowances": 0
  }],
  "nbRandomTraders": 1,
  "randomTrader": {
    "maxPriceDeviation": 0.02,
    "maxQuantity": 5,
    "initialCash": 100000,
    "initialAllowances": 100
  },
  "cap": {
    "trajectory": "linear",
    "initialCap": 4000000,
    "reductionRate": 0.022,
    "freeAllocationShare": 0.4
  },
  "auctions": {"mode": "computed", "interval": 5},
  "msr": {
    "upperThreshold": 833000,
    "lowerThreshold": 400000,
    "withdrawalRate": 0.24,
    "reinjectionAmount": 100000,
    "initialReserve": 0
  },
  "shock": {"start": 0, "end": 0, "magnitude": 0},
  "testedRules": {"feeRate": 0},
  "realData": {"priceFile": "", "startDate": ""}
}`

func TestLoadFromFileAppliesDefaultsAndDecodesFields(t *testing.T) {
	path := writeScenario(t, validScenarioJSON)

	got, err := LoadFromFile(path)
	if err != nil {
		t.Fatalf("LoadFromFile() error = %v", err)
	}
	if got.TurnsPerYear != 50 {
		t.Errorf("TurnsPerYear = %d, want 50", got.TurnsPerYear)
	}
	if got.PenaltyPerTon != 100 {
		t.Errorf("PenaltyPerTon = %v, want 100", got.PenaltyPerTon)
	}
	if got.Industrials[0].Sector != "cement" || got.Industrials[0].Production != 1000000 {
		t.Errorf("industrial params not decoded correctly: %+v", got.Industrials[0])
	}
	if got.RandomTrader.MaxQuantity != 5 || got.Auctions.Interval != 5 {
		t.Errorf("nested scenario params not decoded correctly: %+v", got)
	}
}

func TestLoadFromFileAllowsExplicitDefaultsToBeOverridden(t *testing.T) {
	json := strings.Replace(validScenarioJSON, `"nbYears": 2,`, `"nbYears": 2, "turnsPerYear": 10, "penaltyPerTon": 125,`, 1)
	got, err := LoadFromFile(writeScenario(t, json))
	if err != nil {
		t.Fatalf("LoadFromFile() error = %v", err)
	}
	if got.TurnsPerYear != 10 || got.PenaltyPerTon != 125 {
		t.Errorf("explicit values were not preserved: turnsPerYear=%d penaltyPerTon=%v", got.TurnsPerYear, got.PenaltyPerTon)
	}
}

func TestLoadFromFileRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name string
		json string
	}{
		{name: "malformed JSON", json: `{"name":`},
		{name: "unknown nested field", json: strings.Replace(validScenarioJSON, `"interval": 5`, `"interval": 5, "intrval": 2`, 1)},
		{name: "missing required name", json: strings.Replace(validScenarioJSON, `"name": "test",`, "", 1)},
		{name: "invalid auction interval", json: strings.Replace(validScenarioJSON, `"interval": 5`, `"interval": 0`, 1)},
		{name: "invalid trajectory", json: strings.Replace(validScenarioJSON, `"trajectory": "linear"`, `"trajectory": "unsupported"`, 1)},
		{name: "null default field", json: strings.Replace(validScenarioJSON, `"nbYears": 2,`, `"nbYears": 2, "turnsPerYear": null,`, 1)},
		{name: "multiple JSON values", json: validScenarioJSON + `{}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := LoadFromFile(writeScenario(t, test.json)); err == nil {
				t.Fatal("LoadFromFile() error = nil, want an error")
			}
		})
	}
}

func TestLoadFromFileRejectsNegativeDefaults(t *testing.T) {
	json := strings.Replace(validScenarioJSON, `"nbYears": 2,`, `"nbYears": 2, "turnsPerYear": 0,`, 1)
	if _, err := LoadFromFile(writeScenario(t, json)); err == nil {
		t.Fatal("LoadFromFile() error = nil, want invalid turnsPerYear error")
	}
}

func writeScenario(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "scenario.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write scenario: %v", err)
	}
	return path
}

// TestShippedScenariosAreValid: every scenario of this folder loads, since the server loads them at start-up.
func TestShippedScenariosAreValid(t *testing.T) {
	names, err := filepath.Glob("*.json")
	if err != nil || len(names) == 0 {
		t.Fatalf("no shipped scenario found: %v", err)
	}
	for _, name := range names {
		if _, err := LoadFromFile(name); err != nil {
			t.Errorf("LoadFromFile(%q) error = %v", name, err)
		}
	}

	s, err := LoadFromFile("crisis-and-reform.json")
	if err != nil {
		t.Fatal(err)
	}
	if s.Shock.Magnitude <= 0 || !s.TestedRules.CircuitBreaker.Enabled || s.MSR.InitialReserve <= 0 {
		t.Errorf("crisis-and-reform must enable the shock, the circuit breaker and an MSR reserve: %+v %+v %+v", s.Shock, s.TestedRules.CircuitBreaker, s.MSR)
	}
	sectors := map[string]bool{}
	for _, industrial := range s.Industrials {
		sectors[industrial.Sector] = true
	}
	if len(sectors) < 5 {
		t.Errorf("crisis-and-reform has %d sectors, want at least 5", len(sectors))
	}
}

// TestParseNamesTheInvalidField: each error names the wrong parameter, so the page shows it next to the field.
func TestParseNamesTheInvalidField(t *testing.T) {
	base, err := os.ReadFile("crisis-and-reform.json")
	if err != nil {
		t.Fatal(err)
	}
	industrial := func(scenario map[string]any, index int) map[string]any {
		return scenario["industrials"].([]any)[index].(map[string]any)
	}
	section := func(scenario map[string]any, name string) map[string]any {
		return scenario[name].(map[string]any)
	}
	cases := []struct {
		field  string
		change func(map[string]any)
	}{
		{"name", func(s map[string]any) { s["name"] = "  " }},
		{"nbYears", func(s map[string]any) { s["nbYears"] = 0 }},
		{"initialPrice", func(s map[string]any) { s["initialPrice"] = -1 }},
		{"industrials[2].intensity", func(s map[string]any) { industrial(s, 2)["intensity"] = 0 }},
		{"industrials[0].abatementCost", func(s map[string]any) { industrial(s, 0)["abatementCost"] = -5 }},
		{"industrials[1].maxBuyShare", func(s map[string]any) { industrial(s, 1)["minBuyShare"], industrial(s, 1)["maxBuyShare"] = 0.6, 0.5 }},
		{"industrials[0].initialAllowances", func(s map[string]any) { industrial(s, 0)["initialAllowances"] = -1 }},
		{"nbTrendFollowers", func(s map[string]any) { s["nbTrendFollowers"] = -1 }},
		{"trendFollower.quantity", func(s map[string]any) { section(s, "trendFollower")["quantity"] = 0 }},
		{"marketMaker.targetStock", func(s map[string]any) { section(s, "marketMaker")["targetStock"] = -1 }},
		{"cap.reductionRate", func(s map[string]any) { section(s, "cap")["reductionRate"] = 1.5 }},
		{"msr.upperThreshold", func(s map[string]any) { section(s, "msr")["upperThreshold"] = 100 }},
		{"shock.end", func(s map[string]any) { section(s, "shock")["end"] = 251 }},
		{"shock.start", func(s map[string]any) { section(s, "shock")["start"] = 0 }},
		{"testedRules.circuitBreaker.suspensionDuration", func(s map[string]any) {
			section(s, "testedRules")["circuitBreaker"].(map[string]any)["suspensionDuration"] = 0
		}},
		{"realData.startDate", func(s map[string]any) {
			s["realData"] = map[string]any{"priceFile": "data/eua_prices.csv", "startDate": "11/12/2026"}
		}},
		{"shock.magnitude", func(s map[string]any) { section(s, "shock")["magnitude"] = "beaucoup" }},
		{"industrials[3].production", func(s map[string]any) { industrial(s, 3)["production"] = "beaucoup" }},
		{"amplitude", func(s map[string]any) { section(s, "shock")["amplitude"] = 0.2 }},
		{"turnsPerYear", func(s map[string]any) { s["turnsPerYear"] = nil }},
	}

	for _, c := range cases {
		t.Run(c.field, func(t *testing.T) {
			var decoded map[string]any
			if err := json.Unmarshal(base, &decoded); err != nil {
				t.Fatal(err)
			}
			c.change(decoded)
			data, err := json.Marshal(decoded)
			if err != nil {
				t.Fatal(err)
			}

			_, err = Parse(data)
			var fieldError *FieldError
			if !errors.As(err, &fieldError) {
				t.Fatalf("Parse() error = %v, want a FieldError", err)
			}
			if fieldError.Field != c.field || fieldError.Message == "" {
				t.Errorf("FieldError = {%q, %q}, want field %q with a message", fieldError.Field, fieldError.Message, c.field)
			}
		})
	}
}

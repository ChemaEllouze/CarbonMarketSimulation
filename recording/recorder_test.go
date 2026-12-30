package recording

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"carbonmarket/market"
	"carbonmarket/output"
	"carbonmarket/scenario"
)

// TestResultDirName: the folder name of a simulation (D18).
func TestResultDirName(t *testing.T) {
	tests := []struct {
		name     string
		scenario scenario.Scenario
		start    time.Time
		want     string
	}{
		{
			name:     "example of the coding rules",
			scenario: scenario.Scenario{Name: "reference", Seed: 42},
			start:    time.Date(2026, 11, 21, 15, 42, 0, 0, time.UTC),
			want:     "2026-11-21_15h42_reference_seed42",
		},
		{
			name:     "leading zeros in date and time",
			scenario: scenario.Scenario{Name: "reference", Seed: 1},
			start:    time.Date(2026, 5, 7, 9, 3, 0, 0, time.UTC),
			want:     "2026-05-07_09h03_reference_seed1",
		},
		{
			name:     "space and slash replaced by dashes",
			scenario: scenario.Scenario{Name: "test MSR/2018", Seed: 7},
			start:    time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC),
			want:     "2026-12-09_10h00_test-MSR-2018_seed7",
		},
		{
			name:     "dashes and underscores kept",
			scenario: scenario.Scenario{Name: "crash_2006-v2", Seed: 3},
			start:    time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC),
			want:     "2026-12-09_10h00_crash_2006-v2_seed3",
		},
		{
			name:     "accented letters replaced",
			scenario: scenario.Scenario{Name: "crise_économique", Seed: 5},
			start:    time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC),
			want:     "2026-12-09_10h00_crise_-conomique_seed5",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resultDirName(tt.scenario, tt.start)
			if got != tt.want {
				t.Errorf("resultDirName() = %q, want %q", got, tt.want)
			}
		})
	}
}

// testScenario is a small complete scenario for the Recorder tests.
func testScenario() scenario.Scenario {
	return scenario.Scenario{
		Name:          "reference",
		Seed:          42,
		NbYears:       2,
		TurnsPerYear:  250,
		InitialPrice:  25,
		PenaltyPerTon: 100,
		Industrials: []scenario.IndustrialParams{{
			Count: 2, Sector: "cement", Production: 1000000, Benchmark: 0.656,
			Intensity: 0.81, AbatementCost: 60, InitialCash: 5e7,
		}},
		NbRandomTraders: 3,
		RandomTrader:    scenario.RandomTraderParams{MaxPriceDeviation: 0.02, MaxQuantity: 5},
		Cap:             scenario.CapParams{Trajectory: scenario.TrajectoryLinear, InitialCap: 4000000, ReductionRate: 0.022, FreeAllocationShare: 0.4},
		Auctions:        scenario.AuctionParams{Mode: scenario.AuctionModeRealData, Interval: 5, RealVolumes: map[int]int{1: 120000, 2: 115000}},
		TestedRules:     scenario.TestedRulesParams{FeeRate: 0.01},
	}
}

// testStart is a fixed start time, so the folder name is known.
var testStart = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

// closeRecorder closes the files at the end of a test so t.TempDir can remove them.
func closeRecorder(t *testing.T, r *Recorder) {
	t.Helper()
	t.Cleanup(func() { r.OnEnd() })
}

// TestNewRecorderCreatesFolderAndFiles: NewRecorder creates the folder and every file (UC9, D18).
func TestNewRecorderCreatesFolderAndFiles(t *testing.T) {
	baseDir := filepath.Join(t.TempDir(), "results")

	r, err := NewRecorder(baseDir, testScenario(), testStart)
	if err != nil {
		t.Fatalf("NewRecorder() error = %v", err)
	}
	closeRecorder(t, r)

	wantDir := filepath.Join(baseDir, "2026-12-09_10h00_reference_seed42")
	if r.outputDir != wantDir {
		t.Errorf("outputDir = %q, want %q", r.outputDir, wantDir)
	}

	for _, file := range []string{ParamsFile, TicksFile, TradesFile} {
		if _, err := os.Stat(filepath.Join(wantDir, file)); err != nil {
			t.Errorf("%s not created: %v", file, err)
		}
	}

	headers := map[string]string{
		TicksFile:  "turn,year,price,volume,bestBid,bestAsk,spread,fundamentalValue,volatility,circulatingAllowances,msrReserve,isSuspended,rejectedOrders\n",
		TradesFile: "turn,buyer,seller,price,quantity\n",
	}
	for file, want := range headers {
		data, err := os.ReadFile(filepath.Join(wantDir, file))
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		if string(data) != want {
			t.Errorf("%s = %q, want only the header %q", file, data, want)
		}
	}
}

// TestNewRecorderParamsRoundTrip: params.json reruns the same simulation (R3, D18).
func TestNewRecorderParamsRoundTrip(t *testing.T) {
	want := testScenario()
	r, err := NewRecorder(t.TempDir(), want, testStart)
	if err != nil {
		t.Fatalf("NewRecorder() error = %v", err)
	}
	closeRecorder(t, r)

	data, err := os.ReadFile(filepath.Join(r.outputDir, ParamsFile))
	if err != nil {
		t.Fatalf("read %s: %v", ParamsFile, err)
	}
	var got scenario.Scenario
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode %s: %v", ParamsFile, err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("params.json decodes to %+v, want %+v", got, want)
	}
}

// TestNewRecorderNumbersExistingFolder: a saved simulation is never overwritten; a second run in the same minute gets a number (D18).
func TestNewRecorderNumbersExistingFolder(t *testing.T) {
	baseDir := t.TempDir()
	first, err := NewRecorder(baseDir, testScenario(), testStart)
	if err != nil {
		t.Fatalf("first NewRecorder() error = %v", err)
	}
	closeRecorder(t, first)
	before := readFile(t, first, ParamsFile)

	other := testScenario()
	other.NbYears = 5
	for _, suffix := range []string{"_2", "_3"} {
		next, err := NewRecorder(baseDir, other, testStart)
		if err != nil {
			t.Fatalf("NewRecorder() for folder %s error = %v", suffix, err)
		}
		closeRecorder(t, next)
		if want := first.outputDir + suffix; next.outputDir != want {
			t.Errorf("outputDir = %q, want %q", next.outputDir, want)
		}
		if readFile(t, next, ParamsFile) == before {
			t.Errorf("folder %s holds the first scenario, want its own", suffix)
		}
	}

	if readFile(t, first, ParamsFile) != before {
		t.Errorf("first params.json was modified by the next recorders")
	}
}

// TestCreateSimulationFolderReportsOtherErrors: only a taken name makes it try the next number.
func TestCreateSimulationFolderReportsOtherErrors(t *testing.T) {
	folder, err := createSimulationFolder(filepath.Join(t.TempDir(), "missing", "run"))
	if !errors.Is(err, os.ErrNotExist) || folder != "" {
		t.Errorf("createSimulationFolder() = %q, %v, want an os.ErrNotExist error", folder, err)
	}
}

// readFile reads a file of the simulation folder or stops the test.
func readFile(t *testing.T, r *Recorder, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(r.outputDir, name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(data)
}

// TestOnTurnWritesTicksAndTrades: each turn adds a line to ticks.csv and each trade a line to trades.csv (D18).
func TestOnTurnWritesTicksAndTrades(t *testing.T) {
	r, err := NewRecorder(t.TempDir(), testScenario(), testStart)
	if err != nil {
		t.Fatalf("NewRecorder() error = %v", err)
	}
	closeRecorder(t, r)

	r.OnTurn(output.TurnReport{
		Turn:  1,
		Year:  1,
		Quote: market.Quote{Turn: 1, Price: 81.5, Volume: 12},
		Trades: []market.Trade{
			{Turn: 1, Buyer: "industrial-1", Seller: "trend-1", Price: 81, Quantity: 4},
			{Turn: 1, Buyer: "industrial-1", Seller: "random-2", Price: 81.5, Quantity: 8},
		},
		LastBids: []market.Order{
			{AgentId: "industrial-1", Side: market.Buy, Price: 82, Quantity: 12},
			{AgentId: "random-3", Side: market.Buy, Price: 79, Quantity: 2},
		},
		LastAsks:              []market.Order{},
		FundamentalValue:      60,
		CirculatingAllowances: 1500,
		Indicators: map[string]float64{
			output.IndicatorSpread:         -1.5,
			output.IndicatorVolatility:     0.0125,
			output.IndicatorMSRReserve:     2000,
			output.IndicatorRejectedOrders: 3,
		},
	})
	r.OnTurn(output.TurnReport{
		Turn:                  2,
		Year:                  1,
		Quote:                 market.Quote{Turn: 2, Price: 81.5, Volume: 0},
		FundamentalValue:      60,
		CirculatingAllowances: 1500,
		IsSuspended:           true,
	})

	wantTicks := "turn,year,price,volume,bestBid,bestAsk,spread,fundamentalValue,volatility,circulatingAllowances,msrReserve,isSuspended,rejectedOrders\n" +
		"1,1,81.5,12,82,0,-1.5,60,0.0125,1500,2000,false,3\n" +
		"2,1,81.5,0,0,0,,60,0,1500,0,true,0\n"
	if got := readFile(t, r, TicksFile); got != wantTicks {
		t.Errorf("ticks.csv =\n%s\nwant\n%s", got, wantTicks)
	}

	wantTrades := "turn,buyer,seller,price,quantity\n" +
		"1,industrial-1,trend-1,81,4\n" +
		"1,industrial-1,random-2,81.5,8\n"
	if got := readFile(t, r, TradesFile); got != wantTrades {
		t.Errorf("trades.csv =\n%s\nwant\n%s", got, wantTrades)
	}

	if err := r.Err(); err != nil {
		t.Errorf("Err() = %v, want nil", err)
	}
}

// TestOnTurnKeepsSeriesForSummary: OnTurn keeps what summary.json needs.
func TestOnTurnKeepsSeriesForSummary(t *testing.T) {
	r, err := NewRecorder(t.TempDir(), testScenario(), testStart)
	if err != nil {
		t.Fatalf("NewRecorder() error = %v", err)
	}
	closeRecorder(t, r)

	lastIndicators := map[string]float64{output.IndicatorInterventions: 4}
	r.OnTurn(output.TurnReport{Turn: 1, Quote: market.Quote{Price: 80, Volume: 5}, FundamentalValue: 50})
	r.OnTurn(output.TurnReport{Turn: 2, Quote: market.Quote{Price: 90, Volume: 0}, FundamentalValue: 55})
	r.OnTurn(output.TurnReport{Turn: 3, Quote: market.Quote{Price: 85, Volume: 7}, FundamentalValue: 60, Indicators: lastIndicators})
	lastIndicators[output.IndicatorInterventions] = 99

	if want := []float64{80, 90, 85}; !reflect.DeepEqual(r.prices, want) {
		t.Errorf("prices = %v, want %v", r.prices, want)
	}
	if want := []float64{50, 55, 60}; !reflect.DeepEqual(r.fundamentalValues, want) {
		t.Errorf("fundamentalValues = %v, want %v", r.fundamentalValues, want)
	}
	if r.totalVolume != 12 {
		t.Errorf("totalVolume = %d, want 12", r.totalVolume)
	}
	if got := r.lastIndicators[output.IndicatorInterventions]; got != 4 {
		t.Errorf("lastIndicators[interventions] = %v, want 4 (a copy of the last turn)", got)
	}
}

// readSummary decodes summary.json as a Summary and as raw JSON, to check values and shape.
func readSummary(t *testing.T, r *Recorder) (Summary, map[string]json.RawMessage) {
	t.Helper()
	data := []byte(readFile(t, r, SummaryFile))
	var summary Summary
	if err := json.Unmarshal(data, &summary); err != nil {
		t.Fatalf("decode %s: %v", SummaryFile, err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("decode %s fields: %v", SummaryFile, err)
	}
	return summary, raw
}

// TestOnEndWritesSummary: summary.json sums up the simulation (UC9, D18).
func TestOnEndWritesSummary(t *testing.T) {
	r, err := NewRecorder(t.TempDir(), testScenario(), testStart)
	if err != nil {
		t.Fatalf("NewRecorder() error = %v", err)
	}
	for i, price := range []float64{100, 110, 80, 85} {
		r.OnTurn(output.TurnReport{
			Turn:             i + 1,
			Year:             1,
			Quote:            market.Quote{Turn: i + 1, Price: price, Volume: 5},
			FundamentalValue: 90,
			Indicators: map[string]float64{
				output.IndicatorInterventions: 2,
				output.IndicatorCompliance:    0.75,
				output.IndicatorVolatility:    0.1,
				"wealth.industrial":           1e6,
				"wealth.trend":                5000,
			},
		})
	}
	r.OnEnd()
	r.OnEnd()

	if err := r.Err(); err != nil {
		t.Fatalf("Err() = %v, want nil", err)
	}

	summary, raw := readSummary(t, r)
	if summary.FinalPrice != 85 {
		t.Errorf("finalPrice = %v, want 85", summary.FinalPrice)
	}
	if summary.TotalVolume != 20 {
		t.Errorf("totalVolume = %v, want 20", summary.TotalVolume)
	}
	if want := 30.0 / 110.0; math.Abs(summary.MaxDrawdown-want) > 1e-9 {
		t.Errorf("maxDrawdown = %v, want %v", summary.MaxDrawdown, want)
	}
	if len(summary.Crashes) != 1 || summary.Crashes[0].StartTurn != 2 || summary.Crashes[0].Duration != 1 {
		t.Errorf("crashes = %+v, want one crash starting at turn 2 lasting 1 turn", summary.Crashes)
	}
	if got := string(raw["bubbles"]); got != "[]" {
		t.Errorf("bubbles in file = %s, want []", got)
	}
	if summary.Interventions != 2 || summary.ComplianceRate != 0.75 {
		t.Errorf("interventions, complianceRate = %v, %v, want 2, 0.75", summary.Interventions, summary.ComplianceRate)
	}
	wantWealth := map[string]float64{"industrial": 1e6, "trend": 5000}
	if !reflect.DeepEqual(summary.WealthByType, wantWealth) {
		t.Errorf("wealthByType = %v, want %v", summary.WealthByType, wantWealth)
	}
}

// TestOnEndWithoutTurns: a run stopped before the first turn still writes a valid summary.json.
func TestOnEndWithoutTurns(t *testing.T) {
	r, err := NewRecorder(t.TempDir(), testScenario(), testStart)
	if err != nil {
		t.Fatalf("NewRecorder() error = %v", err)
	}
	r.OnEnd()

	if err := r.Err(); err != nil {
		t.Fatalf("Err() = %v, want nil", err)
	}
	summary, raw := readSummary(t, r)
	if summary.FinalPrice != 0 || summary.TotalVolume != 0 || summary.MaxDrawdown != 0 {
		t.Errorf("summary = %+v, want zero values", summary)
	}
	for field, want := range map[string]string{"bubbles": "[]", "crashes": "[]", "wealthByType": "{}"} {
		if got := string(raw[field]); got != want {
			t.Errorf("%s in file = %s, want %s", field, got, want)
		}
	}
}

// TestErrReportsWriteFailure: a failed write is reported by Err (UC9).
func TestErrReportsWriteFailure(t *testing.T) {
	r, err := NewRecorder(t.TempDir(), testScenario(), testStart)
	if err != nil {
		t.Fatalf("NewRecorder() error = %v", err)
	}
	r.OnTurn(output.TurnReport{Turn: 1, Quote: market.Quote{Price: 80}})
	if err := r.Err(); err != nil {
		t.Fatalf("Err() before the failure = %v, want nil", err)
	}

	r.outputDir = filepath.Join(r.outputDir, "missing")
	r.OnEnd()

	if err := r.Err(); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Err() = %v, want an os.ErrNotExist error", err)
	}
}

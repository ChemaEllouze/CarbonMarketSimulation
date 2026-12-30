// Package recording writes each simulation to results/ (UC9, D18).
package recording

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"carbonmarket/indicators"
	"carbonmarket/output"
	"carbonmarket/scenario"
)

// CSV headers (D18).
var (
	TicksHeader = []string{
		"turn", "year", "price", "volume", "bestBid", "bestAsk", "spread",
		"fundamentalValue", "volatility", "circulatingAllowances",
		"msrReserve", "isSuspended", "rejectedOrders",
	}
	TradesHeader = []string{"turn", "buyer", "seller", "price", "quantity"}
)

// Recorder is an output.Observer.
var _ output.Observer = (*Recorder)(nil)

// Result file names (D18).
const (
	ParamsFile  = "params.json"
	TicksFile   = "ticks.csv"
	TradesFile  = "trades.csv"
	SummaryFile = "summary.json"
)

// Recorder writes a simulation to disk.
type Recorder struct {
	outputDir         string
	scenario          scenario.Scenario
	ticksFile         *os.File
	tradesFile        *os.File
	ticks             *csv.Writer
	trades            *csv.Writer
	prices            []float64
	fundamentalValues []float64
	totalVolume       int
	lastIndicators    map[string]float64
	err               error
}

// resultDirName returns YYYY-MM-DD_HHhMM_<name>_seed<seed> (D18).
func resultDirName(s scenario.Scenario, start time.Time) string {
	date := start.Format("2006-01-02_15h04")

	name := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, s.Name)

	return fmt.Sprintf("%s_%s_seed%d", date, name, s.Seed)
}

// createSimulationFolder creates a new folder, numbered when the name is taken.
func createSimulationFolder(path string) (string, error) {
	folder := path
	for number := 2; ; number++ {
		err := os.Mkdir(folder, 0o755)
		if err == nil {
			return folder, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("create simulation folder %q: %w", folder, err)
		}
		folder = fmt.Sprintf("%s_%d", path, number)
	}
}

// NewRecorder creates the folder and files of a simulation (UC9, D18).
func NewRecorder(baseDir string, s scenario.Scenario, start time.Time) (*Recorder, error) {
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return nil, fmt.Errorf("create results folder %q: %w", baseDir, err)
	}

	outputDir, err := createSimulationFolder(filepath.Join(baseDir, resultDirName(s, start)))
	if err != nil {
		return nil, err
	}

	params, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", ParamsFile, err)
	}
	paramsPath := filepath.Join(outputDir, ParamsFile)
	if err := os.WriteFile(paramsPath, append(params, '\n'), 0o644); err != nil {
		return nil, fmt.Errorf("write %q: %w", paramsPath, err)
	}

	ticksPath := filepath.Join(outputDir, TicksFile)
	ticksFile, err := os.Create(ticksPath)
	if err != nil {
		return nil, fmt.Errorf("create %q: %w", ticksPath, err)
	}
	tradesPath := filepath.Join(outputDir, TradesFile)
	tradesFile, err := os.Create(tradesPath)
	if err != nil {
		ticksFile.Close()
		return nil, fmt.Errorf("create %q: %w", tradesPath, err)
	}

	r := &Recorder{
		outputDir:  outputDir,
		scenario:   s,
		ticksFile:  ticksFile,
		tradesFile: tradesFile,
		ticks:      csv.NewWriter(ticksFile),
		trades:     csv.NewWriter(tradesFile),
	}
	r.ticks.Write(TicksHeader)
	r.trades.Write(TradesHeader)
	r.ticks.Flush()
	r.trades.Flush()
	if err := errors.Join(r.ticks.Error(), r.trades.Error()); err != nil {
		ticksFile.Close()
		tradesFile.Close()
		return nil, fmt.Errorf("write CSV headers in %q: %w", outputDir, err)
	}
	return r, nil
}

// OnTurn records a turn report (UC9, R35, D18).
func (r *Recorder) OnTurn(report output.TurnReport) {
	if r.err != nil {
		return
	}

	bestBid, bestAsk := 0.0, 0.0
	if len(report.LastBids) > 0 {
		bestBid = report.LastBids[0].Price
	}
	if len(report.LastAsks) > 0 {
		bestAsk = report.LastAsks[0].Price
	}
	indicators := report.Indicators
	spread := ""
	if value, ok := indicators[output.IndicatorSpread]; ok {
		spread = formatFloat(value)
	}
	r.ticks.Write([]string{
		strconv.Itoa(report.Turn),
		strconv.Itoa(report.Year),
		formatFloat(report.Quote.Price),
		strconv.Itoa(report.Quote.Volume),
		formatFloat(bestBid),
		formatFloat(bestAsk),
		spread,
		formatFloat(report.FundamentalValue),
		formatFloat(indicators[output.IndicatorVolatility]),
		strconv.Itoa(report.CirculatingAllowances),
		formatFloat(indicators[output.IndicatorMSRReserve]),
		strconv.FormatBool(report.IsSuspended),
		formatFloat(indicators[output.IndicatorRejectedOrders]),
	})

	for _, t := range report.Trades {
		r.trades.Write([]string{
			strconv.Itoa(t.Turn),
			t.Buyer,
			t.Seller,
			formatFloat(t.Price),
			strconv.Itoa(t.Quantity),
		})
	}

	r.ticks.Flush()
	r.trades.Flush()
	if err := errors.Join(r.ticks.Error(), r.trades.Error()); err != nil {
		r.err = fmt.Errorf("write turn %d in %q: %w", report.Turn, r.outputDir, err)
		return
	}

	r.prices = append(r.prices, report.Quote.Price)
	r.fundamentalValues = append(r.fundamentalValues, report.FundamentalValue)
	r.totalVolume += report.Quote.Volume
	r.lastIndicators = maps.Clone(indicators)
}

// formatFloat writes a number with a decimal point and no rounding.
func formatFloat(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// Summary is the content of summary.json.
type Summary struct {
	FinalPrice     float64             `json:"finalPrice"`
	MaxDrawdown    float64             `json:"maxDrawdown"`
	Bubbles        []indicators.Bubble `json:"bubbles"`
	Crashes        []indicators.Crash  `json:"crashes"`
	TotalVolume    int                 `json:"totalVolume"`
	Interventions  float64             `json:"interventions"`
	ComplianceRate float64             `json:"complianceRate"`
	WealthByType   map[string]float64  `json:"wealthByType"`
}

// OnEnd writes summary.json and closes the files (UC9, D18).
func (r *Recorder) OnEnd() {
	if r.ticksFile == nil {
		return
	}

	summary := Summary{
		MaxDrawdown:    indicators.MaxDrawdown(r.prices),
		Bubbles:        indicators.DetectBubbles(r.prices, r.fundamentalValues, indicators.BubbleThreshold, indicators.BubbleMinTurns),
		Crashes:        indicators.DetectCrashes(r.prices, indicators.CrashDrop, indicators.CrashMaxTurns),
		TotalVolume:    r.totalVolume,
		Interventions:  r.lastIndicators[output.IndicatorInterventions],
		ComplianceRate: r.lastIndicators[output.IndicatorCompliance],
		WealthByType:   make(map[string]float64),
	}
	if len(r.prices) > 0 {
		summary.FinalPrice = r.prices[len(r.prices)-1]
	}
	if summary.Bubbles == nil {
		summary.Bubbles = []indicators.Bubble{}
	}
	if summary.Crashes == nil {
		summary.Crashes = []indicators.Crash{}
	}
	for key, value := range r.lastIndicators {
		if agentType, ok := strings.CutPrefix(key, output.IndicatorWealthPrefix); ok {
			summary.WealthByType[agentType] = value
		}
	}

	var errs []error
	data, err := json.MarshalIndent(summary, "", "  ")
	if err == nil {
		summaryPath := filepath.Join(r.outputDir, SummaryFile)
		err = os.WriteFile(summaryPath, append(data, '\n'), 0o644)
	}
	errs = append(errs, err)

	errs = append(errs, r.ticksFile.Close(), r.tradesFile.Close())
	r.ticksFile, r.tradesFile = nil, nil

	if err := errors.Join(errs...); err != nil && r.err == nil {
		r.err = fmt.Errorf("finish recording in %q: %w", r.outputDir, err)
	}
}

// Err returns the first recording error, or nil (UC9).
func (r *Recorder) Err() error {
	return r.err
}

// OutputDir returns the directory containing this simulation's result files.
func (r *Recorder) OutputDir() string {
	return r.outputDir
}

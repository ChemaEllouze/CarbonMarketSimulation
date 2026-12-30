package study

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"time"

	"carbonmarket/scenario"
)

// realDay is one row of the real price file (D19).
type realDay struct {
	date  string
	price float64
}

// realDays reads the whole real price file.
func realDays(path string) ([]realDay, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("real prices: %w", err)
	}
	defer file.Close()
	rows, err := csv.NewReader(file).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("read %q: %w", path, err)
	}

	days := make([]realDay, 0, len(rows))
	for i, row := range rows {
		if i == 0 {
			continue
		}
		if len(row) < 2 || len(row[0]) != len("2006-01-02") {
			return nil, fmt.Errorf("line %d of %q: expected date,price", i+1, path)
		}
		price, err := strconv.ParseFloat(row[1], 64)
		if err != nil || math.IsNaN(price) || math.IsInf(price, 0) {
			return nil, fmt.Errorf("line %d of %q: invalid price", i+1, path)
		}

		if len(days) > 0 && row[0] <= days[len(days)-1].date {
			return nil, fmt.Errorf("line %d of %q: dates must go up", i+1, path)
		}
		days = append(days, realDay{date: row[0], price: price})
	}
	if len(days) == 0 {
		return nil, fmt.Errorf("no price in %q", path)
	}
	return days, nil
}

// YearRules are the real market rules of one year.
type YearRules struct {
	Year       int     `json:"year"`
	Phase      int     `json:"phase"`
	CapMt      float64 `json:"capMt"`
	FreeShare  float64 `json:"freeShare"`
	CBAMFactor float64 `json:"cbamFactor"`
	MSRRate    float64 `json:"msrRate"`
	MSRUpperMt float64 `json:"msrUpperMt"`
	MSRLowerMt float64 `json:"msrLowerMt"`
	Note       string  `json:"note"`
}

// loadYearRules reads the rules of each year.
func loadYearRules(path string) (map[int]YearRules, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("year rules: %w", err)
	}
	defer file.Close()
	var content struct {
		Description string      `json:"description"`
		Sources     []string    `json:"sources"`
		Years       []YearRules `json:"years"`
	}
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&content); err != nil {
		return nil, fmt.Errorf("read %q: %w", path, err)
	}

	fraction := func(value float64) bool { return value >= 0 && value <= 1 }
	rules := make(map[int]YearRules, len(content.Years))
	for _, year := range content.Years {
		switch {
		case year.CapMt <= 0:
			return nil, fmt.Errorf("%q, year %d: capMt must be positive", path, year.Year)
		case !fraction(year.FreeShare) || !fraction(year.CBAMFactor) || !fraction(year.MSRRate):
			return nil, fmt.Errorf("%q, year %d: freeShare, cbamFactor and msrRate must be between 0 and 1", path, year.Year)
		case year.MSRLowerMt < 0 || year.MSRLowerMt > year.MSRUpperMt:
			return nil, fmt.Errorf("%q, year %d: msrLowerMt must be between 0 and msrUpperMt", path, year.Year)
		}
		if _, seen := rules[year.Year]; seen {
			return nil, fmt.Errorf("%q: year %d appears twice", path, year.Year)
		}

		rules[year.Year] = year
	}
	if len(rules) == 0 {
		return nil, fmt.Errorf("no year in %q", path)
	}
	return rules, nil
}

// cbamSectors are the sectors covered by the CBAM.
var cbamSectors = map[string]bool{
	"cement": true, "steel": true, "electric-steel": true,
	"aluminium": true, "fertiliser": true, "fertilizer": true, "hydrogen": true,
}

// msrOff is an upper threshold that disables the MSR.
const msrOff = 1_000_000

// applyYearRules returns a copy of the scenario with the rules of a year.
func applyYearRules(s scenario.Scenario, year, reference YearRules) scenario.Scenario {
	modelCap := float64(s.Cap.InitialCap) * year.CapMt / reference.CapMt
	s.Cap.InitialCap = int(math.Round(modelCap))
	s.Cap.ReductionRate = 0

	var emissions, cbamEmissions float64
	for _, group := range s.Industrials {
		e := float64(group.Count) * group.Production * group.Intensity
		emissions += e
		if cbamSectors[group.Sector] {
			cbamEmissions += e
		}
	}
	cbamShare := 0.0
	if emissions > 0 {
		cbamShare = cbamEmissions / emissions
	}
	s.Cap.FreeAllocationShare = year.FreeShare * (1 - year.CBAMFactor*cbamShare)

	if year.MSRRate == 0 {
		s.MSR = scenario.MSRParams{UpperThreshold: msrOff, InitialReserve: s.MSR.InitialReserve}
		return s
	}
	perMt := modelCap / year.CapMt
	s.MSR.UpperThreshold = int(math.Round(year.MSRUpperMt * perMt))
	s.MSR.LowerThreshold = int(math.Round(year.MSRLowerMt * perMt))
	s.MSR.WithdrawalRate = year.MSRRate
	s.MSR.ReinjectionAmount = int(math.Round(100 * perMt))
	return s
}

// Setting is one agent behaviour tried by calibrate.
type Setting struct {
	Urgency        float64 `json:"urgency"`
	AllowanceScale float64 `json:"allowanceScale"`
	TrendFollowers int     `json:"trendFollowers"`
}

// calibrationGrid lists the settings tried by calibrate.
func calibrationGrid() []Setting {
	var grid []Setting
	for _, urgency := range []float64{0, 0.002, 0.004, 0.006, 0.008, 0.012, 0.016, 0.02} {
		for _, scale := range []float64{0.5, 1, 1.5, 2, 3} {
			for _, followers := range []int{0, 2} {
				grid = append(grid, Setting{Urgency: urgency, AllowanceScale: scale, TrendFollowers: followers})
			}
		}
	}
	return grid
}

// withSetting returns a copy of the scenario with a setting applied.
func withSetting(s scenario.Scenario, g Setting) scenario.Scenario {
	s.Industrials = append([]scenario.IndustrialParams(nil), s.Industrials...)
	for i := range s.Industrials {
		s.Industrials[i].MinUrgency = 0.95 * g.Urgency
		s.Industrials[i].MaxUrgency = g.Urgency
		s.Industrials[i].InitialAllowances = int(math.Round(float64(s.Industrials[i].InitialAllowances) * g.AllowanceScale))
	}
	s.RandomTrader.InitialAllowances = int(math.Round(float64(s.RandomTrader.InitialAllowances) * g.AllowanceScale))
	s.TrendFollower.InitialAllowances = int(math.Round(float64(s.TrendFollower.InitialAllowances) * g.AllowanceScale))
	s.MarketMaker.InitialAllowances = int(math.Round(float64(s.MarketMaker.InitialAllowances) * g.AllowanceScale))
	s.NbTrendFollowers = g.TrendFollowers
	return s
}

// yearScenario prepares the simulation of one real year.
func yearScenario(base scenario.Scenario, days []realDay, rules map[int]YearRules, reference, year int) (scenario.Scenario, []float64, error) {
	yearRules, ok := rules[year]
	if !ok {
		return scenario.Scenario{}, nil, fmt.Errorf("no rules for %d in the rules file", year)
	}
	prefix := strconv.Itoa(year) + "-"
	for _, day := range days {
		if len(day.date) > len(prefix) && day.date[:len(prefix)] == prefix {
			s := applyYearRules(base, yearRules, rules[reference])
			s.NbYears = 1
			s.InitialPrice = day.price
			s.RealData.StartDate = day.date
			_, real, err := RealPrices(s)
			return s, real, err
		}
	}
	return scenario.Scenario{}, nil, fmt.Errorf("no real price in %d", year)
}

// calibrate returns the setting that best reproduces past years.
func calibrate(base scenario.Scenario, days []realDay, rules map[int]YearRules, reference int, years []int, seeds int) (Setting, float64, error) {
	type target struct {
		s    scenario.Scenario
		real []float64
	}
	targets := make([]target, 0, len(years))
	for _, year := range years {
		s, real, err := yearScenario(base, days, rules, reference, year)
		if err != nil {
			return Setting{}, 0, err
		}
		targets = append(targets, target{s, real})
	}
	if len(targets) == 0 {
		return Setting{}, 0, fmt.Errorf("no calibration year")
	}

	grid := calibrationGrid()
	var runs []scenario.Scenario
	for _, g := range grid {
		for _, t := range targets {
			runs = append(runs, withSeeds(withSetting(t.s, g), seeds)...)
		}
	}
	results := simulateAll(runs)

	best, bestError := grid[0], math.Inf(1)
	next := 0
	for _, g := range grid {
		total := 0.0
		for _, t := range targets {
			prices := make([][]float64, seeds)
			for i := range prices {
				prices[i] = results[next].prices
				next++
			}
			total += meanAbsoluteError(quantiles(prices, 0.5), t.real) / t.real[0]
		}
		if average := total / float64(len(targets)); average < bestError {
			best, bestError = g, average
		}
	}
	return best, bestError, nil
}

// meanAbsoluteError returns the mean absolute gap between two curves.
func meanAbsoluteError(a, b []float64) float64 {
	n := min(len(a), len(b))
	if n == 0 {
		return math.Inf(1)
	}
	total := 0.0
	for i := range n {
		total += math.Abs(a[i] - b[i])
	}
	return total / float64(n)
}

// YearPrediction is the simulation of one year and its comparison with reality.
type YearPrediction struct {
	Year        int       `json:"year"`
	StartDate   string    `json:"startDate"`
	StartPrice  float64   `json:"startPrice"`
	Dates       []string  `json:"dates"`
	Median      []float64 `json:"median"`
	Low         []float64 `json:"low"`
	High        []float64 `json:"high"`
	Real        []float64 `json:"real"`
	Error       *float64  `json:"error,omitempty"`
	NaiveError  *float64  `json:"naiveError,omitempty"`
	Correlation *float64  `json:"correlation,omitempty"`
	Rules       YearRules `json:"rules"`
	Setting     Setting   `json:"setting"`
}

// predictYear simulates one year with a setting over several seeds.
func predictYear(base scenario.Scenario, days []realDay, rules map[int]YearRules, reference, year int, g Setting, fallbackPrice float64, seeds int) (YearPrediction, error) {
	s, real, err := yearScenario(base, days, rules, reference, year)
	if err != nil {
		yearRules, ok := rules[year]
		if !ok {
			return YearPrediction{}, err
		}
		s = applyYearRules(base, yearRules, rules[reference])
		s.NbYears = 1
		s.InitialPrice = fallbackPrice
		s.RealData.StartDate = fmt.Sprintf("%d-01-02", year)
		real = nil
	}
	s = withSetting(s, g)

	results := simulateAll(withSeeds(s, seeds))
	prices := make([][]float64, len(results))
	for i, result := range results {
		prices[i] = result.prices
	}
	prediction := YearPrediction{
		Year: year, StartDate: s.RealData.StartDate, StartPrice: s.InitialPrice,
		Median: quantiles(prices, 0.5), Low: quantiles(prices, 0.1), High: quantiles(prices, 0.9),
		Real: real, Rules: rules[year], Setting: g,
	}

	start, err := time.Parse(time.DateOnly, s.RealData.StartDate)
	if err != nil {
		return YearPrediction{}, err
	}
	for turn := range prediction.Median {
		days := int(float64(turn) * 365.25 / float64(s.TurnsPerYear))
		prediction.Dates = append(prediction.Dates, start.AddDate(0, 0, days).Format(time.DateOnly))
	}

	if len(real) > 1 {
		naive := make([]float64, len(real))
		for i := range naive {
			naive[i] = real[0]
		}
		modelError := meanAbsoluteError(prediction.Median, real) / real[0]
		naiveError := meanAbsoluteError(naive, real) / real[0]
		correlation, _ := closeness(real, prediction.Median[:min(len(real), len(prediction.Median))])
		prediction.Error, prediction.NaiveError, prediction.Correlation = &modelError, &naiveError, &correlation
	}
	return prediction, nil
}

// TrackYear is the result of one past prediction.
type TrackYear struct {
	Year       int     `json:"year"`
	Error      float64 `json:"error"`
	NaiveError float64 `json:"naiveError"`
	EndRatio   float64 `json:"endRatio"`
	InsideBand bool    `json:"insideBand"`
	Setting    Setting `json:"setting"`
}

// TrackRecord is the result of the model over every past year.
type TrackRecord struct {
	CalibrationYears int         `json:"calibrationYears"`
	Years            []TrackYear `json:"years"`
	MeanError        float64     `json:"meanError"`
	MeanNaiveError   float64     `json:"meanNaiveError"`
	BetterThanNaive  int         `json:"betterThanNaive"`
	EndLow           float64     `json:"endLow"`
	EndHigh          float64     `json:"endHigh"`
}

// firstTrackedYear is the first year used for calibration.
const firstTrackedYear = 2008

// trackRecord replays a real prediction for every past year.
func trackRecord(base scenario.Scenario, days []realDay, rules map[int]YearRules, reference, calibrationYears, seeds int) (TrackRecord, error) {
	if calibrationYears < 1 {
		return TrackRecord{}, fmt.Errorf("calibrationYears must be at least 1")
	}
	record := TrackRecord{CalibrationYears: calibrationYears}
	lastYear, _ := strconv.Atoi(days[len(days)-1].date[:4])

	var ratios []float64
	for year := firstTrackedYear + calibrationYears; year <= lastYear; year++ {
		if _, ok := rules[year]; !ok {
			continue
		}
		years := make([]int, 0, calibrationYears)
		for y := year - calibrationYears; y < year; y++ {
			years = append(years, y)
		}
		g, _, err := calibrate(base, days, rules, reference, years, seeds/2)
		if err != nil {
			return TrackRecord{}, err
		}
		p, err := predictYear(base, days, rules, reference, year, g, 0, seeds)
		if err != nil {
			return TrackRecord{}, err
		}
		if p.Error == nil {
			continue
		}

		last := len(p.Real) - 1
		ratio := p.Real[last] / p.Median[last]
		ratios = append(ratios, ratio)
		record.Years = append(record.Years, TrackYear{
			Year: year, Error: *p.Error, NaiveError: *p.NaiveError, EndRatio: ratio,
			InsideBand: p.Real[last] >= p.Low[last] && p.Real[last] <= p.High[last],
			Setting:    g,
		})
	}
	if len(record.Years) == 0 {
		return TrackRecord{}, fmt.Errorf("no past year to test")
	}

	for _, y := range record.Years {
		record.MeanError += y.Error / float64(len(record.Years))
		record.MeanNaiveError += y.NaiveError / float64(len(record.Years))
		if y.Error < y.NaiveError {
			record.BetterThanNaive++
		}
	}
	sort.Float64s(ratios)
	record.EndLow = ratios[int(0.1*float64(len(ratios)-1)+0.5)]
	record.EndHigh = ratios[int(0.9*float64(len(ratios)-1)+0.5)]
	return record, nil
}

// PredictionRequest is what the page asks for.
type PredictionRequest struct {
	From             int `json:"from"`
	To               int `json:"to"`
	CalibrationYears int `json:"calibrationYears"`
	Seeds            int `json:"seeds"`
}

// PredictedYear is one year of the answer.
type PredictedYear struct {
	YearPrediction
	CalibrationYears []int           `json:"calibrationYears"`
	CalibrationError float64         `json:"calibrationError"`
	Horizon          int             `json:"horizon"`
	RealisticLow     []float64       `json:"realisticLow"`
	RealisticHigh    []float64       `json:"realisticHigh"`
	Reproduction     *YearPrediction `json:"reproduction,omitempty"`
}

// Prediction is the answer sent to the page.
type Prediction struct {
	Request       PredictionRequest `json:"request"`
	LastRealDate  string            `json:"lastRealDate"`
	LastRealPrice float64           `json:"lastRealPrice"`
	Years         []PredictedYear   `json:"years"`
	Record        TrackRecord       `json:"record"`
}

// Predict predicts the requested years.
func Predict(base scenario.Scenario, reference int, pricesPath, rulesPath string, request PredictionRequest) (Prediction, error) {
	days, err := realDays(pricesPath)
	if err != nil {
		return Prediction{}, err
	}
	rules, err := loadYearRules(rulesPath)
	if err != nil {
		return Prediction{}, err
	}
	if _, ok := rules[reference]; !ok {
		return Prediction{}, fmt.Errorf("no rules for the reference year %d", reference)
	}
	if request.Seeds <= 0 {
		request.Seeds = 30
	}
	if request.CalibrationYears <= 0 {
		request.CalibrationYears = 2
	}
	first := firstTrackedYear + request.CalibrationYears
	switch {
	case request.From > request.To:
		return Prediction{}, fmt.Errorf("from (%d) must not be after to (%d)", request.From, request.To)
	case request.From < first:
		return Prediction{}, fmt.Errorf("with %d calibration years, the first year that can be predicted is %d", request.CalibrationYears, first)
	case request.To-request.From >= 10:
		return Prediction{}, fmt.Errorf("at most 10 years at a time")
	}
	for year := request.From; year <= request.To; year++ {
		if _, ok := rules[year]; !ok {
			return Prediction{}, fmt.Errorf("no rules for %d in %q", year, rulesPath)
		}
	}
	last := days[len(days)-1]
	lastYear, _ := strconv.Atoi(last.date[:4])
	prediction := Prediction{Request: request, LastRealDate: last.date, LastRealPrice: last.price}

	prediction.Record, err = trackRecord(base, days, rules, reference, request.CalibrationYears, request.Seeds)
	if err != nil {
		return Prediction{}, err
	}

	startPrice := last.price
	for year := request.From; year <= request.To; year++ {
		lastKnown := min(year-1, lastYear)
		calibrationYears := make([]int, 0, request.CalibrationYears)
		for y := lastKnown - request.CalibrationYears + 1; y <= lastKnown; y++ {
			calibrationYears = append(calibrationYears, y)
		}
		g, calibrationError, err := calibrate(base, days, rules, reference, calibrationYears, request.Seeds/2)
		if err != nil {
			return Prediction{}, err
		}
		p, err := predictYear(base, days, rules, reference, year, g, startPrice, request.Seeds)
		if err != nil {
			return Prediction{}, err
		}
		year := PredictedYear{
			YearPrediction: p, CalibrationYears: calibrationYears, CalibrationError: calibrationError,
			Horizon: max(1, year-lastYear),
		}
		if len(p.Real) > 1 {
			own, _, err := calibrate(base, days, rules, reference, []int{year.Year}, request.Seeds/2)
			if err != nil {
				return Prediction{}, err
			}
			reproduction, err := predictYear(base, days, rules, reference, year.Year, own, startPrice, request.Seeds)
			if err != nil {
				return Prediction{}, err
			}
			year.Reproduction = &reproduction
		} else {
			startPrice = p.Median[len(p.Median)-1]
		}

		for turn, median := range p.Median {
			horizon := float64(year.Horizon-1) + float64(turn+1)/float64(len(p.Median))
			widen := math.Sqrt(horizon)
			year.RealisticLow = append(year.RealisticLow, median*math.Exp(widen*math.Log(prediction.Record.EndLow)))
			year.RealisticHigh = append(year.RealisticHigh, median*math.Exp(widen*math.Log(prediction.Record.EndHigh)))
		}
		prediction.Years = append(prediction.Years, year)
	}
	return prediction, nil
}

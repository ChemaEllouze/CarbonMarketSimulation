package study

import (
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"carbonmarket/scenario"
)

// Episode is a real market episode and its reproduction.
type Episode struct {
	Name               string    `json:"name"`
	StartDate          string    `json:"startDate"`
	TurnsPerYear       int       `json:"turnsPerYear"`
	Seeds              int       `json:"seeds"`
	Real               []float64 `json:"real"`
	Median             []float64 `json:"median"`
	Low                []float64 `json:"low"`
	High               []float64 `json:"high"`
	Control            []float64 `json:"control"`
	Correlation        float64   `json:"correlation"`
	ControlCorrelation float64   `json:"controlCorrelation"`
	Error              float64   `json:"error"`
	ControlError       float64   `json:"controlError"`
}

// Episodes simulates every episode and its control scenario.
func Episodes(dir string, seeds int) ([]Episode, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "episode-*.json"))
	if err != nil {
		return nil, err
	}
	episodes := make([]Episode, 0, len(paths))
	for _, path := range paths {
		s, err := scenario.LoadFromFile(path)
		if err != nil {
			return nil, err
		}
		control, err := scenario.LoadFromFile(filepath.Join(dir, "controls", filepath.Base(path)))
		if err != nil {
			return nil, err
		}
		_, real, err := RealPrices(s)
		if err != nil {
			return nil, err
		}

		results := simulateAll(append(withSeeds(s, seeds), withSeeds(control, seeds)...))
		prices := make([][]float64, len(results))
		for i, result := range results {
			prices[i] = result.prices
		}
		episode := Episode{
			Name: s.Name, StartDate: s.RealData.StartDate, TurnsPerYear: s.TurnsPerYear, Seeds: seeds,
			Real:    real,
			Median:  quantiles(prices[:seeds], 0.5),
			Low:     quantiles(prices[:seeds], 0.1),
			High:    quantiles(prices[:seeds], 0.9),
			Control: quantiles(prices[seeds:], 0.5),
		}
		episode.Correlation, episode.Error = closeness(real, episode.Median)
		episode.ControlCorrelation, episode.ControlError = closeness(real, episode.Control)
		episodes = append(episodes, episode)
	}
	return episodes, nil
}

// RealPrices returns the date and real price of each turn of a scenario.
func RealPrices(s scenario.Scenario) (dates []string, prices []float64, err error) {
	if s.RealData.PriceFile == "" {
		return nil, nil, nil
	}
	if !filepath.IsLocal(s.RealData.PriceFile) {
		return nil, nil, fmt.Errorf("real prices of %q: %q is outside the program folder", s.Name, s.RealData.PriceFile)
	}
	start, err := time.Parse(time.DateOnly, s.RealData.StartDate)
	if err != nil {
		return nil, nil, fmt.Errorf("start date of %q: %w", s.Name, err)
	}
	file, err := os.Open(s.RealData.PriceFile)
	if err != nil {
		return nil, nil, fmt.Errorf("real prices of %q: %w", s.Name, err)
	}
	defer file.Close()
	rows, err := csv.NewReader(file).ReadAll()
	if err != nil {
		return nil, nil, fmt.Errorf("read %q: %w", s.RealData.PriceFile, err)
	}

	row := 0
	for turn := range s.NbYears * s.TurnsPerYear {
		days := int(float64(turn) * 365.25 / float64(s.TurnsPerYear))
		date := start.AddDate(0, 0, days).Format(time.DateOnly)
		for row+1 < len(rows) && rows[row+1][0] <= date {
			row++
		}
		if row == 0 {
			return nil, nil, fmt.Errorf("no real price on %s in %q", date, s.RealData.PriceFile)
		}
		if row == len(rows)-1 && rows[row][0] < date {
			break
		}
		if len(rows[row]) < 2 {
			return nil, nil, fmt.Errorf("line %d of %q: no price column", row+1, s.RealData.PriceFile)
		}
		price, err := strconv.ParseFloat(rows[row][1], 64)
		if err != nil || math.IsNaN(price) || math.IsInf(price, 0) {
			return nil, nil, fmt.Errorf("line %d of %q: invalid price", row+1, s.RealData.PriceFile)
		}
		dates = append(dates, date)
		prices = append(prices, price)
	}
	if len(prices) == 0 {
		return nil, nil, fmt.Errorf("no real price after %s in %q", s.RealData.StartDate, s.RealData.PriceFile)
	}
	return dates, prices, nil
}

// quantiles returns, for each turn, the value under which a share q of the runs lies.
func quantiles(series [][]float64, q float64) []float64 {
	result := make([]float64, len(series[0]))
	column := make([]float64, len(series))
	for turn := range result {
		for i, values := range series {
			column[i] = values[turn]
		}
		sort.Float64s(column)
		position := q * float64(len(column)-1)
		below := int(position)
		above := min(below+1, len(column)-1)
		result[turn] = column[below] + (position-float64(below))*(column[above]-column[below])
	}
	return result
}

// closeness returns the correlation and the mean absolute error of two curves.
func closeness(a, b []float64) (correlation, meanError float64) {
	n := float64(len(a))
	meanA, meanB := 0.0, 0.0
	for i := range a {
		meanA += a[i] / n
		meanB += b[i] / n
		meanError += math.Abs(a[i]-b[i]) / n
	}
	var product, squareA, squareB float64
	for i := range a {
		product += (a[i] - meanA) * (b[i] - meanB)
		squareA += (a[i] - meanA) * (a[i] - meanA)
		squareB += (b[i] - meanB) * (b[i] - meanB)
	}
	if squareA == 0 || squareB == 0 {
		return 0, meanError
	}
	return product / math.Sqrt(squareA*squareB), meanError
}

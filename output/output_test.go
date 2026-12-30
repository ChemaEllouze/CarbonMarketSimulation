package output

import (
	"encoding/json"
	"testing"

	"carbonmarket/market"
)

func TestTurnReportJSONFieldNames(t *testing.T) {
	report := TurnReport{
		Turn:       3,
		Year:       1,
		Quote:      market.Quote{Turn: 3, Price: 25, Volume: 10},
		Trades:     []market.Trade{},
		LastBids:   []market.Order{},
		LastAsks:   []market.Order{},
		Indicators: map[string]float64{IndicatorReturn: 0.05},
	}

	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}

	for _, field := range []string{
		"turn",
		"year",
		"quote",
		"trades",
		"lastBids",
		"lastAsks",
		"fundamentalValue",
		"isSuspended",
		"circulatingAllowances",
		"indicators",
	} {
		if _, ok := fields[field]; !ok {
			t.Errorf("TurnReport JSON is missing field %q", field)
		}
	}
}

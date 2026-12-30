package indicators

import (
	"math"
	"reflect"
	"testing"

	"carbonmarket/agents"
)

// TestFundamentalValueCoversDeficitByAbatementCost: the fundamental value is the abatement cost that covers the future deficit (R34).
func TestFundamentalValueCoversDeficitByAbatementCost(t *testing.T) {
	first := newEmitterForFundamental("industrial-1", 10)
	second := newEmitterForFundamental("industrial-2", 20)
	emitters := []agents.Emitter{second, first}

	tests := []struct {
		name         string
		circulating  int
		auctionStock int
		futureSupply []int
		want         float64
	}{
		{name: "never short on the horizon", circulating: 200, futureSupply: []int{200, 200}, want: 0},
		{name: "surplus today, shortage next year: the cheap plant is enough", circulating: 250, futureSupply: []int{100}, want: 10},
		{name: "auction stock counts as supply", circulating: 225, auctionStock: 25, futureSupply: []int{100}, want: 10},
		{name: "bigger shortage needs both plants", circulating: 200, futureSupply: []int{200, 0}, want: 20},
		{name: "penalty when there is no time left to abate", circulating: 150, want: 50},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := FundamentalValue(emitters, test.circulating, test.auctionStock, test.futureSupply, MSRForecast{}, 50, 0, 1)
			if math.Abs(got-test.want) > 1e-6 {
				t.Fatalf("FundamentalValue() = %v, want %v", got, test.want)
			}
		})
	}
}

// TestFundamentalValueAnticipatesMSRWithdrawals: the fundamental value accounts for the allowances the MSR will withdraw or release.
func TestFundamentalValueAnticipatesMSRWithdrawals(t *testing.T) {
	emitters := []agents.Emitter{newEmitterForFundamental("industrial-1", 10), newEmitterForFundamental("industrial-2", 20)}
	without := FundamentalValue(emitters, 250, 0, []int{100}, MSRForecast{}, 50, 0, 1)
	with := FundamentalValue(emitters, 250, 0, []int{100}, MSRForecast{Upper: 0, Rate: 1}, 50, 0, 1)
	if math.Abs(without-10) > 1e-6 || math.Abs(with-20) > 1e-6 {
		t.Fatalf("FundamentalValue() = %v without MSR and %v with it, want 10 and 20", without, with)
	}
}

func newEmitterForFundamental(id string, abatementCost float64) *agents.Industrial {
	emitter := agents.NewIndustrial(id, nil, "test", 100, 0, 1, abatementCost, 0.5, 0, 0, 0, 0, 0, 0, 100)
	emitter.ProduceTurn(1, 1, 1)
	return emitter
}

// TestDetectBubblesNeedsAPositiveFundamentalValue: without a positive fundamental value there is no bubble.
func TestDetectBubblesNeedsAPositiveFundamentalValue(t *testing.T) {
	tests := []struct {
		name         string
		prices       []float64
		fundamentals []float64
		want         []Bubble
	}{
		{"two turns above", []float64{100, 140, 150, 100, 135, 100}, []float64{100, 100, 100, 100, 100, 100}, []Bubble{{StartTurn: 2, Duration: 2, Amplitude: 0.5}}},
		{"always zero", []float64{25, 25, 25}, []float64{0, 0, 0}, nil},
		{"negative", []float64{25, 25, 25}, []float64{-10, -10, -10}, nil},
		{"zero cuts a bubble", []float64{150, 150, 150, 150, 150}, []float64{100, 100, 0, 100, 100}, []Bubble{{StartTurn: 1, Duration: 2, Amplitude: 0.5}, {StartTurn: 4, Duration: 2, Amplitude: 0.5}}},
		{"zero leaves parts that are too short", []float64{150, 150, 150}, []float64{100, 0, 100}, nil},
	}
	for _, test := range tests {
		if got := DetectBubbles(test.prices, test.fundamentals, 0.3, 2); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: DetectBubbles() = %+v, want %+v", test.name, got, test.want)
		}
	}
}

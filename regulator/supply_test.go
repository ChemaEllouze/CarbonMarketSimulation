package regulator

import (
	"math"
	"testing"

	"carbonmarket/agents"
)

type allocationTestEmitter struct {
	agents.Emitter
	production float64
	benchmark  float64
}

func (e allocationTestEmitter) GetProduction() float64 {
	return e.production
}

func (e allocationTestEmitter) GetBenchmark() float64 {
	return e.benchmark
}

func TestComputeCap(t *testing.T) {
	tests := []struct {
		name       string
		trajectory CapTrajectory
		year       int
		want       int
	}{
		{name: "stable", trajectory: capTrajectoryStable, year: 4, want: 100},
		{name: "linear", trajectory: capTrajectoryLinear, year: 4, want: 70},
		{name: "geometric floors fractional cap", trajectory: capTrajectoryGeometric, year: 4, want: 72},
		{name: "linear cap never negative", trajectory: capTrajectoryLinear, year: 20, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &Regulator{
				capTrajectory: tt.trajectory,
				initialCap:    100,
				reductionRate: 0.1,
			}
			if got := r.ComputeCap(tt.year); got != tt.want {
				t.Fatalf("ComputeCap(%d) = %d, want %d", tt.year, got, tt.want)
			}
		})
	}
}

func TestFloorCap(t *testing.T) {
	tests := []struct {
		cap        float64
		initialCap int
		want       int
	}{
		{cap: 42.9, initialCap: 100, want: 42},
		{cap: 100, initialCap: 100, want: 100},
		{cap: 101, initialCap: 100, want: 100},
	}

	for _, tt := range tests {
		if got := floorCap(tt.cap, tt.initialCap); got != tt.want {
			t.Errorf("floorCap(%v, %d) = %d, want %d", tt.cap, tt.initialCap, got, tt.want)
		}
	}
}

func TestCorrectionFactor(t *testing.T) {
	tests := []struct {
		name        string
		envelope    float64
		totalDemand float64
		want        float64
	}{
		{name: "demand below envelope", envelope: 40, totalDemand: 30, want: 1},
		{name: "demand equals envelope", envelope: 40, totalDemand: 40, want: 1},
		{name: "demand exceeds envelope", envelope: 40, totalDemand: 80, want: 0.5},
		{name: "no demand", envelope: 40, totalDemand: 0, want: 1},
		{name: "empty envelope", envelope: 0, totalDemand: 10, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := correctionFactor(tt.envelope, tt.totalDemand)
			if math.Abs(got-tt.want) > 1e-12 {
				t.Fatalf("correctionFactor(%v, %v) = %v, want %v",
					tt.envelope, tt.totalDemand, got, tt.want)
			}
		})
	}
}

func TestCalculateFreeAllowances(t *testing.T) {
	tests := []struct {
		name     string
		cap      int
		share    float64
		emitters []agents.Emitter
		want     []int
	}{
		{
			name:  "demand below envelope",
			cap:   100,
			share: 0.4,
			emitters: []agents.Emitter{
				allocationTestEmitter{production: 10, benchmark: 1},
				allocationTestEmitter{production: 20, benchmark: 1},
			},
			want: []int{10, 20},
		},
		{
			name:  "demand exceeds envelope",
			cap:   100,
			share: 0.4,
			emitters: []agents.Emitter{
				allocationTestEmitter{production: 50, benchmark: 1},
				allocationTestEmitter{production: 30, benchmark: 1},
			},
			want: []int{25, 15},
		},
		{
			name:  "fractional allowances are floored",
			cap:   3,
			share: 0.5,
			emitters: []agents.Emitter{
				allocationTestEmitter{production: 3, benchmark: 1},
			},
			want: []int{1},
		},
		{
			name:     "no emitters",
			cap:      100,
			share:    0.4,
			emitters: []agents.Emitter{},
			want:     []int{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := calculateFreeAllowances(tt.cap, tt.share, tt.emitters)
			if len(got) != len(tt.want) {
				t.Fatalf("calculateFreeAllowances() = %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("calculateFreeAllowances() = %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestCalculateFreeAllowancesDepositsRemainderToMSR(t *testing.T) {
	tests := []struct {
		name        string
		cap         int
		share       float64
		emitters    []agents.Emitter
		wantAmounts []int
		wantReserve int
	}{
		{
			name:  "demand below envelope",
			cap:   100,
			share: 0.4,
			emitters: []agents.Emitter{
				allocationTestEmitter{production: 10, benchmark: 1},
				allocationTestEmitter{production: 20, benchmark: 1},
			},
			wantAmounts: []int{10, 20},
			wantReserve: 10,
		},
		{
			name:  "unused whole quotas after flooring",
			cap:   3,
			share: 1,
			emitters: []agents.Emitter{
				allocationTestEmitter{production: 1.5, benchmark: 1},
				allocationTestEmitter{production: 1.5, benchmark: 1},
			},
			wantAmounts: []int{1, 1},
			wantReserve: 1,
		},
		{
			name:        "zero demand",
			cap:         100,
			share:       0.4,
			emitters:    []agents.Emitter{},
			wantAmounts: []int{},
			wantReserve: 40,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msr := &MarketStabilityReserve{reserve: 7}
			got := calculateFreeAllowancesAndDepositRemainder(tt.cap, tt.share, tt.emitters, msr)
			if len(got) != len(tt.wantAmounts) {
				t.Fatalf("allocations = %v, want %v", got, tt.wantAmounts)
			}
			for i := range got {
				if got[i] != tt.wantAmounts[i] {
					t.Fatalf("allocations = %v, want %v", got, tt.wantAmounts)
				}
			}
			if reserve := msr.GetReserve(); reserve != 7+tt.wantReserve {
				t.Fatalf("MSR reserve = %d, want %d", reserve, 7+tt.wantReserve)
			}
		})
	}
}

func TestAuctionLot(t *testing.T) {
	tests := []struct {
		name         string
		stock        int
		auctionsLeft int
		want         int
	}{
		{name: "even split", stock: 9, auctionsLeft: 3, want: 3},
		{name: "rounds up", stock: 10, auctionsLeft: 3, want: 4},
		{name: "less stock than auctions", stock: 2, auctionsLeft: 5, want: 1},
		{name: "empty stock", stock: 0, auctionsLeft: 4, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := auctionLot(tt.stock, tt.auctionsLeft); got != tt.want {
				t.Fatalf("auctionLot(%d, %d) = %d, want %d",
					tt.stock, tt.auctionsLeft, got, tt.want)
			}
		})
	}
}

func TestPostponedAuction(t *testing.T) {
	r := &Regulator{}
	if r.HasPostponedAuction() {
		t.Fatal("new regulator should not have a postponed auction")
	}

	r.PostponeAuction()
	if !r.HasPostponedAuction() {
		t.Fatal("PostponeAuction() did not mark the auction as postponed")
	}

	r.PostponeAuction()
	if !r.HasPostponedAuction() {
		t.Fatal("repeated PostponeAuction() cleared the postponed state")
	}
}

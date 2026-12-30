package regulator

import (
	"fmt"
	"math"

	"carbonmarket/agents"
)

// ComputeCap returns the number of quotas created in the given year.
func (r *Regulator) ComputeCap(year int) int {
	if year < 1 {
		panic("year must be at least 1")
	}
	if r.initialCap < 0 {
		panic("initial cap must not be negative")
	}
	if math.IsNaN(r.reductionRate) || math.IsInf(r.reductionRate, 0) ||
		r.reductionRate < 0 || r.reductionRate > 1 {
		panic("reduction rate must be between 0 and 1")
	}

	switch r.capTrajectory {
	case capTrajectoryStable:

		return r.initialCap
	case capTrajectoryLinear:
		cap := float64(r.initialCap) * (1 - r.reductionRate*float64(year-1))
		if cap <= 0 {
			return 0
		}
		return floorCap(cap, r.initialCap)
	case capTrajectoryGeometric:
		cap := float64(r.initialCap) * math.Pow(1-r.reductionRate, float64(year-1))
		if cap <= 0 {
			return 0
		}
		return floorCap(cap, r.initialCap)
	default:
		panic(fmt.Sprintf("unknown cap trajectory %q", r.capTrajectory))
	}
}

func floorCap(cap float64, initialCap int) int {
	if cap >= float64(initialCap) {
		return initialCap
	}
	return int(math.Floor(cap))
}

func correctionFactor(envelope, totalDemand float64) float64 {
	if math.IsNaN(envelope) || math.IsInf(envelope, 0) || envelope < 0 {
		panic("free-allocation envelope must be finite and non-negative")
	}
	if math.IsNaN(totalDemand) || math.IsInf(totalDemand, 0) || totalDemand < 0 {
		panic("free-allocation demand must be finite and non-negative")
	}
	if totalDemand == 0 || totalDemand <= envelope {
		return 1
	}
	return envelope / totalDemand
}

func calculateFreeAllowances(cap int, share float64, emitters []agents.Emitter) []int {
	if cap < 0 {
		panic("cap must not be negative")
	}
	if math.IsNaN(share) || math.IsInf(share, 0) || share < 0 || share > 1 {
		panic("free allocation share must be between 0 and 1")
	}

	envelope := float64(cap) * share
	demands := make([]float64, len(emitters))
	totalDemand := 0.0
	for i, emitter := range emitters {
		if emitter == nil {
			panic("emitter must not be nil")
		}
		production := emitter.GetProduction()
		benchmark := emitter.GetBenchmark()
		if math.IsNaN(production) || math.IsInf(production, 0) || production < 0 {
			panic("production must be finite and non-negative")
		}
		if math.IsNaN(benchmark) || math.IsInf(benchmark, 0) || benchmark < 0 {
			panic("benchmark must be finite and non-negative")
		}
		demand := production * benchmark
		if math.IsNaN(demand) || math.IsInf(demand, 0) {
			panic("free-allocation demand must be finite")
		}
		demands[i] = demand
		totalDemand += demand
		if math.IsInf(totalDemand, 0) {
			panic("total free-allocation demand must be finite")
		}
	}

	factor := correctionFactor(envelope, totalDemand)
	allocations := make([]int, len(demands))
	totalAllocated := 0
	maxInt := int(^uint(0) >> 1)
	for i, demand := range demands {
		allowances := math.Floor(demand * factor)
		if math.IsNaN(allowances) || math.IsInf(allowances, 0) || allowances >= float64(maxInt) {
			panic("free allocation exceeds the supported integer range")
		}
		allocations[i] = int(allowances)
		if allocations[i] > maxInt-totalAllocated {
			panic("total free allocation exceeds the supported integer range")
		}
		totalAllocated += allocations[i]
	}
	if totalAllocated > floorCap(envelope, cap) {
		panic("free allocation exceeds its envelope")
	}
	return allocations
}

func calculateFreeAllowancesAndDepositRemainder(
	cap int,
	share float64,
	emitters []agents.Emitter,
	msr *MarketStabilityReserve,
) []int {
	if msr == nil {
		panic("MSR must not be nil")
	}
	allocations := calculateFreeAllowances(cap, share, emitters)
	totalAllocated := 0
	for _, allowances := range allocations {
		totalAllocated += allowances
	}
	envelope := floorCap(float64(cap)*share, cap)
	msr.Deposit(envelope - totalAllocated)
	return allocations
}

func auctionLot(stock, auctionsLeft int) int {
	if stock < 0 {
		panic("auction stock must not be negative")
	}
	if auctionsLeft <= 0 {
		panic("auctions left must be positive")
	}
	lot := stock / auctionsLeft
	if stock%auctionsLeft != 0 {
		lot++
	}
	return lot
}

// PostponeAuction records that a scheduled auction could not run.
func (r *Regulator) PostponeAuction() {
	if r == nil {
		panic("regulator must not be nil")
	}
	r.postponedAuction = true
}

// HasPostponedAuction reports whether an auction is waiting to run.
func (r *Regulator) HasPostponedAuction() bool {
	if r == nil {
		panic("regulator must not be nil")
	}
	return r.postponedAuction
}

package regulator

import (
	"math"

	"carbonmarket/scenario"
)

// NewMarketStabilityReserve initializes the MSR from scenario parameters.
func NewMarketStabilityReserve(p scenario.MSRParams) *MarketStabilityReserve {
	return &MarketStabilityReserve{
		upperThreshold:    p.UpperThreshold,
		lowerThreshold:    p.LowerThreshold,
		withdrawalRate:    p.WithdrawalRate,
		reinjectionAmount: p.ReinjectionAmount,
		reserve:           p.InitialReserve,
	}
}

// MarketStabilityReserve stores allowances withheld from circulation.
type MarketStabilityReserve struct {
	upperThreshold    int
	lowerThreshold    int
	withdrawalRate    float64
	reinjectionAmount int
	reserve           int
}

// Adjust applies the annual MSR thresholds and updates the reserve stock.
func (msr *MarketStabilityReserve) Adjust(circulating int) (withholding int, reinjection int) {
	if msr == nil {
		panic("MSR must not be nil")
	}
	if msr.upperThreshold < 0 || msr.lowerThreshold < 0 || msr.lowerThreshold > msr.upperThreshold {
		panic("MSR thresholds must be non-negative and lowerThreshold must not exceed upperThreshold")
	}
	if math.IsNaN(msr.withdrawalRate) || math.IsInf(msr.withdrawalRate, 0) ||
		msr.withdrawalRate < 0 || msr.withdrawalRate > 1 {
		panic("MSR withdrawal rate must be between 0 and 1")
	}
	if msr.reinjectionAmount < 0 || msr.reserve < 0 {
		panic("MSR reinjection amount and reserve must not be negative")
	}
	if circulating < 0 {
		panic("circulating allowances must not be negative")
	}

	if circulating > msr.upperThreshold {
		surplus := circulating - msr.upperThreshold
		if msr.withdrawalRate == 1 {
			withholding = surplus
		} else {
			withholding = floorMSRWithdrawal(float64(surplus) * msr.withdrawalRate)
		}
		msr.Deposit(withholding)
		return withholding, 0
	}

	if circulating < msr.lowerThreshold {
		reinjection = msr.reinjectionAmount
		if reinjection > msr.reserve {
			reinjection = msr.reserve
		}
		msr.reserve -= reinjection
	}
	return 0, reinjection
}

func floorMSRWithdrawal(amount float64) int {
	maxInt := int(^uint(0) >> 1)
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0 || amount >= float64(maxInt) {
		panic("MSR withholding exceeds the supported integer range")
	}

	nearestInteger := math.Round(amount)
	if nearestInteger > amount && nearestInteger <= math.Nextafter(amount, math.Inf(1)) {
		amount = nearestInteger
	}
	return int(math.Floor(amount))
}

// Deposit adds unallocated allowances to the reserve.
func (msr *MarketStabilityReserve) Deposit(allowances int) {
	if msr == nil {
		panic("MSR must not be nil")
	}
	if allowances < 0 {
		panic("MSR deposit must not be negative")
	}
	maxInt := int(^uint(0) >> 1)
	if msr.reserve < 0 || allowances > maxInt-msr.reserve {
		panic("MSR reserve exceeds the supported integer range")
	}
	msr.reserve += allowances
}

// GetReserve returns the current reserve stock.
func (msr *MarketStabilityReserve) GetReserve() int {
	if msr == nil {
		panic("MSR must not be nil")
	}
	return msr.reserve
}

package regulator

import "testing"

func TestMSRAdjustAboveUpperThreshold(t *testing.T) {
	msr := &MarketStabilityReserve{
		upperThreshold: 100,
		lowerThreshold: 50,
		withdrawalRate: 0.24,
		reserve:        10,
	}

	withholding, reinjection := msr.Adjust(150)
	if withholding != 12 || reinjection != 0 {
		t.Fatalf("Adjust(150) = (%d, %d), want (12, 0)", withholding, reinjection)
	}
	if got := msr.GetReserve(); got != 22 {
		t.Fatalf("GetReserve() = %d, want 22", got)
	}
}

func TestMSRAdjustFloorsFractionalWithholding(t *testing.T) {
	msr := &MarketStabilityReserve{
		upperThreshold: 100,
		lowerThreshold: 50,
		withdrawalRate: 0.24,
	}

	withholding, reinjection := msr.Adjust(110)
	if withholding != 2 || reinjection != 0 {
		t.Fatalf("Adjust(110) = (%d, %d), want (2, 0)", withholding, reinjection)
	}
	if got := msr.GetReserve(); got != 2 {
		t.Fatalf("GetReserve() = %d, want 2", got)
	}
}

func TestMSRAdjustFloorsDecimalRateWithoutFloatingPointUndercount(t *testing.T) {
	msr := &MarketStabilityReserve{
		upperThreshold: 0,
		withdrawalRate: 0.29,
	}

	withholding, reinjection := msr.Adjust(100)
	if withholding != 29 || reinjection != 0 {
		t.Fatalf("Adjust(100) = (%d, %d), want (29, 0)", withholding, reinjection)
	}
	if got := msr.GetReserve(); got != 29 {
		t.Fatalf("GetReserve() = %d, want 29", got)
	}
}

func TestMSRAdjustBelowLowerThreshold(t *testing.T) {
	msr := &MarketStabilityReserve{
		upperThreshold:    100,
		lowerThreshold:    50,
		reinjectionAmount: 30,
		reserve:           20,
	}

	withholding, reinjection := msr.Adjust(40)
	if withholding != 0 || reinjection != 20 {
		t.Fatalf("Adjust(40) = (%d, %d), want (0, 20)", withholding, reinjection)
	}
	if got := msr.GetReserve(); got != 0 {
		t.Fatalf("GetReserve() = %d, want 0", got)
	}
}

func TestMSRAdjustAtOrBetweenThresholdsDoesNothing(t *testing.T) {
	for _, circulating := range []int{50, 75, 100} {
		msr := &MarketStabilityReserve{
			upperThreshold:    100,
			lowerThreshold:    50,
			withdrawalRate:    0.24,
			reinjectionAmount: 30,
			reserve:           20,
		}

		withholding, reinjection := msr.Adjust(circulating)
		if withholding != 0 || reinjection != 0 {
			t.Errorf("Adjust(%d) = (%d, %d), want (0, 0)", circulating, withholding, reinjection)
		}
		if got := msr.GetReserve(); got != 20 {
			t.Errorf("GetReserve() after Adjust(%d) = %d, want 20", circulating, got)
		}
	}
}

// Package regulator creates allowances, runs auctions, the MSR, the surrender and the tested market rules.
package regulator

// CapTrajectory describes how the annual allowance cap changes.
type CapTrajectory string

const (
	capTrajectoryStable    CapTrajectory = "stable"
	capTrajectoryLinear    CapTrajectory = "linear"
	capTrajectoryGeometric CapTrajectory = "geometric"
)

// Regulator holds the configuration used to calculate the annual cap.
type Regulator struct {
	capTrajectory       CapTrajectory
	initialCap          int
	reductionRate       float64
	freeAllocationShare float64
	auctionMode         string
	realAuctionVolumes  map[int]int
	auctionsPerYear     int
	auctionsLeft        int
	yearlyAuctionVolume int
	msr                 *MarketStabilityReserve
	penaltyPerTon       float64
	rules               []MarketRule
	interventions       int
	postponedAuction    bool
	fundamentalValue    float64
}

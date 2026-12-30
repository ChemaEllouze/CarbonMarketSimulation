package agents

import (
	"math"
	"math/rand"

	"carbonmarket/market"
)

const ceilTolerance = 1e-9

// Emitter is a participant that emits CO2 and must surrender allowances.
type Emitter interface {
	GetId() string
	ProduceTurn(turn int, activity float64, turnsPerYear int)
	StartNewYear()
	GetProduction() float64
	GetBenchmark() float64
	GetYearEmissions() int
	GetExpectedYearEmissions(turnsLeft int) int
	GetDebt() int
	SetDebt(d int)
	GetAbatementCost() float64
	GetAvoidedTonsPerYear() float64
	AbatementPath(prices []float64, turnsPerYear int) []float64
}

var _ Emitter = (*Industrial)(nil)

// Industrial is a polluting firm that must surrender allowances.
type Industrial struct {
	BaseAgent
	sector                 string
	production             float64
	benchmark              float64
	intensity              float64
	activity               float64
	turnEmissions          float64
	yearEmissions          float64
	debt                   int
	abatementCost          float64
	reductionPerInvestment float64
	investmentDelay        int
	investmentInProgress   bool
	investmentEndTurn      int
	costGrowth             float64
	minIntensity           float64
	minBuyShare            float64
	maxBuyShare            float64
	minUrgency             float64
	maxUrgency             float64
	sellShare              float64
	penaltyPerTon          float64
}

// NewIndustrial creates an industrial running at normal activity.
func NewIndustrial(
	id string,
	rng *rand.Rand,
	sector string,
	production float64,
	benchmark float64,
	intensity float64,
	abatementCost float64,
	reductionPerInvestment float64,
	investmentDelay int,
	minBuyShare float64,
	maxBuyShare float64,
	minUrgency float64,
	maxUrgency float64,
	sellShare float64,
	penaltyPerTon float64,
) *Industrial {
	return &Industrial{
		BaseAgent:              NewBaseAgent(id, rng),
		sector:                 sector,
		production:             production,
		benchmark:              benchmark,
		intensity:              intensity,
		activity:               1,
		abatementCost:          abatementCost,
		reductionPerInvestment: reductionPerInvestment,
		investmentDelay:        investmentDelay,
		minBuyShare:            minBuyShare,
		maxBuyShare:            maxBuyShare,
		minUrgency:             minUrgency,
		maxUrgency:             maxUrgency,
		sellShare:              sellShare,
		penaltyPerTon:          penaltyPerTon,
	}
}

// SetCostCurve makes each investment more expensive and bounds the intensity from below.
func (a *Industrial) SetCostCurve(costGrowth, minIntensity float64) {
	a.costGrowth = costGrowth
	a.minIntensity = minIntensity
}

// reducedIntensity returns the intensity after one investment, never below minIntensity.
func (a *Industrial) reducedIntensity(intensity float64) float64 {
	return math.Max(a.minIntensity, intensity*(1-a.reductionPerInvestment))
}

// Deliberate decides the orders and the investment of the turn.
func (a *Industrial) Deliberate() {
	need, ok := a.computeNeed()
	if ok {
		a.decideTrade(need)
	}
	a.decideInvestment()
}

// computeNeed returns the allowances still needed this year, negative if surplus.
func (a *Industrial) computeNeed() (int, bool) {
	turnsLeft := a.view.TurnsUntilSurrender
	if turnsLeft < 0 {
		turnsLeft = 0
	}

	expectedEmissions := a.yearEmissions + a.turnEmissions*float64(turnsLeft)
	if !canRoundEmissionsToAllowances(expectedEmissions) || a.debt < 0 {
		return 0, false
	}
	expectedAllowances := a.GetExpectedYearEmissions(turnsLeft)
	maxInt := int(^uint(0) >> 1)
	if expectedAllowances > maxInt-a.debt || a.view.MyWallet.Allowances < 0 {
		return 0, false
	}
	return expectedAllowances + a.debt - a.view.MyWallet.Allowances, true
}

// decideTrade buys part of the need or sells part of the surplus.
func (a *Industrial) decideTrade(need int) {
	view := a.view
	if need == 0 || view.IsSuspended || view.TurnsPerYear <= 0 ||
		view.CurrentPrice <= 0 || !isFinite(view.CurrentPrice) {
		return
	}

	progress := 1.0
	if view.TurnsPerYear > 1 {
		turnsLeft := view.TurnsUntilSurrender
		if turnsLeft < 0 {
			turnsLeft = 0
		}
		lastTurnOffset := view.TurnsPerYear - 1
		if turnsLeft >= lastTurnOffset {
			progress = 0
		} else {
			progress = 1 - float64(turnsLeft)/float64(lastTurnOffset)
		}
	}

	if need > 0 {
		if !isFinite(a.minBuyShare) || !isFinite(a.maxBuyShare) ||
			a.minBuyShare < 0 || a.maxBuyShare > 1 || a.minBuyShare > a.maxBuyShare ||
			!isFinite(a.minUrgency) || !isFinite(a.maxUrgency) ||
			a.minUrgency > a.maxUrgency ||
			a.penaltyPerTon <= 0 || !isFinite(a.penaltyPerTon) {
			return
		}

		buyShare := a.minBuyShare + (a.maxBuyShare-a.minBuyShare)*progress
		quantity := quantityForShare(float64(need), buyShare)
		urgency := a.minUrgency + (a.maxUrgency-a.minUrgency)*progress
		ceiling := a.penaltyPerTon
		if fundamental := view.FundamentalValue; fundamental > 0 && fundamental < a.penaltyPerTon {
			ceiling = fundamental + (a.penaltyPerTon-fundamental)*math.Pow(progress, patience)
		}
		limitPrice := math.Min(view.CurrentPrice*(1+urgency), ceiling)
		if quantity > 0 && limitPrice > 0 && isFinite(limitPrice) {
			a.addOrder(market.Buy, limitPrice, quantity)
		}
		return
	}

	if a.sellShare < 0 || a.sellShare > 1 || !isFinite(a.sellShare) {
		return
	}
	urgency := a.minUrgency + (a.maxUrgency-a.minUrgency)*progress
	if fundamental := view.FundamentalValue; fundamental > 0 && view.CurrentPrice < fundamental && view.TurnsPerYear > 0 {
		banked := int(math.Ceil(a.production * a.intensity / float64(view.TurnsPerYear)))
		if banked > 0 {
			a.addOrder(market.Buy, math.Min(view.CurrentPrice*(1+urgency), fundamental), banked)
		}
		return
	}
	quantity := quantityForShare(math.Abs(float64(need)), a.sellShare)
	if quantity > 0 {
		a.addOrder(market.Sell, view.CurrentPrice*(1-urgency), quantity)
	}
}

// patience sets how late in the year a short industrial accepts to pay above the fundamental value (R23).
var patience = 4.0

// decideInvestment starts an investment if the price exceeds the abatement cost.
func (a *Industrial) decideInvestment() {
	if a.investmentInProgress || a.view.CurrentPrice <= a.abatementCost ||
		a.view.CurrentPrice <= 0 || !isFinite(a.view.CurrentPrice) ||
		a.abatementCost < 0 || !isFinite(a.abatementCost) ||
		a.production < 0 || !isFinite(a.production) ||
		a.intensity < 0 || !isFinite(a.intensity) ||
		a.reductionPerInvestment <= 0 || a.reductionPerInvestment > 1 ||
		!isFinite(a.reductionPerInvestment) || a.investmentDelay < 0 {
		return
	}

	avoidedTonsPerYear := a.GetAvoidedTonsPerYear()
	cost := avoidedTonsPerYear * a.abatementCost
	if avoidedTonsPerYear <= 0 || !isFinite(avoidedTonsPerYear) ||
		cost < 0 || !isFinite(cost) ||
		!isFinite(a.view.MyWallet.Cash) || a.view.MyWallet.Cash < cost {
		return
	}

	if a.investmentDelay > 0 && a.view.Turn > int(^uint(0)>>1)-a.investmentDelay {
		return
	}
	a.decision.InvestmentCost = cost
	a.abatementCost *= 1 + a.costGrowth
	if a.investmentDelay == 0 {
		a.intensity = a.reducedIntensity(a.intensity)
		return
	}
	a.investmentInProgress = true
	a.investmentEndTurn = a.view.Turn + a.investmentDelay
}

func quantityForShare(amount, share float64) int {
	if amount <= 0 || share <= 0 || share > 1 || !isFinite(amount) || !isFinite(share) {
		return 0
	}
	quantity := math.Floor(amount * share)
	maxInt := int(^uint(0) >> 1)
	if quantity >= float64(maxInt) {
		return maxInt
	}
	return int(quantity)
}

// ProduceTurn ends a due investment and adds the emissions of the turn.
func (a *Industrial) ProduceTurn(turn int, activity float64, turnsPerYear int) {
	if turnsPerYear <= 0 {
		panic("turnsPerYear must be positive")
	}
	if !isFinite(activity) || activity < 0 || activity > 1 {
		panic("activity must be finite and between 0 and 1")
	}

	intensity := a.intensity
	investmentDue := a.investmentInProgress && turn >= a.investmentEndTurn
	if investmentDue {
		intensity = a.reducedIntensity(intensity)
	}
	if !isFinite(a.production) || a.production < 0 || !isFinite(intensity) || intensity < 0 {
		panic("production and intensity must be finite and non-negative")
	}
	if !isFinite(a.yearEmissions) || a.yearEmissions < 0 {
		panic("year emissions must be finite and non-negative")
	}

	turnEmissions := a.production * (activity / float64(turnsPerYear)) * intensity
	yearEmissions := a.yearEmissions + turnEmissions
	if !isFinite(turnEmissions) || !isFinite(yearEmissions) {
		panic("industrial emissions must remain finite")
	}

	if investmentDue {
		a.intensity = intensity
		a.investmentInProgress = false
		a.investmentEndTurn = 0
	}
	a.activity = activity
	a.turnEmissions = turnEmissions
	a.yearEmissions = yearEmissions
}

// StartNewYear resets the emissions of the year.
func (a *Industrial) StartNewYear() {
	a.yearEmissions = 0
	a.turnEmissions = 0
}

// GetProduction returns the yearly production in tonnes.
func (a *Industrial) GetProduction() float64 {
	return a.production
}

// GetSector returns the sector of the industrial.
func (a *Industrial) GetSector() string {
	return a.sector
}

// GetBenchmark returns the sector benchmark.
func (a *Industrial) GetBenchmark() float64 {
	return a.benchmark
}

// GetYearEmissions returns the emissions since the start of the year, rounded up.
func (a *Industrial) GetYearEmissions() int {
	return roundEmissionsUp(a.yearEmissions)
}

// GetExpectedYearEmissions returns the emissions expected by the end of the year, rounded up.
func (a *Industrial) GetExpectedYearEmissions(turnsLeft int) int {
	if turnsLeft < 0 {
		turnsLeft = 0
	}
	expectedEmissions := a.yearEmissions + a.turnEmissions*float64(turnsLeft)
	return roundEmissionsUp(expectedEmissions)
}

// GetDebt returns the allowances still owed.
func (a *Industrial) GetDebt() int {
	return a.debt
}

// SetDebt sets the allowances still owed.
func (a *Industrial) SetDebt(d int) {
	if d < 0 {
		panic("debt must be non-negative")
	}
	a.debt = d
}

// GetAbatementCost returns the cost of avoiding one tonne.
func (a *Industrial) GetAbatementCost() float64 {
	return a.abatementCost
}

// GetAvoidedTonsPerYear returns the tonnes one investment would avoid each year.
func (a *Industrial) GetAvoidedTonsPerYear() float64 {
	return a.production * math.Max(0, a.intensity-a.reducedIntensity(a.intensity))
}

// AbatementPath returns, for each future year at the given prices, the tonnes avoided per year compared with today:
// one investment at a time, effective after the delay, each one dearer (costGrowth), never below minIntensity.
func (a *Industrial) AbatementPath(prices []float64, turnsPerYear int) []float64 {
	avoided := make([]float64, len(prices))
	if a.production <= 0 || a.reductionPerInvestment <= 0 || !isFinite(a.abatementCost) || turnsPerYear <= 0 {
		return avoided
	}
	delayYears := max(1, int(math.Ceil(float64(a.investmentDelay)/float64(turnsPerYear))))
	intensity, cost := a.intensity, a.abatementCost
	effective := make([]float64, len(prices)+delayYears+1)
	readyYear := 0
	if a.investmentInProgress {
		intensity = a.reducedIntensity(intensity)
		effective[0] = intensity
		readyYear = 1
	}
	for year, price := range prices {
		if year >= readyYear && price > cost && intensity > a.minIntensity {
			intensity = a.reducedIntensity(intensity)
			effective[year+delayYears] = intensity
			cost *= 1 + a.costGrowth
			readyYear = year + delayYears
		}
	}
	current := a.intensity
	for year := range prices {
		if effective[year] > 0 {
			current = effective[year]
		}
		avoided[year] = a.production * a.activity * (a.intensity - current)
	}
	return avoided
}

func canRoundEmissionsToAllowances(emissions float64) bool {
	maxInt := int(^uint(0) >> 1)
	return isFinite(emissions) && emissions >= 0 && emissions < float64(maxInt)
}

func roundEmissionsUp(emissions float64) int {
	if !canRoundEmissionsToAllowances(emissions) {
		panic("emissions must be finite, non-negative, and fit in int")
	}
	return int(math.Ceil(emissions - ceilTolerance))
}

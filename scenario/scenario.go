// Package scenario defines and validates the simulation's JSON configuration.
package scenario

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"
)

const (
	TrajectoryStable    = "stable"
	TrajectoryLinear    = "linear"
	TrajectoryGeometric = "geometric"

	AuctionModeRealData = "realData"
	AuctionModeComputed = "computed"
)

// Scenario contains all parameters needed to configure a simulation.
type Scenario struct {
	Name          string  `json:"name"`
	Title         string  `json:"title,omitempty"`
	Description   string  `json:"description,omitempty"`
	Seed          int64   `json:"seed"`
	NbYears       int     `json:"nbYears"`
	TurnsPerYear  int     `json:"turnsPerYear"`
	InitialPrice  float64 `json:"initialPrice"`
	PenaltyPerTon float64 `json:"penaltyPerTon"`

	Industrials      []IndustrialParams  `json:"industrials"`
	NbRandomTraders  int                 `json:"nbRandomTraders"`
	NbTrendFollowers int                 `json:"nbTrendFollowers"`
	NbMarketMakers   int                 `json:"nbMarketMakers"`
	RandomTrader     RandomTraderParams  `json:"randomTrader"`
	TrendFollower    TrendFollowerParams `json:"trendFollower"`
	MarketMaker      MarketMakerParams   `json:"marketMaker"`

	Cap         CapParams         `json:"cap"`
	Auctions    AuctionParams     `json:"auctions"`
	MSR         MSRParams         `json:"msr"`
	Shock       ShockParams       `json:"shock"`
	TestedRules TestedRulesParams `json:"testedRules"`
	RealData    RealDataParams    `json:"realData"`
}

// IndustrialParams describes one industrial profile, replicated Count times.
type IndustrialParams struct {
	Count                  int     `json:"count"`
	Sector                 string  `json:"sector"`
	Production             float64 `json:"production"`
	Benchmark              float64 `json:"benchmark"`
	Intensity              float64 `json:"intensity"`
	AbatementCost          float64 `json:"abatementCost"`
	ReductionPerInvestment float64 `json:"reductionPerInvestment"`
	InvestmentDelay        int     `json:"investmentDelay"`
	CostGrowth             float64 `json:"costGrowth,omitempty"`
	MinIntensity           float64 `json:"minIntensity,omitempty"`
	MinBuyShare            float64 `json:"minBuyShare"`
	MaxBuyShare            float64 `json:"maxBuyShare"`
	MinUrgency             float64 `json:"minUrgency"`
	MaxUrgency             float64 `json:"maxUrgency"`
	SellShare              float64 `json:"sellShare"`
	InitialCash            float64 `json:"initialCash"`
	InitialAllowances      int     `json:"initialAllowances"`
}

// RandomTraderParams configures the random traders.
type RandomTraderParams struct {
	MaxPriceDeviation float64 `json:"maxPriceDeviation"`
	MaxQuantity       int     `json:"maxQuantity"`
	InitialCash       float64 `json:"initialCash"`
	InitialAllowances int     `json:"initialAllowances"`
}

// TrendFollowerParams configures the trend followers.
type TrendFollowerParams struct {
	Window            int     `json:"window"`
	PriceOffset       float64 `json:"priceOffset"`
	Quantity          int     `json:"quantity"`
	InitialCash       float64 `json:"initialCash"`
	InitialAllowances int     `json:"initialAllowances"`
}

// MarketMakerParams configures the market makers.
type MarketMakerParams struct {
	BaseSpread        float64 `json:"baseSpread"`
	TargetStock       int     `json:"targetStock"`
	Quantity          int     `json:"quantity"`
	InitialCash       float64 `json:"initialCash"`
	InitialAllowances int     `json:"initialAllowances"`
}

// CapParams configures the annual cap and the free allocation.
type CapParams struct {
	Trajectory          string  `json:"trajectory"`
	InitialCap          int     `json:"initialCap"`
	ReductionRate       float64 `json:"reductionRate"`
	FreeAllocationShare float64 `json:"freeAllocationShare"`
}

// AuctionParams controls auction timing and optional year-indexed real volumes.
type AuctionParams struct {
	Mode        string      `json:"mode"`
	Interval    int         `json:"interval"`
	RealVolumes map[int]int `json:"realVolumes,omitempty"`
}

// MSRParams configures the Market Stability Reserve.
type MSRParams struct {
	UpperThreshold    int     `json:"upperThreshold"`
	LowerThreshold    int     `json:"lowerThreshold"`
	WithdrawalRate    float64 `json:"withdrawalRate"`
	ReinjectionAmount int     `json:"reinjectionAmount"`
	InitialReserve    int     `json:"initialReserve"`
}

// ShockParams defines an inclusive turn range with reduced industrial activity; a zero magnitude disables the shock.
type ShockParams struct {
	Start     int     `json:"start"`
	End       int     `json:"end"`
	Magnitude float64 `json:"magnitude"`
}

// TestedRulesParams contains optional market rules and the transaction fee.
type TestedRulesParams struct {
	FeeRate        float64              `json:"feeRate"`
	CircuitBreaker CircuitBreakerParams `json:"circuitBreaker"`
	PriceCorridor  PriceCorridorParams  `json:"priceCorridor"`
	PositionLimit  PositionLimitParams  `json:"positionLimit"`
}

// CircuitBreakerParams configures the circuit breaker (R31).
type CircuitBreakerParams struct {
	Enabled            bool    `json:"enabled"`
	Threshold          float64 `json:"threshold"`
	SuspensionDuration int     `json:"suspensionDuration"`
}

// PriceCorridorParams configures the price corridor (R32).
type PriceCorridorParams struct {
	Enabled bool    `json:"enabled"`
	Floor   float64 `json:"floor"`
	Ceiling float64 `json:"ceiling"`
}

// PositionLimitParams configures the position limit (R33).
type PositionLimitParams struct {
	Enabled bool `json:"enabled"`
	Limit   int  `json:"limit"`
}

// RealDataParams points to the real price file and its start date.
type RealDataParams struct {
	PriceFile string `json:"priceFile"`
	StartDate string `json:"startDate"`
}

// LoadFromFile reads a strict JSON scenario, applies defaults, and validates it.
func LoadFromFile(path string) (Scenario, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Scenario{}, fmt.Errorf("read scenario %q: %w", path, err)
	}

	s, err := Parse(data)
	if err != nil {
		return Scenario{}, fmt.Errorf("load scenario %q: %w", path, err)
	}
	return s, nil
}

// Parse decodes a scenario from memory, applies defaults and validates it.
func Parse(data []byte) (Scenario, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return Scenario{}, fmt.Errorf("decode scenario: %w", err)
	}
	for _, field := range []string{"turnsPerYear", "penaltyPerTon"} {
		if value, ok := fields[field]; ok && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return Scenario{}, fmt.Errorf("decode scenario: %w", invalid(field, "must not be empty (null)"))
		}
	}

	s := Scenario{
		TurnsPerYear:  50,
		PenaltyPerTon: 100,
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&s); err != nil {
		return Scenario{}, fmt.Errorf("decode scenario: %w", decodeFieldError(err))
	}

	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return Scenario{}, fmt.Errorf("decode scenario: multiple JSON values")
		}
		return Scenario{}, fmt.Errorf("decode scenario: %w", err)
	}

	if err := s.validate(); err != nil {
		return Scenario{}, fmt.Errorf("validate scenario: %w", err)
	}
	return s, nil
}

// decodeFieldError turns a JSON decoding error into a FieldError.
func decodeFieldError(err error) error {
	var typeError *json.UnmarshalTypeError
	if errors.As(err, &typeError) && typeError.Field != "" {
		return invalid(bracketIndexes(typeError.Field), "wrong value type (expected %s)", jsonTypeName(typeError.Type.Kind()))
	}
	if name, found := strings.CutPrefix(err.Error(), "json: unknown field "); found {
		return invalid(strings.Trim(name, `"`), "unknown parameter (typo?)")
	}
	return err
}

// bracketIndexes rewrites "a.0.b" as "a[0].b".
func bracketIndexes(path string) string {
	parts := strings.Split(path, ".")
	var b strings.Builder
	for i, part := range parts {
		if _, err := strconv.Atoi(part); err == nil && i > 0 {
			b.WriteString("[" + part + "]")
			continue
		}
		if i > 0 {
			b.WriteString(".")
		}
		b.WriteString(part)
	}
	return b.String()
}

// jsonTypeName names the JSON type expected by a Go type.
func jsonTypeName(kind reflect.Kind) string {
	switch kind {
	case reflect.Bool:
		return "true or false"
	case reflect.String:
		return "text"
	case reflect.Slice, reflect.Array:
		return "list"
	case reflect.Struct, reflect.Map:
		return "object"
	default:
		return "number"
	}
}

// FieldError is a validation error on one parameter.
type FieldError struct {
	Field   string
	Message string
}

// Error returns "<path>: <message>".
func (e *FieldError) Error() string {
	return e.Field + ": " + e.Message
}

// invalid builds a FieldError.
func invalid(field string, format string, args ...any) error {
	return &FieldError{Field: field, Message: fmt.Sprintf(format, args...)}
}

// Repeated validation messages.
const (
	mustBePositive    = "must be greater than 0"
	mustBeAtLeastOne  = "must be at least 1"
	mustNotBeNegative = "must not be negative"
	mustBePercent     = "must be between 0 and 100%%"
)

// validate checks shared settings and the settings of each enabled feature.
func (s Scenario) validate() error {
	if strings.TrimSpace(s.Name) == "" {
		return invalid("name", "the name is required")
	}
	if s.NbYears <= 0 {
		return invalid("nbYears", mustBeAtLeastOne)
	}
	if s.TurnsPerYear <= 0 {
		return invalid("turnsPerYear", mustBeAtLeastOne)
	}
	if s.InitialPrice <= 0 {
		return invalid("initialPrice", mustBePositive)
	}
	if s.PenaltyPerTon <= 0 {
		return invalid("penaltyPerTon", mustBePositive)
	}

	for i, industrial := range s.Industrials {
		if err := validateIndustrial(i, industrial); err != nil {
			return err
		}
	}
	for field, count := range map[string]int{"nbRandomTraders": s.NbRandomTraders, "nbTrendFollowers": s.NbTrendFollowers, "nbMarketMakers": s.NbMarketMakers} {
		if count < 0 {
			return invalid(field, mustNotBeNegative)
		}
	}
	if s.NbRandomTraders > 0 {
		if s.RandomTrader.MaxPriceDeviation < 0 || s.RandomTrader.MaxPriceDeviation >= 1 {
			return invalid("randomTrader.maxPriceDeviation", "must be at least 0 and below 100%%")
		}
		if s.RandomTrader.MaxQuantity <= 0 {
			return invalid("randomTrader.maxQuantity", mustBeAtLeastOne)
		}
		if err := validateStartingPortfolio("randomTrader", s.RandomTrader.InitialCash, s.RandomTrader.InitialAllowances); err != nil {
			return err
		}
	}
	if s.NbTrendFollowers > 0 {
		if s.TrendFollower.Window <= 0 {
			return invalid("trendFollower.window", mustBeAtLeastOne)
		}
		if s.TrendFollower.Quantity <= 0 {
			return invalid("trendFollower.quantity", mustBeAtLeastOne)
		}
		if s.TrendFollower.PriceOffset < 0 || s.TrendFollower.PriceOffset >= 1 {
			return invalid("trendFollower.priceOffset", "must be at least 0 and below 100%%")
		}
		if err := validateStartingPortfolio("trendFollower", s.TrendFollower.InitialCash, s.TrendFollower.InitialAllowances); err != nil {
			return err
		}
	}
	if s.NbMarketMakers > 0 {
		if s.MarketMaker.BaseSpread < 0 || s.MarketMaker.BaseSpread >= 2 {
			return invalid("marketMaker.baseSpread", "must be at least 0 and below 200%%")
		}
		if s.MarketMaker.TargetStock < 0 {
			return invalid("marketMaker.targetStock", mustNotBeNegative)
		}
		if s.MarketMaker.Quantity <= 0 {
			return invalid("marketMaker.quantity", mustBeAtLeastOne)
		}
		if err := validateStartingPortfolio("marketMaker", s.MarketMaker.InitialCash, s.MarketMaker.InitialAllowances); err != nil {
			return err
		}
	}

	if err := s.validateCapAndAuctions(); err != nil {
		return err
	}
	if err := s.validateMSR(); err != nil {
		return err
	}
	if err := s.validateShock(); err != nil {
		return err
	}
	if err := s.validateRules(); err != nil {
		return err
	}
	return s.validateRealData()
}

func validateIndustrial(index int, p IndustrialParams) error {
	prefix := fmt.Sprintf("industrials[%d]", index)
	field := func(name string) string { return prefix + "." + name }
	if p.Count <= 0 {
		return invalid(field("count"), mustBeAtLeastOne)
	}
	if strings.TrimSpace(p.Sector) == "" {
		return invalid(field("sector"), "the sector is required")
	}
	if p.Production <= 0 {
		return invalid(field("production"), mustBePositive)
	}
	if p.Intensity <= 0 {
		return invalid(field("intensity"), mustBePositive)
	}
	if p.Benchmark < 0 {
		return invalid(field("benchmark"), mustNotBeNegative)
	}
	if p.AbatementCost < 0 {
		return invalid(field("abatementCost"), mustNotBeNegative)
	}
	if p.ReductionPerInvestment < 0 || p.ReductionPerInvestment > 1 {
		return invalid(field("reductionPerInvestment"), mustBePercent)
	}
	if p.InvestmentDelay < 0 {
		return invalid(field("investmentDelay"), mustNotBeNegative)
	}
	if p.CostGrowth < 0 {
		return invalid(field("costGrowth"), mustNotBeNegative)
	}
	if p.MinIntensity < 0 || p.MinIntensity > p.Intensity {
		return invalid(field("minIntensity"), "must be between 0 and the starting intensity")
	}
	if !fractionBetweenZeroAndOne(p.MinBuyShare) {
		return invalid(field("minBuyShare"), mustBePercent)
	}
	if !fractionBetweenZeroAndOne(p.MaxBuyShare) {
		return invalid(field("maxBuyShare"), mustBePercent)
	}
	if p.MinBuyShare > p.MaxBuyShare {
		return invalid(field("maxBuyShare"), "must be at least the minimum buy share")
	}
	if p.MinUrgency < 0 {
		return invalid(field("minUrgency"), mustNotBeNegative)
	}
	if p.MaxUrgency < p.MinUrgency {
		return invalid(field("maxUrgency"), "must be at least the minimum urgency")
	}
	if !fractionBetweenZeroAndOne(p.SellShare) {
		return invalid(field("sellShare"), mustBePercent)
	}
	return validateStartingPortfolio(prefix, p.InitialCash, p.InitialAllowances)
}

func validateStartingPortfolio(name string, cash float64, allowances int) error {
	if cash < 0 {
		return invalid(name+".initialCash", mustNotBeNegative)
	}
	if allowances < 0 {
		return invalid(name+".initialAllowances", mustNotBeNegative)
	}
	return nil
}

func (s Scenario) validateCapAndAuctions() error {
	switch s.Cap.Trajectory {
	case TrajectoryStable, TrajectoryLinear, TrajectoryGeometric:
	default:
		return invalid("cap.trajectory", "must be %q, %q or %q", TrajectoryStable, TrajectoryLinear, TrajectoryGeometric)
	}
	if s.Cap.InitialCap <= 0 {
		return invalid("cap.initialCap", mustBeAtLeastOne)
	}
	if !fractionBetweenZeroAndOne(s.Cap.ReductionRate) {
		return invalid("cap.reductionRate", mustBePercent)
	}
	if !fractionBetweenZeroAndOne(s.Cap.FreeAllocationShare) {
		return invalid("cap.freeAllocationShare", mustBePercent)
	}

	if s.Auctions.Mode != AuctionModeComputed && s.Auctions.Mode != AuctionModeRealData {
		return invalid("auctions.mode", "must be %q or %q", AuctionModeComputed, AuctionModeRealData)
	}
	if s.Auctions.Interval <= 0 {
		return invalid("auctions.interval", mustBeAtLeastOne)
	}
	if s.Auctions.Mode == AuctionModeRealData {
		for year := 1; year <= s.NbYears; year++ {
			volume, ok := s.Auctions.RealVolumes[year]
			if !ok {
				return invalid("auctions.realVolumes", "the volume of year %d is missing", year)
			}
			if volume < 0 {
				return invalid("auctions.realVolumes", "the volume of year %d must not be negative", year)
			}
		}
	}
	for year, volume := range s.Auctions.RealVolumes {
		if year <= 0 || year > s.NbYears || volume < 0 {
			return invalid("auctions.realVolumes", "invalid year or volume: %d=%d", year, volume)
		}
	}
	return nil
}

func (s Scenario) validateMSR() error {
	if s.MSR.LowerThreshold < 0 {
		return invalid("msr.lowerThreshold", mustNotBeNegative)
	}
	if s.MSR.UpperThreshold < s.MSR.LowerThreshold {
		return invalid("msr.upperThreshold", "must be at least the lower threshold")
	}
	if !fractionBetweenZeroAndOne(s.MSR.WithdrawalRate) {
		return invalid("msr.withdrawalRate", mustBePercent)
	}
	if s.MSR.ReinjectionAmount < 0 {
		return invalid("msr.reinjectionAmount", mustNotBeNegative)
	}
	if s.MSR.InitialReserve < 0 {
		return invalid("msr.initialReserve", mustNotBeNegative)
	}
	return nil
}

func (s Scenario) validateShock() error {
	if s.Shock.Start < 0 {
		return invalid("shock.start", mustNotBeNegative)
	}
	if s.Shock.End < 0 {
		return invalid("shock.end", mustNotBeNegative)
	}
	if s.Shock.Magnitude < 0 || s.Shock.Magnitude > 1 {
		return invalid("shock.magnitude", mustBePercent)
	}
	if s.Shock.Magnitude > 0 {
		lastTurn := s.NbYears * s.TurnsPerYear
		if s.Shock.Start < 1 {
			return invalid("shock.start", "must be at least 1 when the shock is active")
		}
		if s.Shock.End < s.Shock.Start {
			return invalid("shock.end", "must be at least the start turn (%d)", s.Shock.Start)
		}
		if s.Shock.End > lastTurn {
			return invalid("shock.end", "must be at most %d, the last turn of the simulation", lastTurn)
		}
	}
	return nil
}

func (s Scenario) validateRules() error {
	if !fractionBetweenZeroAndOne(s.TestedRules.FeeRate) {
		return invalid("testedRules.feeRate", mustBePercent)
	}
	cb := s.TestedRules.CircuitBreaker
	if cb.Enabled && cb.Threshold < 0 {
		return invalid("testedRules.circuitBreaker.threshold", mustNotBeNegative)
	}
	if cb.Enabled && cb.SuspensionDuration <= 0 {
		return invalid("testedRules.circuitBreaker.suspensionDuration", "must be at least 1 turn")
	}
	corridor := s.TestedRules.PriceCorridor
	if corridor.Enabled && corridor.Floor < 0 {
		return invalid("testedRules.priceCorridor.floor", mustNotBeNegative)
	}
	if corridor.Enabled && corridor.Ceiling < corridor.Floor {
		return invalid("testedRules.priceCorridor.ceiling", "must be at least the price floor")
	}
	limit := s.TestedRules.PositionLimit
	if limit.Enabled && limit.Limit < 0 {
		return invalid("testedRules.positionLimit.limit", mustNotBeNegative)
	}
	return nil
}

func (s Scenario) validateRealData() error {
	if s.RealData.PriceFile == "" {
		if s.RealData.StartDate != "" {
			return invalid("realData.priceFile", "required when a start date is given")
		}
		return nil
	}
	if s.RealData.StartDate == "" {
		return invalid("realData.startDate", "required when a price file is given")
	}
	if _, err := time.Parse("2006-01-02", s.RealData.StartDate); err != nil {
		return invalid("realData.startDate", "must use the YYYY-MM-DD format")
	}
	return nil
}

func fractionBetweenZeroAndOne(value float64) bool {
	return value >= 0 && value <= 1
}

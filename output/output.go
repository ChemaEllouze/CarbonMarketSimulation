// Package output defines the simulation reports shared by observers.
package output

import "carbonmarket/market"

// TurnReport contains the market state and indicators produced for one turn.
type TurnReport struct {
	Turn                  int                `json:"turn"`
	Year                  int                `json:"year"`
	Quote                 market.Quote       `json:"quote"`
	Trades                []market.Trade     `json:"trades"`
	LastBids              []market.Order     `json:"lastBids"`
	LastAsks              []market.Order     `json:"lastAsks"`
	FundamentalValue      float64            `json:"fundamentalValue"`
	IsSuspended           bool               `json:"isSuspended"`
	CirculatingAllowances int                `json:"circulatingAllowances"`
	Indicators            map[string]float64 `json:"indicators"`
	Agents                []AgentReport      `json:"agents"`
	CapByYear             []int              `json:"capByYear"`
}

// AgentReport describes the wallet of an agent at the end of a turn.
type AgentReport struct {
	Id         string  `json:"id"`
	Type       string  `json:"type"`
	Sector     string  `json:"sector,omitempty"`
	Cash       float64 `json:"cash"`
	Allowances int     `json:"allowances"`
	Wealth     float64 `json:"wealth"`
}

// Observer receives each turn's report and a final notification when the run ends.
type Observer interface {
	OnTurn(r TurnReport)
	OnEnd()
}

// Indicator keys used in TurnReport.Indicators; relative values are fractions.
const (
	IndicatorReturn              = "return"
	IndicatorVolatility          = "volatility"
	IndicatorMaxDrawdown         = "maxDrawdown"
	IndicatorDeviationFromFV     = "deviationFromFV"
	IndicatorSpread              = "spread"
	IndicatorYearEmissions       = "yearEmissions"
	IndicatorMSRReserve          = "msrReserve"
	IndicatorInterventions       = "interventions"
	IndicatorRejectedOrders      = "rejectedOrders"
	IndicatorCompliance          = "complianceRate"
	IndicatorYearCap             = "yearCap"
	IndicatorTurnsUntilSurrender = "turnsUntilSurrender"
	IndicatorWealthPrefix        = "wealth."
)

// VolatilityWindow is the number of returns used by the volatility.
const VolatilityWindow = 20

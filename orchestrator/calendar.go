package orchestrator

// Calendar maps turns to years, auctions and surrenders.
type Calendar struct {
	TurnsPerYear    int
	NbYears         int
	AuctionInterval int
}

// GetYear returns the year of a turn, starting at 1.
func (c Calendar) GetYear(turn int) int {
	return (turn-1)/c.TurnsPerYear + 1
}

// GetTotalTurns returns the number of turns of the simulation.
func (c Calendar) GetTotalTurns() int {
	return c.NbYears * c.TurnsPerYear
}

// IsFirstTurnOfYear reports whether a turn starts a year.
func (c Calendar) IsFirstTurnOfYear(turn int) bool {
	return (turn-1)%c.TurnsPerYear == 0
}

// IsLastTurnOfYear reports whether a turn ends a year.
func (c Calendar) IsLastTurnOfYear(turn int) bool {
	return turn%c.TurnsPerYear == 0
}

// IsAuctionTurn reports whether the regulator auctions on a turn.
func (c Calendar) IsAuctionTurn(turn int) bool {
	position := (turn-1)%c.TurnsPerYear + 1
	return (position-1)%c.AuctionInterval == 0
}

// GetTurnsUntilSurrender returns the turns left before the surrender.
func (c Calendar) GetTurnsUntilSurrender(turn int) int {
	position := (turn-1)%c.TurnsPerYear + 1
	return c.TurnsPerYear - position
}

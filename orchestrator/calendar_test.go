package orchestrator

import "testing"

func TestCalendarYearAndBoundaries(t *testing.T) {
	calendar := Calendar{TurnsPerYear: 5, NbYears: 2, AuctionInterval: 2}

	tests := []struct {
		turn int
		year int
	}{
		{turn: 1, year: 1},
		{turn: 5, year: 1},
		{turn: 6, year: 2},
		{turn: 10, year: 2},
	}
	for _, test := range tests {
		if got := calendar.GetYear(test.turn); got != test.year {
			t.Errorf("GetYear(%d) = %d, want %d", test.turn, got, test.year)
		}
	}

	if got := calendar.GetTotalTurns(); got != 10 {
		t.Errorf("GetTotalTurns() = %d, want 10", got)
	}

	for _, test := range []struct {
		turn  int
		first bool
		last  bool
	}{
		{turn: 1, first: true},
		{turn: 3},
		{turn: 5, last: true},
		{turn: 6, first: true},
		{turn: 10, last: true},
	} {
		if got := calendar.IsFirstTurnOfYear(test.turn); got != test.first {
			t.Errorf("IsFirstTurnOfYear(%d) = %t, want %t", test.turn, got, test.first)
		}
		if got := calendar.IsLastTurnOfYear(test.turn); got != test.last {
			t.Errorf("IsLastTurnOfYear(%d) = %t, want %t", test.turn, got, test.last)
		}
	}
}

func TestCalendarTurnsUntilSurrender(t *testing.T) {
	calendar := Calendar{TurnsPerYear: 5, NbYears: 2, AuctionInterval: 2}

	for _, test := range []struct {
		turn  int
		turns int
	}{
		{turn: 1, turns: 4},
		{turn: 3, turns: 2},
		{turn: 5, turns: 0},
		{turn: 6, turns: 4},
		{turn: 10, turns: 0},
	} {
		if got := calendar.GetTurnsUntilSurrender(test.turn); got != test.turns {
			t.Errorf("GetTurnsUntilSurrender(%d) = %d, want %d", test.turn, got, test.turns)
		}
	}
}

func TestCalendarAuctionTurns(t *testing.T) {
	calendar := Calendar{TurnsPerYear: 5, NbYears: 2, AuctionInterval: 2}

	for _, test := range []struct {
		turn    int
		auction bool
	}{
		{turn: 1, auction: true},
		{turn: 2},
		{turn: 3, auction: true},
		{turn: 5, auction: true},
		{turn: 6, auction: true},
		{turn: 8, auction: true},
		{turn: 10, auction: true},
	} {
		if got := calendar.IsAuctionTurn(test.turn); got != test.auction {
			t.Errorf("IsAuctionTurn(%d) = %t, want %t", test.turn, got, test.auction)
		}
	}
}

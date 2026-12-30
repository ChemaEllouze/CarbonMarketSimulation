package market

// Wallet holds the cash and allowances of an agent.
type Wallet struct {
	Cash       float64
	Allowances int
}

// Wealth returns the cash plus the value of the allowances at the given price.
func (w Wallet) Wealth(price float64) float64 {
	return w.Cash + float64(w.Allowances)*price
}

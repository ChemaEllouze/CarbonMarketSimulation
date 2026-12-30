package market

// Trade is an exchange of allowances between a buyer and a seller.
type Trade struct {
	Turn     int     `json:"turn"`
	Buyer    string  `json:"buyer"`
	Seller   string  `json:"seller"`
	Price    float64 `json:"price"`
	Quantity int     `json:"quantity"`
}

// Amount returns the total value of the trade.
func (t Trade) Amount() float64 {
	return t.Price * float64(t.Quantity)
}

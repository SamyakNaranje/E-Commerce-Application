package models

import "time"

var shopTimeZone = time.FixedZone("IST", 5*60*60+30*60)

func ShopDate(now time.Time) string {
	return now.In(shopTimeZone).Format("2006-01-02")
}

func (p Product) Expired(now time.Time) bool {
	return p.ExpiryDate != "" && p.ExpiryDate < ShopDate(now)
}

func (p Product) SellingPrice(user User, quantity int64) int64 {
	if user.CustomerType == "wholesale" && user.WholesaleApproved && p.WholesalePricePaise > 0 && p.WholesaleMinQuantity > 0 && quantity >= p.WholesaleMinQuantity {
		return p.WholesalePricePaise
	}
	return p.PricePaise
}

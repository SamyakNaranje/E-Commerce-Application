package controllers

import (
	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"strings"
	"time"
)

const catalogDate = "2006-01-02"

type productMetadata struct {
	Brand      *string `json:"brand" binding:"omitempty,max=100"`
	Barcode    *string `json:"barcode" binding:"omitempty,max=80"`
	ExpiryDate *string `json:"expiry_date"`
	MRP        *int64  `json:"mrp_paise" binding:"omitempty,gte=0,lte=1000000000"`
	Cost       *int64  `json:"purchase_price_paise" binding:"omitempty,gte=0,lte=1000000000"`
	Wholesale  *int64  `json:"wholesale_price_paise" binding:"omitempty,gte=0,lte=1000000000"`
	Minimum    *int64  `json:"wholesale_min_quantity" binding:"omitempty,gte=0,lte=1000"`
}

func (m productMetadata) apply(p *models.Product) string {
	if m.Brand != nil {
		p.Brand = strings.TrimSpace(*m.Brand)
	}
	if m.Barcode != nil {
		p.Barcode = strings.TrimSpace(*m.Barcode)
	}
	if m.ExpiryDate != nil {
		p.ExpiryDate = strings.TrimSpace(*m.ExpiryDate)
		if p.ExpiryDate != "" {
			if _, err := time.Parse(catalogDate, p.ExpiryDate); err != nil {
				return "Enter a valid expiry date."
			}
		}
	}
	if m.MRP != nil {
		p.MRPPaise = *m.MRP
	}
	if m.Cost != nil {
		p.PurchasePricePaise = *m.Cost
	}
	if m.Wholesale != nil {
		p.WholesalePricePaise = *m.Wholesale
	}
	if m.Minimum != nil {
		p.WholesaleMinQuantity = *m.Minimum
	}
	if p.MRPPaise > 0 && p.MRPPaise < p.PricePaise {
		return "MRP must be at least the selling price."
	}
	if p.WholesalePricePaise > p.PricePaise {
		return "Wholesale price cannot exceed the retail price."
	}
	if (p.WholesalePricePaise > 0) != (p.WholesaleMinQuantity > 0) {
		return "Set both wholesale price and minimum quantity."
	}
	return ""
}

type invalidProductMetadata string

func (e invalidProductMetadata) Error() string { return string(e) }

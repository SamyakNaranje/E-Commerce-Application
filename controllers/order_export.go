package controllers

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func csvLiteral(value string) string {
	trimmed := strings.TrimLeftFunc(value, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\uFEFF' })
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + value
	}
	if strings.HasPrefix(value, "\t") || strings.HasPrefix(value, "\r") || strings.HasPrefix(value, "\n") {
		return "'" + value
	}
	return value
}

func (h Orders) CSV(c *gin.Context) {
	db := h.DB.WithContext(c.Request.Context())
	var output bytes.Buffer
	output.WriteString("\uFEFF")
	writer := csv.NewWriter(&output)
	writer.UseCRLF = true
	if err := writer.Write([]string{"order_id", "order_date_ist", "customer_id", "customer_name", "login_email", "profile_mobile", "fulfillment", "delivery_or_pickup_details", "order_status", "items_with_qty_and_unit_price_inr", "total_units", "subtotal_inr", "discount_inr", "coupon", "delivery_charge_inr", "order_total_inr", "payment_method", "payment_status", "amount_paid_inr", "payment_reference"}); err != nil {
		catalogError(c, err)
		return
	}

	var orders []models.Order
	err := db.Where(placedOrdersFilter, reservationStatuses).Preload("User", func(q *gorm.DB) *gorm.DB { return q.Select("id", "name", "email", "phone") }).
		Preload("Items", func(q *gorm.DB) *gorm.DB { return q.Order("id ASC") }).
		FindInBatches(&orders, 250, func(tx *gorm.DB, _ int) error {
			ids := make([]uint64, len(orders))
			for i, order := range orders {
				ids[i] = order.ID
			}
			var payments []models.Payment
			if err := tx.Where("order_id IN ?", ids).Find(&payments).Error; err != nil {
				return err
			}
			byOrder := make(map[uint64]models.Payment, len(payments))
			for _, payment := range payments {
				byOrder[payment.OrderID] = payment
			}
			for _, order := range orders {
				payment := byOrder[order.ID]
				email := ""
				if order.User.Email != nil {
					email = *order.User.Email
				}
				var items []string
				var units int64
				for _, item := range order.Items {
					units += item.Quantity
					items = append(items, fmt.Sprintf("%s x%d @ %s", item.ProductName, item.Quantity, decimalINR(item.UnitPricePaise)))
				}
				paid := ""
				if payment.Status == "paid" {
					paid = decimalINR(payment.AmountPaise)
				}
				if err := writer.Write([]string{
					strconv.FormatUint(order.ID, 10), order.PlacementTime().In(reportIST).Format(time.DateTime), strconv.FormatUint(order.UserID, 10),
					csvLiteral(order.User.Name), csvLiteral(email), csvLiteral(order.User.Phone),
					order.Fulfillment, csvLiteral(order.DeliveryAddress), order.Status, csvLiteral(strings.Join(items, " | ")),
					strconv.FormatInt(units, 10), decimalINR(order.SubtotalPaise), decimalINR(order.DiscountPaise), csvLiteral(order.CouponCode),
					decimalINR(order.DeliveryChargePaise), decimalINR(order.TotalPaise), payment.Method, payment.Status, paid, csvLiteral(payment.Reference),
				}); err != nil {
					return err
				}
			}
			return nil
		}).Error
	if err != nil {
		catalogError(c, err)
		return
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		catalogError(c, err)
		return
	}
	c.Header("Content-Disposition", "attachment; filename=beauty-hub-orders.csv")
	c.Data(200, "text/csv; charset=utf-8", output.Bytes())
}

var reportIST = time.FixedZone("IST", 5*60*60+30*60)

func decimalINR(paise int64) string {
	return fmt.Sprintf("%d.%02d", paise/100, paise%100)
}

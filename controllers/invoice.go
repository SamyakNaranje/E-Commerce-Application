package controllers

import (
	"bytes"
	"fmt"
	"html/template"
	"mime"
	"strings"
	"time"
	"unicode"

	"github.com/SamyakNaranje/E-Commerce-Application/assets"
	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const invoiceSeller = "Beauty Hub"

type invoiceLine struct {
	Name                  string
	Quantity              int64
	MRP, UnitPrice, Total string
}

type invoiceField struct{ Label, Value string }

type invoiceDocument struct {
	Title, Seller, Number, OrderDate, PaidDate, Payment, Reference, AddressLabel, Address, Coupon string
	Customer, Phone, PaymentStatus, MRPTotal, StoreSubtotal, Savings, SavingsLabel                string
	Items                                                                                         []invoiceLine
	Totals                                                                                        []invoiceField
}

var invoiceHTML = template.Must(template.New("invoice").Funcs(template.FuncMap{
	"invoiceCSS": func() template.CSS { return template.CSS(assets.InvoiceCSS) },
	"money": func(value string) string {
		if value == "" {
			return "\u2014"
		}
		return "\u20b9" + invoiceMoneyText(value)
	},
}).Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>{{.Seller}} invoice {{.Number}}</title>
<style>
body{margin:2rem auto;width:min(94%,54rem);font:16px system-ui;color:#302125}
*{box-sizing:border-box}
{{invoiceCSS}}
@media print{body{margin:0;width:100%}tr,header,.beauty-invoice-summary{break-inside:avoid}*{print-color-adjust:exact}}
</style></head><body>
<article class="beauty-invoice">
<header>
<div class="invoice-brand"><span class="invoice-monogram" aria-hidden="true">BH</span><strong>{{.Seller}}</strong><span class="invoice-byline">by VM Enterprises</span></div>
<div class="invoice-identity"><small>Shopping invoice</small><b>{{.Number}}</b><span class="beauty-invoice-status">{{.PaymentStatus}}</span></div>
</header>
<div class="beauty-invoice-content">
<dl class="beauty-invoice-facts">
<div><dt>Order date (IST)</dt><dd>{{.OrderDate}}</dd></div>
<div><dt>Payment recorded (IST)</dt><dd>{{.PaidDate}}</dd></div>
<div><dt>Payment method</dt><dd>{{.Payment}}</dd></div>
<div><dt>Coupon applied</dt><dd>{{if .Coupon}}{{.Coupon}}{{else}}&mdash;{{end}}</dd></div>
{{if .Reference}}<div><dt>Transaction reference</dt><dd>{{.Reference}}</dd></div>{{end}}
</dl>
<section class="beauty-invoice-address"><b>{{.AddressLabel}}</b><strong>{{.Customer}}{{if and .Customer .Phone}} | {{end}}{{.Phone}}</strong><span>{{.Address}}</span></section>
<h3 class="beauty-invoice-heading">Your shopping</h3>
<div class="beauty-invoice-items"><table><thead><tr><th>Item</th><th>Qty</th><th>MRP</th><th>Unit price</th><th>Total</th></tr></thead>
<tbody>{{range .Items}}<tr><td>{{.Name}}</td><td>{{.Quantity}}</td><td>{{money .MRP}}</td><td>{{money .UnitPrice}}</td><td>{{money .Total}}</td></tr>{{end}}</tbody></table></div>
{{if not .MRPTotal}}<p class="beauty-invoice-note">Savings include coupon discounts and price reductions on items with a recorded MRP.</p>{{end}}
<div class="beauty-invoice-summary">
<section class="beauty-invoice-comparison"><dl>
<div><dt>MRP total</dt><dd>{{if .MRPTotal}}{{money .MRPTotal}}{{else}}Not available{{end}}</dd></div>
<div><dt>Beauty Hub subtotal</dt><dd>{{money .StoreSubtotal}}</dd></div>
<div><dt>{{.SavingsLabel}}</dt><dd>{{money .Savings}}</dd></div>
</dl></section>
<dl class="beauty-invoice-totals">{{range .Totals}}<div><dt>{{if eq .Label "Discount"}}Coupon discount{{else if eq .Label "Delivery charge"}}Delivery{{else}}{{.Label}}{{end}}</dt><dd>{{if and (eq .Label "Discount") (ne .Value "0.00")}}&minus;{{end}}{{money .Value}}</dd></div>{{end}}</dl>
</div>
{{if and .Savings (ne .Savings "0.00")}}<section class="beauty-invoice-savings">
<strong><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M2 14 14 2h8v8L10 22Z M18 6a1 1 0 1 1-2 0 1 1 0 1 1 2 0"/></svg>{{money .Savings}}</strong>
<span>You saved on your shopping!</span></section>{{end}}
<footer>Thank you for shopping with {{.Seller}}.</footer>
</div></article></body></html>`))

func newInvoice(order models.Order, payment models.Payment) invoiceDocument {
	date := func(at time.Time) string { return at.In(reportIST).Format("02 Jan 2006, 15:04") }
	recorded := payment.UpdatedAt
	if payment.UPITransaction != nil {
		recorded = payment.UPITransaction.VerifiedAt
	}
	method := strings.ToUpper(payment.Method)
	if payment.Method == "cod" {
		method = "Cash on delivery"
		if order.Fulfillment == "pickup" {
			method = "Cash at pickup"
		}
	}
	label := "Delivery address"
	if order.Fulfillment == "pickup" {
		label = "Shop pickup details"
	}
	doc := invoiceDocument{
		Title: "Paid invoice", Seller: invoiceSeller, Number: fmt.Sprintf("BH-%d", order.ID), OrderDate: date(order.PlacementTime()),
		PaidDate: date(recorded), Payment: method, Reference: payment.Reference, Address: order.DeliveryAddress, AddressLabel: label, Coupon: order.CouponCode,
		Customer: order.ContactName, Phone: order.DeliveryPhone, PaymentStatus: strings.ToUpper(payment.Status),
		StoreSubtotal: decimalINR(order.SubtotalPaise),
		Totals: []invoiceField{
			{"Subtotal", decimalINR(order.SubtotalPaise)},
			{"Discount", decimalINR(order.DiscountPaise)},
			{"Delivery charge", decimalINR(order.DeliveryChargePaise)},
			{"Total paid", decimalINR(payment.AmountPaise)},
		},
	}
	if order.Fulfillment == "delivery" && doc.Customer != "" && doc.Phone != "" {
		doc.Address = strings.TrimPrefix(doc.Address, doc.Customer+", "+doc.Phone+", ")
	}
	if payment.Status != "paid" {
		doc.Title = "Order invoice"
		doc.PaidDate = "Not recorded"
		doc.Payment += " (" + payment.Status + ")"
		doc.Totals[len(doc.Totals)-1] = invoiceField{"Order total", decimalINR(order.TotalPaise)}
	}
	mrpAvailable := len(order.Items) > 0
	var mrpTotal, knownSubtotal int64
	for _, item := range order.Items {
		line := invoiceLine{Name: item.ProductName, Quantity: item.Quantity, UnitPrice: decimalINR(item.UnitPricePaise), Total: decimalINR(item.Quantity * item.UnitPricePaise)}
		if item.MRPPaise == nil || *item.MRPPaise <= 0 {
			mrpAvailable = false
		} else {
			line.MRP = decimalINR(*item.MRPPaise)
			mrpTotal += *item.MRPPaise * item.Quantity
			knownSubtotal += item.UnitPricePaise * item.Quantity
		}
		doc.Items = append(doc.Items, line)
	}
	savings := order.DiscountPaise
	doc.SavingsLabel = "Coupon savings"
	if mrpAvailable {
		doc.MRPTotal = decimalINR(mrpTotal)
	}
	// Compare only lines with a recorded MRP. Missing prices must not erase known savings.
	if mrpTotal > knownSubtotal {
		savings += mrpTotal - knownSubtotal
		doc.SavingsLabel = "Price savings"
		if order.DiscountPaise > 0 {
			doc.SavingsLabel = "Price and coupon savings"
		}
	}
	doc.Savings = decimalINR(savings)
	return doc
}

func invoiceForOrder(db *gorm.DB, order models.Order) (invoiceDocument, error) {
	if order.IsPaymentReservation() {
		return invoiceDocument{}, errOrderState
	}
	if order.Items == nil {
		if err := db.Where("order_id = ?", order.ID).Order("id").Find(&order.Items).Error; err != nil {
			return invoiceDocument{}, err
		}
	}
	name, err := orderCustomerName(db, order)
	if err != nil {
		return invoiceDocument{}, err
	}
	order.ContactName = name
	if order.DeliveryPhone == "" && order.Fulfillment == "delivery" {
		order.DeliveryPhone, err = deliveryReceiptPhone(db, order)
		if err != nil {
			return invoiceDocument{}, err
		}
	}
	var payment models.Payment
	if err := db.Preload("UPITransaction").Where("order_id = ?", order.ID).First(&payment).Error; err != nil {
		return invoiceDocument{}, err
	}
	return newInvoice(order, payment), nil
}

func invoiceFilename(doc invoiceDocument, extension string) string {
	name := strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r) || r == '-' || r == '\'' {
			return r
		}
		return ' '
	}, doc.Customer)), " ")
	if name == "" {
		name = "Customer"
	}
	return fmt.Sprintf("Order Invoice for %s - %s.%s", name, doc.Number, extension)
}

func (h Orders) Invoice(c *gin.Context) {
	db := h.DB.WithContext(c.Request.Context())
	var order models.Order
	if err := db.Where("id = ? AND user_id = ?", c.Param("id"), shoppingUser(c)).
		Preload("Items", func(q *gorm.DB) *gorm.DB { return q.Order("id ASC") }).First(&order).Error; err != nil {
		catalogError(c, err)
		return
	}
	if order.Status == "cancelled" || order.IsPaymentReservation() || (c.MustGet("user").(models.User).Guest && order.Status != "delivered") {
		c.JSON(409, gin.H{"error": "The invoice is available once payment is recorded."})
		return
	}
	doc, err := invoiceForOrder(db, order)
	if err != nil {
		catalogError(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	if c.Query("format") == "design" {
		c.JSON(200, gin.H{"invoice": doc, "header_color": defaultInvoiceHeader, "table_color": defaultInvoiceTable})
		return
	}
	if c.Query("format") == "html" {
		var output bytes.Buffer
		if err := invoiceHTML.Execute(&output, doc); err != nil {
			catalogError(c, err)
			return
		}
		c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": invoiceFilename(doc, "html")}))
		c.Data(200, "text/html; charset=utf-8", output.Bytes())
		return
	}
	disposition := "attachment"
	if c.Query("format") == "print" {
		disposition = "inline"
	}
	c.Header("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": invoiceFilename(doc, "pdf")}))
	palette, err := newInvoicePalette(c.Query("header_color"), c.Query("table_color"))
	if err != nil {
		c.Writer.Header().Del("Content-Disposition")
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.Data(200, "application/pdf", invoicePDF(doc, palette))
}

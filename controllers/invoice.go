package controllers

import (
	"bytes"
	"fmt"
	"html/template"
	"mime"
	"strings"
	"time"
	"unicode"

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

var invoiceHTML = template.Must(template.New("invoice").Parse(`<!doctype html>
<html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>{{.Seller}} invoice {{.Number}}</title>
<style>
body{margin:2rem auto;width:min(92%,50rem);font:16px system-ui;color:#302125}
header{background:#c86a88;color:#000;padding:1.3rem 1.5rem}header h1{font-family:Georgia,serif}header p,h1{margin:.25rem 0}
h2{color:#762941;font-size:1rem;margin:1.5rem 0 .35rem}p{overflow-wrap:anywhere}
.meta{display:grid;grid-template-columns:repeat(auto-fit,minmax(13rem,1fr));gap:.35rem 1rem;margin:1.2rem 0}
.meta div{overflow-wrap:anywhere}.meta b{display:block}.table{overflow:auto}
table{border-collapse:collapse;width:100%;margin-top:1rem}th,td{padding:.6rem;text-align:left;border-bottom:1px solid #ebd9df}
th{background:#f6c4d5;color:#592538}td:first-child{overflow-wrap:anywhere}td:not(:first-child){white-space:nowrap}
.totals{margin:1.25rem 0 0 auto;width:min(100%,21rem)}.totals div{display:flex;justify-content:space-between;gap:1rem;padding:.4rem .65rem}
.totals div:last-child{background:#f6c4d5;font-weight:bold}.thanks{margin-top:1.5rem;color:#762941}
@media print{body{margin:0;width:100%}tr,.totals{break-inside:avoid}*{print-color-adjust:exact}}
</style>
<header><h1>{{.Seller}}</h1><div>by VM Enterprises</div><p>{{.Title}} · {{.Number}}</p></header>
<div class="meta"><div><b>Order date (IST)</b>{{.OrderDate}}</div><div><b>Payment recorded (IST)</b>{{.PaidDate}}</div>
<div><b>Payment method</b>{{.Payment}}</div>{{if .Reference}}<div><b>Transaction reference</b>{{.Reference}}</div>{{end}}{{if .Coupon}}<div><b>Coupon</b>{{.Coupon}}</div>{{end}}</div>
<h2>{{.AddressLabel}}</h2><p>{{.Address}}</p>
<div class="table"><table><thead><tr><th>Item</th><th>Qty</th><th>Unit price (INR)</th><th>Total (INR)</th></tr></thead>
<tbody>{{range .Items}}<tr><td>{{.Name}}</td><td>{{.Quantity}}</td><td>{{.UnitPrice}}</td><td>{{.Total}}</td></tr>{{end}}</tbody></table></div>
<div class="totals">{{range .Totals}}<div><span>{{.Label}}</span><span>₹{{.Value}}</span></div>{{end}}</div>
<p class="thanks">Thank you for shopping with {{.Seller}}.</p></html>`))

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

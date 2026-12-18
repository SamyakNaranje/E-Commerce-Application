package controllers

import (
	"errors"
	"fmt"
	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/SamyakNaranje/E-Commerce-Application/services"
	"github.com/gin-gonic/gin"
	driver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"log/slog"
	"net/url"
	"strings"
	"time"
)

type Payments struct{ DB *gorm.DB }

func paymentError(c *gin.Context, err error) {
	var sqlError *driver.MySQLError
	if errors.As(err, &sqlError) {
		slog.Error("Payment database operation failed", "route", c.FullPath(), "mysql_error", sqlError.Number)
		if sqlError.Number == 1146 || sqlError.Number == 1054 {
			c.JSON(503, gin.H{"error": "Payment setup is temporarily unavailable. Please contact the shop before paying again."})
			return
		}
	}
	catalogError(c, err)
}

var errMissingVerifiedReference = errors.New("Enter the UPI transaction reference from your bank statement.")
var errPaymentState = errors.New("invalid payment state")
var errUPIWindowExpired = errors.New("The UPI payment window has expired. Check My Orders for the latest status.")

func (h Payments) Details(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	var order models.Order
	if err := h.DB.Where("id = ? AND user_id = ?", c.Param("id"), shoppingUser(c)).First(&order).Error; err != nil {
		paymentError(c, err)
		return
	}
	var p models.Payment
	if err := h.DB.WithContext(c.Request.Context()).Preload("UPITransaction").Where("order_id = ?", order.ID).First(&p).Error; err != nil {
		paymentError(c, err)
		return
	}
	if p.Status == "paid" {
		// A settlement may have committed between the order and payment reads.
		if err := h.DB.WithContext(c.Request.Context()).First(&order, order.ID).Error; err != nil {
			paymentError(c, err)
			return
		}
	}
	out := gin.H{"payment": p, "order_status": order.Status}
	if p.Status == "paid" {
		if invoice, err := invoiceForOrder(h.DB.WithContext(c.Request.Context()), order); err == nil {
			out["invoice"] = invoice
		}
	}
	if p.Gateway == services.RazorpayGateway {
		out["razorpay_order_started"] = p.RazorpayOrderID != nil
		if p.Status == "pending" && upiOrderPayable(order.Status) && p.AmountPaise > 0 {
			payBy := p.CreatedAt.Add(upiHoldDuration)
			out["pay_by"] = payBy
			if !time.Now().Before(payBy) {
				out["payment_message"] = errUPIWindowExpired.Error()
			} else if services.RazorpayConfigured() {
				out["razorpay_available"] = true
			} else {
				out["payment_message"] = errRazorpayUnavailable.Error()
			}
		}
		c.JSON(200, out)
		return
	}
	if p.Method == "upi" && p.Status == "pending" && upiOrderPayable(order.Status) && p.AmountPaise > 0 {
		payBy := p.UpdatedAt.Add(upiHoldDuration)
		out["pay_by"] = payBy
		if !time.Now().Before(payBy) {
			out["payment_message"] = errUPIWindowExpired.Error()
			c.JSON(200, out)
			return
		}
		vpa := upiAddress()
		if vpa == "" {
			out["payment_message"] = "UPI is temporarily unavailable. Check My Orders before paying."
			c.JSON(200, out)
			return
		}
		q := url.Values{"pa": {vpa}, "pn": {upiPayeeName()}, "am": {fmt.Sprintf("%d.%02d", p.AmountPaise/100, p.AmountPaise%100)}, "cu": {"INR"}, "tn": {fmt.Sprintf("Order %d", order.ID)}}
		out["upi_uri"] = "upi://pay?" + q.Encode()
		out["upi_id"] = vpa
	}
	c.JSON(200, out)
}
func (h Payments) Reference(c *gin.Context) {
	var in struct {
		Reference string `json:"reference" binding:"required,min=6,max=100"`
	}
	if c.ShouldBindJSON(&in) != nil || !upiReferencePattern.MatchString(paymentReference(in.Reference)) {
		c.JSON(400, gin.H{"error": "invalid reference"})
		return
	}
	reference := paymentReference(in.Reference)
	status := "submitted"
	err := h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var o models.Order
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND user_id = ?", c.Param("id"), shoppingUser(c)).First(&o).Error; e != nil {
			return e
		}
		var p models.Payment
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_id = ?", o.ID).First(&p).Error; e != nil {
			return e
		}
		if p.Method != "upi" || p.Gateway == services.RazorpayGateway {
			return errPaymentState
		}
		// A retry after a lost response must not repeat the notification.
		if (p.Status == "submitted" || p.Status == "paid") && paymentReference(p.Reference) == reference {
			status = p.Status
			return nil
		}
		if !upiOrderPayable(o.Status) || p.Status != "pending" {
			return errPaymentState
		}
		if !time.Now().Before(p.UpdatedAt.Add(upiHoldDuration)) {
			return errUPIWindowExpired
		}
		if err := checkVerifiedPaymentReference(tx, p.ID, reference); err != nil {
			return err
		}
		if err := tx.Model(&p).Updates(map[string]interface{}{"reference": reference, "status": "submitted"}).Error; err != nil {
			return err
		}
		return notifyCustomer(tx, o, fmt.Sprintf("Payment reference received for order #%d. Verification is pending.", o.ID))
	})
	if errors.Is(err, errUsedPaymentReference) || errors.Is(err, errUPIWindowExpired) {
		c.JSON(409, gin.H{"error": err.Error()})
		return
	}
	if errors.Is(err, errPaymentState) {
		c.JSON(409, gin.H{"error": "payment cannot be submitted"})
		return
	}
	if err != nil {
		paymentError(c, err)
		return
	}
	c.JSON(200, gin.H{"status": status, "reference": reference})
}
func (h Payments) Verify(c *gin.Context) {
	var in struct {
		upiPayerDetails
		Decision  string `json:"decision" binding:"required,oneof=approve reject"`
		Note      string `json:"note" binding:"required,max=200"`
		Reference string `json:"reference" binding:"max=100"`
	}
	if c.ShouldBindJSON(&in) != nil || strings.TrimSpace(in.Note) == "" || !in.upiPayerDetails.valid() {
		c.JSON(400, gin.H{"error": "invalid decision"})
		return
	}
	err := h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var o models.Order
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&o, "id = ?", c.Param("id")).Error; e != nil {
			return e
		}
		var p models.Payment
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_id = ?", o.ID).First(&p).Error; e != nil {
			return e
		}
		if p.Method != "upi" || p.Gateway == services.RazorpayGateway || !upiOrderPayable(o.Status) || (p.Status != "submitted" && p.Status != "pending") {
			return errPaymentState
		}
		if in.Decision == "approve" {
			reference := paymentReference(p.Reference)
			if p.Status == "pending" {
				reference = paymentReference(in.Reference)
			}
			if !upiReferencePattern.MatchString(reference) {
				return errMissingVerifiedReference
			}
			if e := approveUPI(tx, o, p, reference, shoppingUser(c), in.upiPayerDetails); e != nil {
				return e
			}
		} else {
			if p.Status != "submitted" {
				return errPaymentState
			}
			if e := tx.Model(&p).Update("status", "pending").Error; e != nil {
				return e
			}
			if e := notifyCustomer(tx, o, fmt.Sprintf("The payment reference for order #%d could not be verified. Check your payment before trying again.", o.ID)); e != nil {
				return e
			}
		}
		return tx.Create(&models.AuditLog{UserID: shoppingUser(c), Action: "payment_" + in.Decision, Resource: fmt.Sprintf("order:%d %s", o.ID, in.Note)}).Error
	})
	if errors.Is(err, errMissingVerifiedReference) {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if errors.Is(err, errUsedPaymentReference) {
		c.JSON(409, gin.H{"error": err.Error()})
		return
	}
	if errors.Is(err, errPaymentState) {
		c.JSON(409, gin.H{"error": "invalid payment state"})
		return
	}
	if err != nil {
		paymentError(c, err)
		return
	}
	c.Status(204)
}
func (h Payments) List(c *gin.Context) {
	rows := []models.Payment{}
	q := h.DB.WithContext(c.Request.Context()).Preload("UPITransaction").Preload("Order", func(db *gorm.DB) *gorm.DB { return db.Select("id", "status", "placed_at") }).Order("id DESC").Limit(200)
	if s := c.Query("status"); s == "open" {
		q = q.Where("status IN ?", []string{"pending", "submitted"})
	} else if s != "" {
		q = q.Where("status = ?", s)
	}
	if err := q.Scopes(adminListPage(c)).Find(&rows).Error; err != nil {
		paymentError(c, err)
		return
	}
	type adminPayment struct {
		models.Payment
		OrderStatus string `json:"order_status"`
	}
	result := make([]adminPayment, 0, len(rows))
	for _, row := range rows {
		result = append(result, adminPayment{Payment: row, OrderStatus: row.Order.Status})
	}
	c.JSON(200, result)
}

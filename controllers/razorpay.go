package controllers

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/SamyakNaranje/E-Commerce-Application/services"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var errRazorpayUnavailable = errors.New("Razorpay is temporarily unavailable. Check your order before paying again.")

func razorpayError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, errRazorpayUnavailable):
		c.JSON(503, gin.H{"error": err.Error()})
	case errors.Is(err, errPaymentState), errors.Is(err, errUPIWindowExpired), errors.Is(err, errUsedPaymentReference):
		c.JSON(409, gin.H{"error": err.Error()})
	default:
		paymentError(c, err)
	}
}

func loadOwnedRazorpayPayment(db *gorm.DB, c *gin.Context, lock bool) (models.Order, models.Payment, error) {
	var order models.Order
	var payment models.Payment
	query := db
	if lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := query.Where("id = ? AND user_id = ?", c.Param("id"), shoppingUser(c)).First(&order).Error; err != nil {
		return order, payment, err
	}
	query = db
	if lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := query.Where("order_id = ?", order.ID).First(&payment).Error; err != nil {
		return order, payment, err
	}
	if payment.Gateway != services.RazorpayGateway || !onlineMethod(payment.Method) {
		return order, payment, errPaymentState
	}
	return order, payment, nil
}

func (h Payments) RazorpayStart(c *gin.Context) {
	if !services.RazorpayConfigured() {
		razorpayError(c, errRazorpayUnavailable)
		return
	}
	var result gin.H
	err := h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		order, payment, err := loadOwnedRazorpayPayment(tx, c, true)
		if err != nil {
			return err
		}
		if !upiOrderPayable(order.Status) || payment.Status != "pending" || payment.AmountPaise <= 0 {
			return errPaymentState
		}
		deadline := payment.CreatedAt.Add(upiHoldDuration)
		if !time.Now().Before(deadline) {
			return errUPIWindowExpired
		}
		remoteID := payment.RazorpayOrderID
		if remoteID == nil {
			digest := sha256.Sum256([]byte(fmt.Sprintf("%d/%s", order.ID, order.CheckoutKey)))
			receipt := "bh-" + hex.EncodeToString(digest[:16])
			remote, err := services.FindOrCreateRazorpayOrder(c.Request.Context(), receipt, payment.AmountPaise)
			if err != nil {
				return errRazorpayUnavailable
			}
			if err := tx.Model(&payment).UpdateColumn("razorpay_order_id", remote.ID).Error; err != nil {
				return err
			}
			remoteID = &remote.ID
		}
		if !services.ValidRazorpayOrderID(*remoteID) {
			return errPaymentState
		}
		timeout := int(time.Until(deadline).Seconds())
		if timeout < 1 {
			return errUPIWindowExpired
		}
		result = gin.H{"key": services.RazorpayPublicKey(), "order_id": *remoteID, "amount": payment.AmountPaise, "currency": "INR", "contact": order.DeliveryPhone, "name": order.ContactName, "timeout": timeout}
		return nil
	})
	if err != nil {
		razorpayError(c, err)
		return
	}
	c.JSON(200, result)
}

func razorpaySignatureValid(secret, value, signature string) bool {
	if secret == "" {
		return false
	}
	provided, err := hex.DecodeString(signature)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(value))
	return hmac.Equal(provided, mac.Sum(nil))
}

func onlineMethod(method string) bool {
	return method == "upi" || method == "card" || method == "wallet" || method == "netbanking"
}

func validRazorpayPayment(order models.Order, payment models.Payment, provider services.RazorpayPayment) bool {
	return payment.Gateway == services.RazorpayGateway && onlineMethod(payment.Method) && payment.RazorpayOrderID != nil &&
		provider.OrderID == *payment.RazorpayOrderID && services.ValidRazorpayPaymentID(provider.ID) &&
		provider.Currency == "INR" && onlineMethod(provider.Method) && provider.Amount > 0 &&
		provider.Amount == payment.AmountPaise && provider.Amount == order.TotalPaise
}

// Persist a verified provider payment exactly once, including a late capture on an expired order.
func (h Payments) settleRazorpay(ctx context.Context, localOrderID uint64, provider services.RazorpayPayment) (string, error) {
	var status string
	err := h.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var order models.Order
		var payment models.Payment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, localOrderID).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_id = ?", order.ID).First(&payment).Error; err != nil {
			return err
		}
		if !validRazorpayPayment(order, payment, provider) {
			return errPaymentState
		}
		status = payment.Status
		if payment.Status == "paid" {
			if payment.RazorpayPaymentID != nil && *payment.RazorpayPaymentID == provider.ID {
				return nil
			}
			return errPaymentState
		}
		if provider.Status == "authorized" && !provider.Captured {
			if upiOrderPayable(order.Status) && payment.Status == "pending" {
				if err := tx.Model(&payment).Update("status", "submitted").Error; err != nil {
					return err
				}
				status = "submitted"
			}
			return nil
		}
		if provider.Status != "captured" || !provider.Captured {
			return nil
		}
		// The expiry worker runs once a minute. Close overdue holds under the same locks.
		if upiOrderPayable(order.Status) && (payment.Status == "pending" || payment.Status == "submitted") && !time.Now().Before(payment.CreatedAt.Add(upiHoldDuration)) {
			if err := releaseUPIReservation(tx, order, payment); err != nil {
				return err
			}
			order.Status = models.OrderPaymentExpired
			payment.Status = "cancelled"
		}
		expired := order.Status == "cancelled" || order.Status == models.OrderPaymentExpired
		if !(upiOrderPayable(order.Status) && (payment.Status == "pending" || payment.Status == "submitted")) && !(expired && payment.Status == "cancelled") {
			return errPaymentState
		}
		reference := paymentReference(provider.AcquirerData.RRN)
		if !upiReferencePattern.MatchString(reference) {
			digest := sha256.Sum256([]byte(provider.ID))
			reference = "RAZORPAY-" + strings.ToUpper(hex.EncodeToString(digest[:]))
		}
		if err := claimPaymentReference(tx, payment.ID, reference); err != nil {
			return err
		}
		if err := saveUPITransaction(tx, payment.ID, reference, services.RazorpayGateway, upiPayerDetails{}); err != nil {
			return err
		}
		updates := map[string]any{"method": provider.Method, "reference": reference, "status": "paid", "razorpay_payment_id": provider.ID}
		if expired {
			updates["refund_status"] = "queued"
			updates["refund_next_at"] = time.Now().UTC()
		}
		if err := tx.Model(&payment).Updates(updates).Error; err != nil {
			return err
		}
		status = "paid"
		if expired {
			if err := tx.Create(&models.AuditLog{Action: "razorpay_late_capture", Resource: fmt.Sprintf("order:%d payment:%s", order.ID, provider.ID)}).Error; err != nil {
				return err
			}
			return notifyCustomer(tx, order, fmt.Sprintf("Payment received after checkout #%d closed. A full refund has been queued.", order.ID))
		}
		return finalizePaidUPIOrder(tx, order, true)
	})
	return status, err
}

func (h Payments) RazorpayVerify(c *gin.Context) {
	var in struct {
		OrderID   string `json:"razorpay_order_id"`
		PaymentID string `json:"razorpay_payment_id"`
		Signature string `json:"razorpay_signature"`
	}
	if c.ShouldBindJSON(&in) != nil || !services.ValidRazorpayOrderID(in.OrderID) || !services.ValidRazorpayPaymentID(in.PaymentID) {
		c.JSON(400, gin.H{"error": "Invalid Razorpay payment response."})
		return
	}
	order, payment, err := loadOwnedRazorpayPayment(h.DB.WithContext(c.Request.Context()), c, false)
	if err != nil {
		razorpayError(c, err)
		return
	}
	if payment.RazorpayOrderID == nil || *payment.RazorpayOrderID != in.OrderID || !razorpaySignatureValid(os.Getenv("RAZORPAY_KEY_SECRET"), *payment.RazorpayOrderID+"|"+in.PaymentID, in.Signature) {
		c.JSON(401, gin.H{"error": "Razorpay payment signature could not be verified."})
		return
	}
	provider, err := services.FetchRazorpayPayment(c.Request.Context(), in.PaymentID)
	if err != nil {
		razorpayError(c, errRazorpayUnavailable)
		return
	}
	if provider.ID != in.PaymentID || !validRazorpayPayment(order, payment, provider) {
		razorpayError(c, errPaymentState)
		return
	}
	status, err := h.settleRazorpay(c.Request.Context(), order.ID, provider)
	if err != nil {
		razorpayError(c, err)
		return
	}
	c.JSON(200, gin.H{"status": status})
}

func (h Payments) RazorpayStatus(c *gin.Context) {
	order, payment, err := loadOwnedRazorpayPayment(h.DB.WithContext(c.Request.Context()), c, false)
	if err != nil {
		razorpayError(c, err)
		return
	}
	if payment.Status == "paid" || payment.RazorpayOrderID == nil {
		c.JSON(200, gin.H{"status": payment.Status})
		return
	}
	providers, err := services.FetchRazorpayOrderPayments(c.Request.Context(), *payment.RazorpayOrderID)
	if err != nil {
		razorpayError(c, errRazorpayUnavailable)
		return
	}
	// Resolve a capture before considering an authorization from an earlier attempt.
	for _, desired := range []string{"captured", "authorized"} {
		for _, provider := range providers {
			if provider.Status != desired || !validRazorpayPayment(order, payment, provider) {
				continue
			}
			status, err := h.settleRazorpay(c.Request.Context(), order.ID, provider)
			if err != nil {
				razorpayError(c, err)
				return
			}
			c.JSON(200, gin.H{"status": status})
			return
		}
	}
	c.JSON(200, gin.H{"status": payment.Status})
}

func (h Payments) RazorpayWebhook(c *gin.Context) {
	secret := os.Getenv("RAZORPAY_WEBHOOK_SECRET")
	if secret == "" {
		c.Status(503)
		return
	}
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.Status(400)
		return
	}
	if !razorpaySignatureValid(secret, string(body), c.GetHeader("X-Razorpay-Signature")) {
		c.Status(401)
		return
	}
	var event struct {
		Event   string `json:"event"`
		Payload struct {
			Payment struct {
				Entity services.RazorpayPayment `json:"entity"`
			} `json:"payment"`
		} `json:"payload"`
	}
	if json.Unmarshal(body, &event) != nil {
		c.Status(400)
		return
	}
	if event.Event != "payment.captured" {
		c.Status(204)
		return
	}
	provider := event.Payload.Payment.Entity
	if provider.Status != "captured" || !provider.Captured || !services.ValidRazorpayOrderID(provider.OrderID) {
		c.Status(400)
		return
	}
	var payment models.Payment
	err = h.DB.WithContext(c.Request.Context()).Select("order_id").Where("gateway = ? AND razorpay_order_id = ?", services.RazorpayGateway, provider.OrderID).First(&payment).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.Status(204)
		return
	}
	if err != nil {
		razorpayError(c, err)
		return
	}
	if _, err := h.settleRazorpay(c.Request.Context(), payment.OrderID, provider); err != nil {
		razorpayError(c, err)
		return
	}
	c.Status(204)
}

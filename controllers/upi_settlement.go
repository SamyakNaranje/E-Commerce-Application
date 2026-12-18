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
	"log/slog"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/SamyakNaranje/E-Commerce-Application/services"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const upiHoldDuration = 30 * time.Minute

var (
	errUsedPaymentReference = errors.New("This payment reference is already linked to another order.")
	errUPIUnavailable       = errors.New("UPI is currently unavailable. Choose cash to continue.")
	upiAddressPattern       = regexp.MustCompile("^[A-Za-z0-9._-]+@[A-Za-z0-9._-]+$")
	upiReferencePattern     = regexp.MustCompile("^[A-Z0-9-]{6,100}$")
)

func upiAddress() string {
	value := strings.TrimSpace(os.Getenv("UPI_ID"))
	if !upiAddressPattern.MatchString(value) {
		return ""
	}
	return value
}

func upiPayeeName() string {
	name := strings.TrimSpace(os.Getenv("UPI_PAYEE_NAME"))
	if name == "" {
		return "Beauty Hub"
	}
	return name
}

func paymentReference(value string) string {
	return strings.ToUpper(strings.TrimSpace(value))
}

func checkVerifiedPaymentReference(tx *gorm.DB, paymentID uint64, reference string) error {
	if !upiReferencePattern.MatchString(reference) {
		return errPaymentState
	}
	var duplicates int64
	if err := tx.Model(&models.Payment{}).Where("method = ? AND status = ? AND id <> ? AND UPPER(TRIM(reference)) = ?", "upi", "paid", paymentID, reference).Count(&duplicates).Error; err != nil {
		return err
	}
	if duplicates != 0 {
		return errUsedPaymentReference
	}
	return nil
}

func claimPaymentReference(tx *gorm.DB, paymentID uint64, reference string) error {
	if err := checkVerifiedPaymentReference(tx, paymentID, reference); err != nil {
		return err
	}
	claim := models.PaymentReferenceClaim{Reference: reference, PaymentID: paymentID}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&claim).Error; err != nil {
		return err
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("reference = ?", reference).First(&claim).Error; err != nil {
		return err
	}
	if claim.PaymentID != paymentID {
		// Earlier app versions reserved references on unverified submissions.
		// An obsolete claim cannot block a subsequently verified settlement.
		var claimedPayment models.Payment
		err := tx.Select("id", "status").First(&claimedPayment, claim.PaymentID).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil && claimedPayment.Status == "paid" {
			return errUsedPaymentReference
		}
		return tx.Model(&claim).Update("payment_id", paymentID).Error
	}
	return nil
}

type upiPayerDetails struct {
	PayerName  string `json:"payer_name"`
	PayerUPIID string `json:"payer_upi_id"`
	BankName   string `json:"bank_name"`
	UPIApp     string `json:"upi_app"`
}

func (details *upiPayerDetails) valid() bool {
	details.PayerName = strings.TrimSpace(details.PayerName)
	details.PayerUPIID = strings.TrimSpace(details.PayerUPIID)
	details.BankName = strings.TrimSpace(details.BankName)
	details.UPIApp = strings.TrimSpace(details.UPIApp)
	return utf8.RuneCountInString(details.PayerName) <= 120 &&
		len(details.PayerUPIID) <= 160 && (details.PayerUPIID == "" || upiAddressPattern.MatchString(details.PayerUPIID)) &&
		utf8.RuneCountInString(details.BankName) <= 120 && utf8.RuneCountInString(details.UPIApp) <= 80
}

func saveUPITransaction(tx *gorm.DB, paymentID uint64, reference, source string, payer upiPayerDetails) error {
	record := models.UPITransaction{
		PaymentID: paymentID, Reference: reference, VerifiedAt: time.Now().UTC(), VerificationSource: source,
		PayerName: payer.PayerName, PayerUPIID: payer.PayerUPIID, BankName: payer.BankName, UPIApp: payer.UPIApp,
	}
	updates := map[string]any{"verification_source": source}
	for column, value := range map[string]string{"payer_name": payer.PayerName, "payer_upi_id": payer.PayerUPIID, "bank_name": payer.BankName, "upi_app": payer.UPIApp} {
		if value != "" {
			updates[column] = value
		}
	}
	return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "payment_id"}}, DoUpdates: clause.Assignments(updates)}).Create(&record).Error
}

func upiOrderPayable(status string) bool {
	return status == models.OrderAwaitingPayment || status == "pending"
}

// Keep the cart until capture. Never deduct a replacement row added after checkout.
func removePurchasedItems(tx *gorm.DB, order models.Order) error {
	var items []models.OrderItem
	if err := tx.Where("order_id = ?", order.ID).Order("product_id ASC").Find(&items).Error; err != nil {
		return err
	}
	for _, item := range items {
		var row models.CartItem
		result := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ? AND product_id = ? AND created_at <= ?", order.UserID, item.ProductID, order.CreatedAt).Limit(1).Find(&row)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			continue
		}
		if row.Quantity <= item.Quantity {
			if err := tx.Delete(&row).Error; err != nil {
				return err
			}
		} else if err := tx.Model(&row).Update("quantity", row.Quantity-item.Quantity).Error; err != nil {
			return err
		}
	}
	return nil
}

// Promote the checkout and its payment in the same transaction. Previously placed manual orders keep their original workflow.
func finalizePaidUPIOrder(tx *gorm.DB, order models.Order, gateway bool) error {
	sendPlacement := gateway
	next := "pending"
	if order.Status == models.OrderAwaitingPayment {
		if err := removePurchasedItems(tx, order); err != nil {
			return err
		}
		if gateway {
			next = "confirmed"
		}
		placedAt := time.Now().UTC()
		if err := tx.Model(&order).Updates(map[string]any{"status": next, "placed_at": placedAt}).Error; err != nil {
			return err
		}
		if err := tx.Create(&models.OrderEvent{OrderID: order.ID, FromStatus: models.OrderAwaitingPayment, ToStatus: next}).Error; err != nil {
			return err
		}
		order.Status = next
		order.PlacedAt = &placedAt
		sendPlacement = true
	}
	if sendPlacement {
		if order.PlacedAt == nil {
			placedAt := time.Now().UTC()
			if err := tx.Model(&order).Update("placed_at", placedAt).Error; err != nil {
				return err
			}
		}
		if phonePattern.MatchString(order.DeliveryPhone) {
			sms := models.NewOrderEventSMS(order.ID, models.OrderSMSPlaced, order.DeliveryPhone, order.ContactName)
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&sms).Error; err != nil {
				return err
			}
		}
		if next == "confirmed" {
			return notifyCustomer(tx, order, fmt.Sprintf("Payment successful! Your Beauty Hub order #%d is confirmed.", order.ID))
		}
		return notifyCustomer(tx, order, fmt.Sprintf("Payment successful! Your Beauty Hub order #%d has been placed and is awaiting shop confirmation.", order.ID))
	}
	return notifyCustomer(tx, order, fmt.Sprintf("UPI payment verified for order #%d. Your order is awaiting shop confirmation.", order.ID))
}

func approveUPI(tx *gorm.DB, order models.Order, payment models.Payment, reference string, actor uint64, payer upiPayerDetails) error {
	source := "provider"
	if actor != 0 {
		source = "manual"
	}
	if err := saveUPITransaction(tx, payment.ID, reference, source, payer); err != nil {
		return err
	}
	if err := claimPaymentReference(tx, payment.ID, reference); err != nil {
		return err
	}
	if err := tx.Model(&payment).Updates(map[string]any{"reference": reference, "status": "paid"}).Error; err != nil {
		return err
	}
	return finalizePaidUPIOrder(tx, order, false)
}

// UPIEvent accepts settled INR payments from a trusted, configured payment partner.
func (h Payments) UPIEvent(c *gin.Context) {
	secret := os.Getenv("UPI_WEBHOOK_SECRET")
	if len(secret) < 32 {
		c.JSON(503, gin.H{"error": "Automatic payment verification is not configured."})
		return
	}
	timestamp := c.GetHeader("X-BeautyHub-Timestamp")
	unix, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		c.Status(401)
		return
	}
	drift := time.Since(time.Unix(unix, 0))
	if drift > 5*time.Minute || drift < -5*time.Minute {
		c.Status(401)
		return
	}
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.Status(400)
		return
	}
	header, err := hex.DecodeString(c.GetHeader("X-BeautyHub-Signature"))
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(timestamp + "."))
	_, _ = mac.Write(body)
	if err != nil || !hmac.Equal(header, mac.Sum(nil)) {
		c.Status(401)
		return
	}
	var in struct {
		upiPayerDetails
		OrderID     uint64 `json:"order_id"`
		AmountPaise int64  `json:"amount_paise"`
		Currency    string `json:"currency"`
		Status      string `json:"status"`
		Reference   string `json:"reference"`
	}
	if json.Unmarshal(body, &in) != nil || !in.upiPayerDetails.valid() || in.OrderID == 0 || in.AmountPaise <= 0 || in.Currency != "INR" || in.Status != "paid" || !upiReferencePattern.MatchString(paymentReference(in.Reference)) {
		c.Status(400)
		return
	}
	reference := paymentReference(in.Reference)
	err = h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var order models.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, in.OrderID).Error; err != nil {
			return err
		}
		var payment models.Payment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_id = ?", order.ID).First(&payment).Error; err != nil {
			return err
		}
		if payment.Method != "upi" || payment.Gateway == services.RazorpayGateway || payment.AmountPaise != in.AmountPaise || order.TotalPaise != in.AmountPaise {
			return errPaymentState
		}
		if payment.Status == "paid" && paymentReference(payment.Reference) == reference {
			return saveUPITransaction(tx, payment.ID, reference, "provider", in.upiPayerDetails)
		}
		if !upiOrderPayable(order.Status) || (payment.Status != "pending" && payment.Status != "submitted") {
			return errPaymentState
		}
		return approveUPI(tx, order, payment, reference, 0, in.upiPayerDetails)
	})
	if errors.Is(err, errPaymentState) || errors.Is(err, errUsedPaymentReference) {
		c.JSON(409, gin.H{"error": "The settlement does not match a payable order. Review it manually."})
		return
	}
	if err != nil {
		paymentError(c, err)
		return
	}
	c.Status(204)
}

// RunUPIExpiry releases abandoned, unsubmitted UPI reservations. Submitted
// manual references stay available for shop review.
func RunUPIExpiry(ctx context.Context, db *gorm.DB) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		run, cancel := context.WithTimeout(ctx, 20*time.Second)
		if err := expireUPIOrders(run, db); err != nil && ctx.Err() == nil {
			slog.Error("Could not release expired UPI reservations", "error", err)
		}
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func expireUPIOrders(ctx context.Context, db *gorm.DB) error {
	cutoff := time.Now().Add(-upiHoldDuration)
	var ids []uint64
	if err := db.WithContext(ctx).Model(&models.Payment{}).
		Joins("JOIN orders ON orders.id=payments.order_id").
		Where("payments.method IN ? AND ((payments.gateway=? AND payments.status IN ? AND payments.created_at <= ?) OR (COALESCE(payments.gateway,'')<>? AND payments.status=? AND payments.updated_at <= ?)) AND orders.status IN ?", []string{"upi", "card", "wallet", "netbanking"}, services.RazorpayGateway, []string{"pending", "submitted"}, cutoff, services.RazorpayGateway, "pending", cutoff, []string{"pending", models.OrderAwaitingPayment}).
		Order("payments.updated_at ASC, payments.id ASC").Limit(100).Pluck("payments.order_id", &ids).Error; err != nil {
		return err
	}
	var firstError error
	for _, id := range ids {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var order models.Order
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, id).Error; err != nil {
				return err
			}
			var payment models.Payment
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_id = ?", id).First(&payment).Error; err != nil {
				return err
			}
			expired := payment.Status == "pending" && !payment.UpdatedAt.After(cutoff)
			if payment.Gateway == services.RazorpayGateway {
				expired = (payment.Status == "pending" || payment.Status == "submitted") && !payment.CreatedAt.After(cutoff)
			}
			if !upiOrderPayable(order.Status) || !onlineMethod(payment.Method) || !expired {
				return nil
			}
			return releaseUPIReservation(tx, order, payment)
		})
		if firstError == nil && err != nil {
			firstError = err
		}
	}
	return firstError
}

func releaseUPIReservation(tx *gorm.DB, order models.Order, payment models.Payment) error {
	id := order.ID
	var items []models.OrderItem
	if err := tx.Where("order_id = ?", id).Order("product_id ASC").Find(&items).Error; err != nil {
		return err
	}
	for _, item := range items {
		if _, err := services.AdjustTx(tx, item.ProductID, item.Quantity, "Online payment reservation expired"); err != nil {
			return err
		}
	}
	if err := tx.Model(&payment).Update("status", "cancelled").Error; err != nil {
		return err
	}
	next := "cancelled"
	previous := order.Status
	message := fmt.Sprintf("Order #%d was cancelled because the payment window expired.", order.ID)
	if order.Status == models.OrderAwaitingPayment {
		next = models.OrderPaymentExpired
		message = fmt.Sprintf("Checkout #%d expired before payment. No order was placed.", order.ID)
	}
	if err := tx.Model(&order).Update("status", next).Error; err != nil {
		return err
	}
	if err := tx.Create(&models.OrderEvent{OrderID: id, FromStatus: previous, ToStatus: next}).Error; err != nil {
		return err
	}
	return notifyCustomer(tx, order, message)
}

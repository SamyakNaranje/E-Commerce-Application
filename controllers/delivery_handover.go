package controllers

import (
	"crypto/hmac"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/SamyakNaranje/E-Commerce-Application/services"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	deliveryVerificationWindow = 5 * time.Minute
	deliveryRetryDelay         = 5 * time.Minute
	deliveryCodeAttempts       = 5
)

var (
	deliveryCodePattern        = regexp.MustCompile("^[0-9]{4}$")
	errDeliveryCodeUnavailable = errors.New("delivery OTP unavailable")
	errCashNotReceived         = errors.New("confirm receipt of the cash before completing handover")
	errDeliveryNotVerified     = errors.New("verify the customer’s delivery code before collecting payment or handing over the order")
)

func deliveryCode(challenge models.DeliveryHandover) string {
	return challenge.Code(os.Getenv("JWT_SECRET"))
}

func lockDeliveryHandover(tx *gorm.DB, id string, executive uint64) (models.Order, models.Payment, error) {
	var order models.Order
	var payment models.Payment
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND delivery_executive_id = ? AND fulfillment = 'delivery'", id, executive).
		First(&order).Error
	if err != nil {
		return order, payment, err
	}
	if order.Status != "shipped" || order.AssignmentPending {
		return order, payment, errOrderState
	}
	err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_id = ?", order.ID).First(&payment).Error
	if err == nil && payment.Status != "paid" && !(payment.Method == "cod" && payment.Status == "pending") {
		err = errPaymentState
	}
	return order, payment, err
}

func deliveryHandoverError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrSecurityRateLimit):
		c.JSON(429, gin.H{"error": "Please wait before resending the delivery OTP."})
	case errors.Is(err, errOrderState):
		c.JSON(409, gin.H{"error": "Only dispatched delivery orders can be handed over."})
	case errors.Is(err, errPaymentState):
		c.JSON(409, gin.H{"error": "Payment must be verified before handover."})
	case errors.Is(err, errDeliveryCodeUnavailable):
		c.JSON(409, gin.H{"error": "Request the delivery OTP before verifying it."})
	case errors.Is(err, errDeliveryNotVerified):
		c.JSON(409, gin.H{"error": "Verify the customer’s delivery OTP before collecting payment or handing over the order."})
	case errors.Is(err, errCashNotReceived):
		c.JSON(409, gin.H{"error": "Confirm receipt of the cash before completing handover."})
	default:
		catalogError(c, err)
	}
}

type deliveryCodeStatus struct {
	Requested     bool       `json:"requested"`
	VerifiedUntil *time.Time `json:"verified_until,omitempty"`
	RetryAfter    *time.Time `json:"retry_after,omitempty"`
}

func handoverCodeStatus(challenge models.DeliveryHandover, executive uint64) deliveryCodeStatus {
	status := deliveryCodeStatus{Requested: challenge.RequestedAt != nil, RetryAfter: challenge.RetryAfter}
	if challenge.ExecutiveID == executive {
		status.VerifiedUntil = challenge.VerifiedUntil
	}
	return status
}

// Requeue the same handover code without resetting verification attempts.
func resendDeliveryCode(tx *gorm.DB, order models.Order, challenge models.DeliveryHandover) error {
	if challenge.VerifiedUntil != nil && time.Now().Before(*challenge.VerifiedUntil) {
		return errOrderState
	}
	var job models.OrderEventSMS
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&job, "order_id=? AND kind=?", order.ID, models.NotificationDeliveryOTP).Error; err != nil {
		return err
	}
	if time.Since(job.CreatedAt) < time.Minute {
		return services.ErrSecurityRateLimit
	}
	if err := services.ConsumeSecurityThrottle(tx, "delivery-otp-resend", job.Phone, 5, 15*time.Minute); err != nil {
		return err
	}
	next := models.NewOrderEventSMS(job.OrderID, job.Kind, job.Phone, job.Name)
	return tx.Model(&job).Updates(map[string]any{"message_id": next.MessageID, "attempts": 0, "created_at": time.Now().UTC(), "next_at": next.NextAt}).Error
}

func (h Orders) RequestDeliveryCode(c *gin.Context) {
	executive := shoppingUser(c)
	var challenge models.DeliveryHandover
	err := h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		order, _, err := lockDeliveryHandover(tx, c.Param("id"), executive)
		if err != nil {
			return err
		}
		err = tx.First(&challenge, "order_id = ?", order.ID).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if challenge.RequestedAt != nil {
			if c.Query("resend") == "1" {
				return resendDeliveryCode(tx, order, challenge)
			}
			return nil
		}
		previous := challenge
		for {
			challenge, err = models.NewDeliveryHandover(order.ID)
			if err != nil {
				return err
			}
			if previous.Nonce == "" || deliveryCode(previous) != deliveryCode(challenge) {
				break
			}
		}
		now := time.Now().UTC()
		challenge.RequestedAt = &now
		if err := tx.Save(&challenge).Error; err != nil {
			return err
		}
		phone, err := deliveryReceiptPhone(tx, order)
		if err != nil {
			return err
		}
		name, err := orderCustomerName(tx, order)
		if err != nil {
			return err
		}
		if phone != "" {
			sms := models.NewOrderEventSMS(order.ID, models.NotificationDeliveryOTP, phone, name)
			if err := tx.Create(&sms).Error; err != nil {
				return err
			}
		}
		return notifyCustomerWithKind(tx, order, models.NotificationDeliveryOTP,
			fmt.Sprintf("Your Beauty Hub delivery OTP for order #%d is ready. Open your order details.", order.ID))
	})
	if err != nil {
		deliveryHandoverError(c, err)
		return
	}
	c.JSON(200, handoverCodeStatus(challenge, executive))
}

func activeDeliveryCodes(db *gorm.DB, userID uint64) ([]models.DeliveryHandover, error) {
	var challenges []models.DeliveryHandover
	err := db.Model(&models.DeliveryHandover{}).
		Joins("JOIN orders ON orders.id = delivery_handovers.order_id").
		Where("orders.user_id = ? AND orders.fulfillment = 'delivery' AND orders.status IN ?", userID, []string{"pending", "confirmed", "packed", "shipped"}).
		Where("delivery_handovers.requested_at IS NOT NULL").
		Find(&challenges).Error
	return challenges, err
}

func (h Orders) CustomerDeliveryCodes(c *gin.Context) {
	challenges, err := activeDeliveryCodes(h.DB.WithContext(c.Request.Context()), shoppingUser(c))
	if err != nil {
		catalogError(c, err)
		return
	}
	items := make([]gin.H, 0, len(challenges))
	for _, challenge := range challenges {
		items = append(items, gin.H{"order_id": challenge.OrderID, "code": deliveryCode(challenge)})
	}
	c.JSON(200, gin.H{"items": items})
}

func (h Orders) VerifyDeliveryCode(c *gin.Context) {
	var in struct {
		Code string `json:"code"`
	}
	if c.ShouldBindJSON(&in) != nil || !deliveryCodePattern.MatchString(in.Code) {
		c.JSON(400, gin.H{"error": "Enter the four-digit delivery OTP."})
		return
	}
	executive := shoppingUser(c)
	var challenge models.DeliveryHandover
	wrong := false
	blocked := false
	err := h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		order, _, err := lockDeliveryHandover(tx, c.Param("id"), executive)
		if err != nil {
			return err
		}
		err = tx.First(&challenge, "order_id = ?", order.ID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errDeliveryCodeUnavailable
		}
		if err != nil {
			return err
		}
		if challenge.RequestedAt == nil {
			return errDeliveryCodeUnavailable
		}
		now := time.Now().UTC()
		if challenge.RetryAfter != nil && now.Before(*challenge.RetryAfter) {
			blocked = true
			return nil
		}
		if !hmac.Equal([]byte(in.Code), []byte(deliveryCode(challenge))) {
			wrong = true
			attempts := challenge.Attempts + 1
			challenge.RetryAfter = nil
			if attempts%deliveryCodeAttempts == 0 {
				delay := deliveryRetryDelay
				for round := 1; round < attempts/deliveryCodeAttempts && delay < time.Hour; round++ {
					delay *= 2
				}
				if delay > time.Hour {
					delay = time.Hour
				}
				retry := now.Add(delay)
				challenge.RetryAfter = &retry
			}
			return tx.Model(&challenge).Updates(map[string]any{"attempts": attempts, "retry_after": challenge.RetryAfter}).Error
		}
		verifiedUntil := now.Add(deliveryVerificationWindow)
		challenge.ExecutiveID = executive
		challenge.VerifiedUntil = &verifiedUntil
		challenge.RetryAfter = nil
		return tx.Model(&challenge).Updates(map[string]any{"executive_id": executive, "verified_until": verifiedUntil, "attempts": 0, "retry_after": nil}).Error
	})
	if err != nil {
		deliveryHandoverError(c, err)
		return
	}
	if blocked {
		c.JSON(429, gin.H{"code": "delivery_otp_retry", "error": "Too many attempts. Try the same OTP again after the timer.", "retry_after": challenge.RetryAfter})
		return
	}
	if wrong {
		c.JSON(409, gin.H{"code": "wrong_delivery_otp", "error": "Wrong OTP. Confirm the OTP and try again.", "retry_after": challenge.RetryAfter})
		return
	}
	c.JSON(200, handoverCodeStatus(challenge, executive))
}

func (h Orders) ConfirmDeliveryHandover(c *gin.Context) {
	var in struct {
		CashReceived bool `json:"cash_received"`
	}
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "Submit the handover confirmation."})
		return
	}
	executive := shoppingUser(c)
	err := h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		order, payment, err := lockDeliveryHandover(tx, c.Param("id"), executive)
		if err != nil {
			return err
		}
		var challenge models.DeliveryHandover
		err = tx.First(&challenge, "order_id = ? AND executive_id = ?", order.ID, executive).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errDeliveryNotVerified
		}
		if err != nil {
			return err
		}
		if challenge.RequestedAt == nil || challenge.VerifiedUntil == nil || !time.Now().Before(*challenge.VerifiedUntil) {
			return errDeliveryNotVerified
		}
		cashDue := payment.Method == "cod" && payment.Status == "pending" && payment.AmountPaise > 0
		if cashDue && !in.CashReceived {
			return errCashNotReceived
		}

		resource := fmt.Sprintf("order:%d", order.ID)
		if payment.Status == "pending" {
			if err := tx.Model(&payment).Update("status", "paid").Error; err != nil {
				return err
			}
			if cashDue {
				if err := tx.Create(&models.AuditLog{UserID: executive, Action: "cod_payment_received", Resource: resource}).Error; err != nil {
					return err
				}
			}
		}
		if err := tx.Model(&order).Update("status", "delivered").Error; err != nil {
			return err
		}
		if err := tx.Create(&models.OrderEvent{OrderID: order.ID, FromStatus: "shipped", ToStatus: "delivered", ActorID: executive}).Error; err != nil {
			return err
		}
		if err := tx.Create(&models.AuditLog{UserID: executive, Action: "delivery_handover_verified", Resource: resource}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&challenge).Error; err != nil {
			return err
		}
		phone, err := deliveryReceiptPhone(tx, order)
		if err != nil {
			return err
		}
		if phone != "" {
			name, err := orderCustomerName(tx, order)
			if err != nil {
				return err
			}
			receipt := models.NewDeliveryReceiptSMS(challenge, phone, name)
			if err := tx.Create(&receipt).Error; err != nil {
				return err
			}
		}
		return notifyCustomer(tx, order, models.DeliveryCompletedMessage(order.ID))
	})
	if err != nil {
		deliveryHandoverError(c, err)
		return
	}
	c.JSON(200, gin.H{"status": "delivered", "payment_status": "paid"})
}

func deliveryReceiptPhone(tx *gorm.DB, order models.Order) (string, error) {
	if phonePattern.MatchString(order.DeliveryPhone) {
		return order.DeliveryPhone, nil
	}
	var guest models.GuestOrder
	err := tx.Select("phone").Where("order_id = ?", order.ID).Take(&guest).Error
	if err == nil {
		if phonePattern.MatchString(guest.Phone) {
			return guest.Phone, nil
		}
		return "", nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", err
	}
	// Older account orders stored the checkout phone in the delivery address.
	// Use that snapshot only when it contains a single unambiguous mobile number.
	parts := strings.Split(order.DeliveryAddress, ", ")
	if len(parts) < 5 || !pinPattern.MatchString(parts[len(parts)-1]) {
		return "", nil
	}
	phone := ""
	for i, part := range parts[1 : len(parts)-1] {
		if !phonePattern.MatchString(part) {
			continue
		}
		if phone != "" || i+1 > len(parts)-4 {
			return "", nil
		}
		phone = part
	}
	return phone, nil
}

package controllers

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/big"
	"os"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/SamyakNaranje/E-Commerce-Application/services"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const checkoutOTPResendDelay = time.Minute
const checkoutVerificationDuration = 15 * time.Minute

var errGuestCheckoutOTP = errors.New("guest mobile verification required")
var errCheckoutOTPRecentlySent = errors.New("Please wait one minute before requesting another code.")

type checkoutOTPInput struct {
	Phone string `json:"phone"`
	Key   string `json:"idempotency_key"`
	Code  string `json:"code"`
}

func (h GuestOrders) checkoutSMSReady() bool {
	return len(os.Getenv("JWT_SECRET")) >= 32 && (h.SendCheckoutOTP != nil || services.OrderSMSConfigured())
}

func readCheckoutOTP(c *gin.Context, in *checkoutOTPInput) bool {
	if c.ShouldBindJSON(in) != nil || !phonePattern.MatchString(in.Phone) || !guestKeyPattern.MatchString(in.Key) {
		c.JSON(400, gin.H{"error": "Enter a valid 10-digit mobile number and start checkout again."})
		return false
	}
	in.Key = fmt.Sprintf("%x", sha256.Sum256([]byte(in.Key)))
	return true
}

func checkoutOTPDigest(in checkoutOTPInput) string {
	return guestMAC("checkout-confirmation", in.Key+"/"+in.Phone+"/"+in.Code)
}

func (h GuestOrders) RequestCheckoutOTP(c *gin.Context) {
	var in checkoutOTPInput
	if !readCheckoutOTP(c, &in) {
		return
	}
	if !h.checkoutSMSReady() {
		c.JSON(503, gin.H{"error": "Order confirmation SMS is temporarily unavailable. Please try again later."})
		return
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		catalogError(c, err)
		return
	}
	in.Code = fmt.Sprintf("%06d", n.Int64())
	now := time.Now().UTC()
	expires := now.Add(guestOTPDuration)
	var verifiedUntil *time.Time
	err = h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		guest := models.GuestOrder{Key: in.Key, Phone: in.Phone}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&guest).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&guest, "`key` = ?", in.Key).Error; err != nil {
			return err
		}
		if guest.Phone != in.Phone || guest.OrderID != nil {
			return errGuestCheckoutOTP
		}
		if guest.CheckoutVerifiedUntil != nil && now.Before(*guest.CheckoutVerifiedUntil) {
			verifiedUntil = guest.CheckoutVerifiedUntil
			return nil
		}
		if guest.CheckoutOTPSentAt != nil && now.Before(guest.CheckoutOTPSentAt.Add(checkoutOTPResendDelay)) {
			return errCheckoutOTPRecentlySent
		}
		if err := services.ConsumeSecurityThrottle(tx, "guest-checkout-sms", in.Phone, 5, 15*time.Minute); err != nil {
			return err
		}
		return tx.Model(&guest).Updates(map[string]any{
			"checkout_otp_digest": checkoutOTPDigest(in), "checkout_otp_expires_at": expires,
			"checkout_otp_sent_at": now, "checkout_otp_attempts": 0, "checkout_verified_until": nil,
		}).Error
	})
	if errors.Is(err, errGuestCheckoutOTP) {
		c.JSON(409, gin.H{"error": "Start checkout again to verify this mobile number."})
		return
	}
	if errors.Is(err, errCheckoutOTPRecentlySent) || errors.Is(err, services.ErrSecurityRateLimit) {
		c.JSON(429, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		catalogError(c, err)
		return
	}
	if verifiedUntil != nil {
		c.JSON(200, gin.H{"verified_until": verifiedUntil})
		return
	}
	send := h.SendCheckoutOTP
	if send == nil {
		send = services.SendGuestCheckoutOTP
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 12*time.Second)
	defer cancel()
	if err := send(ctx, in.Phone, in.Code, expires); err != nil {
		c.JSON(503, gin.H{"error": "Could not send the order confirmation OTP. Please try again in one minute."})
		return
	}
	c.JSON(202, gin.H{"expires_at": expires})
}

func (h GuestOrders) VerifyCheckoutOTP(c *gin.Context) {
	var in checkoutOTPInput
	if !readCheckoutOTP(c, &in) {
		return
	}
	if !guestOTPPattern.MatchString(in.Code) {
		c.JSON(400, gin.H{"error": "Enter the 6-digit OTP from your SMS."})
		return
	}
	if len(os.Getenv("JWT_SECRET")) < 32 {
		c.JSON(503, gin.H{"error": "Guest checkout is temporarily unavailable."})
		return
	}
	var verifiedUntil *time.Time
	err := h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var guest models.GuestOrder
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&guest, "`key` = ? AND phone = ?", in.Key, in.Phone).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if guest.OrderID != nil {
			return nil
		}
		if guest.CheckoutVerifiedUntil != nil && now.Before(*guest.CheckoutVerifiedUntil) {
			verifiedUntil = guest.CheckoutVerifiedUntil
			return nil
		}
		if guest.CheckoutOTPExpiresAt == nil || !now.Before(*guest.CheckoutOTPExpiresAt) || guest.CheckoutOTPAttempts >= guestOTPMaxAttempts {
			return nil
		}
		fields := map[string]any{"checkout_otp_attempts": guest.CheckoutOTPAttempts + 1}
		if hmac.Equal([]byte(guest.CheckoutOTPDigest), []byte(checkoutOTPDigest(in))) {
			until := now.Add(checkoutVerificationDuration)
			verifiedUntil = &until
			fields["checkout_verified_until"] = until
			fields["checkout_otp_digest"], fields["checkout_otp_expires_at"] = "", nil
		}
		return tx.Model(&guest).Updates(fields).Error
	})
	if err != nil {
		catalogError(c, err)
		return
	}
	if verifiedUntil == nil {
		c.JSON(401, gin.H{"error": "Incorrect or expired OTP. Check the code or request a new one."})
		return
	}
	c.JSON(200, gin.H{"verified_until": verifiedUntil})
}

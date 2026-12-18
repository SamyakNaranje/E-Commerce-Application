package controllers

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/SamyakNaranje/E-Commerce-Application/services"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const guestOTPDuration = 5 * time.Minute
const guestOTPMaxAttempts = 5
const guestAccessDuration = 30 * time.Minute

var guestKeyPattern = regexp.MustCompile("^[a-f0-9]{32}$")
var guestOTPPattern = regexp.MustCompile("^[0-9]{6}$")

type GuestOrders struct {
	DB              *gorm.DB
	SendOTP         func(context.Context, string, string, models.Order, models.Payment, time.Time) error
	SendCheckoutOTP func(context.Context, string, string, time.Time) error
}

func (h GuestOrders) smsReady() bool {
	return len(os.Getenv("JWT_SECRET")) >= 32 && (h.SendOTP != nil || services.OrderSMSConfigured())
}

func (h GuestOrders) Options(c *gin.Context) {
	_, _, shopLocated, err := shopLocation()
	c.JSON(200, gin.H{
		"upi_available": upiAddress() != "" || services.RazorpayConfigured(), "razorpay_available": services.RazorpayConfigured(), "tracking_sms_available": h.smsReady(),
		"location_only_available": shopLocated && err == nil,
		"city":                    strings.TrimSpace(os.Getenv("DELIVERY_ALLOWED_CITY")),
		"postal_code":             strings.TrimSpace(os.Getenv("DELIVERY_ALLOWED_PIN")),
	})
}

func (h GuestOrders) Place(c *gin.Context) {
	var in struct {
		checkoutInput
		Line       string `json:"line" binding:"max=180"`
		City       string `json:"city" binding:"max=80"`
		PostalCode string `json:"postal_code"`
		Items      []struct {
			ProductID uint64 `json:"product_id" binding:"required"`
			Quantity  int64  `json:"quantity" binding:"gte=1,lte=1000"`
		} `json:"items" binding:"required,min=1,max=100,dive"`
	}
	if c.ShouldBindJSON(&in) != nil || !guestKeyPattern.MatchString(in.Key) ||
		!phonePattern.MatchString(in.Phone) || strings.TrimSpace(in.Recipient) == "" {
		c.JSON(400, gin.H{"error": "Enter your name and a 10-digit mobile number and check your cart."})
		return
	}
	in.Recipient = strings.TrimSpace(in.Recipient)
	if in.Fulfillment == "" {
		in.Fulfillment = "delivery"
	}
	if in.Fulfillment == "delivery" {
		in.Line, in.City = strings.TrimSpace(in.Line), strings.TrimSpace(in.City)
		hasPoint := in.Latitude != nil || in.Longitude != nil
		if hasPoint && (in.Latitude == nil || in.Longitude == nil || !validPoint(*in.Latitude, *in.Longitude)) {
			c.JSON(400, gin.H{"error": errDeliveryLocation.Error()})
			return
		}
		_, _, shopLocated, locationErr := shopLocation()
		if in.Line == "" {
			if !hasPoint || !shopLocated || locationErr != nil {
				c.JSON(400, gin.H{"error": "Enter a delivery address or add a delivery location."})
				return
			}
			in.Line = "Deliver to the shared map location"
		}
		if !pinPattern.MatchString(in.PostalCode) || in.City == "" {
			c.JSON(400, gin.H{"error": "Enter the delivery city and six-digit PIN code."})
			return
		}
	}
	if len(os.Getenv("JWT_SECRET")) < 32 {
		c.JSON(503, gin.H{"error": "Guest checkout is temporarily unavailable."})
		return
	}
	cart := make([]models.CartItem, 0, len(in.Items))
	seen := make(map[uint64]bool, len(in.Items))
	for _, row := range in.Items {
		if seen[row.ProductID] {
			c.JSON(400, gin.H{"error": "Your cart has duplicate products."})
			return
		}
		seen[row.ProductID] = true
		cart = append(cart, models.CartItem{ProductID: row.ProductID, Quantity: row.Quantity})
	}
	in.Key = fmt.Sprintf("%x", sha256.Sum256([]byte(in.Key)))
	var guest models.GuestOrder
	var order models.Order
	err := h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&guest, "`key` = ?", in.Key).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errGuestCheckoutOTP
			}
			return err
		}
		if guest.Phone != in.Phone {
			return errGuestCheckoutOTP
		}
		if guest.OrderID != nil {
			if err := tx.First(&order, *guest.OrderID).Error; err != nil {
				return err
			}
			return loadCheckoutMethod(tx, &order)
		}
		if guest.CheckoutVerifiedUntil == nil || !time.Now().Before(*guest.CheckoutVerifiedUntil) {
			return errGuestCheckoutOTP
		}
		if err := services.ConsumeSecurityThrottle(tx, "guest-checkout", in.Phone, 5, time.Hour); err != nil {
			return err
		}
		owner := models.User{Name: in.Recipient, Phone: in.Phone, PasswordHash: "guest", Guest: true}
		// An explicit update overrides the model's active-account default.
		if err := tx.Create(&owner).Error; err != nil {
			return err
		}
		if err := tx.Model(&owner).Update("active", false).Error; err != nil {
			return err
		}
		if in.Fulfillment == "delivery" {
			addr := models.Address{UserID: owner.ID, Recipient: in.Recipient, Phone: in.Phone, Line: in.Line, City: in.City, PostalCode: in.PostalCode}
			if err := tx.Create(&addr).Error; err != nil {
				return err
			}
			in.AddressID = addr.ID
		}
		for i := range cart {
			cart[i].UserID = owner.ID
		}
		if err := tx.Create(&cart).Error; err != nil {
			return err
		}
		if err := placeOrder(tx, in.checkoutInput, owner, &order, true); err != nil {
			return err
		}
		return tx.Model(&guest).Update("order_id", order.ID).Error
	})
	if errors.Is(err, errGuestCheckoutOTP) {
		c.JSON(401, gin.H{"code": "guest_otp_required", "error": "Verify your mobile number with an OTP before placing your order."})
		return
	}
	if errors.Is(err, services.ErrSecurityRateLimit) {
		c.JSON(429, gin.H{"error": "Too many orders for this mobile number. Please try again later."})
		return
	}
	if checkoutFailed(c, err, in.Method) {
		return
	}
	// Retried requests can recover the original receipt. Payment access still expires
	// relative to the original order placement.
	setGuestCookie(c, "payment", order.ID, order.CreatedAt.Add(guestAccessDuration))
	result := gin.H{"id": order.ID, "TotalPaise": order.TotalPaise, "Fulfillment": order.Fulfillment, "Status": order.Status, "payment_method": order.CheckoutMethod}
	if doc, err := invoiceForOrder(h.DB.WithContext(c.Request.Context()), order); err == nil {
		result["invoice"] = doc
	}
	c.JSON(200, result)
}

type guestTrackingInput struct {
	OrderID uint64 `json:"order_id" binding:"required,lt=9223372036854775808"`
	Phone   string `json:"phone" binding:"required"`
	Code    string `json:"code"`
}

func readGuestTracking(c *gin.Context, in *guestTrackingInput) bool {
	if c.ShouldBindJSON(in) != nil || !phonePattern.MatchString(in.Phone) {
		c.JSON(400, gin.H{"error": "Enter an order number and a 10-digit mobile number."})
		return false
	}
	return true
}

func guestMAC(purpose, value string) string {
	mac := hmac.New(sha256.New, []byte(os.Getenv("JWT_SECRET")))
	fmt.Fprintf(mac, "beauty-hub/guest/%s/%s", purpose, value)
	return hex.EncodeToString(mac.Sum(nil))
}

func (h GuestOrders) RequestOTP(c *gin.Context) {
	var in guestTrackingInput
	if !readGuestTracking(c, &in) {
		return
	}
	if !h.smsReady() {
		c.JSON(503, gin.H{"error": "Tracking SMS is temporarily unavailable. Contact Beauty Hub with your order number."})
		return
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		catalogError(c, err)
		return
	}
	code := fmt.Sprintf("%06d", n.Int64())
	nonceBytes := make([]byte, 16)
	rand.Read(nonceBytes)
	nonce := hex.EncodeToString(nonceBytes)
	now := time.Now().UTC()
	expires := now.Add(guestOTPDuration)
	// One issued challenge per order per five minutes, even across app instances.
	var updated bool
	err = h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		update := tx.Model(&models.GuestOrder{}).
			Where("order_id = ? AND phone = ? AND (last_otp_sent_at IS NULL OR last_otp_sent_at <= ?)", in.OrderID, in.Phone, now.Add(-guestOTPDuration)).
			Updates(map[string]any{
				"otp_nonce": nonce, "otp_digest": guestMAC("otp", nonce+"/"+code),
				"otp_expires_at": expires, "otp_attempts": 0, "last_otp_sent_at": now,
			})
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected == 0 {
			return nil
		}
		if err := services.ConsumeSecurityThrottle(tx, "guest-tracking-sms", in.Phone, 5, 15*time.Minute); err != nil {
			return err
		}
		updated = true
		return nil
	})
	if err != nil && !errors.Is(err, services.ErrSecurityRateLimit) {
		catalogError(c, err)
		return
	}
	if updated {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			if err := h.sendTrackingSMS(ctx, in.OrderID, in.Phone, code, expires); err != nil {
				slog.Warn("Guest order tracking SMS failed", "order_id", in.OrderID)
			}
		}()
	}
	c.JSON(202, gin.H{"message": "If the order number and mobile number match, your Order Tracking Code will arrive by SMS. You can request a new code after 5 minutes."})
}

func (h GuestOrders) sendTrackingSMS(ctx context.Context, orderID uint64, phone, code string, expiresAt time.Time) error {
	db := h.DB.WithContext(ctx)
	var order models.Order
	err := db.Select("id", "user_id", "contact_name", "fulfillment").
		Preload("Items", func(query *gorm.DB) *gorm.DB {
			return query.Select("order_id", "product_name").Order("id")
		}).First(&order, orderID).Error
	if err != nil {
		return err
	}
	order.ContactName, err = orderCustomerName(db, order)
	if err != nil {
		return err
	}
	var payment models.Payment
	if err := db.Select("method", "amount_paise").Where("order_id = ?", order.ID).Take(&payment).Error; err != nil {
		return err
	}
	send := h.SendOTP
	if send == nil {
		send = services.SendTrackingOTP
	}
	return send(ctx, phone, code, order, payment, expiresAt)
}

func (h GuestOrders) VerifyOTP(c *gin.Context) {
	var in guestTrackingInput
	if !readGuestTracking(c, &in) {
		return
	}
	if !guestOTPPattern.MatchString(in.Code) {
		c.JSON(400, gin.H{"error": "Enter the 6-digit Order Tracking Code from your SMS."})
		return
	}
	if len(os.Getenv("JWT_SECRET")) < 32 {
		c.JSON(503, gin.H{"error": "Guest tracking is temporarily unavailable."})
		return
	}
	valid := false
	err := h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var guest models.GuestOrder
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			First(&guest, "order_id = ? AND phone = ?", in.OrderID, in.Phone).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if guest.OTPExpiresAt == nil || !time.Now().Before(*guest.OTPExpiresAt) || guest.OTPAttempts >= guestOTPMaxAttempts {
			return nil
		}
		valid = hmac.Equal([]byte(guest.OTPDigest), []byte(guestMAC("otp", guest.OTPNonce+"/"+in.Code)))
		fields := map[string]any{"otp_attempts": guest.OTPAttempts + 1}
		if valid {
			fields["otp_expires_at"], fields["otp_digest"], fields["otp_nonce"] = nil, "", ""
		}
		return tx.Model(&guest).Updates(fields).Error
	})
	if err != nil {
		catalogError(c, err)
		return
	}
	if !valid {
		c.JSON(401, gin.H{"error": "Could not verify the Order Tracking Code. Check the code in your SMS or request a new one."})
		return
	}
	setGuestCookie(c, "tracking", in.OrderID, time.Now().Add(guestAccessDuration))
	c.Status(204)
}

func setGuestCookie(c *gin.Context, scope string, orderID uint64, expires time.Time) {
	if !expires.After(time.Now()) {
		return
	}
	value := fmt.Sprintf("%d.%d", orderID, expires.Unix())
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie("guest_"+scope, value+"."+guestMAC(scope, value), int(time.Until(expires).Seconds()),
		"/api/guest/orders/"+strconv.FormatUint(orderID, 10), "", os.Getenv("COOKIE_SECURE") != "false", true)
}

func validGuestCookie(c *gin.Context, scope string) bool {
	if len(os.Getenv("JWT_SECRET")) < 32 {
		return false
	}
	cookie, err := c.Cookie("guest_" + scope)
	if err != nil {
		return false
	}
	parts := strings.Split(cookie, ".")
	if len(parts) != 3 || parts[0] != c.Param("id") {
		return false
	}
	expiry, err := strconv.ParseInt(parts[1], 10, 64)
	return err == nil && time.Now().Unix() < expiry &&
		hmac.Equal([]byte(parts[2]), []byte(guestMAC(scope, parts[0]+"."+parts[1])))
}

func (h GuestOrders) AuthorizePayment(c *gin.Context) {
	if !validGuestCookie(c, "payment") && !validGuestCookie(c, "tracking") {
		c.AbortWithStatusJSON(401, gin.H{"error": "Verify your mobile number to access this order."})
		return
	}
	h.authorizeOrder(c)
}

func (h GuestOrders) AuthorizeInvoice(c *gin.Context) {
	if !validGuestCookie(c, "tracking") {
		c.AbortWithStatusJSON(401, gin.H{"error": "Verify your mobile number to access this invoice."})
		return
	}
	h.authorizeOrder(c)
}

func (h GuestOrders) authorizeOrder(c *gin.Context) {
	var order models.Order
	err := h.DB.WithContext(c.Request.Context()).Select("orders.id", "orders.user_id").
		Joins("JOIN guest_orders ON guest_orders.order_id = orders.id").First(&order, "orders.id = ?", c.Param("id")).Error
	if err != nil {
		c.Abort()
		catalogError(c, err)
		return
	}
	c.Set("user", models.User{Base: models.Base{ID: order.UserID}, Guest: true})
}

func (h GuestOrders) Tracking(c *gin.Context) {
	if !validGuestCookie(c, "tracking") {
		c.JSON(401, gin.H{"error": "Verify your mobile number to track this order."})
		return
	}
	db := h.DB.WithContext(c.Request.Context())
	var order models.Order
	err := db.Joins("JOIN guest_orders ON guest_orders.order_id = orders.id").
		Preload("Items").First(&order, "orders.id = ?", c.Param("id")).Error
	if err != nil {
		catalogError(c, err)
		return
	}
	var payment models.Payment
	var shipment models.Shipment
	history := []models.OrderEvent{}
	notices := []models.CustomerNotification{}
	if err := db.Select("method", "status", "amount_paise", "gateway", "razorpay_payment_id").First(&payment, "order_id = ?", order.ID).Error; err != nil {
		catalogError(c, err)
		return
	}
	if err := db.First(&shipment, "order_id = ?", order.ID).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		catalogError(c, err)
		return
	}
	if err := db.Where("order_id = ?", order.ID).Order("id DESC").Limit(50).Find(&history).Error; err != nil {
		catalogError(c, err)
		return
	}
	if err := db.Where("order_id = ? AND user_id = ?", order.ID, order.UserID).Order("id DESC").Limit(50).Find(&notices).Error; err != nil {
		catalogError(c, err)
		return
	}
	codes, err := activeDeliveryCodes(db, order.UserID)
	if err != nil {
		catalogError(c, err)
		return
	}
	result := gin.H{"order": order, "payment": payment, "shipment": shipment, "history": history, "notifications": notices}
	if doc, err := invoiceForOrder(db, order); err == nil {
		result["invoice"] = doc
	}
	if len(codes) > 0 {
		challenge := codes[0]
		result["delivery_otp"] = gin.H{"code": deliveryCode(challenge)}
	}
	c.JSON(200, result)
}

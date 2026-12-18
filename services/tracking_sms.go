package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/models"
)

const androidSMSEndpoint = "https://api.sms-gate.app/3rdparty/v1/messages"

var androidSMSClient = &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type androidSMSConfig struct {
	username, password, deviceID string
	simNumber                    int
}

func loadAndroidSMSConfig() (androidSMSConfig, bool) {
	config := androidSMSConfig{
		username: strings.TrimSpace(os.Getenv("SMSGATE_USERNAME")),
		password: os.Getenv("SMSGATE_PASSWORD"),
		deviceID: strings.TrimSpace(os.Getenv("SMSGATE_DEVICE_ID")),
	}
	if config.username == "" || config.password == "" || config.deviceID == "" {
		return androidSMSConfig{}, false
	}
	if slot := strings.TrimSpace(os.Getenv("SMSGATE_SIM_NUMBER")); slot != "" {
		sim, err := strconv.Atoi(slot)
		if err != nil || sim < 1 || sim > 3 {
			return androidSMSConfig{}, false
		}
		config.simNumber = sim
	}
	return config, true
}

func OrderSMSConfigured() bool {
	switch os.Getenv("GUEST_SMS_PROVIDER") {
	case "smsgate":
		_, valid := loadAndroidSMSConfig()
		return valid
	case "":
		return SMSRelayConfigured()
	default:
		return false
	}
}

func SendTrackingOTP(ctx context.Context, phone, code string, order models.Order, payment models.Payment, expiresAt time.Time) error {
	message := fmt.Sprintf("Your Beauty Hub Order Tracking Code for order #%d is %s. Enter it on Track Order.", order.ID, code)
	switch {
	case payment.AmountPaise == 0:
		message += "\nNo payment is due."
	case payment.Method == "cod" && order.Fulfillment == "pickup":
		message += "\nYou have selected Cash at Pickup."
	case payment.Method == "cod":
		message += "\nYou have selected Cash on Delivery."
	case payment.Gateway == RazorpayGateway:
		message += "\nPayment via Razorpay (" + strings.ToUpper(payment.Method) + ")."
	case payment.Method == "upi":
		message += "\nYou have selected UPI."
	}
	itemNames := make([]string, 0, len(order.Items))
	for _, item := range order.Items {
		if name := strings.Join(strings.Fields(item.ProductName), " "); name != "" {
			itemNames = append(itemNames, name)
		}
	}
	if len(itemNames) > 0 {
		message += "\nItems: " + strings.Join(itemNames, ", ")
	}
	return sendOrderOTP(ctx, phone, code, 4, models.OrderGreeting(order.ContactName, message), "", expiresAt)
}

func sendOrderOTP(ctx context.Context, phone, code string, length int, message, messageID string, sendBy time.Time) error {
	if len(code) != length || strings.Trim(code, "0123456789") != "" {
		return errors.New("invalid order OTP")
	}
	return sendOrderSMS(ctx, phone, message, messageID, sendBy)
}

func SendGuestCheckoutOTP(ctx context.Context, phone, code string, expiresAt time.Time) error {
	message := fmt.Sprintf("Your Beauty Hub order confirmation OTP is %s. Enter it to confirm your mobile number before placing your order. Valid for 5 minutes. Do not share this code.", code)
	return sendOrderOTP(ctx, phone, code, 4, message, "", expiresAt)
}

func sendOrderSMS(ctx context.Context, phone, message, messageID string, sendBy time.Time) error {
	const digits = "0123456789"
	if len(phone) != 10 || strings.Trim(phone, digits) != "" || !sendBy.After(time.Now()) {
		return errors.New("invalid or expired order SMS")
	}
	switch os.Getenv("GUEST_SMS_PROVIDER") {
	case "smsgate":
		config, valid := loadAndroidSMSConfig()
		if valid {
			return config.send(ctx, androidSMSClient, "+91"+phone, message, messageID, sendBy)
		}
	case "":
		if SMSRelayConfigured() {
			return sendResetSMS(ctx, phone, message)
		}
	}
	return errors.New("order SMS is unavailable")
}

func (config androidSMSConfig) send(ctx context.Context, client *http.Client, phone, message, messageID string, expiresAt time.Time) error {
	payload := struct {
		ID           string            `json:"id,omitempty"`
		TextMessage  map[string]string `json:"textMessage"`
		PhoneNumbers []string          `json:"phoneNumbers"`
		DeviceID     string            `json:"deviceId"`
		SIMNumber    int               `json:"simNumber,omitempty"`
		ValidUntil   time.Time         `json:"validUntil"`
	}{
		ID:           messageID,
		TextMessage:  map[string]string{"text": message},
		PhoneNumbers: []string{phone},
		DeviceID:     config.deviceID,
		SIMNumber:    config.simNumber,
		ValidUntil:   expiresAt.UTC().Truncate(time.Second),
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, androidSMSEndpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.SetBasicAuth(config.username, config.password)
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return errors.New("Android SMS gateway did not accept the message")
	}
	return nil
}

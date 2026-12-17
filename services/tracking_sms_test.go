package services

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/models"
)

type smsTransport func(*http.Request) (*http.Response, error)

func (send smsTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return send(r)
}

func TestAndroidTrackingSMS(t *testing.T) {
	t.Setenv("GUEST_SMS_PROVIDER", "smsgate")
	t.Setenv("SMSGATE_USERNAME", "test-user")
	t.Setenv("SMSGATE_PASSWORD", "test-password")
	t.Setenv("SMSGATE_DEVICE_ID", "test-phone")
	t.Setenv("SMSGATE_SIM_NUMBER", "2")

	expiry := time.Now().UTC().Add(5 * time.Minute).Truncate(time.Second)
	previous := androidSMSClient
	t.Cleanup(func() { androidSMSClient = previous })
	calls := 0
	status := http.StatusAccepted
	const trackingMessage = "Hey Demo, your Beauty Hub Order Tracking Code for order #48 is 012345. Enter it on Track Order.\nYou have selected Cash on Delivery.\nItems: Lavender Wax, Aloe Gel"
	expectedMessage := trackingMessage
	expectedID := ""
	androidSMSClient = &http.Client{Transport: smsTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		username, password, auth := r.BasicAuth()
		if !auth || username != "test-user" || password != "test-password" || r.Method != http.MethodPost ||
			r.URL.String() != androidSMSEndpoint || r.Header.Get("Content-Type") != "application/json" {
			t.Fatal("incorrect Android gateway request")
		}
		var payload struct {
			ID           string
			TextMessage  map[string]string
			PhoneNumbers []string
			DeviceID     string
			SIMNumber    int
			ValidUntil   time.Time
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if len(payload.PhoneNumbers) != 1 || payload.PhoneNumbers[0] != "+919876543210" ||
			payload.DeviceID != "test-phone" || payload.SIMNumber != 2 || payload.ID != expectedID ||
			!payload.ValidUntil.Equal(expiry) || payload.TextMessage["text"] != expectedMessage {
			t.Fatal("incorrect phone, SIM, OTP, or expiry")
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})}

	if !OrderSMSConfigured() {
		t.Fatal("complete gateway configuration should be available")
	}
	order := models.Order{Base: models.Base{ID: 48}, ContactName: "Demo", Fulfillment: "delivery", Items: []models.OrderItem{
		{ProductName: "Lavender Wax", Quantity: 2, UnitPricePaise: 49900},
		{ProductName: "Aloe Gel", Quantity: 3, UnitPricePaise: 34900},
	}}
	payment := models.Payment{Method: "cod", AmountPaise: 204500}
	send := func(phone string, until time.Time) error {
		return SendTrackingOTP(context.Background(), phone, "012345", order, payment, until)
	}
	if err := send("9876543210", expiry); err != nil {
		t.Fatal(err)
	}
	expectedMessage = "Hey Demo, your Beauty Hub delivery OTP for order #48 is 0042."
	expectedID = "000102030405060708090a0b0c0d0e0f"
	if err := sendOrderSMS(context.Background(), "9876543210", expectedMessage, expectedID, expiry); err != nil {
		t.Fatal(err)
	}
	payment.Method = "upi"
	expectedMessage = strings.Replace(trackingMessage, "Cash on Delivery", "UPI", 1)
	expectedID = ""
	if err := send("9876543210", expiry); err != nil {
		t.Fatal(err)
	}
	payment.Method = "cod"
	status = http.StatusUnauthorized
	expectedMessage = trackingMessage
	expectedID = ""
	if err := send("9876543210", expiry); err == nil {
		t.Fatal("provider rejection must be reported")
	}
	if err := send("987654321x", expiry); err == nil {
		t.Fatal("invalid mobile number was accepted")
	}
	if err := send("9876543210", time.Now().Add(-time.Minute)); err == nil {
		t.Fatal("expired OTP was accepted")
	}
	t.Setenv("SMSGATE_DEVICE_ID", "")
	if OrderSMSConfigured() || send("9876543210", expiry) == nil || calls != 4 {
		t.Fatal("missing device configuration must reject SMS without contacting the gateway")
	}
}

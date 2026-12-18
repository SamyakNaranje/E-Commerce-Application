package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

const RazorpayGateway = "razorpay"

var razorpayHTTP = &http.Client{Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
var razorpayOrderID = regexp.MustCompile(`^order_[A-Za-z0-9]{1,64}$`)
var razorpayPaymentID = regexp.MustCompile(`^pay_[A-Za-z0-9]{1,64}$`)

func RazorpayConfigured() bool {
	return strings.TrimSpace(os.Getenv("RAZORPAY_KEY_ID")) != "" && strings.TrimSpace(os.Getenv("RAZORPAY_KEY_SECRET")) != ""
}

func RazorpayPublicKey() string { return strings.TrimSpace(os.Getenv("RAZORPAY_KEY_ID")) }

type RazorpayOrder struct {
	ID       string `json:"id"`
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
	Receipt  string `json:"receipt"`
}

type RazorpayPayment struct {
	ID           string `json:"id"`
	OrderID      string `json:"order_id"`
	Amount       int64  `json:"amount"`
	Currency     string `json:"currency"`
	Status       string `json:"status"`
	Method       string `json:"method"`
	Captured     bool   `json:"captured"`
	AcquirerData struct {
		RRN string `json:"rrn"`
	} `json:"acquirer_data"`
}

func ValidRazorpayOrderID(id string) bool   { return razorpayOrderID.MatchString(id) }
func ValidRazorpayPaymentID(id string) bool { return razorpayPaymentID.MatchString(id) }

func requestRazorpay(ctx context.Context, method, path string, payload any, result any) error {
	if !RazorpayConfigured() {
		return errors.New("Razorpay is not configured")
	}
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://api.razorpay.com/v1"+path, body)
	if err != nil {
		return err
	}
	req.SetBasicAuth(RazorpayPublicKey(), os.Getenv("RAZORPAY_KEY_SECRET"))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		if refund, ok := payload.(refundRequest); ok {
			req.Header.Set("X-Refund-Idempotency", refund.Receipt)
		}
	}
	response, err := razorpayHTTP.Do(req)
	if err != nil {
		return errors.New("Razorpay request failed")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("Razorpay returned HTTP %d", response.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(result)
}

// A stable merchant receipt recovers an order if Razorpay accepted an earlier create request but its response was lost.
func FindOrCreateRazorpayOrder(ctx context.Context, receipt string, amount int64) (RazorpayOrder, error) {
	var list struct {
		Items []RazorpayOrder `json:"items"`
	}
	if err := requestRazorpay(ctx, http.MethodGet, "/orders?"+url.Values{"receipt": {receipt}, "count": {"10"}}.Encode(), nil, &list); err != nil {
		return RazorpayOrder{}, err
	}
	var order RazorpayOrder
	for _, candidate := range list.Items {
		if candidate.Receipt != receipt {
			continue
		}
		if order.ID != "" {
			return RazorpayOrder{}, errors.New("multiple Razorpay orders match the receipt")
		}
		order = candidate
	}
	if order.ID == "" {
		payload := map[string]any{"amount": amount, "currency": "INR", "receipt": receipt, "partial_payment": false}
		if err := requestRazorpay(ctx, http.MethodPost, "/orders", payload, &order); err != nil {
			return RazorpayOrder{}, err
		}
	}
	if !ValidRazorpayOrderID(order.ID) || order.Receipt != receipt || order.Currency != "INR" || order.Amount != amount {
		return RazorpayOrder{}, errors.New("Razorpay order does not match checkout")
	}
	return order, nil
}

func FetchRazorpayPayment(ctx context.Context, id string) (RazorpayPayment, error) {
	var payment RazorpayPayment
	if !ValidRazorpayPaymentID(id) {
		return payment, errors.New("invalid Razorpay payment ID")
	}
	err := requestRazorpay(ctx, http.MethodGet, "/payments/"+id, nil, &payment)
	return payment, err
}

func FetchRazorpayOrderPayments(ctx context.Context, id string) ([]RazorpayPayment, error) {
	var list struct {
		Items []RazorpayPayment `json:"items"`
	}
	if !ValidRazorpayOrderID(id) {
		return nil, errors.New("invalid Razorpay order ID")
	}
	err := requestRazorpay(ctx, http.MethodGet, "/orders/"+id+"/payments", nil, &list)
	return list.Items, err
}

type refundRequest struct {
	Amount  int64  `json:"amount"`
	Receipt string `json:"receipt"`
}

type RazorpayRefund struct {
	ID        string `json:"id"`
	PaymentID string `json:"payment_id"`
	Amount    int64  `json:"amount"`
	Currency  string `json:"currency"`
	Status    string `json:"status"`
}

var refundIDPattern = regexp.MustCompile("^rfnd_[A-Za-z0-9]{1,64}$")

// Reuse the same receipt and request body even after a lost API response.
func SyncLateRefund(ctx context.Context, paymentID, refundID string, amount int64) (RazorpayRefund, error) {
	var result RazorpayRefund
	if !ValidRazorpayPaymentID(paymentID) || amount <= 0 || (refundID != "" && !refundIDPattern.MatchString(refundID)) {
		return result, errors.New("invalid refund identifiers or amount")
	}
	var err error
	if refundID == "" {
		digest := sha256.Sum256([]byte(paymentID))
		payload := refundRequest{Amount: amount, Receipt: fmt.Sprintf("bh-%x", digest[:16])}
		err = requestRazorpay(ctx, http.MethodPost, "/payments/"+paymentID+"/refund", payload, &result)
	} else {
		err = requestRazorpay(ctx, http.MethodGet, "/refunds/"+refundID, nil, &result)
	}
	if err != nil {
		return result, err
	}
	if !refundIDPattern.MatchString(result.ID) || (refundID != "" && result.ID != refundID) || result.PaymentID != paymentID || result.Amount != amount || result.Currency != "INR" {
		return result, errors.New("refund does not match captured payment")
	}
	switch result.Status {
	case "pending", "processed", "failed":
		return result, nil
	default:
		return result, errors.New("unknown refund status")
	}
}

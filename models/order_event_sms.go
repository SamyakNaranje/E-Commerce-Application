package models

import (
	"crypto/rand"
	"fmt"
	"strings"
	"time"
)

const OrderSMSPlaced = "placed"

type OrderEventSMS struct {
	OrderID   uint64 `gorm:"primaryKey;autoIncrement:false"`
	Kind      string `gorm:"size:20;primaryKey"`
	Phone     string `gorm:"size:10;not null" json:"-"`
	Name      string `gorm:"size:120;not null" json:"-"`
	MessageID string `gorm:"size:32;not null"`
	CreatedAt time.Time
	NextAt    *time.Time `gorm:"index"`
	Attempts  int        `gorm:"not null;default:0"`
}

func NewOrderEventSMS(orderID uint64, kind, phone, name string) OrderEventSMS {
	now := time.Now().UTC()
	return OrderEventSMS{OrderID: orderID, Kind: kind, Phone: phone, Name: name, MessageID: rand.Text(), NextAt: &now}
}

func OrderGreeting(name, message string) string {
	for _, word := range []string{"Your ", "Order ", "Payment ", "The "} {
		if strings.HasPrefix(message, word) {
			message = strings.ToLower(word) + strings.TrimPrefix(message, word)
			break
		}
	}
	names := strings.Fields(name)
	if len(names) == 0 {
		return "Hey there, " + message
	}
	return "Hey " + names[0] + ", " + message
}

func OrderPlacedMessage(orderID uint64) string {
	return fmt.Sprintf("Your Beauty Hub order #%d has been placed. Thank you!", orderID)
}

func DeliveryOTPMessage(orderID uint64, code string) string {
	return fmt.Sprintf("Your Beauty Hub delivery OTP for order #%d is %s. Share it only at handover.", orderID, code)
}

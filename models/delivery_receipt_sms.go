package models

import (
	"crypto/sha256"
	"fmt"
	"time"
)

type DeliveryReceiptSMS struct {
	OrderID   uint64 `gorm:"primaryKey;autoIncrement:false"`
	Phone     string `gorm:"size:10;not null" json:"-"`
	Name      string `gorm:"size:120;not null;default:''" json:"-"`
	MessageID string `gorm:"size:32;not null"`
	CreatedAt time.Time
	NextAt    *time.Time `gorm:"index"`
	Attempts  int        `gorm:"not null;default:0"`
}

func NewDeliveryReceiptSMS(handover DeliveryHandover, phone, name string) DeliveryReceiptSMS {
	digest := sha256.Sum256([]byte("beauty-hub/delivered/" + handover.Nonce))
	now := time.Now().UTC()
	return DeliveryReceiptSMS{
		OrderID: handover.OrderID, Phone: phone, Name: name, MessageID: fmt.Sprintf("%x", digest[:16]), NextAt: &now,
	}
}

func DeliveryCompletedMessage(orderID uint64) string {
	return fmt.Sprintf("Your Beauty Hub order #%d has been delivered. Thank you for shopping with us!", orderID)
}

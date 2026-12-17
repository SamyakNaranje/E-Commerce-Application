package models

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"time"
)

// DeliveryHandover holds one active verification challenge per order.
type DeliveryHandover struct {
	OrderID       uint64     `gorm:"primaryKey;autoIncrement:false"`
	ExecutiveID   uint64     `gorm:"not null"`
	Nonce         string     `gorm:"size:32;not null" json:"-"`
	ExpiresAt     *time.Time `gorm:"default:null" json:"-"` // Retained for existing database rows.
	VerifiedUntil *time.Time
	Attempts      int `gorm:"not null;default:0"`
	RetryAfter    *time.Time
	RequestedAt   *time.Time
}

func (challenge DeliveryHandover) Code(secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "beauty-hub/delivery-code/v1/%d/%s", challenge.OrderID, challenge.Nonce)
	return fmt.Sprintf("%04d", binary.BigEndian.Uint32(mac.Sum(nil))%10_000)
}

func NewDeliveryHandover(orderID uint64) (DeliveryHandover, error) {
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return DeliveryHandover{}, err
	}
	return DeliveryHandover{OrderID: orderID, Nonce: hex.EncodeToString(nonce[:])}, nil
}

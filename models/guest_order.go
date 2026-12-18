package models

import "time"

// GuestOrder stores a guest checkout challenge and links the resulting order to its tracking challenge.
type GuestOrder struct {
	Key                   string  `gorm:"size:64;primaryKey"`
	OrderID               *uint64 `gorm:"uniqueIndex"`
	Phone                 string  `gorm:"size:10;not null"`
	OTPNonce              string  `gorm:"size:32;not null;default:''"`
	OTPDigest             string  `gorm:"size:64;not null;default:''"`
	OTPExpiresAt          *time.Time
	LastOTPSentAt         *time.Time
	OTPAttempts           int    `gorm:"not null;default:0"`
	CheckoutOTPDigest     string `gorm:"size:64;not null;default:''"`
	CheckoutOTPExpiresAt  *time.Time
	CheckoutOTPSentAt     *time.Time
	CheckoutOTPAttempts   int `gorm:"not null;default:0"`
	CheckoutVerifiedUntil *time.Time
}

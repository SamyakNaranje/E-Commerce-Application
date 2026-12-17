package models

import "time"

type PaymentReferenceClaim struct {
	Reference string `gorm:"size:100;primaryKey"`
	PaymentID uint64 `gorm:"not null;index"`
	CreatedAt time.Time
}

const NotificationDeliveryOTP = "delivery_otp"

type CustomerNotification struct {
	Base
	UserID       uint64     `gorm:"not null;index" json:"-"`
	OrderID      uint64     `gorm:"not null" json:"order_id"`
	Message      string     `gorm:"size:300;not null" json:"message"`
	Kind         string     `gorm:"size:32;not null;default:''" json:"kind,omitempty"`
	ReadAt       *time.Time `json:"read_at"`
	PushNextAt   *time.Time `gorm:"index" json:"-"`
	PushAttempts int        `gorm:"not null;default:0" json:"-"`
}

type PasswordReset struct {
	UserID      uint64    `gorm:"primaryKey;autoIncrement:false"`
	TokenDigest string    `gorm:"size:64;not null;uniqueIndex"`
	ExpiresAt   time.Time `gorm:"not null"`
}

type UPITransaction struct {
	PaymentID          uint64    `gorm:"primaryKey;autoIncrement:false" json:"-"`
	Reference          string    `gorm:"size:100;not null" json:"reference"`
	VerifiedAt         time.Time `gorm:"not null" json:"verified_at"`
	VerificationSource string    `gorm:"size:16;not null" json:"verification_source"`
	PayerName          string    `gorm:"size:120" json:"payer_name,omitempty"`
	PayerUPIID         string    `gorm:"column:payer_upi_id;size:160" json:"payer_upi_id,omitempty"`
	BankName           string    `gorm:"size:120" json:"bank_name,omitempty"`
	UPIApp             string    `gorm:"size:80" json:"upi_app,omitempty"`
}

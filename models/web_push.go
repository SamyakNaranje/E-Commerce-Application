package models

import "time"

type WebPushKeyPair struct {
	ID         uint64 `gorm:"primaryKey;autoIncrement:false"`
	PublicKey  string `gorm:"size:128;not null"`
	PrivateKey string `gorm:"size:128;not null" json:"-"`
}

type WebPushSubscription struct {
	ID        string `gorm:"size:64;primaryKey"`
	UserID    uint64 `gorm:"not null;index"`
	Endpoint  string `gorm:"type:text;not null"`
	Auth      string `gorm:"size:32;not null"`
	P256dh    string `gorm:"size:128;not null"`
	CreatedAt time.Time
}

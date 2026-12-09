package models

import "time"

// LoginSession represents one device login. Credentials are signed separately.
type LoginSession struct {
	ID                 string `gorm:"primaryKey;size:32"`
	UserID             uint64 `gorm:"not null;index"`
	Version            int    `gorm:"not null"`
	Generation         string `gorm:"size:32;not null"`
	PreviousGeneration string `gorm:"size:32"`
	RotatedAt          time.Time
	IdleUntil          time.Time `gorm:"not null;index"`
}

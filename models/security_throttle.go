package models

import "time"

type SecurityThrottle struct {
	Key       string    `gorm:"size:64;primaryKey"`
	Count     int       `gorm:"not null"`
	ExpiresAt time.Time `gorm:"not null;index"`
}

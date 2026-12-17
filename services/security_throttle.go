package services

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrSecurityRateLimit = errors.New("Too many attempts. Please try again later.")

func securityThrottleKey(purpose, identifier string) (string, error) {
	key, err := sessionKey()
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(purpose + "\x00" + identifier))
	return hex.EncodeToString(mac.Sum(nil)), nil
}

// ConsumeSecurityThrottle must run inside a transaction so concurrent requests
// for the same account or mobile number cannot exceed the shared rate limit.
func ConsumeSecurityThrottle(tx *gorm.DB, purpose, identifier string, limit int, window time.Duration) error {
	key, err := securityThrottleKey(purpose, identifier)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	bucket := models.SecurityThrottle{Key: key, ExpiresAt: now.Add(window)}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&bucket).Error; err != nil {
		return err
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&bucket, "`key` = ?", key).Error; err != nil {
		return err
	}
	if !now.Before(bucket.ExpiresAt) {
		bucket.Count = 0
		bucket.ExpiresAt = now.Add(window)
	}
	if bucket.Count >= limit {
		return ErrSecurityRateLimit
	}
	bucket.Count++
	return tx.Save(&bucket).Error
}

func clearSecurityThrottle(db *gorm.DB, purpose, identifier string) error {
	key, err := securityThrottleKey(purpose, identifier)
	if err != nil {
		return err
	}
	return db.Where("`key` = ?", key).Delete(&models.SecurityThrottle{}).Error
}

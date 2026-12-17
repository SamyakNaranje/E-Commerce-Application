package services

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/config"
	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"gorm.io/gorm"
)

func TestSecurityThrottling(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("dedicated test database required")
	}
	t.Setenv("JWT_SECRET", "integration-test-secret-not-for-production")
	db, err := config.OpenMySQL(dsn)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := config.Migrate(db); err != nil {
		t.Fatal(err)
	}
	identifier := fmt.Sprint(time.Now().UnixNano())
	attempt := func() error {
		return db.Transaction(func(tx *gorm.DB) error {
			return ConsumeSecurityThrottle(tx, "test", identifier, 3, time.Minute)
		})
	}
	for i := 0; i < 3; i++ {
		if err := attempt(); err != nil {
			t.Fatal(err)
		}
	}
	if err := attempt(); !errors.Is(err, ErrSecurityRateLimit) {
		t.Fatalf("expected shared throttle, got %v", err)
	}
	key, err := securityThrottleKey("test", identifier)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&models.SecurityThrottle{}).Where("`key` = ?", key).Update("expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if err := attempt(); err != nil {
		t.Fatalf("expired throttle: %v", err)
	}
}

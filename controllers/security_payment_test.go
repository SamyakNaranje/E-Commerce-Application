package controllers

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

func TestUnverifiedPaymentCannotReserveReference(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("dedicated test database required")
	}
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
	ref := fmt.Sprintf("SECURITY-%d", time.Now().UnixNano())
	user := models.User{Name: "Security Test", PasswordHash: "test-only", Role: "customer"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	createPayment := func(key string) models.Payment {
		order := models.Order{UserID: user.ID, CheckoutKey: key, DeliveryAddress: "Test address"}
		if err := db.Create(&order).Error; err != nil {
			t.Fatal(err)
		}
		payment := models.Payment{OrderID: order.ID, Method: "upi", Status: "submitted", Reference: ref, AmountPaise: 100}
		if err := db.Create(&payment).Error; err != nil {
			t.Fatal(err)
		}
		return payment
	}
	first := createPayment("test-first")
	second := createPayment("test-second")
	if err := db.Create(&models.PaymentReferenceClaim{Reference: ref, PaymentID: first.ID}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := claimPaymentReference(tx, second.ID, ref); err != nil {
			return err
		}
		return tx.Model(&second).Update("status", "paid").Error
	}); err != nil {
		t.Fatalf("verified settlement denied: %v", err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		return claimPaymentReference(tx, first.ID, ref)
	}); !errors.Is(err, errUsedPaymentReference) {
		t.Fatalf("expected verified reference reuse to be denied, got %v", err)
	}
}

package config

import (
	"errors"

	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"gorm.io/gorm"
)

func Migrate(db *gorm.DB) error {
	if err := db.Set("gorm:table_options", "ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin").AutoMigrate(
		&models.User{},
		&models.LoginSession{},
		&models.SecurityThrottle{},
		&models.Category{},
		&models.Product{},
		&models.ProductImage{},
		&models.Inventory{},
		&models.StockMovement{},
		&models.Address{},
		&models.CartItem{},
		&models.WishlistItem{},
		&models.Coupon{},
		&models.Order{},
		&models.GuestOrder{},
		&models.DeliveryHandover{},
		&models.DeliveryReceiptSMS{},
		&models.OrderEventSMS{},
		&models.OrderItem{},
		&models.Payment{},
		&models.ReturnRequest{},
		&models.Refund{},
		&models.Review{},
		&models.DeliveryArea{},
		&models.AuditLog{},
		&models.OrderEvent{},
		&models.Shipment{},
		&models.PaymentReferenceClaim{},
		&models.UPITransaction{},
		&models.CustomerNotification{},
		&models.WebPushKeyPair{},
		&models.WebPushSubscription{},
		&models.PasswordReset{},
	); err != nil {
		return err
	}
	// Existing unpaid Razorpay records are checkout reservations, including expired attempts.
	if err := db.Exec("UPDATE orders o JOIN payments p ON p.order_id=o.id SET o.status=? WHERE o.status='pending' AND p.gateway='razorpay' AND p.status IN ('pending','submitted')", models.OrderAwaitingPayment).Error; err != nil {
		return err
	}
	if err := db.Exec("UPDATE orders o JOIN payments p ON p.order_id=o.id SET o.status=? WHERE o.status='cancelled' AND p.gateway='razorpay' AND p.status='cancelled'", models.OrderPaymentExpired).Error; err != nil {
		return err
	}

	// AutoMigrate leaves existing NOT NULL columns unchanged when the model permits NULL.
	migrator := db.Migrator()
	legacyExpiry, err := migrator.ColumnTypes(&models.DeliveryHandover{})
	if err != nil {
		return err
	}
	for _, column := range legacyExpiry {
		if nullable, known := column.Nullable(); column.Name() == "expires_at" && known && !nullable {
			if err := migrator.AlterColumn(&models.DeliveryHandover{}, "ExpiresAt"); err != nil {
				return err
			}
		}
	}
	if migrator.HasConstraint(&models.Coupon{}, "chk_coupons_discount_percent") {
		if err := migrator.DropConstraint(&models.Coupon{}, "chk_coupons_discount_percent"); err != nil {
			return err
		}
	}
	if migrator.HasConstraint(&models.User{}, "chk_users_role") {
		if err := db.Exec("ALTER TABLE users DROP CHECK chk_users_role").Error; err != nil {
			return err
		}
	}
	columns, err := migrator.ColumnTypes(&models.User{})
	if err != nil {
		return err
	}
	for _, column := range columns {
		if column.Name() != "email" {
			continue
		}
		if nullable, ok := column.Nullable(); ok {
			if nullable {
				return nil
			}
			return migrator.AlterColumn(&models.User{}, "Email")
		}
		break
	}
	return errors.New("could not determine users.email nullability")
}

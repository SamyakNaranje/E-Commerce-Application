package config

import (
	"errors"

	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"gorm.io/gorm"
)

func Migrate(db *gorm.DB) error {
	if err := db.Set("gorm:table_options", "ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin").AutoMigrate(
		&models.User{},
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
		&models.OrderItem{},
		&models.Payment{},
		&models.ReturnRequest{},
		&models.Refund{},
		&models.Review{},
		&models.DeliveryArea{},
		&models.AuditLog{},
		&models.OrderEvent{},
		&models.Shipment{},
	); err != nil {
		return err
	}

	// AutoMigrate leaves existing NOT NULL columns unchanged when the model permits NULL.
	migrator := db.Migrator()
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

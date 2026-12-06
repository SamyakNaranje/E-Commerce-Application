package config

import (
	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"gorm.io/gorm"
)

func Migrate(db *gorm.DB) error {
	return db.Set("gorm:table_options", "ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin").AutoMigrate(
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
	)
}

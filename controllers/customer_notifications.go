package controllers

import (
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func orderCustomerName(db *gorm.DB, order models.Order) (string, error) {
	if order.ContactName != "" {
		return order.ContactName, nil
	}
	var owner models.User
	err := db.Select("name").First(&owner, order.UserID).Error
	return owner.Name, err
}

func notifyCustomer(db *gorm.DB, order models.Order, message string) error {
	return notifyCustomerWithKind(db, order, "", message)
}

func notifyCustomerWithKind(db *gorm.DB, order models.Order, kind, message string) error {
	name, err := orderCustomerName(db, order)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	return db.Create(&models.CustomerNotification{UserID: order.UserID, OrderID: order.ID, Kind: kind, Message: models.OrderGreeting(name, message), PushNextAt: &now}).Error
}

type Notifications struct{ DB *gorm.DB }

func (h Notifications) List(c *gin.Context) {
	db := h.DB.WithContext(c.Request.Context())
	uid := shoppingUser(c)
	var unread int64
	if err := db.Model(&models.CustomerNotification{}).Where("user_id = ? AND read_at IS NULL", uid).Count(&unread).Error; err != nil {
		catalogError(c, err)
		return
	}
	if c.Query("count_only") == "true" {
		c.JSON(200, gin.H{"unread": unread})
		return
	}
	rows := []models.CustomerNotification{}
	if err := db.Where("user_id = ?", uid).Order("id DESC").Limit(30).Find(&rows).Error; err != nil {
		catalogError(c, err)
		return
	}
	c.JSON(200, gin.H{"items": rows, "unread": unread})
}

func (h Notifications) Read(c *gin.Context) {
	if err := h.DB.WithContext(c.Request.Context()).Model(&models.CustomerNotification{}).
		Where("user_id = ? AND read_at IS NULL", shoppingUser(c)).Update("read_at", time.Now()).Error; err != nil {
		catalogError(c, err)
		return
	}
	c.Status(204)
}

func (h Notifications) ReadOne(c *gin.Context) {
	db := h.DB.WithContext(c.Request.Context())
	uid := shoppingUser(c)
	if err := db.Model(&models.CustomerNotification{}).
		Where("id = ? AND user_id = ? AND read_at IS NULL", c.Param("id"), uid).
		Update("read_at", time.Now()).Error; err != nil {
		catalogError(c, err)
		return
	}
	var unread int64
	if err := db.Model(&models.CustomerNotification{}).Where("user_id = ? AND read_at IS NULL", uid).Count(&unread).Error; err != nil {
		catalogError(c, err)
		return
	}
	c.JSON(200, gin.H{"unread": unread})
}

package controllers

import (
	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type RefundHistory struct{ DB *gorm.DB }

func (h RefundHistory) List(c *gin.Context) {
	rows := []models.Refund{}
	q := h.DB.Model(&models.Refund{})
	if c.MustGet("user").(models.User).Role != "admin" {
		q = q.Where("return_request_id IN (?)", h.DB.Table("return_requests").Select("return_requests.id").Joins("JOIN order_items ON order_items.id = return_requests.order_item_id").Joins("JOIN orders ON orders.id = order_items.order_id").Where("orders.user_id = ?", shoppingUser(c)))
	}
	if status := c.Query("status"); c.MustGet("user").(models.User).Role == "admin" && status != "" {
		q = q.Where("status = ?", status)
	}
	if e := q.Order("id DESC").Limit(200).Scopes(adminListPage(c)).Find(&rows).Error; e != nil {
		catalogError(c, e)
		return
	}
	c.JSON(200, rows)
}

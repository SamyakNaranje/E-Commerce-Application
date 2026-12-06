package controllers

import (
	"errors"
	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"log/slog"
	"net/http"
)

var errNotWholesaleCustomer = errors.New("The customer must request wholesale access first.")

func (h Dashboard) UpdateCustomer(c *gin.Context) {
	var input struct {
		Active            *bool `json:"active"`
		WholesaleApproved *bool `json:"wholesale_approved"`
	}
	if c.ShouldBindJSON(&input) != nil || (input.Active == nil && input.WholesaleApproved == nil) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Choose a customer update."})
		return
	}
	var customer models.User
	err := h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit("ProfilePhoto", "PasswordHash").Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND role = ?", c.Param("id"), "customer").First(&customer).Error; err != nil {
			return err
		}
		updates := map[string]interface{}{}
		if input.Active != nil {
			updates["active"] = *input.Active
		}
		if input.WholesaleApproved != nil {
			if *input.WholesaleApproved && customer.CustomerType != "wholesale" {
				return errNotWholesaleCustomer
			}
			updates["wholesale_approved"] = *input.WholesaleApproved
		}
		return tx.Model(&customer).Updates(updates).Error
	})
	if errors.Is(err, errNotWholesaleCustomer) {
		c.JSON(409, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		catalogError(c, err)
		return
	}
	slog.Info("Customer access updated", "admin_id", shoppingUser(c), "customer_id", customer.ID, "active", customer.Active, "wholesale_approved", customer.WholesaleApproved)
	c.JSON(http.StatusOK, customer)
}

package controllers

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/SamyakNaranje/E-Commerce-Application/services"
	"github.com/gin-gonic/gin"
	driver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type deliveryExecutive struct {
	ID            uint64  `json:"id"`
	Name          string  `json:"name"`
	LoginUsername *string `json:"username,omitempty"`
}

func (h Orders) DeliveryExecutives(c *gin.Context) {
	staff := []deliveryExecutive{}
	if err := h.DB.WithContext(c.Request.Context()).Model(&models.User{}).Select("id", "name", "login_username").
		Where("role = ? AND active = ?", "delivery_executive", true).Order("name ASC, id ASC").Find(&staff).Error; err != nil {
		catalogError(c, err)
		return
	}
	c.JSON(200, staff)
}

func (h Orders) CreateDeliveryExecutive(c *gin.Context) {
	var in struct {
		Name     string `json:"name" binding:"required,max=120"`
		Email    string `json:"email" binding:"max=254"`
		Username string `json:"username" binding:"required,max=32"`
		Password string `json:"password" binding:"required,max=72"`
	}
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "Enter the executive’s name, username and password."})
		return
	}
	auth := services.Auth{DB: h.DB.WithContext(c.Request.Context())}
	if err := auth.RegisterDeliveryExecutive(in.Name, in.Email, in.Username, in.Password); err != nil {
		if errors.Is(err, services.ErrPasswordFormat) {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
		var dbErr *driver.MySQLError
		if errors.As(err, &dbErr) {
			if dbErr.Number == 1062 {
				c.JSON(409, gin.H{"error": "This email or username is already registered."})
				return
			}
			catalogError(c, err)
			return
		}
		c.JSON(400, gin.H{"error": "Enter a valid name and username. Email is optional."})
		return
	}
	c.Status(201)
}

func (h Orders) DeleteDeliveryExecutive(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(400, gin.H{"error": "Invalid executive ID."})
		return
	}
	err = h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var user models.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND role = ?", id, "delivery_executive").First(&user).Error; err != nil {
			return err
		}
		if !user.Active {
			return nil
		}
		var open int64
		if err := tx.Model(&models.Order{}).Where("delivery_executive_id = ? AND status IN ?", id, []string{"packed", "shipped"}).Count(&open).Error; err != nil {
			return err
		}
		if open > 0 {
			return errOrderState
		}
		if err := tx.Model(&user).Updates(map[string]interface{}{"active": false, "session_version": gorm.Expr("session_version + 1")}).Error; err != nil {
			return err
		}
		return tx.Create(&models.AuditLog{UserID: shoppingUser(c), Action: "delivery_executive_removed", Resource: fmt.Sprintf("user:%d", id)}).Error
	})
	if errors.Is(err, errOrderState) {
		c.JSON(409, gin.H{"error": "Reassign packed orders and complete dispatched deliveries before deleting this account."})
		return
	}
	if err != nil {
		catalogError(c, err)
		return
	}
	c.Status(204)
}

func (h Orders) AssignDeliveryExecutive(c *gin.Context) {
	var in struct {
		ExecutiveID uint64 `json:"executive_id" binding:"required"`
	}
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "Select a delivery executive."})
		return
	}
	err := h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var order models.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, "id = ?", c.Param("id")).Error; err != nil {
			return err
		}
		if order.Fulfillment != "delivery" || (order.Status != "packed" && !(order.Status == "shipped" && order.DeliveryExecutiveID == nil)) {
			return errOrderState
		}
		var executive models.User
		err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Select("id").Where("id = ? AND role = ? AND active = ?", in.ExecutiveID, "delivery_executive", true).First(&executive).Error
		if err != nil {
			return err
		}
		if order.DeliveryExecutiveID != nil && *order.DeliveryExecutiveID == executive.ID {
			return nil
		}
		if err := tx.Model(&order).Updates(map[string]interface{}{"delivery_executive_id": executive.ID, "assignment_pending": order.Status == "packed"}).Error; err != nil {
			return err
		}
		return tx.Create(&models.AuditLog{UserID: shoppingUser(c), Action: "delivery_assigned", Resource: fmt.Sprintf("order:%d executive:%d", order.ID, executive.ID)}).Error
	})
	if errors.Is(err, errOrderState) {
		c.JSON(409, gin.H{"error": "Pack the delivery order before assigning it. Dispatch locks the assignment."})
		return
	}
	if err != nil {
		catalogError(c, err)
		return
	}
	c.Status(204)
}

func (h Orders) AcceptDelivery(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(400, gin.H{"error": "Invalid order."})
		return
	}
	uid := shoppingUser(c)
	err = h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var staff models.User
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("id = ? AND active = ? AND role = ?", uid, true, "delivery_executive").First(&staff).Error; err != nil {
			return err
		}
		result := tx.Model(&models.Order{}).Where("id = ? AND fulfillment = 'delivery' AND status = 'packed' AND (delivery_executive_id IS NULL OR (delivery_executive_id = ? AND assignment_pending = TRUE))", id, uid).Updates(map[string]interface{}{"delivery_executive_id": uid, "assignment_pending": false})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errOrderState
		}
		return tx.Create(&models.AuditLog{UserID: uid, Action: "delivery_accepted", Resource: fmt.Sprintf("order:%d", id)}).Error
	})
	if errors.Is(err, errOrderState) {
		c.JSON(409, gin.H{"error": "This order is no longer available. Refresh the list."})
		return
	}
	if err != nil {
		catalogError(c, err)
		return
	}
	c.Status(204)
}

type executiveOrder struct {
	AssignmentPending  bool                `json:"assignment_pending"`
	Mine               bool                `json:"mine"`
	Unassigned         bool                `json:"unassigned"`
	ID                 uint64              `json:"id"`
	CreatedAt          time.Time           `json:"created_at"`
	Status             string              `json:"status"`
	DeliveryAddress    string              `json:"delivery_address"`
	DeliveryMapAddress string              `json:"delivery_map_address,omitempty"`
	DeliveryLatitude   *float64            `json:"delivery_latitude,omitempty"`
	DeliveryLongitude  *float64            `json:"delivery_longitude,omitempty"`
	AmountPaise        int64               `json:"amount_paise"`
	CashDue            bool                `json:"cash_due"`
	PaymentStatus      string              `json:"payment_status"`
	CanHandover        bool                `json:"can_handover"`
	GuestOrder         bool                `json:"guest_order"`
	DeliveryCode       *deliveryCodeStatus `gorm:"-" json:"delivery_code,omitempty"`
}

func (h Orders) ExecutiveOrders(c *gin.Context) {
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 || page > 100000 {
		c.JSON(400, gin.H{"error": "Invalid page."})
		return
	}
	q := h.DB.WithContext(c.Request.Context()).Table("orders").
		Joins("JOIN payments ON payments.order_id = orders.id").
		Where("orders.fulfillment = ? AND orders.status IN ?", "delivery", []string{"pending", "confirmed", "packed", "shipped"})
	var total int64
	if err := q.Count(&total).Error; err != nil {
		catalogError(c, err)
		return
	}
	rows := []executiveOrder{}
	const cashDue = "(payments.method='cod' AND payments.status='pending' AND payments.amount_paise>0)"
	err = q.Select("orders.id, orders.created_at, orders.status, orders.assignment_pending, orders.delivery_executive_id IS NULL AS unassigned, COALESCE(orders.delivery_executive_id = ?,false) AS mine, CASE WHEN orders.delivery_executive_id = ? THEN orders.delivery_address ELSE '' END AS delivery_address, "+
		"CASE WHEN orders.delivery_executive_id = ? THEN EXISTS (SELECT 1 FROM guest_orders WHERE guest_orders.order_id = orders.id) ELSE FALSE END AS guest_order, "+
		"CASE WHEN orders.delivery_executive_id = ? AND NOT orders.assignment_pending THEN orders.delivery_map_address ELSE '' END AS delivery_map_address, "+
		"CASE WHEN orders.delivery_executive_id = ? AND NOT orders.assignment_pending THEN orders.delivery_latitude END AS delivery_latitude, CASE WHEN orders.delivery_executive_id = ? AND NOT orders.assignment_pending THEN orders.delivery_longitude END AS delivery_longitude, payments.amount_paise, payments.status AS payment_status, "+cashDue+
		" AS cash_due, (orders.status='shipped' AND NOT orders.assignment_pending AND COALESCE(orders.delivery_executive_id = ?, FALSE) AND (payments.status='paid' OR (payments.method='cod' AND payments.status='pending'))) AS can_handover",
		shoppingUser(c), shoppingUser(c), shoppingUser(c), shoppingUser(c), shoppingUser(c), shoppingUser(c), shoppingUser(c)).
		Order(clause.OrderBy{Expression: clause.Expr{SQL: "CASE WHEN orders.assignment_pending AND orders.delivery_executive_id = ? THEN 0 ELSE 1 END, orders.id DESC", Vars: []interface{}{shoppingUser(c)}}}).
		Limit(10).Offset((page - 1) * 10).Scan(&rows).Error

	if err != nil {
		catalogError(c, err)
		return
	}
	orderIndices := make(map[uint64]int)
	var orderIDs []uint64
	for i, order := range rows {
		if order.CanHandover {
			orderIDs = append(orderIDs, order.ID)
			orderIndices[order.ID] = i
		}
	}
	if len(orderIDs) > 0 {
		var challenges []models.DeliveryHandover
		if err := h.DB.WithContext(c.Request.Context()).Where("order_id IN ?", orderIDs).Find(&challenges).Error; err != nil {
			catalogError(c, err)
			return
		}
		for _, challenge := range challenges {
			status := handoverCodeStatus(challenge, shoppingUser(c))
			rows[orderIndices[challenge.OrderID]].DeliveryCode = &status
		}
	}
	c.JSON(200, gin.H{"items": rows, "total": total, "page": page, "queue": "open"})
}

func (h Orders) ExecutiveCashPayment(c *gin.Context) {
	c.JSON(409, gin.H{"error": "Verify the customer’s delivery code to record cash and complete handover."})
}

func (h Orders) AdminCashPayment(c *gin.Context) {
	var in struct {
		Status string `json:"status" binding:"required,oneof=paid pending"`
	}
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "Choose paid or pending."})
		return
	}
	h.updateCashPayment(c, in.Status)
}

func (h Orders) updateCashPayment(c *gin.Context, next string) {
	err := h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var order models.Order
		q := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND fulfillment = ?", c.Param("id"), "delivery")
		if err := q.First(&order).Error; err != nil {
			return err
		}
		if order.Status != "shipped" && order.Status != "delivered" {
			return errPaymentState
		}
		var payment models.Payment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_id = ?", order.ID).First(&payment).Error; err != nil {
			return err
		}
		if payment.Method != "cod" || payment.AmountPaise <= 0 || (payment.Status != "paid" && payment.Status != "pending") {
			return errPaymentState
		}
		if payment.Status == next {
			return nil
		}
		resource := fmt.Sprintf("order:%d", order.ID)
		if order.Status != "delivered" {
			return errPaymentState
		}
		if err := tx.Model(&payment).Update("status", next).Error; err != nil {
			return err
		}
		action, message := "cod_payment_received", fmt.Sprintf("Cash payment received for order #%d.", order.ID)
		if next == "pending" {
			action = "cod_payment_reopened"
			message = fmt.Sprintf("The shop updated the cash payment for order #%d to pending review.", order.ID)
		}
		if err := notifyCustomer(tx, order, message); err != nil {
			return err
		}
		return tx.Create(&models.AuditLog{UserID: shoppingUser(c), Action: action, Resource: resource}).Error
	})
	if errors.Is(err, errPaymentState) {
		c.JSON(409, gin.H{"error": "This cash payment cannot be changed here. Please check the order’s payment status."})
		return
	}
	if err != nil {
		paymentError(c, err)
		return
	}
	c.JSON(200, gin.H{"status": next})
}

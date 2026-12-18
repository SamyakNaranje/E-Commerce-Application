package controllers

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/SamyakNaranje/E-Commerce-Application/services"
	"gorm.io/gorm"
)

// A queued payment is committed with the late capture. A lease lets a second
// server recover a crashed worker without holding database locks during HTTP.
func RunLateRefunds(ctx context.Context, db *gorm.DB) {
	if !services.RazorpayConfigured() {
		return
	}
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		var payments []models.Payment
		err := db.WithContext(ctx).Where("gateway = ? AND status = 'paid' AND refund_status IN ? AND refund_next_at <= ?", services.RazorpayGateway, []string{"queued", "pending"}, time.Now().UTC()).Order("refund_next_at").Limit(20).Find(&payments).Error
		if err != nil && ctx.Err() == nil {
			slog.Error("Could not load queued Razorpay refunds", "error", err)
		}
		for _, payment := range payments {
			if ctx.Err() != nil {
				return
			}
			if err := processLateRefund(ctx, db.WithContext(ctx), payment); err != nil {
				slog.Error("Razorpay refund sync failed", "payment", payment.ID, "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func processLateRefund(ctx context.Context, db *gorm.DB, payment models.Payment) error {
	if payment.RazorpayPaymentID == nil {
		return errPaymentState
	}
	var order models.Order
	if err := db.First(&order, payment.OrderID).Error; err != nil {
		return err
	}
	if (order.Status != models.OrderPaymentExpired && order.Status != "cancelled") || !onlineMethod(payment.Method) || payment.AmountPaise != order.TotalPaise {
		return errPaymentState
	}
	lease := time.Now().UTC().Add(2 * time.Minute).Truncate(time.Second)
	claim := db.Model(&payment).Where("refund_status=? AND refund_next_at<=?", payment.RefundStatus, time.Now().UTC()).UpdateColumn("refund_next_at", lease)
	if claim.Error != nil || claim.RowsAffected == 0 {
		return claim.Error
	}
	refund, err := services.SyncLateRefund(ctx, *payment.RazorpayPaymentID, payment.RazorpayRefundID, payment.AmountPaise)
	if err != nil {
		return err
	}
	updates := map[string]any{"refund_status": refund.Status, "razorpay_refund_id": refund.ID, "refund_next_at": nil}
	if refund.Status == "pending" {
		updates["refund_next_at"] = time.Now().UTC().Add(5 * time.Minute)
	}
	return db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&payment).Where("refund_next_at = ?", lease).UpdateColumns(updates)
		if result.Error != nil || result.RowsAffected == 0 || refund.Status == "pending" {
			return result.Error
		}
		message := fmt.Sprintf("Razorpay processed the full refund for checkout #%d. Refund ID: %s.", order.ID, refund.ID)
		if refund.Status == "failed" {
			message = fmt.Sprintf("Refund failed for checkout #%d. Contact Beauty Hub with refund ID %s.", order.ID, refund.ID)
		}
		return notifyCustomer(tx, order, message)
	})
}

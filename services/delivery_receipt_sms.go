package services

import (
	"context"
	"log/slog"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"gorm.io/gorm"
)

const deliveryReceiptSMSSendWindow = 2 * time.Hour

type DeliveryReceiptSMS struct {
	DB   *gorm.DB
	Send func(context.Context, string, string, string, time.Time) error
}

func (worker DeliveryReceiptSMS) Run(ctx context.Context) {
	runOrderSMSQueue(ctx, "delivery confirmation", worker.ProcessPending)
}

func (worker DeliveryReceiptSMS) ProcessPending(ctx context.Context) error {
	send := worker.Send
	if send == nil {
		if !OrderSMSConfigured() {
			return nil
		}
		send = sendOrderSMS
	}
	db := worker.DB.WithContext(ctx)
	now := time.Now().UTC()
	var receipts []models.DeliveryReceiptSMS
	err := db.Where("next_at <= ? AND attempts <= ? AND created_at > ?", now, len(orderSMSRetryDelays), now.Add(-deliveryReceiptSMSSendWindow)).
		Order("next_at").Limit(10).Find(&receipts).Error
	if err != nil {
		return err
	}
	for _, receipt := range receipts {
		claimedAt := time.Now().UTC()
		sendBy := receipt.CreatedAt.Add(deliveryReceiptSMSSendWindow)
		if !sendBy.After(claimedAt) {
			continue
		}
		nextAt := nextOrderSMSAttempt(claimedAt, receipt.Attempts, worker.Send != nil)
		attempt := receipt.Attempts + 1
		claim := db.Model(&models.DeliveryReceiptSMS{}).
			Where("order_id = ? AND attempts = ? AND next_at <= ?", receipt.OrderID, receipt.Attempts, claimedAt).
			Updates(map[string]any{"attempts": attempt, "next_at": nextAt})
		if claim.Error != nil {
			return claim.Error
		}
		if claim.RowsAffected != 1 {
			continue
		}
		if err := send(ctx, receipt.Phone, models.OrderGreeting(receipt.Name, models.DeliveryCompletedMessage(receipt.OrderID)), receipt.MessageID, sendBy); err != nil {
			slog.Warn("Delivery confirmation SMS was not confirmed by the gateway", "order_id", receipt.OrderID)
			continue
		}
		if nextAt != nil {
			if err := db.Model(&models.DeliveryReceiptSMS{}).Where("order_id = ? AND attempts = ?", receipt.OrderID, attempt).
				Update("next_at", nil).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

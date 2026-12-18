package services

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"gorm.io/gorm"
)

const orderEventSMSSendWindow = 30 * time.Minute

var orderSMSRetryDelays = [...]time.Duration{30 * time.Second, 2 * time.Minute, 8 * time.Minute}

type OrderEventSMS struct {
	DB   *gorm.DB
	Send func(context.Context, string, string, string, time.Time) error
}

func (worker OrderEventSMS) Run(ctx context.Context) {
	runOrderSMSQueue(ctx, "order placed and delivery OTP", worker.ProcessPending)
}

func runOrderSMSQueue(ctx context.Context, name string, process func(context.Context) error) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := process(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("Could not process order SMS queue", "queue", name)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func nextOrderSMSAttempt(now time.Time, attempts int, hasTestSender bool) *time.Time {
	// SMSGate deduplicates the per-order message ID. The generic relay has
	// no idempotency contract, so submit only once through that relay.
	if attempts >= len(orderSMSRetryDelays) || (!hasTestSender && os.Getenv("GUEST_SMS_PROVIDER") != "smsgate") {
		return nil
	}
	next := now.Add(orderSMSRetryDelays[attempts])
	return &next
}

func (worker OrderEventSMS) ProcessPending(ctx context.Context) error {
	secret := os.Getenv("JWT_SECRET")
	if len(secret) < 32 || (worker.Send == nil && !OrderSMSConfigured()) {
		return nil
	}
	db := worker.DB.WithContext(ctx)
	now := time.Now().UTC()
	var jobs []struct {
		models.OrderEventSMS
		Nonce string
	}
	err := db.Table("order_event_sms").
		Select("order_event_sms.*, COALESCE(delivery_handovers.nonce, '') AS nonce").
		Joins("JOIN orders ON orders.id = order_event_sms.order_id").
		Joins("LEFT JOIN delivery_handovers ON delivery_handovers.order_id = orders.id").
		Where("order_event_sms.next_at <= ? AND order_event_sms.attempts <= ? AND order_event_sms.created_at > ?", now, len(orderSMSRetryDelays), now.Add(-orderEventSMSSendWindow)).
		Where("order_event_sms.kind = ? OR (order_event_sms.kind = ? AND orders.status = 'shipped' AND delivery_handovers.requested_at IS NOT NULL)", models.OrderSMSPlaced, models.NotificationDeliveryOTP).
		Order("order_event_sms.next_at").Limit(10).Scan(&jobs).Error
	if err != nil {
		return err
	}
	send := worker.Send
	if send == nil {
		send = sendOrderSMS
	}
	for _, job := range jobs {
		claimedAt := time.Now().UTC()
		sendBy := job.CreatedAt.Add(orderEventSMSSendWindow)
		if !sendBy.After(claimedAt) {
			continue
		}
		nextAt := nextOrderSMSAttempt(claimedAt, job.Attempts, worker.Send != nil)
		attempt := job.Attempts + 1
		row := db.Model(&models.OrderEventSMS{}).Where("order_id = ? AND kind = ? AND message_id = ?", job.OrderID, job.Kind, job.MessageID)
		claim := row.Session(&gorm.Session{}).
			Where("attempts = ? AND next_at <= ?", job.Attempts, claimedAt).
			Updates(map[string]any{"attempts": attempt, "next_at": nextAt})
		if claim.Error != nil {
			return claim.Error
		}
		if claim.RowsAffected != 1 {
			continue
		}
		message := models.OrderPlacedMessage(job.OrderID)
		if job.Kind == models.NotificationDeliveryOTP {
			challenge := models.DeliveryHandover{OrderID: job.OrderID, Nonce: job.Nonce}
			message = models.DeliveryOTPMessage(job.OrderID, challenge.Code(secret))
		}
		if err := send(ctx, job.Phone, models.OrderGreeting(job.Name, message), job.MessageID, sendBy); err != nil {
			slog.Warn("Order SMS was not confirmed by the gateway", "order_id", job.OrderID, "kind", job.Kind)
			continue
		}
		if nextAt != nil {
			if err := row.Where("attempts = ?", attempt).Update("next_at", nil).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

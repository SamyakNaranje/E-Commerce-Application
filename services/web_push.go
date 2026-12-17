package services

import (
	"context"
	"crypto/ecdh"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/models"
	webpush "github.com/SherClockHolmes/webpush-go"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrPushSubscription = errors.New("Invalid or unsupported browser push subscription.")

type WebPush struct{ DB *gorm.DB }

func (h WebPush) Keys(ctx context.Context) (models.WebPushKeyPair, error) {
	db := h.DB.WithContext(ctx)
	var keys models.WebPushKeyPair
	err := db.First(&keys, 1).Error
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return keys, err
	}
	private, public, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		return keys, err
	}
	keys = models.WebPushKeyPair{ID: 1, PublicKey: public, PrivateKey: private}
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&keys).Error; err != nil {
		return keys, err
	}
	err = db.First(&keys, 1).Error
	return keys, err
}

func pushEndpointAllowed(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.Port() != "" || len(endpoint) > 2048 || u.Path == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "fcm.googleapis.com" || host == "updates.push.services.mozilla.com" ||
		host == "web.push.apple.com" || strings.HasSuffix(host, ".push.apple.com") ||
		strings.HasSuffix(host, ".notify.windows.com")
}

func endpointID(endpoint string) string {
	hash := sha256.Sum256([]byte(endpoint))
	return hex.EncodeToString(hash[:])
}

func (h WebPush) Subscribe(ctx context.Context, uid uint64, in webpush.Subscription) error {
	auth, authErr := base64.RawURLEncoding.DecodeString(strings.TrimRight(in.Keys.Auth, "="))
	dh, dhErr := base64.RawURLEncoding.DecodeString(strings.TrimRight(in.Keys.P256dh, "="))
	if !pushEndpointAllowed(in.Endpoint) || authErr != nil || len(auth) != 16 || dhErr != nil {
		return ErrPushSubscription
	}
	if _, err := ecdh.P256().NewPublicKey(dh); err != nil {
		return ErrPushSubscription
	}
	record := models.WebPushSubscription{ID: endpointID(in.Endpoint), UserID: uid, Endpoint: in.Endpoint,
		Auth: base64.RawURLEncoding.EncodeToString(auth), P256dh: base64.RawURLEncoding.EncodeToString(dh)}
	return h.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize subscription changes for the account and retain only its ten newest devices.
		var user models.User
		if err := tx.Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, uid).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.OnConflict{DoUpdates: clause.Assignments(map[string]interface{}{
			"auth": record.Auth, "p256dh": record.P256dh, "created_at": gorm.Expr("CASE WHEN user_id <> ? THEN CURRENT_TIMESTAMP(3) ELSE created_at END", uid), "user_id": uid,
		})}).Create(&record).Error; err != nil {
			return err
		}
		var excess []string
		if err := tx.Model(&models.WebPushSubscription{}).Where("user_id = ?", uid).Order("created_at DESC, id DESC").Offset(10).Limit(100).Pluck("id", &excess).Error; err != nil {
			return err
		}
		if len(excess) == 0 {
			return nil
		}
		return tx.Delete(&models.WebPushSubscription{}, "user_id = ? AND id IN ?", uid, excess).Error
	})
}

func (h WebPush) Unsubscribe(ctx context.Context, uid uint64, endpoint string) error {
	return h.DB.WithContext(ctx).Delete(&models.WebPushSubscription{}, "id = ? AND user_id = ?", endpointID(endpoint), uid).Error
}

var pushClient = &http.Client{
	Timeout:       5 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (h WebPush) Run(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		if err := h.process(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("Order push processing failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (h WebPush) process(ctx context.Context) error {
	db := h.DB.WithContext(ctx)
	now := time.Now().UTC()
	var jobs []models.CustomerNotification
	if err := db.Where("push_next_at <= ?", now).Order("push_next_at, id").Limit(20).Find(&jobs).Error; err != nil {
		return err
	}
	for _, job := range jobs {
		maxAge := 24 * time.Hour
		if job.Kind == models.NotificationDeliveryOTP {
			maxAge = 5 * time.Minute
		}
		if job.PushAttempts >= 4 || now.Sub(job.CreatedAt) >= maxAge {
			if err := db.Model(&job).Update("push_next_at", nil).Error; err != nil {
				return err
			}
			continue
		}
		// A lease prevents two workers from dispatching the same event concurrently.
		claim := db.Model(&job).Where("push_next_at <= ?", now).
			Updates(map[string]interface{}{"push_next_at": time.Now().UTC().Add(2 * time.Minute), "push_attempts": gorm.Expr("push_attempts + 1")})
		if claim.Error != nil {
			return claim.Error
		}
		if claim.RowsAffected == 0 {
			continue
		}
		if !h.deliver(ctx, job) {
			continue
		}
		if err := db.Model(&job).Update("push_next_at", nil).Error; err != nil {
			return err
		}
	}
	return nil
}

func (h WebPush) deliver(ctx context.Context, job models.CustomerNotification) bool {
	db := h.DB.WithContext(ctx)
	var devices []models.WebPushSubscription
	if err := db.Where("user_id = ? AND created_at <= ?", job.UserID, job.CreatedAt).Find(&devices).Error; err != nil {
		return false
	}
	if len(devices) == 0 {
		return true
	}
	keys, err := h.Keys(ctx)
	if err != nil {
		return false
	}
	subject := "notifications@beautyhub.invalid"
	if origin := os.Getenv("APP_ORIGIN"); strings.HasPrefix(origin, "https://") {
		subject = origin
	}
	var orderID uint64
	ttl := 3600
	if job.Kind == models.NotificationDeliveryOTP {
		orderID = job.OrderID
		ttl = int(time.Until(job.CreatedAt.Add(5 * time.Minute)).Seconds())
		if ttl <= 0 {
			return true
		}
	}
	message, err := json.Marshal(struct {
		ID      uint64 `json:"id"`
		Body    string `json:"body"`
		OrderID uint64 `json:"order_id,omitempty"`
	}{job.ID, job.Message, orderID})
	if err != nil {
		return false
	}
	ok := true
	for _, device := range devices {
		if !pushEndpointAllowed(device.Endpoint) {
			continue
		}
		response, err := webpush.SendNotificationWithContext(ctx, message, &webpush.Subscription{
			Endpoint: device.Endpoint, Keys: webpush.Keys{Auth: device.Auth, P256dh: device.P256dh},
		}, &webpush.Options{HTTPClient: pushClient, Subscriber: subject, TTL: ttl, VAPIDPublicKey: keys.PublicKey, VAPIDPrivateKey: keys.PrivateKey})
		if err != nil {
			ok = false
			continue
		}
		response.Body.Close()
		switch response.StatusCode {
		case http.StatusNotFound, http.StatusGone:
			if err := h.Unsubscribe(ctx, device.UserID, device.Endpoint); err != nil {
				ok = false
			}
		default:
			if response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= 500 {
				ok = false
			}
			if response.StatusCode >= 400 {
				slog.Warn("Browser push delivery rejected", "status", response.StatusCode)
			}
		}
	}
	return ok
}

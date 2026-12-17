package services

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/config"
	"github.com/SamyakNaranje/E-Commerce-Application/models"
	webpush "github.com/SherClockHolmes/webpush-go"
)

type webPushTransport func(*http.Request) (*http.Response, error)

func (f webPushTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestOrderWebPush(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("dedicated test database required")
	}
	db, err := config.OpenMySQL(dsn)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	if err := config.Migrate(db); err != nil {
		t.Fatal(err)
	}
	h := WebPush{DB: db}
	ctx := context.Background()
	keys, err := h.Keys(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cached, err := h.Keys(ctx)
	if err != nil || keys.PublicKey == "" || cached.PublicKey != keys.PublicKey {
		t.Fatal("server key was not persisted", err)
	}

	user := models.User{Name: "Push test", Role: "customer", Active: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	defer db.Delete(&user)
	defer db.Where("user_id = ?", user.ID).Delete(&models.WebPushSubscription{})
	defer db.Where("user_id = ?", user.ID).Delete(&models.CustomerNotification{})
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	subscription := webpush.Subscription{
		Endpoint: "https://fcm.googleapis.com/fcm/send/beauty-hub-qa",
		Keys: webpush.Keys{
			Auth:   base64.RawURLEncoding.EncodeToString(make([]byte, 16)),
			P256dh: base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
		},
	}
	invalid := subscription
	invalid.Endpoint = "https://example.invalid/unsupported"
	if err := h.Subscribe(ctx, user.ID, invalid); err != ErrPushSubscription {
		t.Fatalf("unsupported endpoint: %v", err)
	}
	if err := h.Subscribe(ctx, user.ID, subscription); err != nil {
		t.Fatal(err)
	}
	if err := h.Unsubscribe(ctx, user.ID+1, subscription.Endpoint); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Add(time.Second)
	job := models.CustomerNotification{UserID: user.ID, OrderID: 123, Message: "Order #123 is packed.", PushNextAt: &now}
	job.CreatedAt = now
	if err := db.Create(&job).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&job).Update("push_next_at", time.Now().UTC().Add(-time.Second)).Error; err != nil {
		t.Fatal(err)
	}

	client := pushClient
	defer func() { pushClient = client }()
	calls := 0
	pushClient = &http.Client{Transport: webPushTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		body, err := io.ReadAll(req.Body)
		if err != nil || req.Method != "POST" || req.URL.String() != subscription.Endpoint ||
			req.Header.Get("Content-Encoding") != "aes128gcm" || !strings.HasPrefix(req.Header.Get("Authorization"), "vapid ") ||
			len(body) == 0 || strings.Contains(string(body), job.Message) {
			t.Error("expected encrypted push request with VAPID to the registered browser")
		}
		return &http.Response{StatusCode: http.StatusCreated, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	for i := 0; i < 2; i++ {
		if err := h.process(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatalf("expected one dispatch, got %d", calls)
	}
	if err := h.Unsubscribe(ctx, user.ID, subscription.Endpoint); err != nil {
		t.Fatal(err)
	}
}

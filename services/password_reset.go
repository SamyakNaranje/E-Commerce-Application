package services

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrResetUnavailable  = errors.New("Password recovery is unavailable for this contact method.")
	ErrResetInvalid      = errors.New("This reset link is invalid or expired. Request a new link.")
	ErrResetWeakPassword = ErrPasswordFormat
)

func resetDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func resetOrigin() (*url.URL, error) {
	u, err := url.Parse(strings.TrimRight(os.Getenv("APP_ORIGIN"), "/"))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, ErrResetUnavailable
	}
	return u, nil
}

func (a Auth) RequestPasswordReset(ctx context.Context, identifier string) error {
	identifier = strings.ToLower(strings.TrimSpace(identifier))
	mobile := mobilePattern.MatchString(identifier)
	if !mobile && !validEmail(identifier) {
		return ErrInvalidLoginIdentifier
	}
	origin, err := resetOrigin()
	if err != nil {
		return err
	}
	if mobile {
		if !SMSRelayConfigured() {
			return ErrResetUnavailable
		}
	} else if os.Getenv("SMTP_ADDRESS") == "" || !validEmail(os.Getenv("SMTP_FROM")) {
		return ErrResetUnavailable
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	token := hex.EncodeToString(raw)
	var user models.User
	err = a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("active = ?", true)
		if mobile {
			q = q.Where("login_phone = ?", identifier)
		} else {
			q = q.Where("email = ?", identifier)
		}
		if err := q.Select("id").First(&user).Error; err != nil {
			return err
		}
		entry := models.PasswordReset{UserID: user.ID, TokenDigest: resetDigest(token), ExpiresAt: time.Now().Add(20 * time.Minute)}
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}}, DoUpdates: clause.AssignmentColumns([]string{"token_digest", "expires_at"})}).Create(&entry).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	origin.Path = "/login"
	origin.Fragment = "reset=" + token
	message := "Beauty Hub password reset. Open this link within 20 minutes: " + origin.String()
	if mobile {
		err = sendResetSMS(ctx, "+91"+identifier, message)
	} else {
		err = sendResetEmail(ctx, identifier, message)
	}
	if err != nil {
		_ = a.DB.WithContext(ctx).Where("user_id = ? AND token_digest = ?", user.ID, resetDigest(token)).Delete(&models.PasswordReset{}).Error
		return err
	}
	return nil
}

func (a Auth) ResetPassword(ctx context.Context, token, password string) error {
	if len(token) != 64 {
		return ErrResetInvalid
	}
	if _, err := hex.DecodeString(token); err != nil {
		return ErrResetInvalid
	}
	if !validNewPassword(password) {
		return ErrResetWeakPassword
	}
	digest := resetDigest(token)
	db := a.DB.WithContext(ctx)
	var candidate models.PasswordReset
	err := db.Where("token_digest = ? AND expires_at > ?", digest, time.Now()).First(&candidate).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrResetInvalid
	}
	if err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		var user models.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND active = ?", candidate.UserID, true).First(&user).Error; err != nil {
			return err
		}
		var entry models.PasswordReset
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND token_digest = ? AND expires_at > ?", user.ID, digest, time.Now()).First(&entry).Error; err != nil {
			return err
		}
		if err := tx.Model(&user).Updates(map[string]any{"password_hash": string(hash), "session_version": gorm.Expr("session_version + 1")}).Error; err != nil {
			return err
		}
		return tx.Delete(&entry).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrResetInvalid
	}
	return err
}

func sendResetEmail(ctx context.Context, to, message string) error {
	endpoint := os.Getenv("SMTP_ADDRESS")
	host, _, err := net.SplitHostPort(endpoint)
	if err != nil {
		return err
	}
	from, err := mail.ParseAddress(os.Getenv("SMTP_FROM"))
	if err != nil {
		return err
	}
	conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", endpoint)
	if err != nil {
		return err
	}
	defer conn.Close()
	expiry := time.Now().Add(10 * time.Second)
	if deadline, ok := ctx.Deadline(); ok && deadline.Before(expiry) {
		expiry = deadline
	}
	if err := conn.SetDeadline(expiry); err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
		return err
	}
	if user := os.Getenv("SMTP_USER"); user != "" {
		if err := client.Auth(smtp.PlainAuth("", user, os.Getenv("SMTP_PASSWORD"), host)); err != nil {
			return err
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	dst, err := client.Data()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(dst, "From: %s\r\nTo: %s\r\nSubject: Beauty Hub password reset\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n", from.Address, to, message)
	if err != nil {
		return err
	}
	if err := dst.Close(); err != nil {
		return err
	}
	_ = client.Quit()
	return nil
}

func SMSRelayConfigured() bool {
	gateway, err := url.Parse(os.Getenv("RESET_SMS_URL"))
	return err == nil && gateway.Scheme == "https" && gateway.Hostname() != "" && gateway.User == nil && os.Getenv("RESET_SMS_TOKEN") != ""
}

func sendResetSMS(ctx context.Context, to, message string) error {
	body, err := json.Marshal(map[string]string{"to": to, "message": message})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, os.Getenv("RESET_SMS_URL"), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv("RESET_SMS_TOKEN"))
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 2048))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return errors.New("SMS relay rejected the message")
	}
	return nil
}

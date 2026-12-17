package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"os"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	idleTimeout      = 10 * time.Minute
	rotationInterval = 5 * time.Minute
	rotationGrace    = 5 * time.Second
)

var (
	ErrSessionInactive = errors.New("session expired due to inactivity")
	ErrInvalidSession  = errors.New("invalid session")
)

type Claims struct {
	SessionID string `json:"sid"`
	jwt.RegisteredClaims
}

func sessionKey() ([]byte, error) {
	key := os.Getenv("JWT_SECRET")
	if len(key) < 32 {
		return nil, errors.New("JWT_SECRET must be at least 32 bytes")
	}
	return []byte(key), nil
}

func sessionID() (string, error) {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes[:]), nil
}

func signSession(session models.LoginSession, now time.Time) (string, error) {
	key, err := sessionKey()
	if err != nil {
		return "", err
	}
	claims := Claims{SessionID: session.ID, RegisteredClaims: jwt.RegisteredClaims{
		ID: session.Generation, Issuer: "ecommerce", IssuedAt: jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(24 * time.Hour)),
	}}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(key)
}

func parseSession(raw string) (*Claims, error) {
	if len(raw) > 4096 {
		return nil, ErrInvalidSession
	}
	key, err := sessionKey()
	if err != nil {
		return nil, err
	}
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (interface{}, error) { return key, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("ecommerce"), jwt.WithExpirationRequired(), jwt.WithIssuedAt())
	if err != nil || !token.Valid || len(claims.SessionID) != 32 || len(claims.ID) != 32 {
		return nil, ErrInvalidSession
	}
	return claims, nil
}

func (a Auth) startSession(ctx context.Context, user models.User) (string, error) {
	id, err := sessionID()
	if err != nil {
		return "", err
	}
	generation, err := sessionID()
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	session := models.LoginSession{ID: id, UserID: user.ID, Version: user.SessionVersion, Generation: generation, RotatedAt: now, IdleUntil: now.Add(idleTimeout)}
	token, err := signSession(session, now)
	if err != nil {
		return "", err
	}
	if err := a.DB.WithContext(ctx).Create(&session).Error; err != nil {
		return "", err
	}
	return token, nil
}

func validGeneration(session models.LoginSession, generation string, now time.Time) bool {
	return session.Generation == generation ||
		(session.PreviousGeneration == generation && now.Before(session.RotatedAt.Add(rotationGrace)))
}

func (a Auth) Verify(ctx context.Context, raw string) (models.User, *Claims, *models.LoginSession, error) {
	var user models.User
	claims, err := parseSession(raw)
	if err != nil {
		return user, nil, nil, err
	}
	db := a.DB.WithContext(ctx)
	var session models.LoginSession
	if err := db.First(&session, "id = ?", claims.SessionID).Error; err != nil {
		return user, nil, nil, sessionLookupError(err)
	}
	now := time.Now().UTC()
	if !validGeneration(session, claims.ID, now) {
		return user, nil, nil, ErrInvalidSession
	}
	if err := db.Omit("ProfilePhoto").First(&user, session.UserID).Error; err != nil {
		return user, nil, nil, sessionLookupError(err)
	}
	if !user.Active || user.SessionVersion != session.Version {
		return user, nil, nil, ErrInvalidSession
	}
	if !now.Before(session.IdleUntil) {
		return user, nil, nil, ErrSessionInactive
	}
	return user, claims, &session, nil
}

func sessionLookupError(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrInvalidSession
	}
	return err
}

func (a Auth) RenewSession(ctx context.Context, id, generation string) (string, time.Time, error) {
	var token string
	var until time.Time
	err := a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var session models.LoginSession
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&session, "id = ?", id).Error; err != nil {
			return sessionLookupError(err)
		}
		now := time.Now().UTC()
		if !validGeneration(session, generation, now) {
			return ErrInvalidSession
		}
		if !now.Before(session.IdleUntil) {
			return ErrSessionInactive
		}
		until = session.IdleUntil
		// The overlap only lets concurrent requests finish. Only the current credential renews the session.
		if generation != session.Generation {
			return nil
		}
		if now.Sub(session.RotatedAt) >= rotationInterval {
			next, err := sessionID()
			if err != nil {
				return err
			}
			session.PreviousGeneration = session.Generation
			session.Generation = next
			session.RotatedAt = now
			token, err = signSession(session, now)
			if err != nil {
				return err
			}
		}
		until = now.Add(idleTimeout)
		session.IdleUntil = until
		return tx.Save(&session).Error
	})
	return token, until, err
}

func (a Auth) RevokeSession(ctx context.Context, raw string) (uint64, error) {
	claims, err := parseSession(raw)
	if err != nil {
		return 0, err
	}
	var userID uint64
	err = a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var session models.LoginSession
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&session, "id = ?", claims.SessionID).Error; err != nil {
			return sessionLookupError(err)
		}
		if !validGeneration(session, claims.ID, time.Now().UTC()) {
			return ErrInvalidSession
		}
		userID = session.UserID
		return tx.Delete(&session).Error
	})
	return userID, err
}

func (a Auth) RunSessionCleanup(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if err := a.DB.WithContext(ctx).Where("idle_until < ?", time.Now().UTC().Add(-24*time.Hour)).Delete(&models.LoginSession{}).Error; err != nil && ctx.Err() == nil {
			slog.Warn("Unable to clean expired login sessions")
		}
		if err := a.DB.WithContext(ctx).Where("expires_at < ?", time.Now().UTC()).Delete(&models.SecurityThrottle{}).Error; err != nil && ctx.Err() == nil {
			slog.Warn("Unable to clean expired security rate limits")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

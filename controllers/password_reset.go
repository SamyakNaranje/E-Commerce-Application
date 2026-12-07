package controllers

import (
	"errors"
	"log/slog"

	"github.com/SamyakNaranje/E-Commerce-Application/services"
	"github.com/gin-gonic/gin"
)

func (a Auth) RequestReset(c *gin.Context) {
	var in struct {
		Identifier string `json:"identifier" binding:"required,max=254"`
	}
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "Enter your email or mobile number."})
		return
	}
	err := a.Service.RequestPasswordReset(c.Request.Context(), in.Identifier)
	switch {
	case errors.Is(err, services.ErrInvalidLoginIdentifier):
		c.JSON(400, gin.H{"error": "Enter a valid email address or mobile number."})
		return
	case errors.Is(err, services.ErrResetUnavailable):
		c.JSON(503, gin.H{"error": err.Error()})
		return
	case err != nil:
		// Do not expose whether an account exists or print delivery credentials.
		slog.Error("Could not dispatch password reset")
	}
	c.JSON(202, gin.H{"message": "If this contact is registered, a password reset link will be sent."})
}

func (a Auth) ConfirmReset(c *gin.Context) {
	var in struct {
		Token    string `json:"token" binding:"required,len=64"`
		Password string `json:"password" binding:"required,max=72"`
	}
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "Enter a new password or request another reset link."})
		return
	}
	err := a.Service.ResetPassword(c.Request.Context(), in.Token, in.Password)
	if errors.Is(err, services.ErrResetInvalid) || errors.Is(err, services.ErrResetWeakPassword) {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		catalogError(c, err)
		return
	}
	cookie(c, "", -1)
	c.Status(204)
}

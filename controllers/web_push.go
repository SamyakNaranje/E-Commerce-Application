package controllers

import (
	"errors"

	"github.com/SamyakNaranje/E-Commerce-Application/services"
	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/gin-gonic/gin"
)

type WebPush struct{ Service services.WebPush }

func (h WebPush) PublicKey(c *gin.Context) {
	keys, err := h.Service.Keys(c.Request.Context())
	if err != nil {
		catalogError(c, err)
		return
	}
	c.JSON(200, gin.H{"public_key": keys.PublicKey})
}

func (h WebPush) Subscribe(c *gin.Context) {
	var in webpush.Subscription
	if c.ShouldBindJSON(&in) != nil || len(in.Keys.Auth) > 32 || len(in.Keys.P256dh) > 128 {
		c.JSON(400, gin.H{"error": services.ErrPushSubscription.Error()})
		return
	}
	err := h.Service.Subscribe(c.Request.Context(), shoppingUser(c), in)
	if errors.Is(err, services.ErrPushSubscription) {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		catalogError(c, err)
		return
	}
	c.Status(204)
}

func (h WebPush) Unsubscribe(c *gin.Context) {
	var in struct {
		Endpoint string `json:"endpoint" binding:"required,max=2048"`
	}
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "Invalid browser subscription."})
		return
	}
	if err := h.Service.Unsubscribe(c.Request.Context(), shoppingUser(c), in.Endpoint); err != nil {
		catalogError(c, err)
		return
	}
	c.Status(204)
}

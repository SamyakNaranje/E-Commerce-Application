package routes

import (
	"github.com/SamyakNaranje/E-Commerce-Application/controllers"
	"github.com/SamyakNaranje/E-Commerce-Application/middleware"
	"github.com/gin-gonic/gin"
)

func registerGuestOrders(r *gin.Engine, guest controllers.GuestOrders, payments controllers.Payments) {
	r.GET("/api/guest/checkout/options", guest.Options)
	r.POST("/api/guest/checkout/otp/request", middleware.RateLimit(5), guest.RequestCheckoutOTP)
	r.POST("/api/guest/checkout/otp/verify", middleware.RateLimit(15), guest.VerifyCheckoutOTP)
	r.POST("/api/guest/checkout", middleware.RateLimit(15), guest.Place)
	r.POST("/api/guest/track/request", middleware.RateLimit(5), guest.RequestOTP)
	r.POST("/api/guest/track/verify", middleware.RateLimit(10), guest.VerifyOTP)
	r.GET("/api/guest/orders/:id", guest.Tracking)
	r.GET("/api/guest/orders/:id/invoice", guest.AuthorizeInvoice, (controllers.Orders{DB: guest.DB}).Invoice)
	r.POST("/api/guest/orders/:id/cancel", guest.AuthorizePayment, (controllers.Orders{DB: guest.DB}).CancelGuestCheckout)
	r.GET("/api/guest/orders/:id/payment", guest.AuthorizePayment, payments.Details)
	r.POST("/api/guest/orders/:id/payment/reference", guest.AuthorizePayment, payments.Reference)
	r.POST("/api/guest/orders/:id/payment/razorpay/start", middleware.RateLimit(15), guest.AuthorizePayment, payments.RazorpayStart)
	r.POST("/api/guest/orders/:id/payment/razorpay/verify", middleware.RateLimit(15), guest.AuthorizePayment, payments.RazorpayVerify)
	r.POST("/api/guest/orders/:id/payment/razorpay/status", middleware.RateLimit(20), guest.AuthorizePayment, payments.RazorpayStatus)
}

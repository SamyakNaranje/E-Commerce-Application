package routes

import (
 "net/http"
 "strings"
 "github.com/SamyakNaranje/E-Commerce-Application/controllers"
 "github.com/SamyakNaranje/E-Commerce-Application/services"
 "github.com/SamyakNaranje/E-Commerce-Application/middleware"
 "time"
 "context"
 "github.com/gin-gonic/gin"
 "gorm.io/gorm"
)

func Register(r *gin.Engine, db *gorm.DB) {
 register(r, db, controllers.GuestOrders{DB:db})
}

func register(r *gin.Engine, db *gorm.DB, guest controllers.GuestOrders) {
 r.Use(middleware.Security(),middleware.Audit())
 publicReads:=middleware.RateLimit(240)
 apiWrites:=middleware.RateLimit(180)
 activityLimit:=middleware.RateLimit(120)
 r.Use(func(c *gin.Context){
  path:=c.Request.URL.Path
  if path=="/api/auth/activity" {activityLimit(c);return}
  if !strings.HasPrefix(path,"/api/") {c.Next();return}
  if c.Request.Method==http.MethodGet || c.Request.Method==http.MethodHead {publicReads(c);return}
  apiWrites(c)
 })
 limit:=middleware.AuthLimit()
 db=db.Session(&gorm.Session{})
 a:=services.Auth{DB:db}
 h:=controllers.Auth{Service:a}
 r.POST("/api/auth/register",limit,h.Register)
 r.POST("/api/auth/login",limit,h.Login)
 r.POST("/api/auth/logout",h.Logout)
 resetLimit:=middleware.RateLimit(5)
 r.POST("/api/auth/password/request",resetLimit,h.RequestReset)
 r.POST("/api/auth/password/reset",resetLimit,h.ConfirmReset)
 r.GET("/api/auth/me",middleware.Authenticate(a),h.Me)
 r.GET("/api/auth/profile",middleware.Authenticate(a),h.Profile)
 r.PUT("/api/auth/profile",middleware.Authenticate(a),h.UpdateProfile)
 r.POST("/api/auth/activity",middleware.Authenticate(a),h.Activity)
 r.PUT("/api/auth/password",limit,middleware.Authenticate(a),h.ChangePassword)
 r.GET("/api/admin/me",middleware.Authenticate(a),middleware.Admin,h.Me)
 catalog:=controllers.Catalog{DB:db}
 customer:=r.Group("/api",middleware.Authenticate(a),middleware.ShoppingAccount)
 shopping:=controllers.Shopping{DB:db}
 customer.GET("/cart",shopping.Cart)
 customer.PUT("/cart/:id",shopping.SetCart)
 customer.POST("/cart/:id/increment",shopping.AddCart)
 customer.DELETE("/cart/:id",shopping.RemoveCart)
 customer.GET("/wishlist",shopping.Wishlist)
 customer.PUT("/wishlist/:id",shopping.AddWishlist)
 customer.DELETE("/wishlist/:id",shopping.RemoveWishlist)
 r.GET("/api/products",catalog.List)
 r.GET("/api/products/:id",catalog.Detail)
 r.GET("/api/categories",catalog.Categories)
 r.GET("/api/category-previews",catalog.CategoryPreviews)
 r.GET("/media/products/:id",publicReads,catalog.ProductMedia)
 r.HEAD("/media/products/:id",publicReads,catalog.ProductMedia)
 admin:=r.Group("/api/admin",middleware.Authenticate(a),middleware.Admin)
 inventory:=controllers.Inventory{Service:services.Inventory{DB:db}}
 admin.POST("/administrators",h.CreateAdministrator)
 admin.GET("/inventory",inventory.List)
 admin.POST("/inventory/:id/adjust",inventory.Adjust)
 admin.GET("/inventory/:id/history",inventory.History)
 checkout:=controllers.Checkout{DB:db}
 payments:=controllers.Payments{DB:db}
 registerGuestOrders(r, guest, payments)
 customer.GET("/orders/:id/payment",payments.Details)
 customer.POST("/orders/:id/payment/reference",payments.Reference)
 customer.POST("/orders/:id/payment/razorpay/start",middleware.RateLimit(15),payments.RazorpayStart)
 customer.POST("/orders/:id/payment/razorpay/verify",middleware.RateLimit(15),payments.RazorpayVerify)
 customer.POST("/orders/:id/payment/razorpay/status",middleware.RateLimit(20),payments.RazorpayStatus)
 r.POST("/api/payment-events/upi",payments.UPIEvent)
 r.POST("/api/payment-events/razorpay",payments.RazorpayWebhook)
 admin.GET("/payments",payments.List)
 admin.POST("/orders/:id/payment/verify",payments.Verify)
 orders:=controllers.Orders{DB:db}
 customer.GET("/orders",orders.List)
 customer.GET("/orders/delivery-codes",orders.CustomerDeliveryCodes)
 customer.GET("/orders/:id",orders.Detail)
 customer.GET("/orders/:id/invoice",orders.Invoice)
 customer.POST("/orders/:id/cancel",orders.Cancel)
 admin.GET("/orders",orders.AdminList)
 admin.GET("/orders/:id",orders.AdminDetail)
 admin.PUT("/orders/:id/status",orders.AdminStatus)
 admin.GET("/delivery-executives",orders.DeliveryExecutives)
 admin.POST("/delivery-executives",orders.CreateDeliveryExecutive)
 admin.DELETE("/delivery-executives/:id",orders.DeleteDeliveryExecutive)
 admin.PUT("/orders/:id/delivery-executive",orders.AssignDeliveryExecutive)
 admin.PUT("/orders/:id/cash-payment",orders.AdminCashPayment)
 executive:=r.Group("/api/delivery-executive",middleware.Authenticate(a),middleware.DeliveryExecutive)
 executive.GET("/orders",orders.ExecutiveOrders)
 executive.PUT("/orders/:id/accept",orders.AcceptDelivery)
 executive.PUT("/orders/:id/status",orders.ExecutiveStatus)
 executive.PUT("/orders/:id/cash-payment",orders.ExecutiveCashPayment)
 executive.PUT("/orders/:id/handover-code",orders.RequestDeliveryCode)
 executive.POST("/orders/:id/handover/verify",orders.VerifyDeliveryCode)
 executive.POST("/orders/:id/handover",orders.ConfirmDeliveryHandover)
 delivery:=controllers.Delivery{DB:db}
 customer.GET("/orders/:id/shipment",delivery.Shipment)
 admin.PUT("/orders/:id/shipment",delivery.SaveShipment)
 customer.GET("/addresses",delivery.Addresses)
 customer.POST("/addresses",delivery.SaveAddress)
 customer.PUT("/addresses/:id",delivery.SaveAddress)
 customer.DELETE("/addresses/:id",delivery.DeleteAddress)
 r.GET("/api/delivery/:pin",delivery.Check)
 customer.GET("/pickup",delivery.Pickup)
 r.GET("/api/guest/pickup",delivery.Pickup)
 admin.GET("/delivery-areas",delivery.Areas)
 admin.POST("/delivery-areas",delivery.SaveArea)
 admin.PUT("/delivery-areas/:id",delivery.SaveArea)
 refunds:=controllers.RefundHistory{DB:db}
 customer.GET("/refunds",refunds.List)
 admin.GET("/refunds",refunds.List)
 reviews:=controllers.Reviews{DB:db}
 r.GET("/api/products/:id/reviews",reviews.List)
 customer.PUT("/products/:id/review",reviews.Save)
 customer.DELETE("/products/:id/review",reviews.Delete)
 admin.GET("/reviews",reviews.AdminList)
 admin.PUT("/reviews/:id/moderation",reviews.Moderate)
 dashboard:=controllers.Dashboard{DB:db}
 admin.GET("/dashboard",dashboard.Summary)
 admin.GET("/reports/sales",dashboard.Sales)
 admin.GET("/reports/margins",dashboard.Margins)
 admin.GET("/reports/sales.csv",dashboard.CSV)
 admin.GET("/reports/orders.csv",orders.CSV)
 admin.GET("/reports/best-sellers",dashboard.BestSellers)
 admin.GET("/customers",dashboard.Customers)
 admin.PUT("/customers/:id",dashboard.UpdateCustomer)
 r.GET("/api/brands",catalog.Brands)
 customer.GET("/products/:id/wholesale",catalog.WholesaleOffer)
 admin.GET("/customers/:id/photo",dashboard.CustomerPhoto)
 customer.GET("/checkout/options",checkout.Options)
 customer.POST("/checkout",checkout.Place)
 notifications:=controllers.Notifications{DB:db}
 customer.GET("/notifications",notifications.List)
 customer.POST("/notifications/read",notifications.Read)
 customer.POST("/notifications/:id/read",notifications.ReadOne)
 push:=controllers.WebPush{Service:services.WebPush{DB:db}}
 customer.GET("/notifications/push/key",push.PublicKey)
 customer.PUT("/notifications/push",push.Subscribe)
 customer.DELETE("/notifications/push",push.Unsubscribe)
 customer.POST("/checkout/coupon",checkout.CouponPreview)
 customer.GET("/checkout/coupons",checkout.AvailableCoupons)
 admin.POST("/coupons",checkout.CreateCoupon)
 admin.GET("/coupons",checkout.Coupons)
 admin.DELETE("/coupons/:id",checkout.DisableCoupon)
 admin.POST("/products/:id/images",catalog.AddImage)
 admin.DELETE("/products/:id/images/:image",catalog.DeleteImage)
 admin.POST("/products",catalog.Create)
 admin.PUT("/products/:id",catalog.Update)
 admin.DELETE("/products/:id",catalog.Disable)
 admin.POST("/products/:id/activate",catalog.Activate)
 admin.POST("/categories",catalog.CreateCategory)
 admin.PUT("/categories/:id",catalog.UpdateCategory)
 registerPages(r,a)
 registerTextAsset(r,"/assets/qrcode.js","assets/qrcode.js","text/javascript; charset=utf-8")
 registerTextAsset(r,"/assets/upi-payment.js","assets/upi-payment.js","text/javascript; charset=utf-8")
 registerTextAsset(r,"/assets/profile.js","assets/profile.js","text/javascript; charset=utf-8")
 r.GET("/order-push-sw.js",func(c *gin.Context){c.Header("Cache-Control","no-cache");c.File("assets/order-push-sw.js")})
 r.StaticFile("/manifest.webmanifest","assets/manifest.webmanifest")
 registerTextAsset(r,"/assets/order-push.js","assets/order-push.js","text/javascript; charset=utf-8")
 registerTextAsset(r,"/assets/session.js","assets/session.js","text/javascript; charset=utf-8")
 registerTextAsset(r,"/assets/admin.js","assets/admin.js","text/javascript; charset=utf-8")
 registerTextAsset(r,"/assets/account.css","assets/account.css","text/css; charset=utf-8")
 registerTextAsset(r,"/assets/invoice-view.js","assets/invoice-view.js","text/javascript; charset=utf-8")
 registerTextAsset(r,"/assets/invoice-view.css","assets/invoice-view.css","text/css; charset=utf-8")
 registerTextAsset(r,"/assets/motion.css","assets/motion.css","text/css; charset=utf-8")
 r.StaticFile("/assets/shop-hero.jpg","assets/shop-hero.jpg")
 registerTextAsset(r,"/assets/admin.css","assets/admin.css","text/css; charset=utf-8")
 registerTextAsset(r,"/assets/shop.js","assets/shop.js","text/javascript; charset=utf-8")
 registerTextAsset(r,"/assets/storefront.js","assets/storefront.js","text/javascript; charset=utf-8")
 catalogAssets:=r.Group("/assets/catalog",func(c *gin.Context){
  if c.Writer.Header().Get("Cache-Control")==""{c.Header("Cache-Control","public, max-age=31536000, immutable")}
  c.Next()
 })
 catalogAssets.Static("","assets/catalog")
 r.GET("/legacy",func(c *gin.Context){c.Redirect(http.StatusTemporaryRedirect,"/")})
 r.GET("/health",func(c *gin.Context){
  ctx,cancel:=context.WithTimeout(c.Request.Context(), 2*time.Second)
  defer cancel()
  sqlDB,err:=db.DB()
  if err!=nil || sqlDB.PingContext(ctx)!=nil { c.JSON(http.StatusServiceUnavailable,gin.H{"status":"unavailable"});return }
  c.JSON(http.StatusOK,gin.H{"status":"ok"})
 })
}

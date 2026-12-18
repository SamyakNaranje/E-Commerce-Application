package models

import "time"

type Base struct {
 ID uint64 `gorm:"primaryKey" json:"id"`
 CreatedAt time.Time `json:"created_at"`
 UpdatedAt time.Time `json:"updated_at"`
}

type User struct {
 Base
 Name string `gorm:"not null" json:"name"`
 Email *string `gorm:"size:254;uniqueIndex" json:"email"`
 Phone string `gorm:"size:10;not null;default:''" json:"phone"`
 LoginPhone *string `gorm:"size:10;uniqueIndex" json:"-"`
 LoginUsername *string `gorm:"size:32;uniqueIndex" json:"username,omitempty"`
 ProfileAvatar string `gorm:"size:10;not null;default:''" json:"profile_avatar"`
 ProfilePhoto string `gorm:"type:longtext" json:"-"`
 PasswordHash string `gorm:"not null" json:"-"`
 SessionVersion int `gorm:"not null;default:0" json:"-"`
 CustomerType string `gorm:"size:12;not null;default:retail" json:"customer_type"`
 WholesaleApproved bool `gorm:"not null;default:false" json:"wholesale_approved"`
 Role string `gorm:"not null;default:customer;check:chk_users_role_v2,role IN ('admin','customer','delivery_executive')" json:"role"`
 Active bool `gorm:"not null;default:true" json:"active"`
 Guest bool `gorm:"not null;default:false" json:"-"`
}
type Category struct {
 Base
 Name string `gorm:"size:120;uniqueIndex;not null" json:"name"`
}
type Product struct {
 Base
 CategoryID uint64 `gorm:"not null;index;index:idx_products_active_category,priority:2" json:"category_id"`
 Category Category `json:"category,omitempty"`
 Name string `gorm:"not null" json:"name"`
 Description string `json:"description"`
 SKU string `gorm:"size:80;uniqueIndex;not null" json:"sku"`
 Brand string `gorm:"size:100;not null;default:'';index:idx_products_active_brand,priority:2" json:"brand"`
 Barcode string `gorm:"size:80;not null;default:''" json:"barcode"`
 ExpiryDate string `gorm:"size:10;not null;default:''" json:"expiry_date"`
 MRPPaise int64 `gorm:"not null;default:0" json:"mrp_paise"`
 PurchasePricePaise int64 `gorm:"not null;default:0" json:"-"`
 WholesalePricePaise int64 `gorm:"not null;default:0" json:"-"`
 WholesaleMinQuantity int64 `gorm:"not null;default:0" json:"-"`
 PricePaise int64 `gorm:"not null;check:price_paise >= 0;index:idx_products_active_price,priority:2" json:"price_paise"`
 Active bool `gorm:"not null;default:true;index:idx_products_active_category,priority:1;index:idx_products_active_brand,priority:1;index:idx_products_active_price,priority:1" json:"active"`
}
type ProductImage struct {
 Base
 ProductID uint64 `gorm:"not null;index"`
 Product Product `json:"-"`
 URL string `gorm:"not null"`
}
type Inventory struct {
 ProductID uint64 `gorm:"primaryKey;autoIncrement:false" json:"product_id"`
 Product Product `json:"-"`
 Quantity int64 `gorm:"not null;check:quantity >= 0" json:"quantity"`
 UpdatedAt time.Time
}
type StockMovement struct {
 Base
 ProductID uint64 `gorm:"not null;index"`
 Product Product
 Delta int64
 Reason string
}
type Address struct {
 Base
 UserID uint64 `gorm:"not null;index"`
 User User `json:"-"`
 Recipient string
 Phone string
 Line string
 City string
 PostalCode string
}
type CartItem struct {
 Base
 UserID uint64 `gorm:"not null;uniqueIndex:cart_product"`
 User User `json:"-"`
 ProductID uint64 `gorm:"not null;uniqueIndex:cart_product"`
 Product Product
 Quantity int64 `gorm:"not null;check:quantity > 0"`
}
type WishlistItem struct {
 Base
 UserID uint64 `gorm:"not null;uniqueIndex:wishlist_product"`
 User User `json:"-"`
 ProductID uint64 `gorm:"not null;uniqueIndex:wishlist_product"`
 Product Product
}
type Coupon struct {
 Base
 Code string `gorm:"size:80;uniqueIndex;not null"`
 DiscountPercent int64
 DiscountPaise int64 `gorm:"not null;default:0;check:chk_coupon_discount_type,(discount_paise > 0 AND discount_percent = 0) OR (discount_paise = 0 AND discount_percent BETWEEN 1 AND 100)"`
 MinimumSubtotalPaise int64 `gorm:"not null;default:0"`
 ExpiresAt time.Time
 Active bool
}
const OrderAwaitingPayment = "awaiting_payment"
const OrderPaymentExpired = "payment_expired"

type Order struct {
 Base
 UserID uint64 `gorm:"not null;index;uniqueIndex:checkout_user_key"`
 CheckoutMethod string `gorm:"-" json:"payment_method,omitempty"`
 CheckoutKey string `gorm:"size:100;not null;uniqueIndex:checkout_user_key" json:"-"`
 SubtotalPaise int64
 DiscountPaise int64
 DeliveryChargePaise int64
 CouponCode string
 User User `json:"-"`
 Status string `gorm:"not null;default:pending"`
 PlacedAt *time.Time `json:"placed_at,omitempty"`
 TotalPaise int64 `gorm:"check:total_paise >= 0"`
 Fulfillment string `gorm:"size:12;not null;default:delivery"`
 DeliveryDistanceMeters int
 DeliveryLatitude *float64 `json:"delivery_latitude,omitempty"`
 DeliveryLongitude *float64 `json:"delivery_longitude,omitempty"`
 DeliveryMapAddress string `gorm:"size:700;not null;default:''" json:"delivery_map_address,omitempty"`
 AssignmentPending bool `gorm:"not null;default:false" json:"assignment_pending"`
 DeliveryExecutiveID *uint64 `gorm:"index" json:"delivery_executive_id,omitempty"`
 DeliveryAddress string `gorm:"not null"`
 DeliveryPhone string `gorm:"size:10;not null;default:''" json:"-"`
 ContactName string `gorm:"size:120;not null;default:''" json:"-"`
 Items []OrderItem
}
type OrderItem struct {
 Base
 OrderID uint64 `gorm:"not null;index"`
 ProductID uint64 `gorm:"not null"`
 Product Product
 ProductName string
 Quantity int64 `gorm:"check:quantity > 0"`
 UnitCostPaise int64 `gorm:"not null;default:0" json:"-"`
 UnitPricePaise int64 `gorm:"check:unit_price_paise >= 0"`
 MRPPaise *int64 `json:"mrp_paise,omitempty"`
}

func (o Order) IsPaymentReservation() bool {
 return o.Status==OrderAwaitingPayment || o.Status==OrderPaymentExpired
}

func (o Order) PlacementTime() time.Time {
 if o.PlacedAt!=nil {return *o.PlacedAt}
 return o.CreatedAt
}
type Payment struct {
 Base
 OrderID uint64 `gorm:"not null;uniqueIndex"`
 Order Order `json:"-"`
 Method string
 Status string `gorm:"default:pending"`
 AmountPaise int64 `gorm:"check:amount_paise >= 0"`
 Reference string
 Gateway string `gorm:"size:16;not null;default:''" json:"gateway,omitempty"`
 RazorpayOrderID *string `gorm:"size:80;uniqueIndex" json:"razorpay_order_id,omitempty"`
 RefundStatus string `gorm:"size:16;default:null" json:"refund_status,omitempty"`
 RazorpayRefundID string `gorm:"size:80;default:null;uniqueIndex" json:"razorpay_refund_id,omitempty"`
 RefundNextAt *time.Time `gorm:"default:null;index" json:"-"`
 RazorpayPaymentID *string `gorm:"size:80;uniqueIndex" json:"razorpay_payment_id,omitempty"`
 UPITransaction *UPITransaction `gorm:"foreignKey:PaymentID" json:"upi_transaction,omitempty"`
}
type ReturnRequest struct {
 Base
 OrderItemID uint64 `gorm:"not null;uniqueIndex"`
 AdminNote string
 OrderItem OrderItem
 Reason string
 Status string `gorm:"default:pending"`
}
type Refund struct {
 Base
 ReturnRequestID uint64 `gorm:"not null;uniqueIndex"`
 Reference string
 ReturnRequest ReturnRequest
 AmountPaise int64 `gorm:"check:amount_paise >= 0"`
 Status string
}
type Review struct {
 Base
 Hidden bool `gorm:"not null;default:false" json:"-"`
 UserID uint64 `gorm:"not null;uniqueIndex:review_product"`
 User User `json:"-"`
 ProductID uint64 `gorm:"not null;uniqueIndex:review_product"`
 Product Product
 Rating int `gorm:"check:rating BETWEEN 1 AND 5"`
 Comment string
}
type DeliveryArea struct {
 Base
 PostalCode string `gorm:"size:6;uniqueIndex;not null"`
 ChargePaise int64 `gorm:"check:charge_paise >= 0"`
 MinOrderPaise int64 `gorm:"not null;default:0"`
 FreeDeliveryAbovePaise int64 `gorm:"not null;default:0"`
 Active bool
}
type AuditLog struct {
 Base
 UserID uint64 `gorm:"index"`
 Action string
 Resource string
}

type OrderEvent struct {
 Base
 OrderID uint64 `gorm:"not null;index"`
 Order Order `json:"-"`
 FromStatus string
 ToStatus string
 ActorID uint64
}

type Shipment struct {
 Base
 OrderID uint64 `gorm:"not null;uniqueIndex" json:"order_id"`
 Order Order `json:"-"`
 Courier string `json:"courier"`
 TrackingNumber string `json:"tracking_number"`
 ExpectedDelivery *time.Time `json:"expected_delivery"`
}

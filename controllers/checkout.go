package controllers

import (
 "errors"
 "fmt"
 "log/slog"
 "strings"
 "time"
 "github.com/gin-gonic/gin"
 "gorm.io/gorm"
 "gorm.io/gorm/clause"
 "github.com/SamyakNaranje/E-Commerce-Application/models"
 "github.com/SamyakNaranje/E-Commerce-Application/services"
)
type Checkout struct{DB *gorm.DB}
var errCheckoutPhone=errors.New("delivery address phone must contain ten digits")
var errDeliveryArea=errors.New("delivery address outside service area")
type minimumDeliveryOrder int64
func (amount minimumDeliveryOrder) Error() string {return fmt.Sprintf("Home delivery requires an order of at least ₹%.2f. Free shop pickup is available.",float64(amount)/100)}
var errCheckout=errors.New("cart, address, coupon or stock invalid")
var errCheckoutCoupon=errors.New("This coupon is no longer available. Clear it or try another code.")
func couponDiscount(coupon models.Coupon, subtotal int64) (int64,error) {
 if subtotal < coupon.MinimumSubtotalPaise {
  return 0,fmt.Errorf("This coupon requires a shopping subtotal of at least ₹%.2f.",float64(coupon.MinimumSubtotalPaise)/100)
 }
 if coupon.DiscountPaise>0{return min(subtotal,coupon.DiscountPaise),nil}
 if coupon.DiscountPercent<1 || coupon.DiscountPercent>100{return 0,errCheckoutCoupon}
 return subtotal*coupon.DiscountPercent/100,nil
}

func (h Checkout) CouponPreview(c *gin.Context) {
 var in struct{Code string `json:"code" binding:"required,max=80"`}
 if c.ShouldBindJSON(&in)!=nil || strings.TrimSpace(in.Code)=="" {
  c.JSON(400,gin.H{"error":"Enter a coupon code."});return
 }
 db:=h.DB.WithContext(c.Request.Context())
 var coupon models.Coupon
 err:=db.Where("code = ? AND active = ? AND expires_at > ?",strings.ToUpper(strings.TrimSpace(in.Code)),true,time.Now()).First(&coupon).Error
 if errors.Is(err,gorm.ErrRecordNotFound){c.JSON(404,gin.H{"error":"This coupon is invalid or expired."});return}
 if err!=nil{catalogError(c,err);return}
 _,subtotal,err:=cartTotals(db,c.MustGet("user").(models.User))
 if err!=nil{catalogError(c,err);return}
 discount,err:=couponDiscount(coupon,subtotal)
 if err!=nil{c.JSON(409,gin.H{"error":err.Error()});return}
 c.JSON(200,gin.H{"code":coupon.Code,"percent":coupon.DiscountPercent,"discount_paise":discount,"fixed_discount_paise":coupon.DiscountPaise,"minimum_subtotal_paise":coupon.MinimumSubtotalPaise})
}

func (h Checkout) AvailableCoupons(c *gin.Context) {
 db:=h.DB.WithContext(c.Request.Context())
 _,subtotal,err:=cartTotals(db,c.MustGet("user").(models.User))
 if err!=nil{catalogError(c,err);return}
 rows:=[]models.Coupon{}
 if subtotal>0{
  err=db.Where("active = ? AND expires_at > ? AND minimum_subtotal_paise <= ?",true,time.Now(),subtotal).Order("id DESC").Find(&rows).Error
  if err!=nil{catalogError(c,err);return}
 }
 c.JSON(200,rows)
}

func (h Checkout) Options(c *gin.Context) { c.JSON(200,gin.H{"upi_available":upiAddress()!="" || services.RazorpayConfigured(),"razorpay_available":services.RazorpayConfigured()}) }

type checkoutInput struct{
 AddressID uint64 `json:"address_id"`
 Fulfillment string `json:"fulfillment" binding:"omitempty,oneof=delivery pickup"`
 Recipient string `json:"recipient" binding:"max=120"`
 Phone string `json:"phone"`
 deliveryPoint
 Coupon string `json:"coupon" binding:"max=80"`
 Method string `json:"method" binding:"required,oneof=upi cod card wallet netbanking"`
 Key string `json:"idempotency_key" binding:"required,min=16,max=100"`
 }
func (h Checkout) Place(c *gin.Context){
 var in checkoutInput
 if c.ShouldBindJSON(&in)!=nil{c.JSON(400,gin.H{"error":"invalid checkout"});return}
 if in.Fulfillment=="" {in.Fulfillment="delivery"}
 in.Recipient=strings.TrimSpace(in.Recipient)
 if in.Fulfillment=="pickup" && in.Recipient=="" {in.Recipient=c.MustGet("user").(models.User).Name}
 if (in.Fulfillment=="delivery" && in.AddressID==0) || (in.Fulfillment=="pickup" && (in.Recipient=="" || !phonePattern.MatchString(in.Phone))) {
  c.JSON(400,gin.H{"error":"Enter a delivery address or a name and mobile number for pickup."})
  return
 }
 uid:=shoppingUser(c)
 var order models.Order
 placed:=false
 err:=h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB)error{
 var u models.User
 if e:=tx.Clauses(clause.Locking{Strength:"UPDATE"}).First(&u,uid).Error;e!=nil{return e}
 e:=tx.Where("user_id = ? AND checkout_key = ?",uid,in.Key).First(&order).Error
 if e==nil{return loadCheckoutMethod(tx,&order)};if !errors.Is(e,gorm.ErrRecordNotFound){return e}
 err := placeOrder(tx, in, u, &order, false)
 placed = err == nil
 return err
 })
 if checkoutFailed(c, err, in.Method) {return}
 if placed {
  event:="Order placed"
  if order.IsPaymentReservation(){event="Checkout reserved"}
  slog.Info(event,"user_id",uid,"order_id",order.ID,"total_paise",order.TotalPaise,"payment_method",in.Method)
 }
 invoice,err:=invoiceForOrder(h.DB.WithContext(c.Request.Context()),order)
 if err!=nil {c.JSON(200,order);return}
 c.JSON(200,struct{models.Order; Invoice invoiceDocument `json:"invoice"`}{order,invoice})
}

func loadCheckoutMethod(tx *gorm.DB, order *models.Order) error {
 var payment models.Payment
 if err:=tx.Select("method").Where("order_id = ?",order.ID).Take(&payment).Error;err!=nil{return err}
 order.CheckoutMethod=payment.Method
 return nil
}

func placeOrder(tx *gorm.DB, in checkoutInput, u models.User, order *models.Order, guest bool) error {
 uid:=u.ID
 address:=fmt.Sprintf("Pickup at %s · %s, %s",pickupAddress(),in.Recipient,in.Phone)
 deliveryPhone:=in.Phone
 contactName:=in.Recipient
 mapAddress:=""
 quote:=deliveryQuote{}
 var area models.DeliveryArea
 if in.Fulfillment=="delivery" {
  var addr models.Address
  if e:=tx.Where("id = ? AND user_id = ?",in.AddressID,uid).First(&addr).Error;e!=nil{return e}
  if !deliveryPINAllowed(addr.PostalCode) || !deliveryCityAllowed(addr.City){return errDeliveryArea}
  if !phonePattern.MatchString(addr.Phone){addr.Phone=in.Phone}
  if !phonePattern.MatchString(addr.Phone){return errCheckoutPhone}
  if e:=tx.Where("postal_code = ? AND active = ?",addr.PostalCode,true).First(&area).Error;e!=nil{return e}
  var e error
  quote,e=distanceQuote(in.deliveryPoint,area.ChargePaise)
  if e!=nil { return e }
  recipient:=in.Recipient
  if recipient=="" {recipient=addr.Recipient}
  address=fmt.Sprintf("%s, %s, %s, %s, %s",recipient,addr.Phone,addr.Line,addr.City,addr.PostalCode)
  deliveryPhone=addr.Phone
  contactName=recipient
  mapAddress=fmt.Sprintf("%s, %s, %s",addr.Line,addr.City,addr.PostalCode)
 }
 if !phonePattern.MatchString(deliveryPhone){return errCheckoutPhone}
 var cart []models.CartItem
 if e:=tx.Where("user_id = ?",uid).Order("product_id ASC").Find(&cart).Error;e!=nil{return e}
 if len(cart)==0 || len(cart)>1000{return errCheckout}
 var subtotal int64
 items:=[]models.OrderItem{}
 for _,row:=range cart{
 var p models.Product
 if e:=tx.Clauses(clause.Locking{Strength:"UPDATE"}).Where("id = ? AND active = ?",row.ProductID,true).First(&p).Error;e!=nil{return e}
 if p.Expired(time.Now()) {return errCheckout}
 if row.Quantity<1 || row.Quantity>1000 || p.PricePaise<0 || p.PricePaise>1000000000{return errCheckout}
 if _,e:=services.AdjustTx(tx,p.ID,-row.Quantity,"checkout");e!=nil{return e}
 unitPrice:=p.SellingPrice(u,row.Quantity)
 subtotal+=row.Quantity*unitPrice
 item:=models.OrderItem{ProductID:p.ID,ProductName:p.Name,Quantity:row.Quantity,UnitPricePaise:unitPrice,UnitCostPaise:p.PurchasePricePaise}
 if p.MRPPaise>0 && p.MRPPaise<=1000000000 {item.MRPPaise=&p.MRPPaise}
 items=append(items,item)
 }
 if area.MinOrderPaise>0 && subtotal<area.MinOrderPaise {
  return minimumDeliveryOrder(area.MinOrderPaise)
 }
 quote.Charge=0
 if in.Fulfillment=="delivery" && subtotal<freeDeliveryThreshold {quote.Charge=homeDeliveryFee}
 var discount int64
 code:=strings.ToUpper(strings.TrimSpace(in.Coupon))
 if code!=""{
 var coupon models.Coupon
 err:=tx.Clauses(clause.Locking{Strength:"SHARE"}).Where("code = ? AND active = ? AND expires_at > ?",code,true,time.Now()).First(&coupon).Error
 if errors.Is(err,gorm.ErrRecordNotFound){return errCheckoutCoupon}
 if err!=nil{return err}
 discount,err=couponDiscount(coupon,subtotal)
 if err!=nil{return fmt.Errorf("%w: %s",errCheckoutCoupon,err.Error())}
 }
 total:=subtotal-discount+quote.Charge
 if total>0 && in.Method!="cod" && !services.RazorpayConfigured() && (in.Method!="upi" || upiAddress()=="") {return errUPIUnavailable}
 if total==0 {in.Method="cod"}
 gateway:=""
 if in.Method!="cod" && services.RazorpayConfigured(){gateway=services.RazorpayGateway}
 orderStatus:="pending"
 if in.Method!="cod" {orderStatus=models.OrderAwaitingPayment}
 *order=models.Order{UserID:uid,CheckoutKey:in.Key,CheckoutMethod:in.Method,Status:orderStatus,TotalPaise:total,SubtotalPaise:subtotal,DiscountPaise:discount,DeliveryChargePaise:quote.Charge,CouponCode:code,Fulfillment:in.Fulfillment,DeliveryDistanceMeters:quote.DistanceMeters,DeliveryAddress:address,DeliveryPhone:deliveryPhone,ContactName:contactName}
 if guest && in.Fulfillment=="delivery" {
  order.DeliveryLatitude=in.Latitude
  order.DeliveryLongitude=in.Longitude
 }
 order.DeliveryMapAddress=mapAddress
 if e:=tx.Create(order).Error;e!=nil{return e}
 for i:=range items{items[i].OrderID=order.ID}
 if e:=tx.Create(&items).Error;e!=nil{return e}
 if e:=tx.Create(&models.Payment{OrderID:order.ID,Method:in.Method,Status:"pending",AmountPaise:order.TotalPaise,Gateway:gateway}).Error;e!=nil{return e}
 if guest || in.Method=="cod" {
  if e:=tx.Where("user_id = ?",uid).Delete(&models.CartItem{}).Error;e!=nil{return e}
 }
 message:=models.OrderPlacedMessage(order.ID)
 if order.IsPaymentReservation() {message=fmt.Sprintf("Checkout #%d is awaiting payment. Your order will be placed once payment is verified.",order.ID)}
 if e:=notifyCustomer(tx,*order,message);e!=nil{return e}
 if !order.IsPaymentReservation() && phonePattern.MatchString(order.DeliveryPhone) {
  sms:=models.NewOrderEventSMS(order.ID,models.OrderSMSPlaced,order.DeliveryPhone,order.ContactName)
  if e:=tx.Create(&sms).Error;e!=nil{return e}
 }
 order.Items=items
 return nil
}

func checkoutFailed(c *gin.Context, err error, method string) bool {
 if errors.Is(err,errUPIUnavailable){c.JSON(409,gin.H{"code":"upi_unavailable","error":err.Error()});return true}
 if errors.Is(err,errCheckoutCoupon){c.JSON(409,gin.H{"code":"coupon_unavailable","error":err.Error()});return true}
 var minimum minimumDeliveryOrder
 if errors.As(err,&minimum){c.JSON(409,gin.H{"error":minimum.Error()});return true}
 if errors.Is(err,errDeliveryLocation) || errors.Is(err,errDeliveryDistance) {c.JSON(409,gin.H{"error":err.Error()});return true}
 if errors.Is(err,errCheckoutPhone){c.JSON(400,gin.H{"code":"mobile_required","error":"Enter your 10-digit mobile number."});return true}
 if errors.Is(err,errDeliveryArea){c.JSON(409,gin.H{"error":deliveryAreaMessage()});return true}
 if errors.Is(err,errCheckout)||errors.Is(err,services.ErrInvalidStock)||errors.Is(err,gorm.ErrRecordNotFound){c.JSON(409,gin.H{"error":"checkout unavailable: verify cart, stock, address and coupon"});return true}
 if err!=nil{
  if method!="cod" {paymentError(c,err)} else {catalogError(c,err)}
  return true
 }
 return false
}
func (h Checkout) CreateCoupon(c *gin.Context){
 var in struct{Code string `json:"code" binding:"required,max=80"`;Percent int64 `json:"discount_percent" binding:"gte=0,lte=100"`;Fixed int64 `json:"discount_paise" binding:"gte=0,lte=1000000000"`;Minimum int64 `json:"minimum_subtotal_paise" binding:"gte=0,lte=1000000000"`;Expires time.Time `json:"expires_at" binding:"required"`}
 if c.ShouldBindJSON(&in)!=nil || (in.Percent==0)==(in.Fixed==0) || !in.Expires.After(time.Now()) || strings.TrimSpace(in.Code)==""{c.JSON(400,gin.H{"error":"invalid coupon"});return}
 coupon:=models.Coupon{Code:strings.ToUpper(strings.TrimSpace(in.Code)),DiscountPercent:in.Percent,DiscountPaise:in.Fixed,MinimumSubtotalPaise:in.Minimum,ExpiresAt:in.Expires,Active:true}
 if err:=h.DB.Create(&coupon).Error;err!=nil{catalogError(c,err);return};c.JSON(201,coupon)
}
func (h Checkout) Coupons(c *gin.Context){
 rows:=[]models.Coupon{}
 if err:=h.DB.Order("id DESC").Limit(200).Scopes(adminListPage(c)).Find(&rows).Error;err!=nil{catalogError(c,err);return};c.JSON(200,rows)
}
func (h Checkout) DisableCoupon(c *gin.Context){
 r:=h.DB.Model(&models.Coupon{}).Where("id = ?",c.Param("id")).Update("active",false)
 if r.Error!=nil{catalogError(c,r.Error);return};if r.RowsAffected==0{catalogError(c,gorm.ErrRecordNotFound);return};c.Status(204)
}

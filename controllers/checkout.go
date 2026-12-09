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
var errDeliveryArea=errors.New("delivery address outside service area")
type minimumDeliveryOrder int64
func (amount minimumDeliveryOrder) Error() string {return fmt.Sprintf("Home delivery requires an order of at least ₹%.2f. Free shop pickup is available.",float64(amount)/100)}
var errCheckout=errors.New("cart, address, coupon or stock invalid")
var errCheckoutCoupon=errors.New("This coupon is no longer available. Clear it or try another code.")
func (h Checkout) CouponPreview(c *gin.Context) {
 var in struct{Code string `json:"code" binding:"required,max=80"`}
 if c.ShouldBindJSON(&in)!=nil || strings.TrimSpace(in.Code)=="" {
  c.JSON(400,gin.H{"error":"Enter a coupon code."});return
 }
 code:=strings.ToUpper(strings.TrimSpace(in.Code))
 percent,err:=checkoutCouponPercent(h.DB.WithContext(c.Request.Context()),code)
 if errors.Is(err,gorm.ErrRecordNotFound)||errors.Is(err,errCheckout) {
  c.JSON(404,gin.H{"error":"This coupon is invalid or expired."});return
 }
 if err!=nil{catalogError(c,err);return}
 c.JSON(200,gin.H{"code":code,"percent":percent})
}

func checkoutCouponPercent(db *gorm.DB, code string) (int64,error) {
 var coupon models.Coupon
 if err:=db.Where("code = ? AND active = ? AND expires_at > ?",code,true,time.Now()).First(&coupon).Error;err!=nil{return 0,err}
 if coupon.DiscountPercent<1 || coupon.DiscountPercent>100{return 0,errCheckout}
 return coupon.DiscountPercent,nil
}

func (h Checkout) Options(c *gin.Context) { c.JSON(200,gin.H{"upi_available":upiAddress()!=""}) }

func (h Checkout) Place(c *gin.Context){
 var in struct{
 AddressID uint64 `json:"address_id"`
 Fulfillment string `json:"fulfillment" binding:"omitempty,oneof=delivery pickup"`
 Recipient string `json:"recipient" binding:"max=120"`
 Phone string `json:"phone"`
 deliveryPoint
 Coupon string `json:"coupon" binding:"max=80"`
 Method string `json:"method" binding:"required,oneof=upi cod"`
 Key string `json:"idempotency_key" binding:"required,min=16,max=100"`
 }
 if c.ShouldBindJSON(&in)!=nil{c.JSON(400,gin.H{"error":"invalid checkout"});return}
 if in.Fulfillment=="" {in.Fulfillment="delivery"}
 in.Recipient=strings.TrimSpace(in.Recipient)
 if in.Fulfillment=="pickup" && in.Recipient=="" {in.Recipient=c.MustGet("user").(models.User).Name}
 in.Phone=strings.TrimSpace(in.Phone)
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
 if e==nil{return nil};if !errors.Is(e,gorm.ErrRecordNotFound){return e}
 address:=fmt.Sprintf("Pickup at %s · %s, %s",pickupAddress(),in.Recipient,in.Phone)
 quote:=deliveryQuote{}
 var area models.DeliveryArea
 if in.Fulfillment=="delivery" {
  var addr models.Address
  if e:=tx.Where("id = ? AND user_id = ?",in.AddressID,uid).First(&addr).Error;e!=nil{return e}
  if !deliveryPINAllowed(addr.PostalCode) || !deliveryCityAllowed(addr.City){return errDeliveryArea}
  if e:=tx.Where("postal_code = ? AND active = ?",addr.PostalCode,true).First(&area).Error;e!=nil{return e}
  var e error
  quote,e=distanceQuote(in.deliveryPoint,area.ChargePaise)
  if e!=nil { return e }
  recipient:=in.Recipient
  if recipient=="" {recipient=addr.Recipient}
  address=fmt.Sprintf("%s, %s, %s, %s, %s",recipient,addr.Phone,addr.Line,addr.City,addr.PostalCode)
 }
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
 items=append(items,models.OrderItem{ProductID:p.ID,ProductName:p.Name,Quantity:row.Quantity,UnitPricePaise:unitPrice,UnitCostPaise:p.PurchasePricePaise})
 }
 if area.MinOrderPaise>0 && subtotal<area.MinOrderPaise {
  return minimumDeliveryOrder(area.MinOrderPaise)
 }
 quote.Charge=0
 if in.Fulfillment=="delivery" && subtotal<freeDeliveryThreshold {quote.Charge=homeDeliveryFee}
 var discount int64
 code:=strings.ToUpper(strings.TrimSpace(in.Coupon))
 if code!=""{
 percent,err:=checkoutCouponPercent(tx,code)
 if errors.Is(err,gorm.ErrRecordNotFound)||errors.Is(err,errCheckout){return errCheckoutCoupon}
 if err!=nil{return err}
 discount=subtotal*percent/100
 }
 total:=subtotal-discount+quote.Charge
 if in.Method=="upi" && total>0 && upiAddress()=="" {return errUPIUnavailable}
 if total==0 {in.Method="cod"}
 order=models.Order{UserID:uid,CheckoutKey:in.Key,Status:"pending",TotalPaise:total,SubtotalPaise:subtotal,DiscountPaise:discount,DeliveryChargePaise:quote.Charge,CouponCode:code,Fulfillment:in.Fulfillment,DeliveryDistanceMeters:quote.DistanceMeters,DeliveryAddress:address}
 if e:=tx.Create(&order).Error;e!=nil{return e}
 for i:=range items{items[i].OrderID=order.ID}
 if e:=tx.Create(&items).Error;e!=nil{return e}
 if e:=tx.Create(&models.Payment{OrderID:order.ID,Method:in.Method,Status:"pending",AmountPaise:order.TotalPaise}).Error;e!=nil{return e}
 if e:=tx.Where("user_id = ?",uid).Delete(&models.CartItem{}).Error;e!=nil{return e}
 if e:=notifyCustomer(tx,order,fmt.Sprintf("Order #%d was placed.",order.ID));e!=nil{return e}
 order.Items=items
 placed=true
 return nil
 })
 if errors.Is(err,errUPIUnavailable){c.JSON(409,gin.H{"code":"upi_unavailable","error":err.Error()});return}
 if errors.Is(err,errCheckoutCoupon){c.JSON(409,gin.H{"code":"coupon_unavailable","error":err.Error()});return}
 var minimum minimumDeliveryOrder
 if errors.As(err,&minimum){c.JSON(409,gin.H{"error":minimum.Error()});return}
 if errors.Is(err,errDeliveryLocation) || errors.Is(err,errDeliveryDistance) {c.JSON(409,gin.H{"error":err.Error()});return}
 if errors.Is(err,errDeliveryArea){c.JSON(409,gin.H{"error":deliveryAreaMessage()});return}
 if errors.Is(err,errCheckout)||errors.Is(err,services.ErrInvalidStock)||errors.Is(err,gorm.ErrRecordNotFound){c.JSON(409,gin.H{"error":"checkout unavailable: verify cart, stock, address and coupon"});return}
 if err!=nil{
  if in.Method=="upi" {paymentError(c,err)} else {catalogError(c,err)}
  return
 }
 if placed {slog.Info("Order placed","user_id",uid,"order_id",order.ID,"total_paise",order.TotalPaise,"payment_method",in.Method)}
 c.JSON(200,order)
}
func (h Checkout) CreateCoupon(c *gin.Context){
 var in struct{Code string `json:"code" binding:"required,max=80"`;Percent int64 `json:"discount_percent" binding:"required,gte=1,lte=100"`;Expires time.Time `json:"expires_at" binding:"required"`}
 if c.ShouldBindJSON(&in)!=nil || !in.Expires.After(time.Now()) || strings.TrimSpace(in.Code)==""{c.JSON(400,gin.H{"error":"invalid coupon"});return}
 coupon:=models.Coupon{Code:strings.ToUpper(strings.TrimSpace(in.Code)),DiscountPercent:in.Percent,ExpiresAt:in.Expires,Active:true}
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

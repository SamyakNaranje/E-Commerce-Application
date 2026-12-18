package controllers

import (
 "errors"
 "fmt"
 "strconv"
 "github.com/gin-gonic/gin"
 "gorm.io/gorm"
 "gorm.io/gorm/clause"
 "github.com/SamyakNaranje/E-Commerce-Application/models"
 "github.com/SamyakNaranje/E-Commerce-Application/services"
)
type Orders struct{DB *gorm.DB}
var errOrderState=errors.New("invalid order transition")
const confirmQueue = "orders.status = 'pending'"
const packingQueue = "orders.status = 'confirmed' AND orders.fulfillment = 'delivery'"
const placedOrdersFilter = "orders.status NOT IN ?"
var reservationStatuses = []string{models.OrderAwaitingPayment,models.OrderPaymentExpired}

func (h Orders) list(c *gin.Context,admin bool){
 page,e:=strconv.Atoi(c.DefaultQuery("page","1"))
 if e!=nil || page<1 || page>100000{c.JSON(400,gin.H{"error":"invalid page"});return}
 db:=h.DB.WithContext(c.Request.Context())
 q:=db.Model(&models.Order{}).Where(placedOrdersFilter,reservationStatuses)
 if !admin {
  q=q.Where("user_id = ?",shoppingUser(c))
 } else if customer:=c.Query("user_id");customer!="" {
  id,err:=strconv.ParseUint(customer,10,64)
  if err!=nil || id==0 {c.JSON(400,gin.H{"error":"invalid customer ID"});return}
  q=q.Where("user_id = ?",id)
 }
 if s:=c.Query("status");s!=""{q=q.Where("status = ?",s)}
 if admin {
  switch c.Query("queue"){
  case "confirm": q=q.Where(confirmQueue)
  case "pack_delivery": q=q.Where(packingQueue)
  }
 }
 if admin && c.Query("today")=="true" {
  today:=shopToday()
  q=q.Where("COALESCE(placed_at,created_at) >= ? AND COALESCE(placed_at,created_at) < ?",today.UTC(),today.AddDate(0,0,1).UTC())
 }
 var total int64
 if e:=q.Count(&total).Error;e!=nil{catalogError(c,e);return}
 rows:=[]models.Order{}
 if admin {
  q=q.Preload("User",func(db *gorm.DB)*gorm.DB{return db.Select("id","name","email","guest")})
 }
 if e:=q.Preload("Items").Order("id DESC").Limit(20).Offset((page-1)*20).Scopes(adminListPage(c)).Find(&rows).Error;e!=nil{catalogError(c,e);return}
 reservations:=[]models.Order{}
 if !admin && page==1 {
  err:=db.Model(&models.Order{}).Select("orders.*").Joins("JOIN payments ON payments.order_id=orders.id").Where("orders.user_id = ? AND (orders.status = ? OR (orders.status = ? AND payments.status = ?))",shoppingUser(c),models.OrderAwaitingPayment,models.OrderPaymentExpired,"paid").Preload("Items").Order("orders.id DESC").Limit(20).Find(&reservations).Error
  if err!=nil{catalogError(c,err);return}
 }
 ids:=make([]uint64,0,len(rows)+len(reservations))
 for _,row:=range rows {ids=append(ids,row.ID)}
 for _,row:=range reservations {ids=append(ids,row.ID)}
 statuses:=map[uint64]string{}
 if len(ids)>0 {
  var payments []models.Payment
  if err:=h.DB.WithContext(c.Request.Context()).Select("order_id","status").Where("order_id IN ?",ids).Find(&payments).Error;err!=nil{catalogError(c,err);return}
  for _,payment:=range payments {statuses[payment.OrderID]=payment.Status}
 }
 if admin {
  type adminOrder struct {
   models.Order
   PaymentStatus string `json:"payment_status"`
   CustomerName string `json:"customer_name"`
   CustomerEmail *string `json:"customer_email"`
   CustomerIsGuest bool `json:"customer_is_guest"`
  }
  result:=make([]adminOrder,0,len(rows))
  for _,row:=range rows {
   result=append(result,adminOrder{Order:row,PaymentStatus:statuses[row.ID],CustomerName:row.User.Name,CustomerEmail:row.User.Email,CustomerIsGuest:row.User.Guest})
  }
  c.JSON(200,gin.H{"items":result,"total":total,"page":page})
  return
 }
 type customerOrder struct {
  models.Order
  PaymentStatus string `json:"payment_status"`
  CanCancel bool `json:"can_cancel"`
  CanInvoice bool `json:"can_invoice"`
 }
 result:=make([]customerOrder,0,len(rows))
 for _,row:=range rows {
  status:=statuses[row.ID]
  result=append(result,customerOrder{Order:row,PaymentStatus:status,CanCancel:allowedOrderTransition(row.Status,"cancelled","",status,false),CanInvoice:status!=""})
 }
 pending:=make([]customerOrder,0,len(reservations))
 for _,reservation:=range reservations {
  status:=statuses[reservation.ID]
  pending=append(pending,customerOrder{Order:reservation,PaymentStatus:status,CanCancel:allowedOrderTransition(reservation.Status,"cancelled","",status,false)})
 }
 c.JSON(200,gin.H{"items":result,"payment_reservations":pending,"total":total,"page":page,"delivery_otp_enabled":true})
}
func(h Orders) List(c *gin.Context){h.list(c,false)}
func(h Orders) AdminList(c *gin.Context){h.list(c,true)}
func(h Orders) detail(c *gin.Context,admin bool){
 var o models.Order
 q:=h.DB.WithContext(c.Request.Context()).Preload("Items").Where("id = ?",c.Param("id"))
 if !admin{q=q.Where("user_id = ?",shoppingUser(c))}
 if e:=q.First(&o).Error;e!=nil{catalogError(c,e);return}
 var p models.Payment
 if e:=h.DB.WithContext(c.Request.Context()).Preload("UPITransaction").Where("order_id = ?",o.ID).First(&p).Error;e!=nil{catalogError(c,e);return}
 history:=[]models.OrderEvent{}
 if e:=h.DB.Where("order_id = ?",o.ID).Order("id ASC").Find(&history).Error;e!=nil{catalogError(c,e);return}
 result:=gin.H{"order":o,"payment":p,"history":history}
 if admin {
  result["customer_contact"]=gin.H{"name":o.ContactName,"mobile":o.DeliveryPhone,"delivery_address":o.DeliveryAddress}
 }
 if !admin {
  result["delivery_otp_enabled"]=true
  if doc,err:=invoiceForOrder(h.DB.WithContext(c.Request.Context()),o);err==nil {result["invoice"]=doc}
 }
 c.JSON(200,result)
}
func(h Orders) Detail(c *gin.Context){h.detail(c,false)}
func(h Orders) AdminDetail(c *gin.Context){h.detail(c,true)}
func(h Orders) transition(c *gin.Context,next,actor string){
 admin:=actor=="admin"
 executive:=actor=="delivery_executive"
 err:=h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB)error{
 var o models.Order
 q:=tx.Clauses(clause.Locking{Strength:"UPDATE"}).Where("id = ?",c.Param("id"))
 if executive {q=q.Where("delivery_executive_id = ? AND fulfillment = ?",shoppingUser(c),"delivery")} else if !admin {q=q.Where("user_id = ?",shoppingUser(c))}
 if e:=q.First(&o).Error;e!=nil{return e}

 if actor=="guest_checkout" && o.Status!=models.OrderAwaitingPayment {return errOrderState}
 if admin && o.Fulfillment=="delivery" && (next=="shipped" || next=="delivered"){return errOrderState}
 if o.Status==next || (o.Status==models.OrderPaymentExpired && next=="cancelled"){next=o.Status;return nil}
 var p models.Payment
 if e:=tx.Clauses(clause.Locking{Strength:"UPDATE"}).Where("order_id = ?",o.ID).First(&p).Error;e!=nil{return e}
 pickupCollection:=o.Fulfillment=="pickup" && o.Status=="packed" && next=="delivered"
 fromState:=o.Status
 if pickupCollection {fromState="shipped"}
 if (o.Fulfillment=="pickup" && next=="shipped") || !allowedOrderTransition(fromState,next,p.Method,p.Status,admin || executive){return errOrderState}
 switch next{
 case "cancelled":
 if (o.Status!="pending" && o.Status!="confirmed" && o.Status!=models.OrderAwaitingPayment) || p.Status!="pending"{return errOrderState}
 var items []models.OrderItem
 if e:=tx.Where("order_id = ?",o.ID).Order("product_id ASC").Find(&items).Error;e!=nil{return e}
 for _,i:=range items{if _,e:=services.AdjustTx(tx,i.ProductID,i.Quantity,"order cancellation");e!=nil{return e}}
 if e:=tx.Model(&p).Update("status","cancelled").Error;e!=nil{return e}
 if o.Status==models.OrderAwaitingPayment {next=models.OrderPaymentExpired}
 case "confirmed":
 if !admin || o.Status!="pending"{return errOrderState}
 case "packed":
 if !admin || o.Status!="confirmed"{return errOrderState}
 case "shipped":
 if o.AssignmentPending || o.DeliveryExecutiveID==nil || o.Status!="packed"{return errOrderState}
 case "delivered":
 if o.Status!="shipped" && !pickupCollection{return errOrderState}
 if p.Method=="cod" && p.Status=="pending" && (pickupCollection || p.AmountPaise==0){if e:=tx.Model(&p).Update("status","paid").Error;e!=nil{return e}}else if p.Status!="paid"{return errPaymentState}
 default:return errOrderState
 }
 previous:=o.Status
 if e:=tx.Model(&o).Update("status",next).Error;e!=nil{return e}
 if e:=tx.Create(&models.OrderEvent{OrderID:o.ID,FromStatus:previous,ToStatus:next,ActorID:shoppingUser(c)}).Error;e!=nil{return e}
 label:=next
 if next=="shipped"{label="dispatched"}
 if pickupCollection{label="collected"}
 message:=fmt.Sprintf("Order #%d is %s.",o.ID,label)
 if next==models.OrderPaymentExpired {message=fmt.Sprintf("Checkout #%d was cancelled. No order was placed.",o.ID)}
 if e:=notifyCustomer(tx,o,message);e!=nil{return e}
 return tx.Create(&models.AuditLog{UserID:shoppingUser(c),Action:"order_"+next,Resource:fmt.Sprintf("order:%d",o.ID)}).Error
 })
 if errors.Is(err,errPaymentState){c.JSON(409,gin.H{"error":"Record the payment before marking this order delivered."});return}
 if errors.Is(err,errOrderState){c.JSON(409,gin.H{"error":"This order cannot be moved to that status."});return}
 if err!=nil{catalogError(c,err);return};c.JSON(200,gin.H{"status":next})
}
func(h Orders) CancelGuestCheckout(c *gin.Context){h.transition(c,"cancelled","guest_checkout")}
func(h Orders) Cancel(c *gin.Context){h.transition(c,"cancelled","customer")}
func(h Orders) AdminStatus(c *gin.Context){
 var in struct{Status string `json:"status" binding:"required,oneof=confirmed packed shipped delivered cancelled"`}
 if c.ShouldBindJSON(&in)!=nil{c.JSON(400,gin.H{"error":"invalid status"});return}
 h.transition(c,in.Status,"admin")
}

func(h Orders) ExecutiveStatus(c *gin.Context){
 var in struct{Status string `json:"status" binding:"required,oneof=shipped delivered"`}
 if c.ShouldBindJSON(&in)!=nil{c.JSON(400,gin.H{"error":"Choose dispatch or delivered."});return}
 if in.Status=="delivered" {
  c.JSON(409,gin.H{"error":"Verify the customer’s delivery code to complete handover."})
  return
 }
 h.transition(c,in.Status,"delivery_executive")
}

func allowedOrderTransition(current,next,method,payment string,admin bool)bool{
 switch next{
 case "cancelled":return (current=="pending" || current=="confirmed" || current==models.OrderAwaitingPayment) && payment=="pending"
 case "confirmed":return admin && current=="pending" && (payment=="paid" || (method=="cod" && payment=="pending"))
 case "packed":return admin && current=="confirmed" && (payment=="paid" || (method=="cod" && payment=="pending"))
 case "shipped":return admin && current=="packed" && (payment=="paid" || (method=="cod" && payment=="pending"))
 case "delivered":return admin && current=="shipped" && (payment=="paid" || (method=="cod" && payment=="pending"))
 }
 return false
}

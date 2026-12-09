package controllers

import (
 "strings"
 "os"
 "regexp"
 "net/url"
 "errors"
 "strconv"
 "github.com/gin-gonic/gin"
 "gorm.io/gorm"
 "gorm.io/gorm/clause"
 "github.com/SamyakNaranje/E-Commerce-Application/models"
)
type Delivery struct{DB *gorm.DB}
var pinPattern=regexp.MustCompile("^[1-9][0-9]{5}$")
func deliveryPINAllowed(pin string) bool {
 allowed:=strings.TrimSpace(os.Getenv("DELIVERY_ALLOWED_PIN"))
 return allowed=="" || pin==allowed
}

func deliveryCityAllowed(city string) bool {
 allowed:=strings.TrimSpace(os.Getenv("DELIVERY_ALLOWED_CITY"))
 return allowed=="" || strings.EqualFold(strings.TrimSpace(city),allowed)
}

func deliveryAreaMessage() string {
 city:=strings.TrimSpace(os.Getenv("DELIVERY_ALLOWED_CITY"))
 pin:=strings.TrimSpace(os.Getenv("DELIVERY_ALLOWED_PIN"))
 if city!="" && pin!="" { return "Delivery is available only in "+city+" (PIN "+pin+")." }
 return "Delivery is unavailable for this address."
}

var phonePattern=regexp.MustCompile("^[6-9][0-9]{9}$")
type addressInput struct{
 Recipient string `json:"recipient" binding:"required,max=120"`
 Phone string `json:"phone" binding:"required"`
 Line string `json:"line" binding:"required,max=500"`
 City string `json:"city" binding:"required,max=120"`
 PostalCode string `json:"postal_code" binding:"required"`
}
func(h Delivery) Addresses(c *gin.Context){
 rows:=[]models.Address{}
 if e:=h.DB.Where("user_id = ?",shoppingUser(c)).Order("id DESC").Find(&rows).Error;e!=nil{catalogError(c,e);return};c.JSON(200,rows)
}
func(h Delivery) SaveAddress(c *gin.Context){
 var in addressInput
 if c.ShouldBindJSON(&in)!=nil || !pinPattern.MatchString(in.PostalCode)||!phonePattern.MatchString(in.Phone)||strings.TrimSpace(in.Recipient)==""||strings.TrimSpace(in.Line)==""||strings.TrimSpace(in.City)==""{c.JSON(400,gin.H{"error":"invalid address"});return}
 a:=models.Address{UserID:shoppingUser(c),Recipient:strings.TrimSpace(in.Recipient),Phone:in.Phone,Line:strings.Join(strings.Fields(in.Line)," "),City:strings.Join(strings.Fields(in.City)," "),PostalCode:in.PostalCode}
 if id:=c.Param("id");id!=""{
 r:=h.DB.Model(&models.Address{}).Where("id = ? AND user_id = ?",id,a.UserID).Updates(map[string]interface{}{"recipient":a.Recipient,"phone":a.Phone,"line":a.Line,"city":a.City,"postal_code":a.PostalCode})
 if r.Error!=nil{catalogError(c,r.Error);return};if r.RowsAffected==0{catalogError(c,gorm.ErrRecordNotFound);return};c.Status(204);return
 }
 err:=h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB)error {
  var customer models.User
  if err:=tx.Select("id").Clauses(clause.Locking{Strength:"UPDATE"}).First(&customer,a.UserID).Error;err!=nil{return err}
  var saved models.Address
  result:=tx.Where("user_id = ? AND phone = ? AND postal_code = ?",a.UserID,a.Phone,a.PostalCode).
   Where("recipient COLLATE utf8mb4_0900_as_ci = ? AND line COLLATE utf8mb4_0900_as_ci = ? AND city COLLATE utf8mb4_0900_as_ci = ?",a.Recipient,a.Line,a.City).
   Order("id DESC").First(&saved)
  if result.Error==nil {a=saved;return nil}
  if !errors.Is(result.Error,gorm.ErrRecordNotFound){return result.Error}
  return tx.Create(&a).Error
 })
 if err!=nil{catalogError(c,err);return}
 c.JSON(201,a)
}
func(h Delivery) DeleteAddress(c *gin.Context){
 r:=h.DB.Where("id = ? AND user_id = ?",c.Param("id"),shoppingUser(c)).Delete(&models.Address{})
 if r.Error!=nil{catalogError(c,r.Error);return};if r.RowsAffected==0{catalogError(c,gorm.ErrRecordNotFound);return};c.Status(204)
}
func(h Delivery) Check(c *gin.Context){
 pin:=c.Param("pin")
 if !pinPattern.MatchString(pin){c.JSON(400,gin.H{"error":"invalid PIN"});return}
 city,hasCity:=c.GetQuery("city")
 if !deliveryPINAllowed(pin) || (hasCity && !deliveryCityAllowed(city)) {
  c.JSON(200,gin.H{"serviceable":false,"message":deliveryAreaMessage()})
  return
 }
 var a models.DeliveryArea
 r:=h.DB.Where("postal_code = ? AND active = ?",pin,true).Limit(1).Find(&a)
 if r.Error!=nil{catalogError(c,r.Error);return}
 if r.RowsAffected==0{c.JSON(200,gin.H{"serviceable":false});return}
 point:=deliveryPoint{}
 if raw:=c.Query("latitude");raw!="" {
  value,err:=strconv.ParseFloat(raw,64);if err!=nil {c.JSON(400,gin.H{"error":errDeliveryLocation.Error()});return};point.Latitude=&value
 }
 if raw:=c.Query("longitude");raw!="" {
  value,err:=strconv.ParseFloat(raw,64);if err!=nil {c.JSON(400,gin.H{"error":errDeliveryLocation.Error()});return};point.Longitude=&value
 }
 quote,err:=distanceQuote(point,a.ChargePaise)
 if errors.Is(err,errDeliveryLocation) {
  c.JSON(400,gin.H{"error":err.Error()})
  return
 }
 if errors.Is(err,errDeliveryDistance) {
  c.JSON(200,gin.H{"serviceable":false,"message":err.Error()})
  return
 }
 if err!=nil {c.JSON(503,gin.H{"error":err.Error()});return}
 c.JSON(200,gin.H{"serviceable":true,"charge_paise":homeDeliveryFee,"distance_meters":quote.DistanceMeters,"minimum_order_paise":a.MinOrderPaise,"free_delivery_above_paise":freeDeliveryThreshold})
}
func(h Delivery) Areas(c *gin.Context){
 rows:=[]models.DeliveryArea{}
 if e:=h.DB.Order("postal_code").Limit(1000).Scopes(adminListPage(c)).Find(&rows).Error;e!=nil{catalogError(c,e);return};c.JSON(200,rows)
}
func(h Delivery) SaveArea(c *gin.Context){
 var in struct{PostalCode string `json:"postal_code" binding:"required"`;ChargePaise *int64 `json:"charge_paise" binding:"required"`;Active *bool `json:"active" binding:"required"`;MinOrder *int64 `json:"minimum_order_paise" binding:"omitempty,gte=0,lte=1000000000"`;FreeAbove *int64 `json:"free_delivery_above_paise" binding:"omitempty,gte=0,lte=1000000000"`}
 if c.ShouldBindJSON(&in)!=nil || !pinPattern.MatchString(in.PostalCode)||*in.ChargePaise<0||*in.ChargePaise>10000000{c.JSON(400,gin.H{"error":"invalid delivery area"});return}
 a:=models.DeliveryArea{PostalCode:in.PostalCode,ChargePaise:*in.ChargePaise,Active:*in.Active}
 if in.MinOrder!=nil {a.MinOrderPaise=*in.MinOrder}
 if in.FreeAbove!=nil {a.FreeDeliveryAbovePaise=*in.FreeAbove}
 if id:=c.Param("id");id!=""{
 updates:=map[string]interface{}{"postal_code":a.PostalCode,"charge_paise":a.ChargePaise,"active":a.Active}
 if in.MinOrder!=nil {updates["min_order_paise"]=*in.MinOrder}
 if in.FreeAbove!=nil {updates["free_delivery_above_paise"]=*in.FreeAbove}
 r:=h.DB.Model(&models.DeliveryArea{}).Where("id = ?",id).Updates(updates)
 if r.Error!=nil{catalogError(c,r.Error);return};if r.RowsAffected==0{catalogError(c,gorm.ErrRecordNotFound);return};c.Status(204);return
 }
 if e:=h.DB.Create(&a).Error;e!=nil{catalogError(c,e);return}
 c.JSON(201,a)
}

func (h Delivery) Pickup(c *gin.Context) {
 info:=gin.H{"address":pickupAddress()}
 if lat,lon,configured,err:=shopLocation();err==nil && configured {
  query:=url.Values{"api":{"1"},"query":{strconv.FormatFloat(lat,'f',-1,64)+","+strconv.FormatFloat(lon,'f',-1,64)}}
  info["maps_url"]="https://www.google.com/maps/search/?"+query.Encode()
 }
 c.JSON(200,info)
}

const homeDeliveryFee = 4000
const freeDeliveryThreshold = 100000

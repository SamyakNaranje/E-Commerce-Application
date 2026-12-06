package controllers

import (
 "errors"
 "strconv"
 "strings"
 "github.com/gin-gonic/gin"
 "github.com/SamyakNaranje/E-Commerce-Application/models"
 "github.com/SamyakNaranje/E-Commerce-Application/services"
)
type Inventory struct { Service services.Inventory }
func (h Inventory) List(c *gin.Context){
 q:=h.Service.DB.WithContext(c.Request.Context()).Model(&models.Inventory{}).
  Joins("JOIN products ON products.id = inventories.product_id")
 if c.Query("active_only")=="true" {q=q.Where("products.active = ?",true)}
 if c.Query("inactive_only")=="true" {q=q.Where("products.active = ?",false)}
 if search:=strings.TrimSpace(c.Query("search")); search!="" {
  if len([]rune(search))>200 {
   c.JSON(400,gin.H{"error":"Search must be at most 200 characters"})
   return
  }
  q=q.Where("LOCATE(?, products.name COLLATE utf8mb4_0900_as_ci) > 0",search)
 }
 switch c.Query("status"){
 case "low_stock":q=q.Where("quantity BETWEEN 1 AND 9")
 case "out_of_stock":q=q.Where("quantity = 0")
 case "in_stock":q=q.Where("quantity >= 10")
 case "":
 default:c.JSON(400,gin.H{"error":"invalid status"});return
 }
 today:=shopToday()
 switch c.Query("expiry") {
 case "expired": q=q.Where("products.expiry_date <> ? AND products.expiry_date < ?","",today.Format(catalogDate))
 case "soon": q=q.Where("products.expiry_date BETWEEN ? AND ?",today.Format(catalogDate),today.AddDate(0,0,30).Format(catalogDate))
 case "":
 default: c.JSON(400,gin.H{"error":"invalid expiry filter"});return
 }
 page,e:=strconv.Atoi(c.DefaultQuery("page","1"))
 if e!=nil || page<1 || page>100000{c.JSON(400,gin.H{"error":"invalid page"});return}
 var total int64
 if err:=q.Count(&total).Error;err!=nil{catalogError(c,err);return}
 rows:=[]models.Inventory{}
 if err:=q.Preload("Product.Category").Order("products.created_at DESC, products.id DESC").Limit(50).Offset((page-1)*50).Scopes(adminListPage(c)).Find(&rows).Error;err!=nil{catalogError(c,err);return}
 items:=[]gin.H{}
 for _,v:=range rows{items=append(items,gin.H{"product_id":v.ProductID,"name":v.Product.Name,"active":v.Product.Active,"sku":v.Product.SKU,"description":v.Product.Description,"brand":v.Product.Brand,"barcode":v.Product.Barcode,"expiry_date":v.Product.ExpiryDate,"mrp_paise":v.Product.MRPPaise,"purchase_price_paise":v.Product.PurchasePricePaise,"wholesale_price_paise":v.Product.WholesalePricePaise,"wholesale_min_quantity":v.Product.WholesaleMinQuantity,"category_id":v.Product.CategoryID,"category":v.Product.Category.Name,"price_paise":v.Product.PricePaise,"quantity":v.Quantity,"status":services.StockStatus(v.Quantity)})}
 c.JSON(200,gin.H{"items":items,"total":total,"page":page})
}
func (h Inventory) Adjust(c *gin.Context){
 id,e:=strconv.ParseUint(c.Param("id"),10,64)
 var in struct{Delta int64 `json:"delta" binding:"required"`;Reason string `json:"reason" binding:"required,max=200"`}
 if e!=nil || id==0 || c.ShouldBindJSON(&in)!=nil || strings.TrimSpace(in.Reason)==""{c.JSON(400,gin.H{"error":"invalid adjustment"});return}
 u:=c.MustGet("user").(models.User)
 stock,err:=h.Service.Adjust(c.Request.Context(),id,in.Delta,strings.TrimSpace(in.Reason),u.ID)
 if errors.Is(err,services.ErrInvalidStock){c.JSON(409,gin.H{"error":"stock adjustment exceeds allowed quantity"});return}
 if err!=nil{catalogError(c,err);return}
 c.JSON(200,gin.H{"product_id":id,"quantity":stock.Quantity,"status":services.StockStatus(stock.Quantity)})
}
func (h Inventory) History(c *gin.Context){
 id,e:=strconv.ParseUint(c.Param("id"),10,64)
 page,pErr:=strconv.Atoi(c.DefaultQuery("page","1"))
 if e!=nil || id==0 || pErr!=nil || page<1 || page>100000{c.JSON(400,gin.H{"error":"invalid request"});return}
 rows:=[]models.StockMovement{}
 if err:=h.Service.DB.WithContext(c.Request.Context()).Where("product_id = ?",id).Order("id DESC").Limit(50).Offset((page-1)*50).Find(&rows).Error;err!=nil{catalogError(c,err);return}
 c.JSON(200,rows)
}

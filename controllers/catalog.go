package controllers

import (
 "errors"
 "log/slog"
 "net/url"
 "strconv"
 "strings"
 "github.com/gin-gonic/gin"
 "gorm.io/gorm"
 "github.com/SamyakNaranje/E-Commerce-Application/models"
)
type Catalog struct { DB *gorm.DB }
type productInput struct {
 Name string `json:"name" binding:"required,max=200"`
 SKU string `json:"sku" binding:"required,max=80"`
 Description string `json:"description" binding:"max=10000"`
 CategoryID uint64 `json:"category_id" binding:"required"`
 PricePaise int64 `json:"price_paise" binding:"gte=0,lte=1000000000"`
}
func (h Catalog) List(c *gin.Context){
 q:=h.DB.WithContext(c.Request.Context()).Model(&models.Product{}).Where("active = ?",true)
 if s:=strings.TrimSpace(c.Query("search"));s!="" {if len(s)>200 {c.JSON(400,gin.H{"error":"Search must be at most 200 characters"});return}; for _,word:=range strings.Fields(s){pattern:="%"+word+"%";q=q.Where("(name COLLATE utf8mb4_0900_as_ci LIKE ? OR description COLLATE utf8mb4_0900_as_ci LIKE ? OR sku COLLATE utf8mb4_0900_as_ci LIKE ?)",pattern,pattern,pattern)}}
 if s:=c.Query("category_id");s!="" {id,e:=strconv.ParseUint(s,10,64);if e!=nil {c.JSON(400,gin.H{"error":"invalid category"});return};q=q.Where("category_id = ?",id)}
 for _,filter:=range []struct{key,condition string}{{"min_price","price_paise >= ?"},{"max_price","price_paise <= ?"}}{
 if raw:=c.Query(filter.key);raw!=""{v,e:=strconv.ParseInt(raw,10,64);if e!=nil||v<0||v>1000000000{c.JSON(400,gin.H{"error":"Invalid price filter (use paise)"});return};q=q.Where(filter.condition,v)}
 }
 if raw:=c.Query("in_stock");raw!=""{v,e:=strconv.ParseBool(raw);if e!=nil{c.JSON(400,gin.H{"error":"Invalid stock filter"});return};if v{q=q.Where("EXISTS (SELECT 1 FROM inventories WHERE inventories.product_id = products.id AND quantity > 0)")}}
 if raw:=c.Query("min_rating");raw!=""{v,e:=strconv.Atoi(raw);if e!=nil||v<1||v>5{c.JSON(400,gin.H{"error":"Rating must be between 1 and 5"});return};q=q.Where("(SELECT AVG(rating) FROM reviews WHERE reviews.product_id = products.id AND hidden = false) >= ?",v)}
 sort:=map[string]string{"price_asc":"price_paise ASC, id ASC","price_desc":"price_paise DESC, id ASC","name":"name ASC, id ASC","newest":"id DESC","rating":"(SELECT COALESCE(AVG(rating),0) FROM reviews WHERE reviews.product_id = products.id AND hidden = false) DESC, id DESC"}[c.Query("sort")]
 if sort=="" {sort="id DESC"}
 page,e:=strconv.Atoi(c.DefaultQuery("page","1"));if e!=nil || page<1 || page>100000 {c.JSON(400,gin.H{"error":"invalid page"});return}
 var total int64
 if q.Count(&total).Error!=nil {c.JSON(500,gin.H{"error":"catalog unavailable"});return}
 items:=[]models.Product{}
 if q.Preload("Category").Order(sort).Limit(20).Offset((page-1)*20).Find(&items).Error!=nil {c.JSON(500,gin.H{"error":"catalog unavailable"});return}
 ids:=make([]uint64,0,len(items))
 for _,p:=range items{ids=append(ids,p.ID)}
 images:=[]models.ProductImage{}
 if len(ids)>0{if err:=h.DB.Where("product_id IN ?",ids).Order("id ASC").Find(&images).Error;err!=nil{catalogError(c,err);return}}
 first:=map[uint64]string{}
 for _,im:=range images{if _,ok:=first[im.ProductID];!ok{first[im.ProductID]=im.URL}}
 result:=make([]gin.H,0,len(items))
 for _,p:=range items{result=append(result,gin.H{"id":p.ID,"name":p.Name,"description":p.Description,"sku":p.SKU,"category_id":p.CategoryID,"category":p.Category,"price_paise":p.PricePaise,"active":p.Active,"image":first[p.ID]})}
 c.JSON(200,gin.H{"items":result,"total":total,"page":page,"page_size":20})
}
func (h Catalog) Detail(c *gin.Context){
 var p models.Product
 if err:=h.DB.Preload("Category").Where("id = ? AND active = ?",c.Param("id"),true).First(&p).Error;err!=nil {catalogError(c,err);return}
 images:=[]models.ProductImage{}
 var stock models.Inventory
 if h.DB.Where("product_id = ?",p.ID).Find(&images).Error!=nil {c.JSON(500,gin.H{"error":"catalog unavailable"});return}
 err:=h.DB.First(&stock,"product_id = ?",p.ID).Error
 if err!=nil && !errors.Is(err,gorm.ErrRecordNotFound){catalogError(c,err);return}
 c.JSON(200,gin.H{"product":p,"images":images,"available":stock.Quantity>0})
}
func catalogError(c *gin.Context,err error){
 if errors.Is(err,gorm.ErrRecordNotFound){c.JSON(404,gin.H{"error":"not found"});return}
 c.JSON(500,gin.H{"error":"database operation failed"})
}
func (h Catalog) Create(c *gin.Context){
 var in struct {
  productInput
  Quantity int64 `json:"quantity" binding:"gte=0,lte=1000000000"`
  Image string `json:"image"`
 }
 if c.ShouldBindJSON(&in)!=nil || strings.TrimSpace(in.Name)=="" || strings.TrimSpace(in.SKU)=="" {c.JSON(400,gin.H{"error":"invalid product"});return}
 photo,ok:=productPhoto(in.Image); if !ok {c.JSON(400,gin.H{"error":"Invalid product image"});return}
 p:=models.Product{Name:strings.TrimSpace(in.Name),SKU:strings.TrimSpace(in.SKU),Description:in.Description,CategoryID:in.CategoryID,PricePaise:in.PricePaise,Active:true}
 err:=h.DB.Transaction(func(tx *gorm.DB)error{
 var cat models.Category
 if e:=tx.First(&cat,in.CategoryID).Error;e!=nil{return e}
 if e:=tx.Create(&p).Error;e!=nil{return e}
 if e:=tx.Create(&models.Inventory{ProductID:p.ID,Quantity:in.Quantity}).Error;e!=nil{return e}
 if in.Quantity>0 {
  if e:=tx.Create(&models.StockMovement{ProductID:p.ID,Delta:in.Quantity,Reason:"Opening stock"}).Error;e!=nil{return e}
 }
 if photo!="" {return tx.Create(&models.ProductImage{ProductID:p.ID,URL:photo}).Error}
 return nil
 })
 if err!=nil {catalogError(c,err);return}
 slog.Info("Product added","admin_id",shoppingUser(c),"product_id",p.ID,"name",p.Name,"sku",p.SKU,"opening_stock",in.Quantity)
 c.JSON(201,p)
}
func (h Catalog) Update(c *gin.Context){
 var in productInput
 if c.ShouldBindJSON(&in)!=nil || strings.TrimSpace(in.Name)=="" || strings.TrimSpace(in.SKU)=="" {c.JSON(400,gin.H{"error":"invalid product"});return}
 var cat models.Category
 if err:=h.DB.First(&cat,in.CategoryID).Error;err!=nil {catalogError(c,err);return}
 r:=h.DB.Model(&models.Product{}).Where("id = ?",c.Param("id")).Updates(map[string]interface{}{"name":strings.TrimSpace(in.Name),"sku":strings.TrimSpace(in.SKU),"description":in.Description,"category_id":in.CategoryID,"price_paise":in.PricePaise})
 if r.Error!=nil {catalogError(c,r.Error);return};if r.RowsAffected==0 {catalogError(c,gorm.ErrRecordNotFound);return};c.JSON(200,gin.H{"message":"updated"})
}
func (h Catalog) Disable(c *gin.Context){
 r:=h.DB.Model(&models.Product{}).Where("id = ?",c.Param("id")).Update("active",false)
 if r.Error!=nil {catalogError(c,r.Error);return};if r.RowsAffected==0 {catalogError(c,gorm.ErrRecordNotFound);return};c.Status(204)
}
func (h Catalog) Categories(c *gin.Context){
 items:=[]models.Category{}
 if err:=h.DB.Order("name ASC").Find(&items).Error;err!=nil {catalogError(c,err);return};c.JSON(200,items)
}
func (h Catalog) CreateCategory(c *gin.Context){
 var in struct {Name string `json:"name" binding:"required,max=120"`}
 if c.ShouldBindJSON(&in)!=nil || strings.TrimSpace(in.Name)=="" {c.JSON(400,gin.H{"error":"invalid category"});return}
 cat:=models.Category{Name:strings.TrimSpace(in.Name)}
 if err:=h.DB.Create(&cat).Error;err!=nil {catalogError(c,err);return};c.JSON(201,cat)
}
func (h Catalog) UpdateCategory(c *gin.Context){
 var in struct {Name string `json:"name" binding:"required,max=120"`}
 if c.ShouldBindJSON(&in)!=nil || strings.TrimSpace(in.Name)=="" {c.JSON(400,gin.H{"error":"invalid category"});return}
 r:=h.DB.Model(&models.Category{}).Where("id = ?",c.Param("id")).Update("name",strings.TrimSpace(in.Name))
 if r.Error!=nil {catalogError(c,r.Error);return};if r.RowsAffected==0 {catalogError(c,gorm.ErrRecordNotFound);return};c.Status(204)
}

func(h Catalog) AddImage(c *gin.Context){
 var in struct{URL string `json:"url" binding:"required,max=2048"`}
 if c.ShouldBindJSON(&in)!=nil{c.JSON(400,gin.H{"error":"invalid image"});return}
 u,e:=url.Parse(in.URL)
 if e!=nil||u.Scheme!="https"||u.Hostname()==""||u.User!=nil{c.JSON(400,gin.H{"error":"HTTPS image URL required"});return}
 var p models.Product
 if e:=h.DB.First(&p,"id = ?",c.Param("id")).Error;e!=nil{catalogError(c,e);return}
 img:=models.ProductImage{ProductID:p.ID,URL:u.String()}
 if e:=h.DB.Create(&img).Error;e!=nil{catalogError(c,e);return};c.JSON(201,img)
}
func(h Catalog) DeleteImage(c *gin.Context){
 r:=h.DB.Where("id = ? AND product_id = ?",c.Param("image"),c.Param("id")).Delete(&models.ProductImage{})
 if r.Error!=nil{catalogError(c,r.Error);return};if r.RowsAffected==0{catalogError(c,gorm.ErrRecordNotFound);return};c.Status(204)
}

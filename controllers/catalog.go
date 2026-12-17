package controllers

import (
 "errors"
 "log/slog"
 "net/url"
 "strconv"
 "strings"
 "time"
 "github.com/gin-gonic/gin"
 "gorm.io/gorm"
 "gorm.io/gorm/clause"
 "github.com/SamyakNaranje/E-Commerce-Application/models"
)
type Catalog struct { DB *gorm.DB }
type productInput struct {
 Name string `json:"name" binding:"required,max=200"`
 SKU string `json:"sku" binding:"required,max=80"`
 Description string `json:"description" binding:"max=10000"`
 CategoryID uint64 `json:"category_id" binding:"required"`
 PricePaise int64 `json:"price_paise" binding:"gte=0,lte=1000000000"`
 productMetadata
}
func (h Catalog) List(c *gin.Context){
 q:=h.DB.WithContext(c.Request.Context()).Model(&models.Product{}).Where("active = ?",true)
 if s:=strings.TrimSpace(c.Query("search"));s!="" {if len(s)>200 {c.JSON(400,gin.H{"error":"Search must be at most 200 characters"});return}; for _,word:=range strings.Fields(s){pattern:="%"+word+"%";q=q.Where("(name COLLATE utf8mb4_0900_as_ci LIKE ? OR description COLLATE utf8mb4_0900_as_ci LIKE ? OR sku COLLATE utf8mb4_0900_as_ci LIKE ? OR brand COLLATE utf8mb4_0900_as_ci LIKE ?)",pattern,pattern,pattern,pattern)}}
 if brand:=strings.TrimSpace(c.Query("brand"));brand!="" {q=q.Where("brand = ?",brand)}
 if s:=c.Query("category_id");s!="" {id,e:=strconv.ParseUint(s,10,64);if e!=nil {c.JSON(400,gin.H{"error":"invalid category"});return};q=q.Where("category_id = ?",id)}
 for _,filter:=range []struct{key,condition string}{{"min_price","price_paise >= ?"},{"max_price","price_paise <= ?"}}{
 if raw:=c.Query(filter.key);raw!=""{v,e:=strconv.ParseInt(raw,10,64);if e!=nil||v<0||v>1000000000{c.JSON(400,gin.H{"error":"Invalid price filter (use paise)"});return};q=q.Where(filter.condition,v)}
 }
 if raw:=c.Query("in_stock");raw!=""{v,e:=strconv.ParseBool(raw);if e!=nil{c.JSON(400,gin.H{"error":"Invalid stock filter"});return};if v{q=q.Where("EXISTS (SELECT 1 FROM inventories WHERE inventories.product_id = products.id AND quantity > 0)").Where("(expiry_date = ? OR expiry_date >= ?)","",models.ShopDate(time.Now()))}}
 if raw:=c.Query("min_rating");raw!=""{v,e:=strconv.Atoi(raw);if e!=nil||v<1||v>5{c.JSON(400,gin.H{"error":"Rating must be between 1 and 5"});return};q=q.Where("(SELECT AVG(rating) FROM reviews WHERE reviews.product_id = products.id AND hidden = false) >= ?",v)}
 sort:=map[string]string{"price_asc":"price_paise ASC, id ASC","price_desc":"price_paise DESC, id ASC","name":"name ASC, id ASC","newest":"id DESC","popularity":"(SELECT COALESCE(SUM(order_items.quantity),0) FROM order_items JOIN orders ON orders.id=order_items.order_id WHERE order_items.product_id=products.id AND orders.status='delivered') DESC, id DESC","rating":"(SELECT COALESCE(AVG(rating),0) FROM reviews WHERE reviews.product_id = products.id AND hidden = false) DESC, id DESC"}[c.Query("sort")]
 if sort=="" {sort="id DESC"}
 page,e:=strconv.Atoi(c.DefaultQuery("page","1"));if e!=nil || page<1 || page>100000 {c.JSON(400,gin.H{"error":"invalid page"});return}
 pageSize,e:=strconv.Atoi(c.DefaultQuery("page_size","20"))
 if e!=nil || pageSize<1 || pageSize>20 {
  c.JSON(400,gin.H{"error":"page_size must be between 1 and 20"})
  return
 }
 var total int64
 if q.Count(&total).Error!=nil {c.JSON(500,gin.H{"error":"catalog unavailable"});return}
 items:=[]models.Product{}
 if q.Preload("Category").Order(sort).Limit(pageSize).Offset((page-1)*pageSize).Find(&items).Error!=nil {c.JSON(500,gin.H{"error":"catalog unavailable"});return}
 ids:=make([]uint64,0,len(items))
 for _,p:=range items{ids=append(ids,p.ID)}
 images:=[]catalogImage{}
 db:=h.DB.WithContext(c.Request.Context())
 if len(ids)>0{
  firstIDs:=db.Model(&models.ProductImage{}).Select("MIN(id)").Where("product_id IN ?",ids).Group("product_id")
  if err:=db.Model(&models.ProductImage{}).Select(catalogImageColumns).Where("id IN (?)",firstIDs).Scan(&images).Error;err!=nil{catalogError(c,err);return}
 }
 quantities:=map[uint64]int64{}
 if len(ids)>0{
  var stocks []models.Inventory
  if err:=db.Select("product_id","quantity").Where("product_id IN ?",ids).Find(&stocks).Error;err!=nil {catalogError(c,err);return}
  for _,stock:=range stocks {quantities[stock.ProductID]=stock.Quantity}
 }
 first:=map[uint64]string{}
 for _,im:=range images{first[im.ProductID]=im.publicURL()}
 result:=make([]gin.H,0,len(items))
 for _,p:=range items{result=append(result,gin.H{"id":p.ID,"name":p.Name,"description":p.Description,"sku":p.SKU,"brand":p.Brand,"mrp_paise":p.MRPPaise,"expiry_date":p.ExpiryDate,"category_id":p.CategoryID,"category":p.Category,"price_paise":p.PricePaise,"active":p.Active,"available":quantities[p.ID]>0 && !p.Expired(time.Now()),"image":first[p.ID]})}
 c.JSON(200,gin.H{"items":result,"total":total,"page":page,"page_size":pageSize})
}
func (h Catalog) Detail(c *gin.Context){
 db:=h.DB.WithContext(c.Request.Context())
 var p models.Product
 if err:=db.Preload("Category").Where("id = ? AND active = ?",c.Param("id"),true).First(&p).Error;err!=nil {catalogError(c,err);return}
 images:=[]catalogImage{}
 var stock models.Inventory
 if db.Model(&models.ProductImage{}).Select(catalogImageColumns).Where("product_id = ?",p.ID).Order("id ASC").Scan(&images).Error!=nil {c.JSON(500,gin.H{"error":"catalog unavailable"});return}
 for i:=range images{images[i].URL=images[i].publicURL()}
 err:=db.First(&stock,"product_id = ?",p.ID).Error
 if err!=nil && !errors.Is(err,gorm.ErrRecordNotFound){catalogError(c,err);return}
 c.JSON(200,gin.H{"product":p,"images":images,"available":stock.Quantity>0 && !p.Expired(time.Now())})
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
 if message:=in.productMetadata.apply(&p);message!="" {c.JSON(400,gin.H{"error":message});return}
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
func (h Catalog) Update(c *gin.Context) {
 var in struct {
  productInput
  Image string `json:"image"`
 }
 if c.ShouldBindJSON(&in)!=nil || strings.TrimSpace(in.Name)=="" || strings.TrimSpace(in.SKU)=="" {
  c.JSON(400,gin.H{"error":"invalid product"})
  return
 }
 photo,ok:=productPhoto(in.Image)
 if !ok {c.JSON(400,gin.H{"error":"Invalid product image"});return}
 err:=h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
  var cat models.Category
  if err:=tx.First(&cat,in.CategoryID).Error;err!=nil {return err}
  var product models.Product
  if err:=tx.Clauses(clause.Locking{Strength:"UPDATE"}).First(&product,c.Param("id")).Error;err!=nil {return err}
  product.PricePaise=in.PricePaise
  if message:=in.productMetadata.apply(&product);message!="" {return invalidProductMetadata(message)}
  fields:=map[string]interface{}{"name":strings.TrimSpace(in.Name),"sku":strings.TrimSpace(in.SKU),"description":in.Description,"category_id":in.CategoryID,"price_paise":product.PricePaise,"brand":product.Brand,"barcode":product.Barcode,"expiry_date":product.ExpiryDate,"mrp_paise":product.MRPPaise,"purchase_price_paise":product.PurchasePricePaise,"wholesale_price_paise":product.WholesalePricePaise,"wholesale_min_quantity":product.WholesaleMinQuantity}
  if err:=tx.Model(&product).Updates(fields).Error;err!=nil {return err}
  if photo=="" {return nil}
  var image models.ProductImage
  err:=tx.Where("product_id = ?",product.ID).First(&image).Error
  if errors.Is(err,gorm.ErrRecordNotFound) {
   return tx.Create(&models.ProductImage{ProductID:product.ID,URL:photo}).Error
  }
  if err!=nil {return err}
  return tx.Model(&image).Update("url",photo).Error
 })
 var metadataError invalidProductMetadata
 if errors.As(err,&metadataError) {c.JSON(400,gin.H{"error":metadataError.Error()});return}
 if err!=nil {catalogError(c,err);return}
 slog.Info("Product updated","admin_id",shoppingUser(c),"product_id",c.Param("id"))
 c.JSON(200,gin.H{"message":"updated"})
}
func (h Catalog) Activate(c *gin.Context) {
 r:=h.DB.WithContext(c.Request.Context()).Model(&models.Product{}).Where("id = ?",c.Param("id")).Update("active",true)
 if r.Error!=nil {catalogError(c,r.Error);return}
 if r.RowsAffected==0 {catalogError(c,gorm.ErrRecordNotFound);return}
 c.Status(204)
}
func (h Catalog) Disable(c *gin.Context){
 r:=h.DB.Model(&models.Product{}).Where("id = ?",c.Param("id")).Update("active",false)
 if r.Error!=nil {catalogError(c,r.Error);return};if r.RowsAffected==0 {catalogError(c,gorm.ErrRecordNotFound);return};slog.Info("Product removed from storefront","admin_id",shoppingUser(c),"product_id",c.Param("id"));c.Status(204)
}
func(h Catalog) CategoryPreviews(c *gin.Context) {
 previews:=[]struct{
  CategoryID uint64 `json:"category_id"`
  Name string `json:"name"`
  SKU string `json:"sku"`
  Image string `json:"image"`
  ImageID uint64 `json:"-"`
  ImageUpdatedAt *time.Time `json:"-"`
  Embedded bool `json:"-"`
 }{}
 err:=h.DB.WithContext(c.Request.Context()).Raw(`
  WITH ranked AS (
   SELECT p.id, p.category_id, p.name, p.sku,
    ROW_NUMBER() OVER (PARTITION BY p.category_id ORDER BY p.id DESC) AS row_num
   FROM products p
   JOIN inventories i ON i.product_id = p.id AND i.quantity > 0
   WHERE p.active = TRUE AND (p.expiry_date = '' OR p.expiry_date >= ?)
  )
  SELECT ranked.category_id, ranked.name, ranked.sku, COALESCE(pi.id,0) AS image_id,
   pi.updated_at AS image_updated_at,
   COALESCE(CASE WHEN LEFT(pi.url,23) = 'data:image/jpeg;base64,' THEN '' ELSE pi.url END,'') AS image,
   COALESCE(LEFT(pi.url,23) = 'data:image/jpeg;base64,',FALSE) AS embedded
  FROM ranked LEFT JOIN product_images pi ON pi.id = (SELECT MIN(id) FROM product_images WHERE product_id = ranked.id)
  WHERE ranked.row_num = 1
 `,models.ShopDate(time.Now())).Scan(&previews).Error
 if err!=nil{catalogError(c,err);return}
 for i:=range previews{
  preview:=&previews[i]
  if preview.Embedded && preview.ImageUpdatedAt!=nil{
   preview.Image=(catalogImage{ID:preview.ImageID,UpdatedAt:*preview.ImageUpdatedAt,Embedded:true}).publicURL()
  }
 }
 c.JSON(200,previews)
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

func (h Catalog) Brands(c *gin.Context) {
 brands:=[]string{}
 err:=h.DB.WithContext(c.Request.Context()).Model(&models.Product{}).Where("active = ? AND brand <> ''",true).
  Distinct().Order("brand").Pluck("brand",&brands).Error
 if err!=nil {catalogError(c,err);return}
 c.JSON(200,brands)
}

func (h Catalog) WholesaleOffer(c *gin.Context) {
 user:=c.MustGet("user").(models.User)
 var product models.Product
 if err:=h.DB.WithContext(c.Request.Context()).Where("id = ? AND active = ?",c.Param("id"),true).First(&product).Error;err!=nil {
  catalogError(c,err)
  return
 }
 if !user.WholesaleApproved || user.CustomerType!="wholesale" || product.WholesalePricePaise<=0 || product.WholesaleMinQuantity<=0 || product.Expired(time.Now()) {
  c.JSON(200,gin.H{"eligible":false});return
 }
 c.JSON(200,gin.H{"eligible":true,"price_paise":product.WholesalePricePaise,"min_quantity":product.WholesaleMinQuantity})
}

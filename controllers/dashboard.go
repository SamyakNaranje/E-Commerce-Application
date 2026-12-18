package controllers
import (
 "encoding/csv"
 "strconv"
 "time"
 "github.com/gin-gonic/gin"
 "gorm.io/gorm"
 "github.com/SamyakNaranje/E-Commerce-Application/models"
)
type Dashboard struct{DB *gorm.DB}
func shopToday() time.Time {
 now:=time.Now().In(time.FixedZone("IST",19800))
 return time.Date(now.Year(),now.Month(),now.Day(),0,0,0,0,now.Location())
}

func(h Dashboard) Summary(c *gin.Context){
 db:=h.DB.WithContext(c.Request.Context())
 out:=gin.H{}
 today:=shopToday()
 var todayOrders int64
 if err:=db.Model(&models.Order{}).Where(placedOrdersFilter,reservationStatuses).Where("COALESCE(placed_at,created_at) >= ? AND COALESCE(placed_at,created_at) < ?",today.UTC(),today.AddDate(0,0,1).UTC()).Count(&todayOrders).Error;err!=nil {catalogError(c,err);return}
 out["orders_today"]=todayOrders
 var nearExpiry,expired int64
 products:=db.Model(&models.Inventory{}).Joins("JOIN products ON products.id = inventories.product_id").Where("products.active = ? AND products.expiry_date <> ?",true,"")
 if err:=products.Session(&gorm.Session{}).Where("expiry_date BETWEEN ? AND ?",today.Format(catalogDate),today.AddDate(0,0,30).Format(catalogDate)).Count(&nearExpiry).Error;err!=nil {catalogError(c,err);return}
 if err:=products.Session(&gorm.Session{}).Where("expiry_date < ?",today.Format(catalogDate)).Count(&expired).Error;err!=nil {catalogError(c,err);return}
 out["expiring_within_30_days"]=nearExpiry
 out["expired_products"]=expired
 var margin int64
 err:=db.Table(costedMarginTable).Select("COALESCE(SUM(margin_paise),0)").Scan(&margin).Error
 if err!=nil {catalogError(c,err);return}
 out["gross_margin_costed_orders_paise"]=margin
 for _,v:=range []struct{key string;model interface{};where string}{
 {"customers",&models.User{},"role = 'customer' AND guest = false"},
 {"orders_to_confirm",&models.Order{},confirmQueue},
 {"orders_to_pack",&models.Order{},packingQueue},
 {"pending_orders",&models.Order{},"status = 'pending'"},
 {"pending_payments",&models.Payment{},"status IN ('pending','submitted')"},
 {"low_stock",&models.Inventory{},"quantity BETWEEN 1 AND 9 AND product_id IN (SELECT id FROM products WHERE active = TRUE)"},
 {"out_of_stock",&models.Inventory{},"quantity = 0 AND product_id IN (SELECT id FROM products WHERE active = TRUE)"},
 {"pending_refunds",&models.Refund{},"status = 'pending'"},
 }{
 var n int64
 if e:=db.Model(v.model).Where(v.where).Count(&n).Error;e!=nil{catalogError(c,e);return};out[v.key]=n
 }
 var placedOrders int64
 if err:=db.Model(&models.Order{}).Where(placedOrdersFilter,reservationStatuses).Count(&placedOrders).Error;err!=nil{catalogError(c,err);return}
 out["orders"]=placedOrders
 var gross,refund int64
 if e:=db.Model(&models.Payment{}).Where("status = ?","paid").Select("COALESCE(SUM(amount_paise),0)").Scan(&gross).Error;e!=nil{catalogError(c,e);return}
 if e:=db.Model(&models.Refund{}).Where("status = ?","completed").Select("COALESCE(SUM(amount_paise),0)").Scan(&refund).Error;e!=nil{catalogError(c,e);return}
 var lateRefunds int64
 if e:=db.Model(&models.Payment{}).Where("refund_status = ?","processed").Select("COALESCE(SUM(amount_paise),0)").Scan(&lateRefunds).Error;e!=nil{catalogError(c,e);return}
 refund+=lateRefunds
 out["gross_paid_paise"]=gross;out["completed_refunds_paise"]=refund;out["net_receipts_paise"]=gross-refund
 c.JSON(200,out)
}
const costedMarginTable = `(
  SELECT o.id AS order_id, o.subtotal_paise-o.discount_paise AS merchandise_paise,
   SUM(oi.quantity*oi.unit_cost_paise) AS cost_paise, (o.subtotal_paise-o.discount_paise-SUM(oi.quantity*oi.unit_cost_paise)) AS margin_paise
  FROM orders o JOIN order_items oi ON oi.order_id=o.id
  JOIN payments p ON p.order_id=o.id AND p.status='paid'
  WHERE o.status='delivered' AND NOT EXISTS (
   SELECT 1 FROM return_requests rr JOIN order_items returned ON returned.id=rr.order_item_id
   JOIN refunds r ON r.return_request_id=rr.id WHERE returned.order_id=o.id AND r.status='completed'
  )
  GROUP BY o.id,o.subtotal_paise,o.discount_paise HAVING MIN(oi.unit_cost_paise)>0
 ) AS costed`

func(h Dashboard) Margins(c *gin.Context) {
 rows:=[]struct {
  OrderID uint64 `json:"order_id"`
  MerchandisePaise int64 `json:"merchandise_paise"`
  CostPaise int64 `json:"cost_paise"`
  MarginPaise int64 `json:"margin_paise"`
 }{}
 q:=h.DB.WithContext(c.Request.Context()).Table(costedMarginTable).Order("order_id DESC").Limit(10)
 if err:=q.Scopes(adminListPage(c)).Find(&rows).Error;err!=nil {catalogError(c,err);return}
 c.JSON(200,rows)
}

type salesRow struct{Day string `json:"day"`;Orders int64 `json:"orders"`;GrossPaise int64 `json:"gross_paise"`}
func(h Dashboard) sales(c *gin.Context)([]salesRow,bool){
 days,e:=strconv.Atoi(c.DefaultQuery("days","30"))
 if e!=nil||days<1||days>366{c.JSON(400,gin.H{"error":"days must be 1 to 366"});return nil,false}
 loc:=time.FixedZone("IST",19800)
 now:=time.Now().In(loc)
 end:=time.Date(now.Year(),now.Month(),now.Day(),0,0,0,0,loc).AddDate(0,0,1)
 start:=end.AddDate(0,0,-days)
 rows:=[]salesRow{}
 // Payment updated_at is the current paid-status timestamp, not a settlement ledger.
 err:=h.DB.WithContext(c.Request.Context()).Raw("SELECT DATE_FORMAT(CONVERT_TZ(payments.updated_at, '+00:00', '+05:30'), '%Y-%m-%d') AS day, COUNT(*) AS orders, COALESCE(SUM(payments.amount_paise),0) AS gross_paise FROM payments JOIN orders ON orders.id=payments.order_id WHERE payments.status = ? AND orders.status NOT IN (?, ?) AND payments.updated_at >= ? AND payments.updated_at < ? GROUP BY 1 ORDER BY 1","paid",models.OrderAwaitingPayment,models.OrderPaymentExpired,start.UTC(),end.UTC()).Scan(&rows).Error
 if err!=nil{catalogError(c,err);return nil,false}
 byDay:=map[string]salesRow{}
 for _,r:=range rows{byDay[r.Day]=r}
 result:=[]salesRow{}
 for d:=start;d.Before(end);d=d.AddDate(0,0,1){key:=d.Format("2006-01-02");r:=byDay[key];r.Day=key;result=append(result,r)}
 return result,true
}
func(h Dashboard) Sales(c *gin.Context){if rows,ok:=h.sales(c);ok{c.JSON(200,rows)}}
func(h Dashboard) CSV(c *gin.Context){
 rows,ok:=h.sales(c);if !ok{return}
 c.Header("Content-Disposition","attachment; filename=sales.csv")
 c.Header("Content-Type","text/csv; charset=utf-8")
 w:=csv.NewWriter(c.Writer)
 _=w.Write([]string{"date","paid_orders","gross_paise"})
 for _,r:=range rows{_=w.Write([]string{r.Day,strconv.FormatInt(r.Orders,10),strconv.FormatInt(r.GrossPaise,10)})};w.Flush()
}
func(h Dashboard) BestSellers(c *gin.Context){
 rows:=[]struct{ProductID uint64 `json:"product_id"`;ProductName string `json:"product_name"`;Quantity int64 `json:"quantity"`}{}
 e:=h.DB.Raw("SELECT oi.product_id, MAX(oi.product_name) AS product_name, SUM(oi.quantity) AS quantity FROM order_items oi JOIN orders o ON o.id=oi.order_id WHERE o.status = ? GROUP BY oi.product_id ORDER BY quantity DESC, oi.product_id LIMIT 20","delivered").Scan(&rows).Error
 if e!=nil{catalogError(c,e);return};c.JSON(200,rows)
}
func(h Dashboard) Customers(c *gin.Context){
 page,e:=strconv.Atoi(c.DefaultQuery("page","1"))
 if e!=nil||page<1||page>100000{c.JSON(400,gin.H{"error":"invalid page"});return}
 rows:=[]models.User{}
 if e:=h.DB.Omit("ProfilePhoto","PasswordHash").Where("role = ? AND guest = false","customer").Order("id DESC").Limit(50).Offset((page-1)*50).Scopes(adminListPage(c)).Find(&rows).Error;e!=nil{catalogError(c,e);return};c.JSON(200,rows)
}

func (h Dashboard) CustomerPhoto(c *gin.Context) {
 var customer models.User
 err := h.DB.WithContext(c.Request.Context()).
  Select("id", "profile_photo").
  Where("id = ? AND role = ? AND guest = false", c.Param("id"), "customer").
  First(&customer).Error
 if err != nil {
  catalogError(c, err)
  return
 }
 c.Header("Cache-Control", "private, no-store")
 c.JSON(200, gin.H{"photo": customer.ProfilePhoto})
}

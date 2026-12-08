package routes

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/SamyakNaranje/E-Commerce-Application/config"
	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCheckoutLifecycle(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("dedicated test database required")
	}
	t.Setenv("JWT_SECRET", "integration-test-secret-not-for-production")
	t.Setenv("COOKIE_SECURE", "false")
	t.Setenv("APP_ORIGIN", "http://example.com")
	t.Setenv("DELIVERY_ALLOWED_PIN", "999999")
	t.Setenv("DELIVERY_ALLOWED_CITY", "Test city")
	db, e := config.OpenMySQL(dsn)
	if e != nil {
		t.Fatal(e)
	}
	sqlDB, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	defer sqlDB.Close()
	if e = config.Migrate(db); e != nil {
		t.Fatal(e)
	}
	suffix := fmt.Sprint(time.Now().UnixNano())
	email := "checkout-" + suffix + "@example.invalid"
	r := gin.New()
	Register(r, db)
	cookie := ""
	call := func(method, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://example.com")
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w
	}
	credentials := fmt.Sprintf(`{"email":%q,"password":"aB@9!7","name":"Checkout test"}`, email)
	call("POST", "/api/auth/register", strings.Replace(credentials, "aB@9!7", "12345", 1), 400)
	call("POST", "/api/auth/register", strings.Replace(credentials, "aB@9!7", "12345*", 1), 400)
	call("POST", "/api/auth/register", strings.Replace(credentials, "aB@9!7", "04@ 97", 1), 400)
	call("POST", "/api/auth/register", credentials, 201)
	w := call("POST", "/api/auth/login", credentials, 200)
	cs := w.Result().Cookies()
	if len(cs) == 0 {
		t.Fatal("missing cookie")
	}
	cookie = cs[0].Name + "=" + cs[0].Value
	create := func(v interface{}) {
		t.Helper()
		if e := db.Create(v).Error; e != nil {
			t.Fatal(e)
		}
	}
	cat := models.Category{Name: "Test " + suffix}
	create(&cat)
	p := models.Product{Name: "Test product", SKU: suffix, CategoryID: cat.ID, PricePaise: 10000, Active: true}
	create(&p)
	create(&models.Inventory{ProductID: p.ID, Quantity: 3})
	w = call("GET", fmt.Sprintf("/api/products?search=tEsT+pRoDuCt&category_id=%d", cat.ID), "", 200)
	var catalog struct {
		Total int64 `json:"total"`
	}
	if e = json.Unmarshal(w.Body.Bytes(), &catalog); e != nil || catalog.Total != 1 {
		t.Fatalf("case-insensitive catalog search: %s", w.Body)
	}
	call("GET", "/api/category-previews", "", 200)
	expired := models.Product{Name: "Expired " + suffix, SKU: "expired-" + suffix, CategoryID: cat.ID, PricePaise: 10000, Active: true, ExpiryDate: "2000-01-01"}
	create(&expired)
	create(&models.Inventory{ProductID: expired.ID, Quantity: 3})
	w = call("GET", fmt.Sprintf("/api/products?in_stock=true&category_id=%d", cat.ID), "", 200)
	if err := json.Unmarshal(w.Body.Bytes(), &catalog); err != nil || catalog.Total != 1 {
		t.Fatalf("expired product passed stock filter: %s", w.Body)
	}
	area := models.DeliveryArea{PostalCode: "999999", ChargePaise: 1000, Active: true}
	if e := db.Where("postal_code = ?", area.PostalCode).Assign(area).FirstOrCreate(&area).Error; e != nil {
		t.Fatal(e)
	}
	w = call("POST", "/api/addresses", `{"recipient":"Test","phone":"9876543210","line":"Test street","city":"Test city","postal_code":"999999"}`, 201)
	var a models.Address
	if e = json.Unmarshal(w.Body.Bytes(), &a); e != nil {
		t.Fatal(e)
	}
	w = call("POST", "/api/addresses", `{"recipient":"Test","phone":"9876543210","line":"Test street","city":"test CITY","postal_code":"999999"}`, 201)
	var saved models.Address
	if err := json.Unmarshal(w.Body.Bytes(), &saved); err != nil || saved.ID != a.ID {
		t.Fatalf("equivalent address duplicated: %s", w.Body)
	}
	call("POST", "/api/auth/password/request", `{"identifier":"fake@example.invalid"}`, 503)
	path := fmt.Sprintf("/api/cart/%d", p.ID)
	call("PUT", path, `{"quantity":4}`, 409)
	call("PUT", path, `{"quantity":2}`, 204)
	body := fmt.Sprintf(`{"address_id":%d,"method":"cod","idempotency_key":%q}`, a.ID, "checkout-"+suffix)
	w = call("POST", "/api/checkout", body, 200)
	var o models.Order
	if e = json.Unmarshal(w.Body.Bytes(), &o); e != nil {
		t.Fatal(e)
	}
	if o.TotalPaise != 21000 || o.ID == 0 {
		t.Fatalf("unexpected order: %+v", o)
	}
	w = call("POST", "/api/checkout", body, 200)
	var duplicate models.Order
	if e = json.Unmarshal(w.Body.Bytes(), &duplicate); e != nil || duplicate.ID != o.ID {
		t.Fatal("idempotency failed")
	}
	stock := func(want int64) {
		t.Helper()
		var inv models.Inventory
		if e := db.First(&inv, "product_id = ?", p.ID).Error; e != nil || inv.Quantity != want {
			t.Fatalf("stock: %d want %d error %v", inv.Quantity, want, e)
		}
	}
	stock(1)
	cancel := fmt.Sprintf("/api/orders/%d/cancel", o.ID)
	call("POST", cancel, "", 200)
	stock(3)
	call("POST", cancel, "", 200)
	stock(3)
	customerCookie := cookie
	t.Setenv("UPI_ID", "test@example")
	t.Setenv("UPI_PAYEE_NAME", "Test store")
	call("PUT", path, `{"quantity":1}`, 204)
	body = fmt.Sprintf(`{"address_id":%d,"method":"upi","idempotency_key":%q}`, a.ID, "payment-"+suffix)
	w = call("POST", "/api/checkout", body, 200)
	var paidOrder models.Order
	if e = json.Unmarshal(w.Body.Bytes(), &paidOrder); e != nil {
		t.Fatal(e)
	}
	stock(2)
	orderPath := fmt.Sprintf("/api/orders/%d", paidOrder.ID)
	w = call("GET", orderPath+"/payment", "", 200)
	if !strings.Contains(w.Body.String(), "upi://pay?") {
		t.Fatal("missing UPI URI")
	}
	manualReference := "TEST" + suffix
	referenceBody := fmt.Sprintf(`{"reference":%q}`, manualReference)
	call("POST", orderPath+"/payment/reference", referenceBody, 200)
	call("POST", orderPath+"/payment/reference", referenceBody, 409)
	adminEmail := "admin-" + suffix + "@example.invalid"
	adminCredentials := fmt.Sprintf(`{"email":%q,"password":"041927","name":"Test admin"}`, adminEmail)
	call("POST", "/api/auth/register", adminCredentials, 201)
	if e = db.Model(&models.User{}).Where("email = ?", adminEmail).Update("role", "admin").Error; e != nil {
		t.Fatal(e)
	}
	w = call("POST", "/api/auth/login", adminCredentials, 200)
	cs = w.Result().Cookies()
	if len(cs) == 0 {
		t.Fatal("missing admin cookie")
	}
	adminCookie := cs[0].Name + "=" + cs[0].Value
	cookie = adminCookie
	if got:=call("GET","/?checkout=1","",302).Header().Get("Location");got!="/admin"{t.Fatalf("admin storefront redirect: %q",got)}
	cookie = customerCookie
	call("POST", fmt.Sprintf("/api/admin/orders/%d/payment/verify", paidOrder.ID), `{"decision":"approve","note":"Test verification"}`, 403)
	call("POST", "/api/admin/administrators", adminCredentials, 403)
	cookie = adminCookie
	newAdminEmail := "operator-" + suffix + "@example.invalid"
	newAdmin := fmt.Sprintf(`{"email":%q,"password":"042819123456789","name":"Another test admin"}`, newAdminEmail)
	call("POST", "/api/admin/administrators", strings.Replace(newAdmin, "042819123456789", "0428191234567890", 1), 400)
	call("POST", "/api/admin/administrators", newAdmin, 201)
	var newAdministrator models.User
	if err := db.Where("email = ? AND role = ?", newAdminEmail, "admin").First(&newAdministrator).Error; err != nil {
		t.Fatal(err)
	}
	adminPath := fmt.Sprintf("/api/admin/orders/%d", paidOrder.ID)
	call("POST", adminPath+"/payment/verify", `{"decision":"approve","note":"Test verification","payer_name":"Test payer","payer_upi_id":"test@verification","bank_name":"Example Bank","upi_app":"Example UPI"}`, 204)
	ist := time.FixedZone("IST", 5*60*60+30*60)
	now := time.Now().In(ist)
	paidAt := time.Date(now.Year(), now.Month(), now.Day(), 0, 15, 0, 0, ist).AddDate(0, 0, -1)
	if e = db.Model(&models.Payment{}).Where("order_id = ?", paidOrder.ID).Update("updated_at", paidAt.UTC()).Error; e != nil {
		t.Fatal(e)
	}
	w = call("GET", "/api/admin/reports/sales?days=2", "", 200)
	var sales []struct {
		Day        string `json:"day"`
		GrossPaise int64  `json:"gross_paise"`
	}
	if e = json.Unmarshal(w.Body.Bytes(), &sales); e != nil || len(sales) != 2 || sales[0].Day != paidAt.Format("2006-01-02") || sales[0].GrossPaise < 11000 {
		t.Fatalf("sales grouped by IST day: %s", w.Body)
	}
	execEmail := "delivery-" + suffix + "@example.invalid"
	executiveUsername := "Courier-" + suffix
	executiveCredentials := fmt.Sprintf(`{"email":%q,"username":%q,"password":"041927","name":"Delivery test"}`, execEmail, executiveUsername)
	call("POST", "/api/admin/delivery-executives", strings.Replace(executiveCredentials, "041927", "1234567890123456", 1), 400)
	call("POST", "/api/admin/delivery-executives", executiveCredentials, 201)
	var executive models.User
	if err := db.Where("email = ? AND role = ?", execEmail, "delivery_executive").First(&executive).Error; err != nil {
		t.Fatal(err)
	}
	assignment := fmt.Sprintf(`{"executive_id":%d}`, executive.ID)
	call("PUT", adminPath+"/delivery-executive", assignment, 409)
	call("PUT", adminPath+"/status", `{"status":"confirmed"}`, 200)
	call("PUT", adminPath+"/status", `{"status":"packed"}`, 200)
	call("PUT", adminPath+"/status", `{"status":"shipped"}`, 409)
	call("PUT", adminPath+"/delivery-executive", assignment, 204)
	executivePath := fmt.Sprintf("/api/delivery-executive/orders/%d/status", paidOrder.ID)
	cookie = customerCookie
	call("PUT", executivePath, `{"status":"shipped"}`, 403)
	cookie = ""
	w = call("POST", "/api/auth/login", fmt.Sprintf(`{"email":%q,"password":"041927"}`, strings.ToUpper(executiveUsername)), 200)
	cs = w.Result().Cookies()
	if len(cs) == 0 {
		t.Fatal("missing delivery executive session")
	}
	executiveCookie := cs[0].Name + "=" + cs[0].Value
	cookie = executiveCookie
	call("GET", "/api/cart", "", 403)
	call("GET", "/api/admin/orders", "", 403)
	w = call("GET", "/api/delivery-executive/orders", "", 200)
	if !strings.Contains(w.Body.String(), fmt.Sprintf(`"id":%d`, paidOrder.ID)) || strings.Contains(w.Body.String(), "payment_reference") {
		t.Fatalf("unexpected delivery queue: %s", w.Body)
	}
	call("PUT", executivePath, `{"status":"confirmed"}`, 400)
	call("PUT", adminPath+"/status", `{"status":"shipped"}`, 403)
	cookie = adminCookie
	call("PUT", adminPath+"/status", `{"status":"shipped"}`, 409)
	cookie = executiveCookie
	call("PUT", executivePath, `{"status":"shipped"}`, 200)
	call("PUT", executivePath, `{"status":"delivered"}`, 200)
	cookie = customerCookie
	w = call("GET", orderPath, "", 200)
	if !strings.Contains(w.Body.String(), `"Status":"delivered"`) {
		t.Fatalf("customer delivery state: %s", w.Body)
	}
	var item models.OrderItem
	if e = db.Where("order_id = ?", paidOrder.ID).First(&item).Error; e != nil {
		t.Fatal(e)
	}
	cookie = customerCookie
	request := fmt.Sprintf(`{"order_item_id":%d,"reason":"Test return"}`, item.ID)
	w = call("POST", "/api/returns", request, 201)
	var ret models.ReturnRequest
	if e = json.Unmarshal(w.Body.Bytes(), &ret); e != nil {
		t.Fatal(e)
	}
	call("POST", "/api/returns", request, 409)
	cookie = adminCookie
	retPath := fmt.Sprintf("/api/admin/returns/%d/status", ret.ID)
	call("PUT", retPath, `{"status":"approved","note":"Approved"}`, 204)
	call("PUT", retPath, `{"status":"received","note":"Received","restock":true}`, 204)
	stock(3)
	call("PUT", retPath, `{"status":"received","note":"Received","restock":true}`, 204)
	stock(3)
	call("PUT", retPath, `{"status":"refunded","note":"Refunded","reference":"TESTREFUND"}`, 204)
	call("PUT", retPath, `{"status":"refunded","note":"Refunded","reference":"TESTREFUND"}`, 204)

	cookie = customerCookie
	w = call("GET", orderPath+"/payment", "", 200)
	if !strings.Contains(w.Body.String(), `"Status":"paid"`) || !strings.Contains(w.Body.String(), `"payer_upi_id":"test@verification"`) ||
		strings.Contains(w.Body.String(), "upi://pay?") {
		t.Fatalf("incorrect verified payment details: %s", w.Body)
	}
	invoice := call("GET", orderPath+"/invoice", "", 200)
	printView := call("GET", orderPath+"/invoice?format=print", "", 200)
	if printView.Body.String() != invoice.Body.String() ||
		!strings.HasPrefix(invoice.Header().Get("Content-Disposition"), "attachment;") ||
		!strings.HasPrefix(printView.Header().Get("Content-Disposition"), "inline;") ||
		printView.Header().Get("Content-Type") != "application/pdf" {
		t.Fatal("download and print must serve the same PDF with the appropriate content disposition")
	}
	design := call("GET", orderPath+"/invoice?format=design", "", 200)
	if !strings.Contains(design.Body.String(), "Test product") || !strings.Contains(design.Body.String(), "#762941") {
		t.Fatal("invoice editor did not receive the paid order and default palette")
	}
	colors := "header_color=%23FFFFFF&table_color=%23002244"
	customDownload := call("GET", orderPath+"/invoice?"+colors, "", 200)
	customPrint := call("GET", orderPath+"/invoice?format=print&"+colors, "", 200)
	if customDownload.Body.String() != customPrint.Body.String() ||
		!strings.Contains(customDownload.Body.String(), "1.00 1.00 1.00 rg") ||
		!strings.Contains(customDownload.Body.String(), "0.00 0.13 0.27 rg") {
		t.Fatal("custom download and print did not use the same edited palette")
	}
	call("GET", orderPath+"/invoice?header_color=invalid", "", 400)
	printable := call("GET", orderPath+"/invoice?format=html", "", 200)
	for _, must := range []string{"Beauty Hub", "Test product", "Delivery address", "Total paid", "110.00"} {
		if !strings.Contains(printable.Body.String(), must) {
			t.Fatalf("invoice missing %q: %s", must, printable.Body)
		}
	}
	call("GET", "/api/admin/reports/orders.csv", "", 403)
	cookie = adminCookie
	exported := call("GET", "/api/admin/reports/orders.csv", "", 200)
	records, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(exported.Body.String(), "\uFEFF"))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, record := range records[1:] {
		if record[0] != strconv.FormatUint(paidOrder.ID, 10) {
			continue
		}
		found = true
		if record[3] != "Checkout test" || !strings.Contains(record[9], "Test product x1 @ 100.00") || record[17] != "paid" || record[18] != "110.00" || record[19] != manualReference {
			t.Fatalf("unexpected order CSV row: %v", record)
		}
	}
	if !found {
		t.Fatalf("paid order %d not included in export", paidOrder.ID)
	}
	cookie = customerCookie
	if !strings.HasPrefix(invoice.Body.String(), "%PDF-") {
		t.Fatal("invoice download did not contain a PDF")
	}
	w = call("GET", "/api/orders", "", 200)
	var orders struct {
		Items []struct {
			ID        uint64 `json:"id"`
			CanCancel bool   `json:"can_cancel"`
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &orders); err != nil || len(orders.Items) == 0 || orders.Items[0].ID != paidOrder.ID || orders.Items[0].CanCancel {
		t.Fatalf("delivered order still cancellable: %s", w.Body)
	}
	call("GET", "/api/notifications", "", 200)

	t.Setenv("UPI_ID", "")
	call("POST", path+"/increment", `{"quantity":1}`, 204)
	body = fmt.Sprintf(`{"fulfillment":"pickup","phone":"9876543210","method":"upi","idempotency_key":%q}`, "callback-"+suffix)
	call("POST", "/api/checkout", body, 409)
	stock(3)
	t.Setenv("UPI_ID", "test@example")
	w = call("POST", "/api/checkout", body, 200)
	var webhookOrder models.Order
	if err := json.Unmarshal(w.Body.Bytes(), &webhookOrder); err != nil || webhookOrder.ID == 0 {
		t.Fatalf("UPI retry did not preserve cart: %s", w.Body)
	}
	stock(2)
	webhookPath := fmt.Sprintf("/api/orders/%d/payment", webhookOrder.ID)
	w = call("GET", webhookPath, "", 200)
	if !strings.Contains(w.Body.String(), `"Status":"pending"`) || strings.Contains(w.Body.String(), "upi_transaction") {
		t.Fatalf("incorrect pending state: %s", w.Body)
	}
	call("POST", webhookPath+"/reference", referenceBody, 409)

	bankReference := "BANK" + suffix
	secret := "test-only-upi-settlement-secret-at-least-32"
	t.Setenv("UPI_WEBHOOK_SECRET", secret)
	send := func(amount int64, validSignature bool, want int) {
		t.Helper()
		payload := fmt.Sprintf(`{"order_id":%d,"amount_paise":%d,"currency":"INR","status":"paid","reference":%q,"payer_name":"Verified payer","payer_upi_id":"payer@example","bank_name":"Example Bank","upi_app":"Example UPI"}`, webhookOrder.ID, amount, bankReference)
		req := httptest.NewRequest("POST", "/api/payment-events/upi", strings.NewReader(payload))
		timestamp := strconv.FormatInt(time.Now().Unix(), 10)
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write([]byte(timestamp + "." + payload))
		sig := hex.EncodeToString(mac.Sum(nil))
		if !validSignature {
			sig = "bad"
		}
		req.Header.Set("X-BeautyHub-Timestamp", timestamp)
		req.Header.Set("X-BeautyHub-Signature", sig)
		result := httptest.NewRecorder()
		r.ServeHTTP(result, req)
		if result.Code != want {
			t.Fatalf("settlement: got %d want %d: %s", result.Code, want, result.Body)
		}
	}
	send(webhookOrder.TotalPaise, false, 401)
	send(webhookOrder.TotalPaise+1, true, 409)
	send(webhookOrder.TotalPaise, true, 204)
	send(webhookOrder.TotalPaise, true, 204)
	w = call("GET", webhookPath, "", 200)
	var result struct{ Payment models.Payment }
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	receipt := result.Payment.UPITransaction
	if result.Payment.Status != "paid" || receipt == nil || receipt.Reference != bankReference || receipt.PayerName != "Verified payer" ||
		receipt.PayerUPIID != "payer@example" || receipt.BankName != "Example Bank" || receipt.UPIApp != "Example UPI" || receipt.VerificationSource != "provider" ||
		strings.Contains(w.Body.String(), "upi://pay?") {
		t.Fatalf("incorrect settled payment: %s", w.Body)
	}
	var events int64
	if err := db.Model(&models.OrderEvent{}).Where("order_id = ? AND to_status = ?", webhookOrder.ID, "confirmed").Count(&events).Error; err != nil || events != 0 {
		t.Fatalf("UPI verification confirmed the order before admin approval: %d, %v", events, err)
	}

	call("POST", path+"/increment", `{"quantity":1}`, 204)
	body = fmt.Sprintf(`{"fulfillment":"pickup","phone":"9876543210","method":"upi","idempotency_key":%q}`, "manual-direct-"+suffix)
	w = call("POST", "/api/checkout", body, 200)
	var manualOrder models.Order
	if err := json.Unmarshal(w.Body.Bytes(), &manualOrder); err != nil || manualOrder.ID == 0 {
		t.Fatalf("direct manual checkout: %s", w.Body)
	}
	verifyPath := fmt.Sprintf("/api/admin/orders/%d/payment/verify", manualOrder.ID)
	newRef := "DIRECT" + suffix
	confirmBody := fmt.Sprintf(`{"decision":"approve","note":"Matched bank credit","reference":%q}`, newRef)
	call("POST", verifyPath, confirmBody, 403)
	cookie = adminCookie
	call("POST", verifyPath, `{"decision":"approve","note":"Missing UTR"}`, 400)
	call("POST", verifyPath, fmt.Sprintf(`{"decision":"approve","note":"Duplicate UTR","reference":%q}`, manualReference), 409)
	call("POST", verifyPath, confirmBody, 204)
	cookie = customerCookie
	details := call("GET", fmt.Sprintf("/api/orders/%d/payment", manualOrder.ID), "", 200)
	if err := json.Unmarshal(details.Body.Bytes(), &result); err != nil || result.Payment.Status != "paid" || result.Payment.UPITransaction == nil ||
		result.Payment.UPITransaction.Reference != newRef || strings.Contains(details.Body.String(), "upi://pay?") {
		t.Fatalf("direct admin payment verification: %s", details.Body)
	}

	call("POST", path+"/increment", `{"quantity":1}`, 204)
	body = fmt.Sprintf(`{"address_id":%d,"method":"cod","idempotency_key":%q}`, a.ID, "executive-cash-"+suffix)
	resultOrder := call("POST", "/api/checkout", body, 200)
	var cashOrder models.Order
	if err := json.Unmarshal(resultOrder.Body.Bytes(), &cashOrder); err != nil || cashOrder.ID == 0 {
		t.Fatalf("cash order: %s", resultOrder.Body)
	}
	cashPath := fmt.Sprintf("/api/delivery-executive/orders/%d", cashOrder.ID)
	cashAdmin := fmt.Sprintf("/api/admin/orders/%d", cashOrder.ID)
	call("PUT", cashPath+"/cash-payment", "", 403)
	cookie = executiveCookie
	call("PUT", cashPath+"/cash-payment", "", 404)
	call("PUT", cashPath+"/status", `{"status":"shipped"}`, 404)
	call("PUT", fmt.Sprintf("/api/delivery-executive/orders/%d/cash-payment", paidOrder.ID), "", 409)
	cookie = adminCookie
	call("PUT", cashAdmin+"/status", `{"status":"confirmed"}`, 200)
	call("PUT", cashAdmin+"/status", `{"status":"packed"}`, 200)
	call("PUT", cashAdmin+"/delivery-executive", assignment, 204)
	cookie = executiveCookie
	call("PUT", cashPath+"/cash-payment", "", 409)
	call("PUT", cashPath+"/status", `{"status":"shipped"}`, 200)
	call("PUT", cashPath+"/status", `{"status":"delivered"}`, 409)
	cookie = executiveCookie
	call("PUT", cashPath+"/cash-payment", "", 200)
	call("PUT", cashPath+"/cash-payment", "", 200)
	queue := call("GET", "/api/delivery-executive/orders", "", 200)
	var assigned struct {
		Items []struct {
			ID            uint64 `json:"id"`
			Status        string `json:"status"`
			PaymentStatus string `json:"payment_status"`
		}
	}
	if err := json.Unmarshal(queue.Body.Bytes(), &assigned); err != nil || len(assigned.Items) == 0 ||
		assigned.Items[0].ID != cashOrder.ID || assigned.Items[0].Status != "shipped" || assigned.Items[0].PaymentStatus != "paid" {
		t.Fatalf("cash verification should keep delivery status while showing paid: %s", queue.Body)
	}
	call("PUT", cashAdmin+"/cash-payment", `{"status":"pending"}`, 403)
	cookie = adminCookie
	call("PUT", cashAdmin+"/cash-payment", `{"status":"pending"}`, 200)
	cookie = executiveCookie
	call("PUT", cashPath+"/cash-payment", "", 409)
	queue = call("GET", "/api/delivery-executive/orders", "", 200)
	if !strings.Contains(queue.Body.String(), `"can_mark_payment":false`) {
		t.Fatalf("admin payment correction did not lock the executive action: %s", queue.Body)
	}
	cookie = adminCookie
	call("PUT", cashAdmin+"/cash-payment", `{"status":"paid"}`, 200)
	cookie = executiveCookie
	call("PUT", cashPath+"/status", `{"status":"delivered"}`, 200)
	cookie = customerCookie
	cashReceipt := call("GET", fmt.Sprintf("/api/orders/%d/payment", cashOrder.ID), "", 200)
	if !strings.Contains(cashReceipt.Body.String(), `"Status":"paid"`) {
		t.Fatalf("customer did not see paid COD: %s", cashReceipt.Body)
	}
	var refunds []models.Refund
	if e = db.Where("return_request_id = ?", ret.ID).Find(&refunds).Error; e != nil {
		t.Fatal(e)
	}
	if len(refunds) != 1 || refunds[0].Status != "completed" || refunds[0].AmountPaise != 10000 {
		t.Fatalf("unexpected refunds: %+v", refunds)
	}
}

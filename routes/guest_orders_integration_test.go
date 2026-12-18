package routes

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/config"
	"github.com/SamyakNaranje/E-Commerce-Application/controllers"
	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/SamyakNaranje/E-Commerce-Application/services"
	"github.com/gin-gonic/gin"
)

func TestGuestCheckoutTrackingAndHandover(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("dedicated test database required")
	}
	t.Setenv("JWT_SECRET", "integration-test-secret-not-for-production")
	t.Setenv("COOKIE_SECURE", "false")
	t.Setenv("APP_ORIGIN", "http://example.com")
	t.Setenv("DELIVERY_ALLOWED_PIN", "442001")
	t.Setenv("DELIVERY_ALLOWED_CITY", "Wardha")
	t.Setenv("DELIVERY_SHOP_LAT", "20.745")
	t.Setenv("DELIVERY_SHOP_LON", "78.602")
	db, err := config.OpenMySQL(dsn)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	if err := config.Migrate(db); err != nil {
		t.Fatal(err)
	}
	type sms struct {
		phone, code string
		order       models.Order
		payment     models.Payment
	}
	sent := make(chan sms, 4)
	checkoutCodes := make(chan sms, 4)
	router := gin.New()
	register(router, db, controllers.GuestOrders{
		DB: db,
		SendCheckoutOTP: func(_ context.Context, phone, code string, _ time.Time) error {
			checkoutCodes <- sms{phone: phone, code: code}
			return nil
		},
		SendOTP: func(_ context.Context, phone, code string, order models.Order, payment models.Payment, _ time.Time) error {
			sent <- sms{phone: phone, code: code, order: order, payment: payment}
			return nil
		},
	})
	call := func(method, path, body, cookie string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://example.com")
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w
	}
	responseCookie := func(w *httptest.ResponseRecorder) string {
		t.Helper()
		cookies := w.Result().Cookies()
		if len(cookies) != 1 || !cookies[0].HttpOnly {
			t.Fatal("expected one HTTP-only cookie")
		}
		return cookies[0].Name + "=" + cookies[0].Value
	}
	create := func(record any) {
		t.Helper()
		if err := db.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	suffix := fmt.Sprint(time.Now().UnixNano())
	cat := models.Category{Name: "Guest test " + suffix}
	create(&cat)
	product := models.Product{CategoryID: cat.ID, Name: "Guest order product", SKU: "guest-" + suffix, PricePaise: 10000, MRPPaise: 15000}
	create(&product)
	create(&models.Inventory{ProductID: product.ID, Quantity: 5})
	area := models.DeliveryArea{PostalCode: "442001", Active: true}
	if err := db.Where("postal_code = ?", area.PostalCode).Assign(area).FirstOrCreate(&area).Error; err != nil {
		t.Fatal(err)
	}
	const phone = "9876543210"
	const wrongPhone = "9876543211"
	checkoutURL := "/api/guest/checkout"
	place := func(key, mobile, location string) string {
		return fmt.Sprintf(`{"recipient":"Guest shopper","phone":%q,"city":"Wardha","postal_code":"442001","fulfillment":"delivery","method":"cod","idempotency_key":%q,"items":[{"product_id":%d,"quantity":1}],%s}`, mobile, key, product.ID, location)
	}
	firstKey := fmt.Sprintf("%032x", time.Now().UnixNano())
	secondKey := fmt.Sprintf("%032x", time.Now().UnixNano()+1)
	requestCheckoutOTP := func(key, mobile string) string {
		t.Helper()
		request := fmt.Sprintf(`{"phone":%q,"idempotency_key":%q}`, mobile, key)
		call("POST", checkoutURL+"/otp/request", request, "", 202)
		message := <-checkoutCodes
		if message.phone != mobile || len(message.code) != 6 {
			t.Fatal("checkout OTP must be sent to the supplied mobile")
		}
		return message.code
	}
	verifyCheckoutOTP := func(key, mobile, code string, want int) {
		t.Helper()
		call("POST", checkoutURL+"/otp/verify", fmt.Sprintf(`{"phone":%q,"idempotency_key":%q,"code":%q}`, mobile, key, code), "", want)
	}
	pinned := place(firstKey, phone, `"latitude":20.745,"longitude":78.602`)
	call("POST", checkoutURL, strings.Replace(pinned, phone, "987654321x", 1), "", 400)
	call("POST", checkoutURL, pinned, "", 401)
	code := requestCheckoutOTP(firstKey, phone)
	var checkoutChallenge models.GuestOrder
	if err := db.First(&checkoutChallenge, "`key` = ?", fmt.Sprintf("%x", sha256.Sum256([]byte(firstKey)))).Error; err != nil || checkoutChallenge.CheckoutOTPDigest == code || checkoutChallenge.CheckoutOTPExpiresAt == nil {
		t.Fatal("checkout OTP must be stored as a timed digest")
	}
	if err := db.Model(&checkoutChallenge).Update("checkout_otp_expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	verifyCheckoutOTP(firstKey, phone, code, 401)
	if err := db.Model(&checkoutChallenge).Update("checkout_otp_expires_at", time.Now().Add(time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	call("POST", checkoutURL, pinned, "", 401)
	call("POST", checkoutURL, strings.Replace(pinned, `"method":"cod"`, `"method":"upi"`, 1), "", 401)
	verifyCheckoutOTP(firstKey, wrongPhone, code, 401)
	wrongCheckoutCode := "000000"
	if code == wrongCheckoutCode {
		wrongCheckoutCode = "111111"
	}
	verifyCheckoutOTP(firstKey, phone, wrongCheckoutCode, 401)
	call("POST", checkoutURL, pinned, "", 401)
	verifyCheckoutOTP(firstKey, phone, code, 200)
	if err := db.Model(&checkoutChallenge).Update("checkout_verified_until", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	call("POST", checkoutURL, pinned, "", 401)
	if err := db.Model(&checkoutChallenge).Update("checkout_verified_until", time.Now().Add(time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	call("POST", checkoutURL, strings.Replace(pinned, phone, wrongPhone, 1), "", 401)
	call("POST", checkoutURL, strings.Replace(pinned, "20.745", "24.745", 1), "", 409)
	w := call("POST", checkoutURL, pinned, "", 200)
	paymentCookie := responseCookie(w)
	var order models.Order
	if err := json.Unmarshal(w.Body.Bytes(), &order); err != nil || order.ID == 0 || order.TotalPaise != 14000 {
		t.Fatalf("unexpected guest receipt: %s", w.Body)
	}
	w = call("POST", checkoutURL, pinned, "", 200)
	var retry models.Order
	if err := json.Unmarshal(w.Body.Bytes(), &retry); err != nil || retry.ID != order.ID {
		t.Fatalf("guest checkout retry placed a different order: %s", w.Body)
	}
	otherCheckout := place(secondKey, wrongPhone, `"line":"Test street"`)
	call("POST", checkoutURL, otherCheckout, "", 401)
	verifyCheckoutOTP(secondKey, wrongPhone, requestCheckoutOTP(secondKey, wrongPhone), 200)
	w = call("POST", checkoutURL, otherCheckout, "", 200)
	var other models.Order
	if err := json.Unmarshal(w.Body.Bytes(), &other); err != nil || other.ID == order.ID {
		t.Fatalf("guest address checkout failed: %s", w.Body)
	}
	var stock models.Inventory
	if err := db.First(&stock, "product_id = ?", product.ID).Error; err != nil || stock.Quantity != 3 {
		t.Fatalf("guest orders did not adjust stock exactly once: %d (%v)", stock.Quantity, err)
	}
	if err := db.Preload("User").First(&order, order.ID).Error; err != nil || order.User.Active || !order.User.Guest || order.User.LoginPhone != nil || order.User.Email != nil {
		t.Fatal("guest order must have an inactive, non-login owner")
	}
	type orderText struct{ phone, message, id string }
	var orderTexts []orderText
	var registeredOrder models.Order
	smsWorker := services.OrderEventSMS{DB: db, Send: func(_ context.Context, phone, message, id string, sendBy time.Time) error {
		if id == "" || !sendBy.After(time.Now()) {
			t.Fatal("invalid order SMS delivery envelope")
		}
		orderTexts = append(orderTexts, orderText{phone, message, id})
		return nil
	}}
	processOrderTexts := func() {
		t.Helper()
		worker := smsWorker
		worker.DB = db.Where("order_event_sms.order_id IN ?", []uint64{order.ID, other.ID, registeredOrder.ID})
		if err := worker.ProcessPending(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	assertOrderText := func(mobile, message string) {
		t.Helper()
		matches := 0
		for _, text := range orderTexts {
			if text.phone == mobile && text.message == message {
				matches++
			}
		}
		if matches != 1 {
			t.Fatalf("expected exactly one matching order message, got %d", matches)
		}
	}
	processOrderTexts()
	if len(orderTexts) != 2 {
		t.Fatal("guest checkout should send only one placement SMS per order")
	}
	assertOrderText(phone, models.OrderGreeting("Guest", models.OrderPlacedMessage(order.ID)))
	assertOrderText(wrongPhone, models.OrderGreeting("Guest", models.OrderPlacedMessage(other.ID)))
	path := fmt.Sprintf("/api/guest/orders/%d", order.ID)
	call("GET", path, "", "", 401)
	call("GET", path, "", paymentCookie, 401)
	call("GET", path+"/invoice", "", paymentCookie, 401)
	call("GET", path+"/payment", "", paymentCookie, 200)
	call("GET", "/api/auth/me", "", paymentCookie, 401)
	requestBody := func(mobile string) string {
		return fmt.Sprintf(`{"order_id":%d,"phone":%q}`, order.ID, mobile)
	}
	verifyBody := func(mobile, code string) string {
		return fmt.Sprintf(`{"order_id":%d,"phone":%q,"code":%q}`, order.ID, mobile, code)
	}
	call("POST", "/api/guest/track/request", requestBody(wrongPhone), "", 202)
	var challenge models.GuestOrder
	if err := db.First(&challenge, "order_id = ?", order.ID).Error; err != nil || challenge.OTPExpiresAt != nil {
		t.Fatal("wrong mobile number must not issue a challenge")
	}
	call("POST", "/api/guest/track/request", requestBody(phone), "", 202)
	var message sms
	select {
	case message = <-sent:
		if message.phone != phone || len(message.code) != 6 {
			t.Fatal("wrong mobile number or SMS OTP format")
		}
		if message.order.ID != order.ID || message.order.ContactName != "Guest shopper" ||
			len(message.order.Items) != 1 || message.order.Items[0].ProductName != product.Name ||
			message.payment.Method != "cod" {
			t.Fatal("tracking SMS must use the matched order's saved items and payment method")
		}
	case <-time.After(time.Second):
		t.Fatal("tracking SMS was not dispatched")
	}
	call("POST", "/api/guest/track/request", requestBody(phone), "", 202)
	if err := db.First(&challenge, "order_id = ?", order.ID).Error; err != nil || challenge.OTPDigest == message.code {
		t.Fatal("tracking OTP must be stored as a digest")
	}
	call("POST", "/api/guest/track/verify", verifyBody(wrongPhone, message.code), "", 401)
	wrongCode := "000000"
	if message.code == wrongCode {
		wrongCode = "111111"
	}
	call("POST", "/api/guest/track/verify", verifyBody(phone, wrongCode), "", 401)
	w = call("POST", "/api/guest/track/verify", verifyBody(phone, message.code), "", 204)
	trackingCookie := responseCookie(w)
	call("GET", path+"/invoice", "", trackingCookie, 409)
	call("GET", fmt.Sprintf("/api/guest/orders/%d/invoice", other.ID), "", trackingCookie, 401)
	call("POST", "/api/guest/track/verify", verifyBody(phone, message.code), "", 401)
	call("GET", fmt.Sprintf("/api/guest/orders/%d", other.ID), "", trackingCookie, 401)
	w = call("GET", path, "", trackingCookie, 200)
	if !strings.Contains(w.Body.String(), "Guest order product") || !strings.Contains(w.Body.String(), models.OrderGreeting("Guest", models.OrderPlacedMessage(order.ID))) {
		t.Fatalf("missing order details or notification: %s", w.Body)
	}

	var track struct {
		DeliveryOTP struct{ Code string } `json:"delivery_otp"`
	}

	if strings.Contains(w.Body.String(), `"delivery_otp"`) {
		t.Fatal("guest tracking revealed a delivery code or notification before the request")
	}

	auth := services.Auth{DB: db}
	adminEmail, execEmail := "guest-admin-"+suffix+"@example.invalid", "guest-exec-"+suffix+"@example.invalid"
	const password = "Checkout9!"
	if err := auth.RegisterAdministrator("Guest test admin", adminEmail, password); err != nil {
		t.Fatal(err)
	}
	if err := auth.RegisterDeliveryExecutive("Guest test executive", execEmail, "guest"+suffix, password); err != nil {
		t.Fatal(err)
	}
	login := func(email string) string {
		return responseCookie(call("POST", "/api/auth/login", fmt.Sprintf(`{"email":%q,"password":%q}`, email, password), "", 200))
	}
	admin := login(adminEmail)
	exec := login(execEmail)
	adminPath := fmt.Sprintf("/api/admin/orders/%d", order.ID)
	execPath := fmt.Sprintf("/api/delivery-executive/orders/%d", order.ID)
	w = call("GET", "/api/admin/orders", "", admin, 200)
	if !strings.Contains(w.Body.String(), `"customer_is_guest":true`) || !strings.Contains(w.Body.String(), "Guest shopper") {
		t.Fatal("guest order missing from the admin order queue")
	}
	if !strings.Contains(w.Body.String(), `"delivery_latitude":20.745`) ||
		!strings.Contains(w.Body.String(), `"delivery_map_address":"Test street, Wardha, 442001"`) {
		t.Fatal("admin must see both the shared map coordinates and the typed address before assignment")
	}
	call("PUT", adminPath+"/status", `{"status":"confirmed"}`, admin, 200)
	call("PUT", adminPath+"/status", `{"status":"packed"}`, admin, 200)
	w = call("GET", "/api/delivery-executive/orders", "", exec, 200)
	if strings.Contains(w.Body.String(), `"delivery_latitude"`) || strings.Contains(w.Body.String(), phone) {
		t.Fatal("unassigned executives must not receive the customer location")
	}
	var assignedExecutive models.User
	if err := db.Where("email = ?", execEmail).First(&assignedExecutive).Error; err != nil {
		t.Fatal(err)
	}
	call("PUT", adminPath+"/delivery-executive", fmt.Sprintf(`{"executive_id":%d}`, assignedExecutive.ID), admin, 204)
	w = call("GET", "/api/delivery-executive/orders", "", exec, 200)
	if strings.Contains(w.Body.String(), `"delivery_latitude"`) || strings.Contains(w.Body.String(), `"delivery_map_address"`) {
		t.Fatal("the Google Maps destination must stay hidden until the executive accepts")
	}
	call("PUT", execPath+"/accept", "", exec, 204)
	w = call("GET", "/api/delivery-executive/orders", "", exec, 200)
	if !strings.Contains(w.Body.String(), `"delivery_latitude":20.745`) ||
		!strings.Contains(w.Body.String(), phone) || !strings.Contains(w.Body.String(), `"guest_order":true`) {
		t.Fatal("assigned executive did not receive the guest delivery details")
	}
	call("PUT", execPath+"/status", `{"status":"shipped"}`, exec, 200)
	call("POST", execPath+"/handover", `{"cash_received":true}`, exec, 409)
	call("POST", execPath+"/handover/verify", `{"code":"1234"}`, exec, 409)
	call("PUT", execPath+"/handover-code", "", exec, 200)
	call("PUT", execPath+"/handover-code", "", exec, 200)
	w = call("GET", path, "", trackingCookie, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &track); err != nil || len(track.DeliveryOTP.Code) != 4 ||
		!strings.Contains(w.Body.String(), `"kind":"delivery_otp"`) {
		t.Fatal("requested OTP and notification must be visible in guest tracking")
	}
	handoverCode := track.DeliveryOTP.Code
	processOrderTexts()
	assertOrderText(phone, models.OrderGreeting("Guest", models.DeliveryOTPMessage(order.ID, handoverCode)))
	if len(orderTexts) != 3 {
		t.Fatal("repeated requests must not send another OTP")
	}
	var savedHandover models.DeliveryHandover
	if err := db.First(&savedHandover, "order_id = ?", order.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&savedHandover).Update("expires_at", time.Now().Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	call("GET", path, "", paymentCookie, 401)
	wrongDeliveryCode := "0000"
	if handoverCode == wrongDeliveryCode {
		wrongDeliveryCode = "1111"
	}
	for attempt := 0; attempt < 5; attempt++ {
		w = call("POST", execPath+"/handover/verify", fmt.Sprintf(`{"code":%q}`, wrongDeliveryCode), exec, 409)
		if !strings.Contains(w.Body.String(), `"code":"wrong_delivery_otp"`) {
			t.Fatal("wrong code must trigger the executive popup")
		}
	}
	call("POST", execPath+"/handover/verify", fmt.Sprintf(`{"code":%q}`, handoverCode), exec, 429)
	if err := db.Model(&savedHandover).Update("retry_after", time.Now().Add(-time.Second)).Error; err != nil {
		t.Fatal(err)
	}
	w = call("GET", path, "", trackingCookie, 200)
	if !strings.Contains(w.Body.String(), `"delivery_otp":{"code":"`+handoverCode+`"}`) {
		t.Fatal("delivery code changed or expired before handover")
	}
	call("POST", execPath+"/handover/verify", fmt.Sprintf(`{"code":%q}`, handoverCode), exec, 200)
	w = call("GET", path, "", trackingCookie, 200)
	if !strings.Contains(w.Body.String(), `"delivery_otp":{"code":"`+handoverCode+`"}`) {
		t.Fatal("delivery OTP must remain visible until delivery completes")
	}
	type receiptText struct{ phone, message, id string }
	var receiptTexts []receiptText
	receiptWorker := services.DeliveryReceiptSMS{DB: db, Send: func(_ context.Context, phone, message, id string, sendBy time.Time) error {
		if id == "" || !sendBy.After(time.Now()) {
			t.Fatal("delivery confirmation needs a message ID and a future deadline")
		}
		receiptTexts = append(receiptTexts, receiptText{phone, message, id})
		return nil
	}}
	processReceipts := func() {
		t.Helper()
		worker := receiptWorker
		worker.DB = db.Where("delivery_receipt_sms.order_id IN ?", []uint64{order.ID, other.ID, registeredOrder.ID})
		if err := worker.ProcessPending(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	processReceipts()
	if len(receiptTexts) != 0 {
		t.Fatal("verifying the OTP must not send a delivered message before handover")
	}
	// Older guest orders are still addressed using their original checkout number.
	if err := db.Model(&models.Order{}).Where("id = ?", order.ID).Update("delivery_phone", "").Error; err != nil {
		t.Fatal(err)
	}

	call("POST", execPath+"/handover", `{"cash_received":true}`, exec, 200)
	call("POST", execPath+"/handover", `{"cash_received":true}`, exec, 409)
	processReceipts()
	guestReceipt := models.OrderGreeting("Guest", models.DeliveryCompletedMessage(order.ID))
	if len(receiptTexts) != 1 || receiptTexts[0].phone != phone || receiptTexts[0].message != guestReceipt || receiptTexts[0].id == orderTexts[2].id {
		t.Fatal("guest delivery confirmation must use the checkout mobile, receipt message and distinct message ID")
	}
	w = call("GET", path, "", trackingCookie, 200)
	if strings.Contains(w.Body.String(), `"delivery_otp":{`) || !strings.Contains(w.Body.String(), `"Status":"delivered"`) ||
		!strings.Contains(w.Body.String(), `"Status":"paid"`) || !strings.Contains(w.Body.String(), guestReceipt) {
		t.Fatalf("incorrect result after guest handover: %s", w.Body)
	}
	if err := db.Model(&product).Update("mrp_paise", 19000).Error; err != nil {
		t.Fatal(err)
	}
	w = call("GET", path+"/invoice?format=design", "", trackingCookie, 200)
	if !strings.Contains(w.Body.String(), `"MRP":"150.00"`) || !strings.Contains(w.Body.String(), `"Customer":"Guest shopper"`) {
		t.Fatal("invoice must retain the original MRP and checkout name")
	}
	w = call("GET", path+"/invoice", "", trackingCookie, 200)
	if !strings.HasPrefix(w.Body.String(), "%PDF-") || !strings.Contains(w.Header().Get("Content-Disposition"), "Order Invoice for Guest shopper") {
		t.Fatal("guest invoice must download as a customer-named PDF")
	}

	const accountPhone = "9876543212"
	const deliveryPhone = "9876543213"
	customerEmail := "guest-test-customer-" + suffix + "@example.invalid"
	if err := auth.Register("Registered shopper", customerEmail, password, "", accountPhone, "retail"); err != nil {
		t.Fatal(err)
	}
	customer := login(customerEmail)
	w = call("POST", "/api/addresses", fmt.Sprintf(`{"recipient":"Delivery recipient","phone":%q,"line":"Account checkout street","city":"Wardha","postal_code":"442001"}`, deliveryPhone), customer, 201)
	var address models.Address
	if err := json.Unmarshal(w.Body.Bytes(), &address); err != nil || address.ID == 0 {
		t.Fatal("registered customer delivery address missing")
	}
	call("PUT", fmt.Sprintf("/api/cart/%d", product.ID), `{"quantity":1}`, customer, 204)
	w = call("POST", "/api/checkout", fmt.Sprintf(`{"address_id":%d,"method":"cod","idempotency_key":%q}`, address.ID, "account-"+suffix), customer, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &registeredOrder); err != nil || registeredOrder.ID == 0 {
		t.Fatal("registered customer order missing")
	}
	w = call("GET", "/api/orders/delivery-codes", "", customer, 200)
	var accountCodes struct {
		Items []struct {
			OrderID uint64 `json:"order_id"`
			Code    string
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &accountCodes); err != nil || len(accountCodes.Items) != 0 {
		t.Fatal("account order OTP must stay hidden before the executive requests it")
	}
	processOrderTexts()
	assertOrderText(deliveryPhone, models.OrderGreeting("Delivery", models.OrderPlacedMessage(registeredOrder.ID)))
	if len(orderTexts) != 4 {
		t.Fatal("account checkout must only send the placement message")
	}
	accountOrderPath := fmt.Sprintf("/api/admin/orders/%d", registeredOrder.ID)
	accountExecPath := fmt.Sprintf("/api/delivery-executive/orders/%d", registeredOrder.ID)
	call("PUT", accountOrderPath+"/status", `{"status":"confirmed"}`, admin, 200)
	call("PUT", accountOrderPath+"/status", `{"status":"packed"}`, admin, 200)
	call("PUT", accountExecPath+"/accept", "", exec, 204)
	call("PUT", accountExecPath+"/status", `{"status":"shipped"}`, exec, 200)
	call("PUT", accountExecPath+"/handover-code", "", exec, 200)
	w = call("GET", "/api/orders/delivery-codes", "", customer, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &accountCodes); err != nil || len(accountCodes.Items) != 1 ||
		accountCodes.Items[0].OrderID != registeredOrder.ID || len(accountCodes.Items[0].Code) != 4 {
		t.Fatal("account OTP must be visible only after request")
	}
	processOrderTexts()
	assertOrderText(deliveryPhone, models.OrderGreeting("Delivery", models.DeliveryOTPMessage(registeredOrder.ID, accountCodes.Items[0].Code)))

	call("POST", accountExecPath+"/handover/verify", fmt.Sprintf(`{"code":%q}`, accountCodes.Items[0].Code), exec, 200)
	call("POST", accountExecPath+"/handover", `{"cash_received":true}`, exec, 200)
	processReceipts()
	accountReceipt := models.OrderGreeting("Delivery", models.DeliveryCompletedMessage(registeredOrder.ID))
	if len(receiptTexts) != 2 || receiptTexts[1].phone != deliveryPhone || receiptTexts[1].message != accountReceipt {
		t.Fatal("account delivery confirmation must use the order delivery number instead of the login mobile")
	}
	w = call("GET", "/api/notifications", "", customer, 200)
	if !strings.Contains(w.Body.String(), accountReceipt) {
		t.Fatal("account customer must see the delivered confirmation in website notifications")
	}
	processReceipts()
	if len(receiptTexts) != 2 {
		t.Fatal("a completed order must send only one delivery confirmation")
	}
}

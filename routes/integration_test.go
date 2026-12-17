package routes

import (
	"github.com/SamyakNaranje/E-Commerce-Application/config"
	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestIntegrationAuth(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("dedicated test database required")
	}
	t.Setenv("JWT_SECRET", "integration-test-secret-not-for-production")
	t.Setenv("COOKIE_SECURE", "false")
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
	email := "integration@example.invalid"
	if e = db.Where("email = ?", email).Delete(&models.User{}).Error; e != nil {
		t.Fatal(e)
	}
	defer db.Where("email = ?", email).Delete(&models.User{})
	r := gin.New()
	Register(r, db)
	call := func(method, path, body string, cookie string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://example.com")
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	if w := call("GET", "/api/cart", "", ""); w.Code != 401 {
		t.Fatalf("anonymous cart: %d", w.Code)
	}
	if w := call("POST", "/api/auth/register", `{"name":"Integration","email":"integration@example.invalid","password":"Integration9!"}`, ""); w.Code != 201 {
		t.Fatalf("register: %d %s", w.Code, w.Body)
	}
	w := call("POST", "/api/auth/login", `{"email":"integration@example.invalid","password":"Integration9!"}`, "")
	if w.Code != 200 {
		t.Fatalf("login: %d %s", w.Code, w.Body)
	}
	cookies := w.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("missing session cookie")
	}
	cookie := cookies[0].Name + "=" + cookies[0].Value
	if w := call("GET", "/api/auth/me", "", cookie); w.Code != 200 {
		t.Fatalf("me: %d", w.Code)
	}
	if w := call("GET", "/api/admin/dashboard", "", cookie); w.Code != 403 {
		t.Fatalf("customer admin access: %d", w.Code)
	}
	var session models.LoginSession
	if err := db.Order("idle_until DESC").First(&session).Error; err != nil {
		t.Fatal(err)
	}
	login := `{"email":"integration@example.invalid","password":"Integration9!"}`
	other := call("POST", "/api/auth/login", login, "")
	if other.Code != 200 || len(other.Result().Cookies()) == 0 {
		t.Fatal("second device login failed")
	}
	otherCookie := other.Result().Cookies()[0].String()
	if err := db.Model(&session).Update("rotated_at", time.Now().Add(-6*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	renewed := call("POST", "/api/auth/activity", "", cookie)
	if renewed.Code != 204 || len(renewed.Result().Cookies()) == 0 {
		t.Fatalf("activity rotation: %d", renewed.Code)
	}
	replacement := renewed.Result().Cookies()[0]
	rotated := replacement.Name + "=" + replacement.Value
	if rotated == cookie {
		t.Fatal("activity did not rotate the credential")
	}
	if w := call("GET", "/api/auth/me", "", rotated); w.Code != 200 {
		t.Fatalf("rotated session rejected: %d", w.Code)
	}
	if err := db.Model(&session).Update("rotated_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if w := call("GET", "/api/auth/me", "", cookie); w.Code != 401 {
		t.Fatalf("superseded credential accepted: %d", w.Code)
	}
	if w := call("POST", "/api/auth/logout", "", rotated); w.Code != 200 {
		t.Fatalf("logout: %d", w.Code)
	}
	if w := call("GET", "/api/auth/me", "", rotated); w.Code != 401 {
		t.Fatalf("revoked credential accepted: %d", w.Code)
	}
	if w := call("GET", "/api/auth/me", "", otherCookie); w.Code != 200 {
		t.Fatalf("other device was logged out: %d", w.Code)
	}
	if err := db.Model(&models.LoginSession{}).Where("user_id = ?", session.UserID).Update("idle_until", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if w := call("GET", "/api/auth/me", "", otherCookie); w.Code != 401 || !strings.Contains(w.Body.String(), "session_inactive") {
		t.Fatalf("idle expiry: %d %s", w.Code, w.Body.String())
	}
	defer db.Where("user_id = ?", session.UserID).Delete(&models.LoginSession{})
}

package controllers

import (
	"errors"
	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/SamyakNaranje/E-Commerce-Application/services"
	"github.com/gin-gonic/gin"
	driver "github.com/go-sql-driver/mysql"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
)

type Auth struct{ Service services.Auth }
type credentials struct {
	Name          string `json:"name"`
	Email         string `json:"email"`
	Password      string `json:"password" binding:"required"`
	ProfileAvatar string `json:"profile_avatar"`
	Phone         string `json:"phone"`
	CustomerType  string `json:"customer_type"`
}

func (a Auth) Register(c *gin.Context) {
	var in credentials
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "Invalid registration details."})
		return
	}
	if strings.TrimSpace(in.Email) == "" && strings.TrimSpace(in.Phone) == "" {
		c.JSON(400, gin.H{"error": "Enter an email address or mobile number."})
		return
	}
	err := a.Service.Register(in.Name, in.Email, in.Password, in.ProfileAvatar, in.Phone, in.CustomerType)
	if errors.Is(err, services.ErrPasswordFormat) {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(400, gin.H{"error": "Registration failed. Check your name and contact details."})
		return
	}
	c.JSON(201, gin.H{"message": "registered"})
}
func (a Auth) CreateAdministrator(c *gin.Context) {
	var in credentials
	if c.ShouldBindJSON(&in) != nil || strings.TrimSpace(in.Email) == "" {
		c.JSON(400, gin.H{"error": "Enter the administrator’s name, email and password."})
		return
	}
	err := a.Service.RegisterAdministrator(in.Name, in.Email, in.Password)
	if errors.Is(err, services.ErrPasswordFormat) {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	var sqlErr *driver.MySQLError
	if errors.As(err, &sqlErr) {
		if sqlErr.Number == 1062 {
			c.JSON(409, gin.H{"error": "This email is already registered."})
			return
		}
		catalogError(c, err)
		return
	}
	if err != nil {
		c.JSON(400, gin.H{"error": "Enter a valid name and email address."})
		return
	}
	c.Status(201)
}

func cookie(c *gin.Context, value string, age int) {
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie("session", value, age, "/", "", os.Getenv("COOKIE_SECURE") != "false", true)
}
func (a Auth) Login(c *gin.Context) {
	var in credentials
	if c.ShouldBindJSON(&in) != nil || strings.TrimSpace(in.Email) == "" {
		c.JSON(400, gin.H{"error": "Enter your email, mobile number or staff username."})
		return
	}
	slog.Info("Login requested", "ip", c.ClientIP())
	token, age, err := a.Service.Login(in.Email, in.Password)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrInvalidLoginIdentifier):
			c.JSON(400, gin.H{"code": "invalid_login_identifier", "error": "Hey dear, even typos need a touch-up! Please enter a valid email, mobile number or staff username."})
		case errors.Is(err, services.ErrInvalidCredentials):
			slog.Warn("Login rejected", "ip", c.ClientIP(), "reason", "invalid credentials")
			c.JSON(401, gin.H{"code": "invalid_credentials", "error": "The login details are incorrect."})
		case errors.Is(err, services.ErrSecurityRateLimit):
			c.JSON(429, gin.H{"error": "Too many login attempts. Please try again later."})
		default:
			slog.Error("Unable to complete login", "ip", c.ClientIP())
			c.JSON(500, gin.H{"error": "Unable to log in. Please try again."})
		}
		return
	}
	cookie(c, token, age)
	c.JSON(200, gin.H{"message": "logged in"})
}
func (a Auth) Activity(c *gin.Context) {
	session := c.MustGet("login_session").(*models.LoginSession)
	claims := c.MustGet("session_claims").(*services.Claims)
	token, until, err := a.Service.RenewSession(c.Request.Context(), session.ID, claims.ID)
	if errors.Is(err, services.ErrSessionInactive) {
		c.JSON(401, gin.H{"error": "Due to inactivity, you have been logged out.", "code": "session_inactive"})
		return
	}
	if errors.Is(err, services.ErrInvalidSession) {
		c.JSON(401, gin.H{"error": "Invalid session."})
		return
	}
	if err != nil {
		c.JSON(503, gin.H{"error": "Unable to refresh the session. Please try again."})
		return
	}
	c.Header("X-Session-Idle-Until", strconv.FormatInt(until.UnixMilli(), 10))
	if token != "" {
		cookie(c, token, 0)
	}
	c.Status(http.StatusNoContent)
}
func (a Auth) Logout(c *gin.Context) {
	if raw, err := c.Cookie("session"); err == nil {
		userID, err := a.Service.RevokeSession(c.Request.Context(), raw)
		if err != nil && !errors.Is(err, services.ErrInvalidSession) {
			c.JSON(503, gin.H{"error": "Unable to log out. Please try again."})
			return
		}
		if userID != 0 {
			slog.Info("Account logged out", "user_id", userID, "reason", "manual")
		}
	}
	cookie(c, "", -1)
	c.JSON(200, gin.H{"message": "logged out"})
}
func (a Auth) Me(c *gin.Context) { v, _ := c.Get("user"); c.JSON(200, v) }

func (a Auth) ChangePassword(c *gin.Context) {
	var input struct {
		Current string `json:"current_password" binding:"required,max=72"`
		New     string `json:"new_password" binding:"required,max=72"`
	}
	if c.ShouldBindJSON(&input) != nil {
		c.JSON(400, gin.H{"error": "Enter both passwords."})
		return
	}
	user := c.MustGet("user").(models.User)
	if err := a.Service.ChangePassword(user.ID, input.Current, input.New); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	cookie(c, "", -1)
	slog.Info("Account password changed", "user_id", user.ID, "role", user.Role)
	c.Status(http.StatusNoContent)
}

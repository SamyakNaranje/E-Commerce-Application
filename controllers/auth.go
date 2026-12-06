package controllers

import (
 "errors"
 "net/http"
 "log/slog"
 "os"
 "strconv"
 "strings"
 "github.com/gin-gonic/gin"
 "github.com/SamyakNaranje/E-Commerce-Application/models"
 "github.com/SamyakNaranje/E-Commerce-Application/services"
)
type Auth struct { Service services.Auth }
type credentials struct {
 Name string `json:"name"`
 Email string `json:"email"`
 Password string `json:"password" binding:"required"`
 ProfileAvatar string `json:"profile_avatar"`
 Phone string `json:"phone"`
 CustomerType string `json:"customer_type"`
}
func (a Auth) Register(c *gin.Context){
 var in credentials
 if c.ShouldBindJSON(&in)!=nil {c.JSON(400,gin.H{"error":"Invalid registration details."});return}
 if strings.TrimSpace(in.Email)=="" && strings.TrimSpace(in.Phone)=="" {c.JSON(400,gin.H{"error":"Enter an email address or mobile number."});return}
 err:=a.Service.Register(in.Name,in.Email,in.Password,in.ProfileAvatar,in.Phone,in.CustomerType)
 if err!=nil {c.JSON(400,gin.H{"error":"Registration failed. Check your details and password requirements."});return}
 c.JSON(201,gin.H{"message":"registered"})
}
func cookie(c *gin.Context,value string,age int){
 c.SetSameSite(http.SameSiteStrictMode)
 c.SetCookie("session",value,age,"/","",os.Getenv("COOKIE_SECURE")!="false",true)
}
func (a Auth) Login(c *gin.Context){
 var in credentials
 if c.ShouldBindJSON(&in)!=nil || strings.TrimSpace(in.Email)=="" {c.JSON(400,gin.H{"error":"Enter your email or mobile number."});return}
 slog.Info("Login requested","ip",c.ClientIP())
 token,age,err:=a.Service.Login(in.Email,in.Password)
 if err!=nil {
  switch {
  case errors.Is(err,services.ErrAccountNotRegistered):
   slog.Warn("Login rejected","ip",c.ClientIP(),"reason","account not registered")
   c.JSON(401,gin.H{"code":"account_not_registered","error":"Account is not registered."})
  case errors.Is(err,services.ErrInvalidLoginIdentifier):
   c.JSON(400,gin.H{"code":"invalid_login_identifier","error":"Hey dear, even typos need a touch-up! Please enter a valid email address or mobile number."})
  case errors.Is(err,services.ErrInvalidCredentials):
   slog.Warn("Login rejected","ip",c.ClientIP(),"reason","invalid credentials")
   c.JSON(401,gin.H{"code":"invalid_credentials","error":"Email, mobile number or password is incorrect."})
  default:
   slog.Error("Unable to complete login","ip",c.ClientIP())
   c.JSON(500,gin.H{"error":"Unable to log in. Please try again."})
  }
  return
 }
 cookie(c,token,age);c.JSON(200,gin.H{"message":"logged in"})
}
func (a Auth) Activity(c *gin.Context) {
 claims:=c.MustGet("session_claims").(*services.Claims)
 user:=c.MustGet("user").(models.User)
 token,age,err:=claims.RefreshActivity(user.Role)
 if err!=nil {c.JSON(401,gin.H{"error":"invalid session"});return}
 c.Header("X-Session-Idle-Until",strconv.FormatInt(claims.IdleUntil(user.Role).UnixMilli(),10))
 cookie(c,token,age)
 c.Status(http.StatusNoContent)
}
func (a Auth) Logout(c *gin.Context){
 if raw,err:=c.Cookie("session");err==nil {
  if user,_,err:=a.Service.Verify(raw);err==nil {
   c.Set("user",user)
   slog.Info("Account logged out","user_id",user.ID,"role",user.Role,"reason","manual")
  }
 }
 cookie(c,"",-1)
 c.JSON(200,gin.H{"message":"logged out"})
}
func (a Auth) Me(c *gin.Context){v,_:=c.Get("user");c.JSON(200,v)}

func (a Auth) ChangePassword(c *gin.Context) {
 var input struct {
  Current string `json:"current_password" binding:"required,max=72"`
  New string `json:"new_password" binding:"required,max=72"`
 }
 if c.ShouldBindJSON(&input)!=nil {c.JSON(400,gin.H{"error":"Enter both passwords."});return}
 user:=c.MustGet("user").(models.User)
 if err:=a.Service.ChangePassword(user.ID,input.Current,input.New);err!=nil {c.JSON(400,gin.H{"error":err.Error()});return}
 cookie(c,"",-1)
 slog.Info("Account password changed","user_id",user.ID,"role",user.Role)
 c.Status(http.StatusNoContent)
}

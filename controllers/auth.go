package controllers

import (
 "net/http"
 "log/slog"
 "os"
 "strconv"
 "github.com/gin-gonic/gin"
 "github.com/SamyakNaranje/E-Commerce-Application/models"
 "github.com/SamyakNaranje/E-Commerce-Application/services"
)
type Auth struct { Service services.Auth }
type credentials struct {
 Name string `json:"name"`
 Email string `json:"email" binding:"required"`
 Password string `json:"password" binding:"required"`
}
func (a Auth) Register(c *gin.Context){
 var in credentials
 if c.ShouldBindJSON(&in)!=nil || a.Service.Register(in.Name,in.Email,in.Password)!=nil {c.JSON(400,gin.H{"error":"registration failed"});return}
 c.JSON(201,gin.H{"message":"registered"})
}
func cookie(c *gin.Context,value string,age int){
 c.SetSameSite(http.SameSiteStrictMode)
 c.SetCookie("session",value,age,"/","",os.Getenv("COOKIE_SECURE")!="false",true)
}
func (a Auth) Login(c *gin.Context){
 var in credentials
 if c.ShouldBindJSON(&in)!=nil {c.JSON(400,gin.H{"error":"invalid request"});return}
 slog.Info("Login requested","ip",c.ClientIP())
 token,age,err:=a.Service.Login(in.Email,in.Password)
 if err!=nil {slog.Warn("authentication failed","ip",c.ClientIP());c.JSON(401,gin.H{"error":"login failed"});return}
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

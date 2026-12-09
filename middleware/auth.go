package middleware

import (
 "errors"
 "log/slog"
 "net/http"
 "strconv"
 "os"
 "github.com/gin-gonic/gin"
 "github.com/SamyakNaranje/E-Commerce-Application/services"
 "github.com/SamyakNaranje/E-Commerce-Application/models"
)
func Authenticate(a services.Auth) gin.HandlerFunc {
 return func(c *gin.Context){
  raw,err:=c.Cookie("session")
  if err!=nil {c.AbortWithStatusJSON(http.StatusUnauthorized,gin.H{"error":"login required"});return}
  u,claims,session,err:=a.Verify(c.Request.Context(),raw)
  if errors.Is(err,services.ErrSessionInactive) {
   c.SetSameSite(http.SameSiteStrictMode)
   c.SetCookie("session","",-1,"/","",os.Getenv("COOKIE_SECURE")!="false",true)
   slog.Info("Account logged out","user_id",u.ID,"role",u.Role,"reason","inactivity")
   c.AbortWithStatusJSON(http.StatusUnauthorized,gin.H{"error":"Due to inactivity, you have been logged out.","code":"session_inactive"});return
  }
  if errors.Is(err,services.ErrInvalidSession) {c.AbortWithStatusJSON(http.StatusUnauthorized,gin.H{"error":"invalid session"});return}
  if err!=nil {c.AbortWithStatusJSON(http.StatusServiceUnavailable,gin.H{"error":"unable to verify session"});return}
  c.Header("X-Session-Idle-Until",strconv.FormatInt(session.IdleUntil.UnixMilli(),10))
  c.Set("user",u);c.Set("session_claims",claims);c.Set("login_session",session);c.Next()
 }
}
func Admin(c *gin.Context){
 v,ok:=c.Get("user");u,valid:=v.(models.User)
 if !ok || !valid || u.Role!="admin" {c.AbortWithStatusJSON(http.StatusForbidden,gin.H{"error":"admin required"});return}
 c.Next()
}


func DeliveryExecutive(c *gin.Context) {
 if c.MustGet("user").(models.User).Role!="delivery_executive" {
  c.AbortWithStatusJSON(http.StatusForbidden,gin.H{"error":"delivery executive required"})
  return
 }
 c.Next()
}

func ShoppingAccount(c *gin.Context) {
 if c.MustGet("user").(models.User).Role=="delivery_executive" {
  c.AbortWithStatusJSON(http.StatusForbidden,gin.H{"error":"shopping account required"})
  return
 }
 c.Next()
}

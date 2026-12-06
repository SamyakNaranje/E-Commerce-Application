package services

import (
 "errors"
 "log/slog"
 "unicode"
 "strings"
 "net/mail"
 "time"
 "os"
 "context"
 "github.com/golang-jwt/jwt/v5"
 "golang.org/x/crypto/bcrypt"
 "gorm.io/gorm"
 "github.com/SamyakNaranje/E-Commerce-Application/models"
)

type Auth struct { DB *gorm.DB }
const AdminIdleTimeout = 10 * time.Minute
const CustomerIdleTimeout = 30 * time.Minute

var ErrSessionInactive = errors.New("session expired due to inactivity")

type Claims struct {
 UserID uint64 `json:"uid"`
 Activity *jwt.NumericDate `json:"activity,omitempty"`
 AdminActivity *jwt.NumericDate `json:"admin_activity,omitempty"`
 jwt.RegisteredClaims
}
func secret() ([]byte,error) {
 s:=os.Getenv("JWT_SECRET")
 if len(s)<32 { return nil,errors.New("JWT_SECRET must be at least 32 bytes") }
 return []byte(s),nil
}
func strongPassword(p string)bool{
 if len(p)<12||len(p)>72{return false}
 var upper,lower,digit,symbol bool
 for _,r:=range p{if unicode.IsControl(r){return false};upper=upper||unicode.IsUpper(r);lower=lower||unicode.IsLower(r);digit=digit||unicode.IsDigit(r);symbol=symbol||unicode.IsPunct(r)||unicode.IsSymbol(r)}
 return upper&&lower&&digit&&symbol
}
func (a Auth) Register(name,email,password string) error {
 email=strings.ToLower(strings.TrimSpace(email))
 name=strings.TrimSpace(name)
 addr,err:=mail.ParseAddress(email)
 if err!=nil || addr.Address!=email || len(email)>254 || len(name)==0 || len(name)>120 || !strongPassword(password) { return errors.New("invalid registration") }
 hash,err:=bcrypt.GenerateFromPassword([]byte(password),bcrypt.DefaultCost)
 if err!=nil{return err}
 user:=models.User{Name:name,Email:email,PasswordHash:string(hash),Role:"customer",Active:true}
 if err:=a.DB.Create(&user).Error;err!=nil{return err}
 slog.Info("Customer account created","user_id",user.ID,"role",user.Role)
 return nil
}
func (a Auth) Login(email,password string)(string,int,error){
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 var u models.User
 if len(email)>254 || len(password)==0 || len(password)>72 || a.DB.WithContext(ctx).Where("email = ?",strings.ToLower(strings.TrimSpace(email))).First(&u).Error!=nil || !u.Active || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash),[]byte(password))!=nil {return "",0,errors.New("invalid credentials")}
 claims:=Claims{UserID:u.ID,RegisteredClaims:jwt.RegisteredClaims{Issuer:"ecommerce"}}
 token,age,err:=claims.RefreshActivity(u.Role)
 if err==nil{slog.Info("Account logged in","user_id",u.ID,"role",u.Role)}
 return token,age,err
}
func (a Auth) Verify(raw string)(models.User,*Claims,error){
 var u models.User
 key,err:=secret();if err!=nil{return u,nil,err}
 if len(raw)>4096{return u,nil,errors.New("invalid token")}
 claims:=&Claims{}
 token,err:=jwt.ParseWithClaims(raw,claims,func(t *jwt.Token)(interface{},error){return key,nil},jwt.WithValidMethods([]string{"HS256"}),jwt.WithIssuer("ecommerce"),jwt.WithExpirationRequired(),jwt.WithIssuedAt())
 if err!=nil || !token.Valid || claims.UserID==0{return u,nil,errors.New("invalid token")}
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 err=a.DB.WithContext(ctx).First(&u,claims.UserID).Error
 if err!=nil || !u.Active{return u,nil,errors.New("inactive account")}
 if !time.Now().Before(claims.IdleUntil(u.Role)) {
  return u,nil,ErrSessionInactive
 }
 return u,claims,nil
}

func (claims Claims) IdleUntil(role string) time.Time {
 activity:=claims.Activity
 if activity==nil && role=="admin" {activity=claims.AdminActivity}
 if activity==nil {activity=claims.IssuedAt}
 if activity==nil {return time.Time{}}
 if role=="admin" {return activity.Add(AdminIdleTimeout)}
 return activity.Add(CustomerIdleTimeout)
}

func (claims *Claims) RefreshActivity(role string) (string,int,error) {
 key,err:=secret()
 if err!=nil {return "",0,err}
 now:=time.Now()
 claims.Activity=jwt.NewNumericDate(now)
 claims.IssuedAt=claims.Activity
 // Keep the signed cookie briefly after idle expiry so the browser can show why it logged out.
 claims.ExpiresAt=jwt.NewNumericDate(claims.IdleUntil(role).Add(time.Minute))
 token,err:=jwt.NewWithClaims(jwt.SigningMethodHS256,claims).SignedString(key)
 return token,int(claims.ExpiresAt.Sub(now).Seconds())+1,err
}

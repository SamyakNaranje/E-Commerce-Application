package services

import (
 "errors"
 "regexp"
 "log/slog"
 "strings"
 "net/mail"
 "time"
 "context"
 "golang.org/x/crypto/bcrypt"
 "gorm.io/gorm"
 "github.com/SamyakNaranje/E-Commerce-Application/models"
)

type Auth struct { DB *gorm.DB }

var ErrAccountNotRegistered = errors.New("account is not registered")
var ErrInvalidLoginIdentifier = errors.New("invalid login identifier")
var ErrInvalidCredentials = errors.New("invalid credentials")
var ErrPasswordFormat = errors.New("Use 6 to 15 characters including uppercase, lowercase, a digit and one of @ # $ % & !. Spaces are not allowed.")

var passwordPattern=regexp.MustCompile("^[A-Za-z0-9@#$%&!]{6,15}$")

func validNewPassword(password string)bool{
 if !passwordPattern.MatchString(password){return false}
 var upper,lower,digit,symbol bool
 for _,ch:=range password{
  switch {
  case ch>='A' && ch<='Z': upper=true
  case ch>='a' && ch<='z': lower=true
  case ch>='0' && ch<='9': digit=true
  default: symbol=true
  }
 }
 return upper && lower && digit && symbol
}
func ValidProfileAvatar(value string) bool {
 return value=="" || value=="male" || value=="female"
}

var mobilePattern=regexp.MustCompile("^[6-9][0-9]{9}$")
var usernamePattern=regexp.MustCompile("^[a-z][a-z0-9_-]{2,31}$")

func validEmail(email string) bool {
 if len(email)>254{return false}
 address,err:=mail.ParseAddress(email)
 return err==nil && address.Address==email
}

func (a Auth) Register(name,email,password,avatar,phone,customerType string) error {
 return a.register(name,email,password,avatar,phone,customerType,"customer","")
}

func (a Auth) RegisterDeliveryExecutive(name,email,username,password string) error {
 username=strings.ToLower(strings.TrimSpace(username))
 if !usernamePattern.MatchString(username) {return ErrInvalidLoginIdentifier}
 return a.register(name,email,password,"","","retail","delivery_executive",username)
}

func (a Auth) RegisterAdministrator(name,email,password string) error {
 return a.register(name,email,password,"","","retail","admin","")
}

func (a Auth) register(name,email,password,avatar,phone,customerType,role,username string) error {
 phone=strings.TrimSpace(phone)
 if customerType=="" {customerType="retail"}
 if (phone!="" && !mobilePattern.MatchString(phone)) || (customerType!="retail" && customerType!="wholesale") {return errors.New("invalid registration details")}
 if !ValidProfileAvatar(avatar) {return errors.New("invalid profile avatar")}
 email=strings.ToLower(strings.TrimSpace(email))
 name=strings.TrimSpace(name)
 if (email=="" && phone=="" && username=="") || len(name)==0 || len(name)>120 {return errors.New("invalid registration")}
 if !validNewPassword(password) {return ErrPasswordFormat}
 if email!="" && !validEmail(email) {return errors.New("invalid email address")}
 hash,err:=bcrypt.GenerateFromPassword([]byte(password),bcrypt.DefaultCost)
 if err!=nil{return err}
 user:=models.User{Name:name,PasswordHash:string(hash),Role:role,Active:true,ProfileAvatar:avatar,Phone:phone,CustomerType:customerType}
 if email!="" {user.Email=&email}
 if phone!="" {user.LoginPhone=&phone}
 if username!="" {user.LoginUsername=&username}
 if err:=a.DB.Create(&user).Error;err!=nil{return err}
 slog.Info("Account created","user_id",user.ID,"role",user.Role)
 return nil
}
func (a Auth) Login(identifier,password string)(string,int,error){
 identifier=strings.ToLower(strings.TrimSpace(identifier))
 mobile:=mobilePattern.MatchString(identifier)
 email:=validEmail(identifier)
 if !mobile && !email && !usernamePattern.MatchString(identifier) {return "",0,ErrInvalidLoginIdentifier}
 if len(password)==0 || len(password)>72 {return "",0,ErrInvalidCredentials}

 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 var u models.User
 query:=a.DB.WithContext(ctx).Omit("ProfilePhoto")
 if mobile {
  query=query.Where("login_phone = ?",identifier)
 } else if email {
  query=query.Where("email = ?",identifier)
 } else {
  query=query.Where("login_username = ? AND role = ?",identifier,"delivery_executive")
 }
 if err:=query.First(&u).Error;err!=nil {
  if errors.Is(err,gorm.ErrRecordNotFound) {return "",0,ErrAccountNotRegistered}
  return "",0,err
 }
 if !u.Active || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash),[]byte(password))!=nil {
  return "",0,ErrInvalidCredentials
 }
 token,err:=a.startSession(ctx,u)
 if err==nil{slog.Info("Account logged in","user_id",u.ID,"role",u.Role)}
 return token,0,err
}

func (a Auth) ChangePassword(userID uint64, current, next string) error {
 if !validNewPassword(next) {return ErrPasswordFormat}
 if current==next || len(current)>72 {
  return errors.New("Choose a different password.")
 }
 var user models.User
 if err:=a.DB.Select("id","password_hash").Where("id = ? AND active = ?",userID,true).First(&user).Error;err!=nil ||
  bcrypt.CompareHashAndPassword([]byte(user.PasswordHash),[]byte(current))!=nil {
  return errors.New("The current password is incorrect.")
 }
 hash,err:=bcrypt.GenerateFromPassword([]byte(next),bcrypt.DefaultCost)
 if err!=nil{return errors.New("Could not change the password.")}
 update:=a.DB.Model(&models.User{}).Where("id = ? AND password_hash = ? AND active = ?",userID,user.PasswordHash,true).
  Updates(map[string]interface{}{"password_hash":string(hash),"session_version":gorm.Expr("session_version + 1")})
 if update.Error!=nil || update.RowsAffected!=1 {return errors.New("Could not change the password.")}
 return nil
}

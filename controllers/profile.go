package controllers

import (
 "errors"
 mysql "github.com/go-sql-driver/mysql"
	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/SamyakNaranje/E-Commerce-Application/services"
	"github.com/gin-gonic/gin"
	"net/http"
	"strings"
)

func (a Auth) Profile(c *gin.Context) {
	user := c.MustGet("user").(models.User)
	var photo string
	if err := a.Service.DB.WithContext(c.Request.Context()).Model(&models.User{}).Where("id = ?", user.ID).Select("COALESCE(profile_photo, '')").Scan(&photo).Error; err != nil {
		catalogError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"photo": photo})
}

func (a Auth) UpdateProfile(c *gin.Context) {
	var input struct {
		Name         string  `json:"name" binding:"required,max=120"`
		Phone        string  `json:"phone"`
		Avatar       *string `json:"profile_avatar"`
		Photo        *string `json:"photo"`
		CustomerType *string `json:"customer_type"`
	}
	if c.ShouldBindJSON(&input) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Enter a valid name and mobile number."})
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Phone = strings.TrimSpace(input.Phone)
	if input.Name == "" || (input.Phone != "" && !phonePattern.MatchString(input.Phone)) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Enter a name and a valid 10-digit Indian mobile number."})
		return
	}
	user := c.MustGet("user").(models.User)
	updates := map[string]interface{}{"name": input.Name, "phone": input.Phone}
	if user.Role == "customer" {
		if user.Email == nil && input.Phone == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Keep a mobile number on this account so you can sign in."})
			return
		}
		if input.Phone == "" {
			updates["login_phone"] = nil
		} else {
			updates["login_phone"] = input.Phone
		}
		if input.CustomerType != nil {
			if *input.CustomerType != "retail" && *input.CustomerType != "wholesale" {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Choose retail or wholesale."})
				return
			}
			if *input.CustomerType != user.CustomerType {
				updates["customer_type"] = *input.CustomerType
				updates["wholesale_approved"] = false
			}
		}
	}
	if input.Avatar != nil {
		if !services.ValidProfileAvatar(*input.Avatar) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Choose a valid demo profile picture."})
			return
		}
		updates["profile_avatar"] = *input.Avatar
	}
	if input.Photo != nil {
		photo := ""
		if *input.Photo != "" {
			var ok bool
			photo, ok = compressProfilePhoto(*input.Photo)
			if !ok {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Choose a valid JPEG profile photo under 300 KB."})
				return
			}
		}
		updates["profile_photo"] = photo
	}
	if err := a.Service.DB.WithContext(c.Request.Context()).Model(&user).Updates(updates).Error; err != nil {
      var duplicate *mysql.MySQLError
      if errors.As(err,&duplicate) && duplicate.Number==1062 && input.Phone!="" {
        c.JSON(http.StatusConflict, gin.H{"error":"This mobile number is already linked to another account."})
        return
      }
		catalogError(c, err)
		return
	}
	c.JSON(http.StatusOK, user)
}

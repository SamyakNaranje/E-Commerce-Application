package controllers

import (
	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/gin-gonic/gin"
	"net/http"
	"strings"
)

func (a Auth) UpdateProfile(c *gin.Context) {
	var input struct {
		Name  string `json:"name" binding:"required,max=120"`
		Phone string `json:"phone"`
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
	if err := a.Service.DB.WithContext(c.Request.Context()).Model(&user).Updates(map[string]interface{}{"name": input.Name, "phone": input.Phone}).Error; err != nil {
		catalogError(c, err)
		return
	}
	c.JSON(http.StatusOK, user)
}

package controllers

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// The admin UI requests one extra row to determine whether Next is available.
func adminListPage(c *gin.Context) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		if c.Query("page_size") != "10" {
			return db
		}
		page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
		if err != nil || page < 1 || page > 100000 {
			return db.Where("1 = 0")
		}
		return db.Offset((page - 1) * 10).Limit(11)
	}
}

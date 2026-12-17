package controllers

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/gin-gonic/gin"
)

const embeddedPhotoPrefix = "data:image/jpeg;base64,"

// Select only the URL of external images. Uploaded JPEGs are downloaded separately.
const catalogImageColumns = `id, product_id, created_at, updated_at,
 CASE WHEN LEFT(url, 23) = 'data:image/jpeg;base64,' THEN '' ELSE url END AS url,
 LEFT(url, 23) = 'data:image/jpeg;base64,' AS embedded`

type catalogImage struct {
	ID        uint64    `json:"id"`
	ProductID uint64    `json:"ProductID"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	URL       string    `json:"URL"`
	Embedded  bool      `json:"-"`
}

func (image catalogImage) publicURL() string {
	if image.Embedded {
		return fmt.Sprintf("/media/products/%d?v=%d", image.ID, image.UpdatedAt.UnixMicro())
	}
	return image.URL
}

func (h Catalog) ProductMedia(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.Status(http.StatusNotFound)
		return
	}
	var image models.ProductImage
	err = h.DB.WithContext(c.Request.Context()).Model(&models.ProductImage{}).
		Select("product_images.id", "product_images.url", "product_images.updated_at").
		Joins("JOIN products ON products.id = product_images.product_id AND products.active = TRUE").
		Where("product_images.id = ?", id).First(&image).Error
	if err != nil {
		catalogError(c, err)
		return
	}
	if !strings.HasPrefix(image.URL, embeddedPhotoPrefix) {
		c.Status(http.StatusNotFound)
		return
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(image.URL, embeddedPhotoPrefix))
	if err != nil || len(data) == 0 || http.DetectContentType(data) != "image/jpeg" {
		c.Status(http.StatusNotFound)
		return
	}
	if c.Query("v") == strconv.FormatInt(image.UpdatedAt.UnixMicro(), 10) {
		c.Header("Cache-Control", "public, max-age=86400, immutable")
	} else {
		c.Header("Cache-Control", "no-cache")
	}
	c.Header("Content-Type", "image/jpeg")
	c.Header("ETag", fmt.Sprintf(`"%x"`, sha256.Sum256(data)))
	http.ServeContent(c.Writer, c.Request, "product.jpg", image.UpdatedAt, bytes.NewReader(data))
}

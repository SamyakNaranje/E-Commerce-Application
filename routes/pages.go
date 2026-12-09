package routes

import (
	"bytes"
	"net/http"
	"os"
	"regexp"

	"github.com/SamyakNaranje/E-Commerce-Application/services"
	"github.com/gin-gonic/gin"
)

var validRevision = regexp.MustCompile("^[a-f0-9]{32}$")

func registerPages(r *gin.Engine, auth services.Auth) {
	stamp := os.Getenv("SHOP_DEV_STAMP")
	dev := stamp != "" && os.Getenv("APP_ENV") != "production"
	if dev {
		r.Use(func(c *gin.Context) {
			c.Header("Cache-Control", "no-store")
			c.Request.Header.Del("If-Modified-Since")
			c.Next()
		})
		r.GET("/__dev/version", func(c *gin.Context) {
			value, err := os.ReadFile(stamp)
			if err != nil || !validRevision.Match(value) {
				c.Status(http.StatusServiceUnavailable)
				return
			}
			c.Data(http.StatusOK, "text/plain", value)
		})
	}

	page := func(path string) gin.HandlerFunc {
		return func(c *gin.Context) {
			if !dev {
				c.File(path)
				return
			}
			revision, err := os.ReadFile(stamp)
			if err != nil || !validRevision.Match(revision) {
				c.Status(http.StatusServiceUnavailable)
				return
			}
			html, err := os.ReadFile(path)
			if err != nil {
				c.Status(http.StatusInternalServerError)
				return
			}
			script := `<script>(async function watch(){try{const r=await fetch('/__dev/version',{cache:'no-store'});if(r.ok&&(await r.text())!=='` + string(revision) + `'){location.reload();return}}catch{}setTimeout(watch,450)})();</script>`
			c.Data(http.StatusOK, "text/html; charset=utf-8", bytes.Replace(html, []byte("</body>"), []byte(script+"</body>"), 1))
		}
	}
	storefront := page("views/live-storefront.html")
	r.GET("/", func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		if token, err := c.Cookie("session"); err == nil {
			if user, _, _, err := auth.Verify(c.Request.Context(), token); err == nil {
				switch user.Role {
				case "admin":
					c.Redirect(http.StatusFound, "/admin")
					return
				case "delivery_executive":
					c.Redirect(http.StatusFound, "/delivery-executive")
					return
				}
			}
		}
		storefront(c)
	})
	r.GET("/admin/login", func(c *gin.Context) { c.Redirect(http.StatusFound, "/login") })
	for _, path := range []string{"/account", "/login", "/admin", "/delivery-executive"} {
		r.GET(path, page("views/shop.html"))
	}
}

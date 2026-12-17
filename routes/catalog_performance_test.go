package routes

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/config"
	"github.com/SamyakNaranje/E-Commerce-Application/models"
	"github.com/gin-gonic/gin"
)

func TestCompressedStaticAsset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.js")
	data := []byte(strings.Repeat("const message='Beauty Hub';\n", 100))
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	registerTextAsset(router, "/test.js", path, "text/javascript")
	call := func(encoding, etag string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/test.js", nil)
		req.Header.Set("Accept-Encoding", encoding)
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	compressed := call("gzip", "")
	if compressed.Code != 200 || compressed.Header().Get("Content-Encoding") != "gzip" || compressed.Body.Len() >= len(data) {
		t.Fatal("expected a smaller gzip representation")
	}
	reader, err := gzip.NewReader(compressed.Body)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := io.ReadAll(reader)
	reader.Close()
	if err != nil || !bytes.Equal(decoded, data) {
		t.Fatal("compressed response changed file contents")
	}
	if unchanged := call("gzip", compressed.Header().Get("ETag")); unchanged.Code != 304 {
		t.Fatalf("expected conditional request to return 304, got %d", unchanged.Code)
	}
	identity := call("gzip;q=0", "")
	if identity.Header().Get("Content-Encoding") != "" || !bytes.Equal(identity.Body.Bytes(), data) {
		t.Fatal("gzip must honor the client's encoding preferences")
	}
}

func TestCatalogMediaDelivery(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("dedicated test database required")
	}
	db, err := config.OpenMySQL(dsn)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := config.Migrate(db); err != nil {
		t.Fatal(err)
	}
	stamp := fmt.Sprint(time.Now().UnixNano())
	category := models.Category{Name: "Media test " + stamp}
	if err := db.Create(&category).Error; err != nil {
		t.Fatal(err)
	}
	product := models.Product{Name: "Media Test", SKU: "media-" + stamp, CategoryID: category.ID, Active: true}
	if err := db.Create(&product).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Inventory{ProductID: product.ID, Quantity: 2}).Error; err != nil {
		t.Fatal(err)
	}
	var picture bytes.Buffer
	if err := jpeg.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 4, 4)), nil); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.ProductImage{ProductID: product.ID, URL: "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(picture.Bytes())}).Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	Register(router, db)
	call := func(path, etag string, expected int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest("GET", path, nil)
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != expected {
			t.Fatalf("%s: expected %d, got %d: %s", path, expected, w.Code, w.Body)
		}
		return w
	}
	list := call(fmt.Sprintf("/api/products?category_id=%d", category.ID), "", 200)
	var catalog struct{ Items []struct{ Image string } }
	if err := json.Unmarshal(list.Body.Bytes(), &catalog); err != nil || len(catalog.Items) != 1 || !strings.HasPrefix(catalog.Items[0].Image, "/media/products/") {
		t.Fatalf("catalog must deliver a small media reference: %s", list.Body)
	}
	url := catalog.Items[0].Image
	for _, path := range []string{fmt.Sprintf("/api/products/%d", product.ID), "/api/category-previews"} {
		response := call(path, "", 200)
		if !strings.Contains(response.Body.String(), url) || strings.Contains(response.Body.String(), "data:image/jpeg;base64,") {
			t.Fatalf("%s did not use the media reference", path)
		}
	}
	media := call(url, "", 200)
	if !bytes.Equal(media.Body.Bytes(), picture.Bytes()) || !strings.Contains(media.Header().Get("Cache-Control"), "immutable") || media.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatal("media bytes or cache headers differ")
	}
	call(url, media.Header().Get("ETag"), 304)
	if err := db.Model(&product).Update("active", false).Error; err != nil {
		t.Fatal(err)
	}
	call(url, "", 404)
}

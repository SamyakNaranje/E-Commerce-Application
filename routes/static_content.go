package routes

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type staticRepresentation struct {
	data []byte
	etag string
}

func representation(data []byte) staticRepresentation {
	return staticRepresentation{data: data, etag: fmt.Sprintf(`"%x"`, sha256.Sum256(data))}
}

func acceptsGzip(value string) bool {
	wildcard := false
	for _, item := range strings.Split(value, ",") {
		parts := strings.Split(item, ";")
		encoding := strings.ToLower(strings.TrimSpace(parts[0]))
		quality := 1.0
		for _, parameter := range parts[1:] {
			key, val, ok := strings.Cut(strings.TrimSpace(parameter), "=")
			if ok && strings.EqualFold(key, "q") {
				parsed, err := strconv.ParseFloat(val, 64)
				if err != nil || parsed < 0 || parsed > 1 {
					quality = 0
				} else {
					quality = parsed
				}
			}
		}
		if encoding == "gzip" {
			return quality > 0
		}
		if encoding == "*" {
			wildcard = quality > 0
		}
	}
	return wildcard
}

// The text files contain no session credentials. Compress once per file change
// and reuse both representations without compressing private API responses.
func staticText(path, contentType string) gin.HandlerFunc {
	var mu sync.Mutex
	var modified time.Time
	var size int64
	var plain, compressed staticRepresentation
	return func(c *gin.Context) {
		info, err := os.Stat(path)
		if err != nil {
			c.Status(http.StatusNotFound)
			return
		}
		mu.Lock()
		if plain.data == nil || !modified.Equal(info.ModTime()) || size != info.Size() {
			data, err := os.ReadFile(path)
			if err != nil {
				mu.Unlock()
				c.Status(http.StatusInternalServerError)
				return
			}
			var buffer bytes.Buffer
			writer := gzip.NewWriter(&buffer)
			_, err = writer.Write(data)
			closeErr := writer.Close()
			if err != nil || closeErr != nil {
				mu.Unlock()
				c.Status(http.StatusInternalServerError)
				return
			}
			plain, compressed = representation(data), representation(buffer.Bytes())
			modified, size = info.ModTime(), info.Size()
		}
		result, lastModified := plain, modified
		useGzip := acceptsGzip(c.GetHeader("Accept-Encoding")) && len(compressed.data) < len(plain.data)
		if useGzip {
			result = compressed
		}
		mu.Unlock()
		c.Header("Content-Type", contentType)
		c.Writer.Header().Add("Vary", "Accept-Encoding")
		if useGzip {
			c.Header("Content-Encoding", "gzip")
		}
		c.Header("ETag", result.etag)
		http.ServeContent(c.Writer, c.Request, filepath.Base(path), lastModified, bytes.NewReader(result.data))
	}
}

func registerTextAsset(r *gin.Engine, url, path, contentType string) {
	serve := staticText(path, contentType)
	handler := func(c *gin.Context) {
		if c.Writer.Header().Get("Cache-Control") == "" {
			c.Header("Cache-Control", "public, max-age=300, must-revalidate")
		}
		serve(c)
	}
	r.GET(url, handler)
	r.HEAD(url, handler)
}

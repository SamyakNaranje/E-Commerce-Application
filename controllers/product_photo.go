package controllers

import (
	"bytes"
	"encoding/base64"
	"image/jpeg"
	"strings"
)

// Store only a decoded and re-encoded JPEG from the admin upload form.
func productPhoto(value string) (string, bool) {
	if value == "" {
		return "", true
	}
	const prefix = "data:image/jpeg;base64,"
	if !strings.HasPrefix(value, prefix) || len(value) > 750000 {
		return "", false
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, prefix))
	if err != nil {
		return "", false
	}
	size, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || size.Width > 1200 || size.Height > 1200 {
		return "", false
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return "", false
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 82}); err != nil {
		return "", false
	}
	return prefix + base64.StdEncoding.EncodeToString(out.Bytes()), true
}

package controllers

import (
	"bytes"
	"encoding/base64"
	"image/jpeg"
	"strings"
)

const profilePhotoJPEG = "data:image/jpeg;base64,"
const profilePhotoMaxBytes = 300000

func compressProfilePhoto(value string) (string, bool) {
	if !strings.HasPrefix(value, profilePhotoJPEG) || len(value) > len(profilePhotoJPEG)+base64.StdEncoding.EncodedLen(profilePhotoMaxBytes) {
		return "", false
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, profilePhotoJPEG))
	if err != nil || len(data) >= profilePhotoMaxBytes {
		return "", false
	}
	dimensions, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || dimensions.Width > 640 || dimensions.Height > 640 {
		return "", false
	}
	photo, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return "", false
	}
	for _, quality := range []int{80, 65, 50, 35} {
		var out bytes.Buffer
		if err := jpeg.Encode(&out, photo, &jpeg.Options{Quality: quality}); err != nil {
			return "", false
		}
		if out.Len() < profilePhotoMaxBytes {
			return profilePhotoJPEG + base64.StdEncoding.EncodeToString(out.Bytes()), true
		}
	}
	return "", false
}

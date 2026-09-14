package util

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
)

func DeviceFingerprint(r *http.Request) string {
	ua := r.UserAgent()
	deviceID := r.Header.Get("X-Device_Id")

	h := sha256.Sum256([]byte(ua + "|" + deviceID))
	return hex.EncodeToString(h[:])
}

func ClientIP(r *http.Request) string {
	return middleware.GetClientIP(r.Context())
}

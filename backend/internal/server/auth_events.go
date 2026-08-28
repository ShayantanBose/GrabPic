package server

import (
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"

	"github.com/ShayantanBose/GrabPic/internal/models"
	"github.com/ShayantanBose/GrabPic/internal/store"
	"github.com/aarondl/authboss/v3"
	"github.com/go-chi/chi/v5/middleware"
)

func RegisterAuthEvents(ab *authboss.Authboss, storer *store.CachedUserStorer, logger *slog.Logger) {
	ab.Events.After(authboss.EventAuth, func(w http.ResponseWriter, r *http.Request, handled bool) (bool, error) {
		user, err := ab.CurrentUser(r)
		if err != nil {
			logger.Error("auth event: failed to get current user", "error", err)
			return false, nil
		}
		if user == nil {
			return false, nil // unauthenticated — normal, no log
		}
		u, ok := user.(*models.User)
		if !ok {
			return false, nil
		}

		fingerprint := deviceFingerprint(r)
		ip := clientIP(r)

		if err := storer.RecordLoginAndNotifyIfNewDevice(r.Context(), u.ID, u.Email, fingerprint, ip); err != nil {
			logger.Error("auth event: failed to record login", "user_id", u.ID, "email", u.Email, "error", err)
		}

		return false, nil
	})
}

func deviceFingerprint(r *http.Request) string {
	ua := r.UserAgent()
	deviceID := r.Header.Get("X-Device_Id")

	h := sha256.Sum256([]byte(ua + "|" + deviceID))
	return hex.EncodeToString(h[:])
}

func clientIP(r *http.Request) string {
	return middleware.GetClientIP(r.Context())
}

package middleware

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"github.com/ShayantanBose/GrabPic/internal/models"
	"github.com/ShayantanBose/GrabPic/internal/store"
)

func RequireEventMembership(db *gorm.DB) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			eventID := chi.URLParam(r, "eventID")
			userID, ok := store.UserIDFromContext(r.Context())
			if !ok {
				http.Error(w, "failed to fetch user_id from session", http.StatusUnauthorized)
				return
			}

			var membership models.EventMembership
			err := db.WithContext(r.Context()).Where("event_id = ? AND user_id = ?", eventID, userID).First(&membership).Error
			if err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					http.Error(w, "not a member of this event", http.StatusForbidden)
					return
				}
				http.Error(w, "failed to verify event membership", http.StatusInternalServerError)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

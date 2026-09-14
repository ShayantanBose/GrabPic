package server

import (
	"log/slog"
	"net/http"

	"github.com/ShayantanBose/GrabPic/internal/models"
	"github.com/ShayantanBose/GrabPic/internal/store"
	"github.com/ShayantanBose/GrabPic/internal/util"
	"github.com/aarondl/authboss/v3"
)

func RegisterAuthEvents(ab *authboss.Authboss, storer *store.CachedUserStorer, logger *slog.Logger) {
	ab.Events.After(authboss.EventAuth, func(w http.ResponseWriter, r *http.Request, handled bool) (bool, error) {
		user, err := ab.CurrentUser(r)
		if err != nil {
			logger.Error("auth event: failed to get current user", "error", err)
			return false, nil
		}
		if user == nil {
			return false, nil
		}
		u, ok := user.(*models.User)
		if !ok {
			return false, nil
		}

		if err := storer.RecordLoginAndNotifyIfNewDevice(r.Context(), u.ID, u.Email, util.DeviceFingerprint(r), util.ClientIP(r)); err != nil {
			logger.Error("auth event: failed to record login", "user_id", u.ID, "email", u.Email, "error", err)
		}

		return false, nil
	})
}

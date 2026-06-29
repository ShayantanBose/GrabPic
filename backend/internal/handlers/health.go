package handlers

import (
	"net/http"

	"github.com/ShayantanBose/GrabPic/internal/util"
)

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	h.logger.Debug("health check request", "method", r.Method, "path", r.URL.Path)
	util.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) Ready(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	sqlDB, err := h.db.DB()
	if err != nil || sqlDB.PingContext(ctx) != nil {
		util.JSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "not ready",
			"reason": "database unavailable",
		})
		return
	}

	if err := h.redis.Ping(ctx).Err(); err != nil {
		util.JSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "not ready",
			"reason": "redis unavailable",
		})
		return
	}
	util.JSON(w, http.StatusOK, map[string]string{
		"status": "ready",
	})
}

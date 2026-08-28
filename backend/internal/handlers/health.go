package handlers

import (
	"net/http"

	"github.com/ShayantanBose/GrabPic/internal/util"
)

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	h.logger.Debug("health check request", "method", r.Method, "path", r.URL.Path)
	util.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"}, h.logger)
}

func (h *Handler) Ready(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	sqlDB, err := h.db.DB()
	if err != nil {
		h.logger.Error("ready check: failed to get db handle", "error", err)
		util.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "not ready",
			"reason": "database unavailable",
		}, h.logger)
		return
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		h.logger.Error("ready check: database ping failed", "error", err)
		util.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "not ready",
			"reason": "database unavailable",
		}, h.logger)
		return
	}

	if err := h.redis.Ping(ctx).Err(); err != nil {
		h.logger.Error("ready check: redis ping failed", "error", err)
		util.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "not ready",
			"reason": "redis unavailable",
		}, h.logger)
		return
	}
	util.WriteJSON(w, http.StatusOK, map[string]string{
		"status": "ready",
	}, h.logger)
}

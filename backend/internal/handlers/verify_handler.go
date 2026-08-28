package handlers

import (
	"errors"
	"net/http"

	"github.com/ShayantanBose/GrabPic/internal/store"
	"github.com/ShayantanBose/GrabPic/internal/util"
)

func (h *Handler) Verify(w http.ResponseWriter, r *http.Request) {
	selector := r.URL.Query().Get("selector")
	verifier := r.URL.Query().Get("verifier")

	if selector == "" || verifier == "" {
		util.WriteError(w, http.StatusBadRequest, "invalid verification link", h.logger)
		return
	}

	err := h.userStorer.VerifyUser(r.Context(), selector, verifier)
	if err != nil {
		if errors.Is(err, store.ErrInvalidToken) {
			h.logger.Debug("invalid verification token", "error", err)
			util.WriteError(w, http.StatusBadRequest, "invalid or expired verification link", h.logger)
			return
		}
		h.logger.Error("failed to verify user", "error", err)
		util.WriteError(w, http.StatusInternalServerError, "internal error", h.logger)
		return
	}

	util.WriteJSON(w, http.StatusOK, map[string]string{
		"message": "email verified",
	}, h.logger)
}

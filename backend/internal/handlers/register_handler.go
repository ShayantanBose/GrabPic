package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/ShayantanBose/GrabPic/internal/models"
	"github.com/ShayantanBose/GrabPic/internal/store"
	"github.com/ShayantanBose/GrabPic/internal/util"
	"golang.org/x/crypto/bcrypt"
)

type registerRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		util.WriteError(w, http.StatusBadRequest, "invalid request body", h.logger)
		return
	}

	if req.Username == "" || req.Email == "" || req.Password == "" {
		util.WriteError(w, http.StatusBadRequest, "username, email and password are required", h.logger)
		return
	}

	if len(req.Password) < 8 {
		util.WriteError(w, http.StatusBadRequest, "password must be atleast 8 characters", h.logger)
		return
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		h.logger.Error("failed to hash password", "error", err)
		util.WriteError(w, http.StatusInternalServerError, "internal error", h.logger)
		return
	}

	u := &models.User{
		Username: req.Username,
		Email:    req.Email,
		Password: string(hashed),
	}

	if err := h.userStorer.CreateUser(r.Context(), u); err != nil {
		switch {
		case errors.Is(err, store.ErrEmailExists):
			h.logger.Debug("registration conflict", "email", req.Email, "error", err)
			util.WriteError(w, http.StatusConflict, "email already registered", h.logger)
		case errors.Is(err, store.ErrUsernameExists):
			h.logger.Debug("registration conflict", "email", req.Email, "error", err)
			util.WriteError(w, http.StatusConflict, "username already taken", h.logger)
		default:
			h.logger.Error("failed to create user", "email", req.Email, "username", req.Username, "error", err)
			util.WriteError(w, http.StatusInternalServerError, "registration failed", h.logger)
		}
		return
	}

	util.WriteJSON(w, http.StatusCreated, map[string]string{
		"message": "account created, check your email to verify",
	}, h.logger)
}
